//go:build windows

package scan

import "io/fs"

type fileID struct{}

const cluster = 4096 // the NTFS default; good enough for an estimate

// allocated estimates on-disk size by rounding up to whole clusters. Windows
// drives are separate roots, so there is no other filesystem to stray onto.
func allocated(info fs.FileInfo) (int64, fileID, bool) {
	size := info.Size()
	return (size + cluster - 1) / cluster * cluster, fileID{}, false
}

func deviceOf(fs.FileInfo) uint64 { return 0 }
