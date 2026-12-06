package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu     sync.Mutex
	events []any
	done   chan DoneEvent
}

func newRecorder() *recorder { return &recorder{done: make(chan DoneEvent, 10)} }

func (r *recorder) emit(name string, data any) {
	r.mu.Lock()
	r.events = append(r.events, data)
	r.mu.Unlock()
	if d, ok := data.(DoneEvent); ok {
		r.done <- d
	}
}

func (r *recorder) wait(t *testing.T) DoneEvent {
	t.Helper()
	select {
	case d := <-r.done:
		return d
	case <-time.After(10 * time.Second):
		t.Fatal("scan never finished")
		return DoneEvent{}
	}
}

func write(t *testing.T, path string, size int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanThenBrowse(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "Movies", "holiday.mp4"), 90_000)
	write(t, filepath.Join(root, "Movies", "trailer.mov"), 10_000)
	write(t, filepath.Join(root, "notes.txt"), 500)

	rec := newRecorder()
	svc := New(rec.emit, nil)
	if _, err := svc.Dir(nil); err == nil {
		t.Error("Dir before any scan should fail")
	}
	id, err := svc.StartScan(root)
	if err != nil {
		t.Fatal(err)
	}
	done := rec.wait(t)
	if done.ScanID != id || done.Cancelled || done.Error != "" || done.Files != 3 {
		t.Fatalf("done = %+v", done)
	}

	top, err := svc.Dir(nil)
	if err != nil {
		t.Fatal(err)
	}
	if top.Name != root || top.Size != 100_500 || len(top.Entries) != 2 || top.Entries[0].Name != "Movies" || top.Entries[0].Kind != "video" {
		t.Errorf("root view = %+v", top)
	}

	if b := top.Breakdown; len(b) != 2 || b[0].Kind != "video" || b[0].Size != 100_000 || b[1].Kind != "document" {
		t.Errorf("breakdown = %+v", b)
	}
	if pv := top.Entries[0].Preview; len(pv) != 2 || pv[0].Name != "holiday.mp4" || pv[0].Kind != "video" {
		t.Errorf("Movies preview = %+v", pv)
	}

	movies, err := svc.Dir([]string{"Movies"})
	if err != nil {
		t.Fatal(err)
	}
	if movies.FullPath != filepath.Join(root, "Movies") || movies.Entries[0].Name != "holiday.mp4" || movies.Entries[0].Kind != "video" {
		t.Errorf("movies view = %+v", movies)
	}
	if _, err := svc.Dir([]string{"Nope"}); err == nil {
		t.Error("unknown folder should fail")
	}
}

func TestHugeFoldersAreCapped(t *testing.T) {
	root := t.TempDir()
	for i := range MaxEntries + 25 {
		write(t, filepath.Join(root, fmt.Sprintf("f%04d", i)), 1)
	}
	rec := newRecorder()
	svc := New(rec.emit, nil)
	svc.StartScan(root)
	rec.wait(t)
	view, _ := svc.Dir(nil)
	if len(view.Entries) != MaxEntries || view.HiddenCount != 25 || view.HiddenSize != 25 {
		t.Errorf("entries %d hidden %d (%d bytes)", len(view.Entries), view.HiddenCount, view.HiddenSize)
	}
}

func TestNewScanCancelsTheOldOne(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, filepath.Join(b, "x"), 10)
	rec := newRecorder()
	svc := New(rec.emit, nil)
	first, _ := svc.StartScan(a)
	second, _ := svc.StartScan(b)

	results := map[int]DoneEvent{}
	for len(results) < 2 {
		d := rec.wait(t)
		results[d.ScanID] = d
	}
	if results[second].Cancelled || results[second].Files != 1 {
		t.Errorf("second scan = %+v", results[second])
	}
	_ = first // may finish or be cancelled, depending on timing; either is fine
	view, _ := svc.Dir(nil)
	if view.Root != b {
		t.Errorf("results are for %s, want the latest scan %s", view.Root, b)
	}
}

func TestStartScanValidates(t *testing.T) {
	svc := New(nil, nil)
	file := filepath.Join(t.TempDir(), "f.txt")
	write(t, file, 1)
	for _, p := range []string{"", "   ", file, filepath.Join(t.TempDir(), "missing")} {
		if _, err := svc.StartScan(p); err == nil {
			t.Errorf("StartScan(%q) should fail", p)
		}
	}
	if home, _ := os.UserHomeDir(); home != "" {
		if p, err := clean("~"); err != nil || p != home {
			t.Errorf("clean(~) = %q, %v", p, err)
		}
	}
}

func TestRevealRejectsEscapes(t *testing.T) {
	rec := newRecorder()
	svc := New(rec.emit, nil)
	svc.StartScan(t.TempDir())
	rec.wait(t)
	for _, p := range [][]string{{".."}, {"a/../../etc"}} {
		if err := svc.Reveal(p); err == nil {
			t.Errorf("Reveal(%v) should be refused", p)
		}
	}
}
