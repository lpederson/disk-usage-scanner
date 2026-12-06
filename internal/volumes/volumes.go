// Package volumes lists the drives worth offering to scan.
package volumes

// Volume is a mounted drive.
type Volume struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Total int64  `json:"total"` // bytes
	Free  int64  `json:"free"`  // bytes available to this user
}

// List returns the machine's drives, the main one first. Drives that can't be
// read are left out rather than failing the whole list.
func List() []Volume {
	return list()
}
