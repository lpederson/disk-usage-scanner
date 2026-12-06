// Package scan walks a directory tree concurrently and totals up how much
// space everything takes, the way du does, keeping the whole tree in memory
// so the GUI can drill into any folder instantly.
package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Node is a file or folder. Folder totals are filled in once the scan ends.
type Node struct {
	Name    string
	Dir     bool
	Size    int64 // apparent size in bytes: what the file says it holds
	Usage   int64 // bytes actually allocated on disk (sparse files, compression and block rounding differ)
	Files   int64 // files inside, at any depth (folders only)
	Dirs    int64 // folders inside, at any depth (folders only)
	ModTime time.Time
	Err     string // the folder couldn't be read (fully); its totals are a lower bound
	Skipped string // deliberately not scanned, and why

	Children []*Node // folders only; largest first once the scan ends

	// Kinds totals everything inside a folder by type of file ("video",
	// "image"…), so the GUI can say what a folder is mostly made of.
	Kinds map[string]Bytes
}

// Bytes is a pair of totals.
type Bytes struct {
	Size  int64 `json:"size"`
	Usage int64 `json:"usage"`
}

// MainKind is the type of file taking up the most space in a folder, or
// "folder" if it holds nothing.
func (n *Node) MainKind() string {
	if !n.Dir {
		return Kind(n.Name)
	}
	best, bestUsage := "folder", int64(-1)
	for k, b := range n.Kinds {
		if b.Usage > bestUsage || (b.Usage == bestUsage && k < best) {
			best, bestUsage = k, b.Usage
		}
	}
	if bestUsage <= 0 {
		return "folder"
	}
	return best
}

// Find follows a path of names down from n. It returns nil if any step is missing.
func (n *Node) Find(path []string) *Node {
	cur := n
	for _, name := range path {
		var next *Node
		for _, c := range cur.Children {
			if c.Name == name {
				next = c
				break
			}
		}
		if next == nil || !next.Dir {
			return nil
		}
		cur = next
	}
	return cur
}

// Options tune a scan.
type Options struct {
	// Workers is how many folders are read at once. Scanning is mostly waiting
	// on the disk, so this can be well above the CPU count. 0 picks a default.
	Workers int
	// OneFileSystem stays on the drive the scan started on (like du -x), so
	// scanning / doesn't wander into mounted network shares or other disks.
	OneFileSystem bool
}

// Progress is a running count, safe to read while a scan is in flight.
type Progress struct {
	Files   int64         `json:"files"`
	Dirs    int64         `json:"dirs"`
	Bytes   int64         `json:"bytes"` // on disk
	Errors  int64         `json:"errors"`
	Current string        `json:"current"` // a folder being read right now
	Elapsed time.Duration `json:"elapsed"`
}

// Scanner runs one scan. Create one per scan with New.
type Scanner struct {
	opts    Options
	sem     chan struct{}
	wg      sync.WaitGroup
	rootDev uint64
	started time.Time
	ended   atomic.Int64 // UnixNano once finished

	files, dirs, bytes, errs atomic.Int64
	current                  atomic.Pointer[string]

	seenMu sync.Mutex
	seen   map[fileID]struct{} // hard-linked files already counted
}

func New(opts Options) *Scanner {
	if opts.Workers <= 0 {
		opts.Workers = max(16, 4*runtime.GOMAXPROCS(0))
	}
	return &Scanner{opts: opts, sem: make(chan struct{}, opts.Workers), seen: map[fileID]struct{}{}}
}

// Progress reports how far the scan has got.
func (s *Scanner) Progress() Progress {
	p := Progress{Files: s.files.Load(), Dirs: s.dirs.Load(), Bytes: s.bytes.Load(), Errors: s.errs.Load()}
	if c := s.current.Load(); c != nil {
		p.Current = *c
	}
	if !s.started.IsZero() {
		end := time.Now()
		if e := s.ended.Load(); e != 0 {
			end = time.Unix(0, e)
		}
		p.Elapsed = end.Sub(s.started)
	}
	return p
}

// Run scans root and returns its tree. If ctx is cancelled it stops early and
// returns what it found so far along with ctx's error.
func (s *Scanner) Run(ctx context.Context, root string) (*Node, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", root)
	}
	s.started = time.Now()
	s.rootDev = deviceOf(info)

	tree := &Node{Name: root, Dir: true, ModTime: info.ModTime()}
	s.walk(ctx, tree, root)
	s.wg.Wait()
	s.ended.Store(time.Now().UnixNano())
	total(tree)
	return tree, ctx.Err()
}

// walk reads one folder. Subfolders go to another goroutine when a worker slot
// is free and are read inline otherwise, so the number of goroutines stays
// bounded however deep or wide the tree is, and nothing can deadlock waiting
// for a slot.
func (s *Scanner) walk(ctx context.Context, n *Node, path string) {
	s.dirs.Add(1)
	s.current.Store(&path)

	entries, err := os.ReadDir(path) // may return some entries along with an error
	if err != nil {
		n.Err = describe(err)
		s.errs.Add(1)
	}
	n.Children = make([]*Node, 0, len(entries))
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		info, err := e.Info()
		if err != nil {
			continue // deleted while we were looking
		}
		child := &Node{Name: e.Name(), ModTime: info.ModTime()}
		n.Children = append(n.Children, child)

		// Symlinks are not followed (e.IsDir is false for them), so nothing is
		// counted twice and loops are impossible.
		if e.IsDir() {
			child.Dir = true
			if s.opts.OneFileSystem && deviceOf(info) != s.rootDev {
				child.Skipped = "On a different drive"
				continue
			}
			childPath := filepath.Join(path, e.Name())
			select {
			case s.sem <- struct{}{}:
				s.wg.Go(func() {
					defer func() { <-s.sem }()
					s.walk(ctx, child, childPath)
				})
			default:
				s.walk(ctx, child, childPath)
			}
			continue
		}

		s.files.Add(1)
		child.Size = info.Size()
		usage, id, hardLinked := allocated(info)
		if hardLinked && !s.firstSighting(id) {
			usage = 0 // the same data under another name; du counts it once too
		}
		child.Usage = usage
		s.bytes.Add(usage)
	}
}

func (s *Scanner) firstSighting(id fileID) bool {
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	if _, ok := s.seen[id]; ok {
		return false
	}
	s.seen[id] = struct{}{}
	return true
}

// total adds up every folder bottom-up and sorts its contents, largest first.
func total(n *Node) {
	n.Kinds = map[string]Bytes{}
	for _, c := range n.Children {
		if c.Dir {
			total(c)
			n.Dirs += c.Dirs + 1
			n.Files += c.Files
			for k, b := range c.Kinds {
				t := n.Kinds[k]
				n.Kinds[k] = Bytes{t.Size + b.Size, t.Usage + b.Usage}
			}
		} else {
			n.Files++
			k := Kind(c.Name)
			t := n.Kinds[k]
			n.Kinds[k] = Bytes{t.Size + c.Size, t.Usage + c.Usage}
		}
		n.Size += c.Size
		n.Usage += c.Usage
	}
	slices.SortFunc(n.Children, func(a, b *Node) int {
		if a.Usage != b.Usage {
			if a.Usage > b.Usage {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
}

func describe(err error) string {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "Permission denied"
	case errors.Is(err, fs.ErrNotExist):
		return "Disappeared during the scan"
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
