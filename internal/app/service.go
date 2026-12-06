// Package app is the Go side of the GUI: every exported method on
// DiskService can be called from the frontend, which gets typed TypeScript
// bindings for it.
package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lpederson/disk-usage-scanner/internal/reveal"
	"github.com/lpederson/disk-usage-scanner/internal/scan"
	"github.com/lpederson/disk-usage-scanner/internal/volumes"
)

// Event names sent to the frontend.
const (
	EventProgress = "scan:progress"
	EventDone     = "scan:done"
)

// MaxEntries caps how many items one folder view returns. A folder holding
// 100,000 files would otherwise make the UI crawl; the rest are summed up
// into one "smaller items" row.
const MaxEntries = 400

// ProgressEvent is sent several times a second while a scan runs.
type ProgressEvent struct {
	ScanID int    `json:"scanId"`
	Path   string `json:"path"`
	scan.Progress
}

// DoneEvent is sent once when a scan finishes, fails or is cancelled.
type DoneEvent struct {
	ScanID    int    `json:"scanId"`
	Path      string `json:"path"`
	Cancelled bool   `json:"cancelled"`
	Error     string `json:"error,omitempty"`
	scan.Progress
}

// Entry is one file or folder in a folder view.
type Entry struct {
	Name    string    `json:"name"`
	Dir     bool      `json:"dir"`
	Kind    string    `json:"kind"` // video, image, audio, archive, code, document, app, data, other; for folders, what they mostly hold
	Size    int64     `json:"size"`
	Usage   int64     `json:"usage"`
	Files   int64     `json:"files"`
	Dirs    int64     `json:"dirs"`
	ModTime time.Time `json:"modTime"`
	Err     string    `json:"err,omitempty"`
	Skipped string    `json:"skipped,omitempty"`
	// For folders in a DirView: their biggest items, so the treemap can show
	// what's inside without another round trip.
	Preview []Preview `json:"preview,omitempty"`
}

// KindTotal is how much of a folder one type of file takes up.
type KindTotal struct {
	Kind string `json:"kind"`
	scan.Bytes
}

// Preview is a glimpse of one item inside a folder.
type Preview struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Kind  string `json:"kind"`
	Size  int64  `json:"size"`
	Usage int64  `json:"usage"`
}

const (
	previewFolders = 60 // folders in a view that get a preview
	previewItems   = 24 // items in each preview
)

// DirView is a folder and its contents, largest first.
type DirView struct {
	Path     []string `json:"path"`     // names from the scan root down
	FullPath string   `json:"fullPath"` // on disk
	Root     string   `json:"root"`     // the folder that was scanned
	Entry
	Entries     []Entry   `json:"entries"`
	HiddenCount int       `json:"hiddenCount"` // smaller items left out of Entries
	HiddenSize  int64     `json:"hiddenSize"`
	HiddenUsage int64     `json:"hiddenUsage"`
	ScannedAt   time.Time `json:"scannedAt"`
	// Everything inside, at any depth, totalled by type, largest first.
	Breakdown []KindTotal `json:"breakdown"`
}

// DiskService scans one folder or drive at a time and answers questions about it.
type DiskService struct {
	emit   func(name string, data any)
	choose func() (string, error)

	mu       sync.Mutex
	scanID   int
	cancel   context.CancelFunc
	root     *scan.Node
	rootPath string
	scanned  time.Time
}

// New wires the service to the window: emit sends events to the frontend,
// choose shows a native folder picker.
func New(emit func(string, any), choose func() (string, error)) *DiskService {
	return &DiskService{emit: emit, choose: choose}
}

// Volumes lists the drives on this machine.
func (d *DiskService) Volumes() []volumes.Volume {
	return volumes.List()
}

// Home is the user's home folder, the usual place to start.
func (d *DiskService) Home() string {
	home, _ := os.UserHomeDir()
	return home
}

// ChooseFolder shows the system folder picker. It returns "" if cancelled.
func (d *DiskService) ChooseFolder() (string, error) {
	if d.choose == nil {
		return "", errors.New("no folder picker available")
	}
	return d.choose()
}

// StartScan begins scanning path in the background, cancelling any scan in
// progress, and returns the new scan's ID. Progress and completion arrive as
// events carrying that ID.
func (d *DiskService) StartScan(path string) (int, error) {
	path, err := clean(path)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.mu.Lock()
	if d.cancel != nil {
		d.cancel()
	}
	d.scanID++
	id := d.scanID
	d.cancel = cancel
	d.mu.Unlock()

	scanner := scan.New(scan.Options{OneFileSystem: true})
	go func() {
		defer cancel()
		stopTicker := make(chan struct{})
		go func() {
			t := time.NewTicker(150 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					d.send(EventProgress, ProgressEvent{ScanID: id, Path: path, Progress: scanner.Progress()})
				case <-stopTicker:
					return
				}
			}
		}()
		tree, err := scanner.Run(ctx, path)
		close(stopTicker)

		done := DoneEvent{ScanID: id, Path: path, Progress: scanner.Progress()}
		d.mu.Lock()
		current := id == d.scanID
		switch {
		case errors.Is(err, context.Canceled):
			done.Cancelled = true
		case err != nil:
			done.Error = err.Error()
		case current:
			d.root, d.rootPath, d.scanned = tree, path, time.Now()
		}
		if current {
			d.cancel = nil
		}
		d.mu.Unlock()
		d.send(EventDone, done)
	}()
	return id, nil
}

// Cancel stops the scan in progress, if any. The previous results stay.
func (d *DiskService) Cancel() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.cancel != nil {
		d.cancel()
	}
}

// Dir returns a folder from the last finished scan. path lists folder names
// from the scanned root down; empty means the root itself.
func (d *DiskService) Dir(path []string) (DirView, error) {
	d.mu.Lock()
	root, rootPath, scanned := d.root, d.rootPath, d.scanned
	d.mu.Unlock()
	if root == nil {
		return DirView{}, errors.New("nothing has been scanned yet")
	}
	n := root.Find(path)
	if n == nil {
		return DirView{}, fmt.Errorf("%s isn't in the scan", strings.Join(path, "/"))
	}
	view := DirView{
		Path:      append([]string{}, path...),
		FullPath:  filepath.Join(append([]string{rootPath}, path...)...),
		Root:      rootPath,
		Entry:     entry(n),
		ScannedAt: scanned,
	}
	if len(path) == 0 {
		view.Name = rootPath
	}
	for i, c := range n.Children {
		if i >= MaxEntries {
			view.HiddenCount++
			view.HiddenSize += c.Size
			view.HiddenUsage += c.Usage
			continue
		}
		e := entry(c)
		if c.Dir && i < previewFolders {
			for _, g := range c.Children[:min(len(c.Children), previewItems)] {
				e.Preview = append(e.Preview, Preview{Name: g.Name, Dir: g.Dir, Kind: g.MainKind(), Size: g.Size, Usage: g.Usage})
			}
		}
		view.Entries = append(view.Entries, e)
	}
	if view.Entries == nil {
		view.Entries = []Entry{}
	}
	view.Breakdown = []KindTotal{}
	for k, b := range n.Kinds {
		view.Breakdown = append(view.Breakdown, KindTotal{Kind: k, Bytes: b})
	}
	slices.SortFunc(view.Breakdown, func(a, b KindTotal) int {
		if a.Usage != b.Usage {
			return cmp.Compare(b.Usage, a.Usage)
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	return view, nil
}

// Reveal shows an item from the last scan in Finder, Explorer or the file manager.
func (d *DiskService) Reveal(path []string) error {
	d.mu.Lock()
	rootPath := d.rootPath
	d.mu.Unlock()
	if rootPath == "" {
		return errors.New("nothing has been scanned yet")
	}
	for _, p := range path {
		if p == ".." || strings.ContainsAny(p, `/\`) {
			return errors.New("invalid path")
		}
	}
	return reveal.Path(filepath.Join(append([]string{rootPath}, path...)...))
}

func (d *DiskService) send(name string, data any) {
	if d.emit != nil {
		d.emit(name, data)
	}
}

func entry(n *scan.Node) Entry {
	return Entry{Name: n.Name, Dir: n.Dir, Kind: n.MainKind(), Size: n.Size, Usage: n.Usage,
		Files: n.Files, Dirs: n.Dirs, ModTime: n.ModTime, Err: n.Err, Skipped: n.Skipped}
}

// clean expands ~, makes the path absolute and checks it's a folder.
func clean(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", errors.New("choose a folder to scan")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("can't open %s", abs)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is a file, not a folder", abs)
	}
	return abs, nil
}
