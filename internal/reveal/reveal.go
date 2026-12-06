// Package reveal shows a file in the system's file manager.
package reveal

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Path opens the file manager with path selected (or, on Linux, opens the
// folder that contains it).
func Path(path string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", path).Start()
	case "windows":
		return exec.Command("explorer", "/select,", path).Start()
	default:
		dir := path
		if fi, err := os.Stat(path); err == nil && !fi.IsDir() {
			dir = filepath.Dir(path)
		}
		return exec.Command("xdg-open", dir).Start()
	}
}
