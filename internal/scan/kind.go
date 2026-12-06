package scan

import (
	"path/filepath"
	"strings"
)

// Kind groups files by what they are, for colour-coding.
func Kind(name string) string {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if k, ok := kinds[ext]; ok {
		return k
	}
	return "other"
}

var kinds = map[string]string{}

func init() {
	for kind, exts := range map[string]string{
		"video":    "mp4 mov mkv avi webm m4v wmv flv mpg mpeg",
		"image":    "jpg jpeg png gif heic heif webp tif tiff bmp raw cr2 nef arw dng psd svg ico",
		"audio":    "mp3 wav flac aac m4a ogg opus aiff aif wma",
		"archive":  "zip tar gz tgz bz2 xz 7z rar zst dmg iso img pkg deb rpm msi",
		"code":     "go js ts tsx jsx py rb java kt rs c h cpp hpp cs swift php sh json yaml yml toml xml html css scss sql lock map",
		"document": "pdf doc docx xls xlsx ppt pptx txt md rtf odt ods odp csv epub pages numbers key",
		"app":      "app exe dll so dylib a o class jar wasm bin",
		"data":     "db sqlite sqlite3 log bak vmdk vdi qcow2 parquet",
	} {
		for _, ext := range strings.Fields(exts) {
			kinds[ext] = kind
		}
	}
}
