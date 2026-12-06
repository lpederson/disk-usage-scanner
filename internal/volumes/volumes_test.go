package volumes

import "testing"

func TestListFindsAtLeastTheMainDrive(t *testing.T) {
	vols := List()
	if len(vols) == 0 {
		t.Fatal("no volumes found")
	}
	v := vols[0]
	if v.Path == "" || v.Total <= 0 || v.Free < 0 || v.Free > v.Total {
		t.Errorf("main volume = %+v", v)
	}
}
