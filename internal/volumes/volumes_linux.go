package volumes

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

func list() []Volume {
	f, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Volume
	seen := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		dev, mount := fields[0], unescape(fields[1])
		// Real disks only: skip /proc, tmpfs, snap loop devices and so on.
		if !strings.HasPrefix(dev, "/dev/") || strings.HasPrefix(dev, "/dev/loop") || seen[mount] || strings.HasPrefix(mount, "/boot") {
			continue
		}
		seen[mount] = true
		total, free, ok := space(mount)
		if !ok || total == 0 {
			continue
		}
		name := filepath.Base(mount)
		if mount == "/" {
			name = "System"
		}
		v := Volume{Name: name, Path: mount, Total: total, Free: free}
		if mount == "/" {
			out = append([]Volume{v}, out...)
		} else {
			out = append(out, v)
		}
	}
	return out
}

// unescape undoes the octal escapes /proc/mounts uses for spaces and tabs.
func unescape(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\134`, `\`).Replace(s)
}
