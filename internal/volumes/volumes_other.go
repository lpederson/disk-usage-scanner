//go:build unix && !darwin && !linux

package volumes

func list() []Volume {
	if total, free, ok := space("/"); ok {
		return []Volume{{Name: "System", Path: "/", Total: total, Free: free}}
	}
	return nil
}
