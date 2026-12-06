package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tree creates files from "path": size pairs under a temp folder.
func tree(t *testing.T, files map[string]int) string {
	t.Helper()
	root := t.TempDir()
	for name, size := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") { // an empty folder
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestTotalsAndOrder(t *testing.T) {
	root := tree(t, map[string]int{
		"small.txt":        10,
		"photos/a.jpg":     30_000,
		"photos/b.jpg":     50_000,
		"photos/raw/c.dng": 100_000,
		"docs/notes.md":    2_000,
		"empty/":           0,
	})
	got, err := New(Options{Workers: 2}).Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != 182_010 {
		t.Errorf("size = %d, want 182010", got.Size)
	}
	if got.Files != 5 || got.Dirs != 4 {
		t.Errorf("files %d dirs %d, want 5 and 4", got.Files, got.Dirs)
	}
	if got.Usage < got.Size {
		t.Errorf("usage %d should be at least the size %d for plain files", got.Usage, got.Size)
	}
	if names := childNames(got); names[0] != "photos" {
		t.Errorf("largest first, got %v", names)
	}
	photos := got.Find([]string{"photos"})
	if photos == nil || photos.Size != 180_000 || photos.Files != 3 || photos.Dirs != 1 {
		t.Fatalf("photos = %+v", photos)
	}
	if got.Kinds["image"].Size != 180_000 || got.Kinds["document"].Size != 2_010 {
		t.Errorf("kinds = %+v", got.Kinds)
	}
	if photos.MainKind() != "image" || got.Find([]string{"empty"}).MainKind() != "folder" {
		t.Errorf("main kinds: photos %q, empty %q", photos.MainKind(), got.Find([]string{"empty"}).MainKind())
	}
	if raw := got.Find([]string{"photos", "raw"}); raw == nil || raw.Children[0].Name != "c.dng" {
		t.Errorf("photos/raw = %+v", raw)
	}
	if got.Find([]string{"photos", "a.jpg"}) != nil {
		t.Error("Find should not descend into a file")
	}
	if got.Find([]string{"nope"}) != nil {
		t.Error("Find of a missing name should be nil")
	}
}

func TestManyFoldersWithFewWorkers(t *testing.T) {
	// More folders than worker slots exercises the read-it-inline fallback.
	files := map[string]int{}
	for i := range 40 {
		for j := range 5 {
			files[filepath.ToSlash(filepath.Join("d"+string(rune('a'+i%26))+string(rune('0'+i/26)), "sub", "f"+string(rune('0'+j))))] = 100
		}
	}
	root := tree(t, files)
	s := New(Options{Workers: 1})
	got, err := s.Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Files != 200 || got.Size != 20_000 {
		t.Errorf("files %d size %d, want 200 and 20000", got.Files, got.Size)
	}
	if p := s.Progress(); p.Files != 200 || p.Dirs != 81 || p.Elapsed <= 0 {
		t.Errorf("progress = %+v", p)
	}
}

func TestSymlinksAreNotFollowed(t *testing.T) {
	root := tree(t, map[string]int{"real/big.bin": 50_000})
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	got, err := New(Options{}).Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Size > 50_000+100 {
		t.Errorf("size %d: the linked folder was counted twice", got.Size)
	}
	if link := find(got, "link"); link == nil || link.Dir {
		t.Errorf("link = %+v, want a non-folder entry", link)
	}
}

func TestHardLinksCountOnce(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hard-link detection is unix-only")
	}
	root := tree(t, map[string]int{"a.bin": 64 * 1024})
	if err := os.Link(filepath.Join(root, "a.bin"), filepath.Join(root, "b.bin")); err != nil {
		t.Skip(err)
	}
	got, err := New(Options{}).Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	a, b := find(got, "a.bin"), find(got, "b.bin")
	if a.Usage+b.Usage != max(a.Usage, b.Usage) {
		t.Errorf("both links counted: %d + %d", a.Usage, b.Usage)
	}
}

func TestUnreadableFolderIsReportedNotFatal(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix permissions and a non-root user")
	}
	root := tree(t, map[string]int{"locked/secret.txt": 10, "open.txt": 5})
	locked := filepath.Join(root, "locked")
	os.Chmod(locked, 0)
	t.Cleanup(func() { os.Chmod(locked, 0o755) })

	s := New(Options{})
	got, err := s.Run(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if l := find(got, "locked"); l == nil || l.Err != "Permission denied" {
		t.Errorf("locked = %+v", l)
	}
	if s.Progress().Errors != 1 || got.Size != 5 {
		t.Errorf("errors %d size %d", s.Progress().Errors, got.Size)
	}
}

func TestCancel(t *testing.T) {
	root := tree(t, map[string]int{"a/b/c.txt": 1})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err := New(Options{}).Run(ctx, root)
	if !errors.Is(err, context.Canceled) || got == nil {
		t.Errorf("got %v, %v; want a partial tree and context.Canceled", got, err)
	}
}

func TestRejectsFilesAndMissingPaths(t *testing.T) {
	root := tree(t, map[string]int{"f.txt": 1})
	if _, err := New(Options{}).Run(context.Background(), filepath.Join(root, "f.txt")); err == nil {
		t.Error("scanning a file should fail")
	}
	if _, err := New(Options{}).Run(context.Background(), filepath.Join(root, "missing")); err == nil {
		t.Error("scanning a missing path should fail")
	}
}

func TestKind(t *testing.T) {
	for name, want := range map[string]string{"Movie.MKV": "video", "IMG_001.heic": "image", "a.tar.gz": "archive", "main.go": "code", "README": "other"} {
		if got := Kind(name); got != want {
			t.Errorf("Kind(%q) = %q, want %q", name, got, want)
		}
	}
}

func find(n *Node, name string) *Node {
	for _, c := range n.Children {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func childNames(n *Node) []string {
	var out []string
	for _, c := range n.Children {
		out = append(out, c.Name)
	}
	return out
}
