package volumes

import "golang.org/x/sys/windows"

func list() []Volume {
	var out []Volume
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(root)
		var free, total, totalFree uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &total, &totalFree) != nil {
			continue // an empty card reader, a disconnected network drive…
		}
		out = append(out, Volume{Name: root[:2], Path: root, Total: int64(total), Free: int64(free)})
	}
	return out
}
