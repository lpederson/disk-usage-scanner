//go:build unix

package scan

import (
	"io/fs"
	"syscall"
)

type fileID struct{ dev, ino uint64 }

// allocated reports the space a file takes on disk (blocks are always 512
// bytes in stat, whatever the filesystem's real block size).
func allocated(info fs.FileInfo) (usage int64, id fileID, hardLinked bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), fileID{}, false
	}
	return int64(st.Blocks) * 512, fileID{uint64(st.Dev), uint64(st.Ino)}, st.Nlink > 1
}

func deviceOf(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Dev)
	}
	return 0
}
