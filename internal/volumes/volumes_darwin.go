package volumes

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func list() []Volume {
	var out []Volume
	// Since Catalina the startup disk is split in two: a read-only system
	// volume at / and a data volume that holds everything you can actually
	// clean up. Scanning / would stop at the boundary, so offer the data side.
	main := "/System/Volumes/Data"
	if _, err := os.Stat(main); err != nil {
		main = "/"
	}
	if total, free, ok := space(main); ok {
		out = append(out, Volume{Name: "Macintosh HD", Path: main, Total: total, Free: free})
	}
	entries, _ := os.ReadDir("/Volumes")
	for _, e := range entries {
		p := filepath.Join("/Volumes", e.Name())
		if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeSymlink != 0 {
			continue // "Macintosh HD" is a symlink back to /
		}
		if hidden(p) {
			continue // Recovery, Preboot and friends: system volumes Finder hides too
		}
		if total, free, ok := space(p); ok {
			out = append(out, Volume{Name: e.Name(), Path: p, Total: total, Free: free})
		}
	}
	return out
}

// hidden reports volumes marked "don't browse", which Finder leaves out.
func hidden(path string) bool {
	var st unix.Statfs_t
	return unix.Statfs(path, &st) == nil && st.Flags&unix.MNT_DONTBROWSE != 0
}
