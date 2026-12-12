package device

import "testing"

func TestDetectorUsesFinder(t *testing.T) {
	var dev *MPCDevice
	d := New(WithFinder(func() *MPCDevice { return dev }))
	if d.Scan() != nil {
		t.Fatal("no card: Scan should return nil")
	}
	dev = &MPCDevice{VolumeName: CardLabel, MountPath: `D:\`}
	if got := d.Scan(); got == nil || got.MountPath != `D:\` {
		t.Fatalf("Scan = %+v, want the finder's card", got)
	}
	dev = nil
	if d.Scan() != nil || d.Current() != nil {
		t.Fatal("card gone: Current should be nil")
	}
}

func TestFindCardNoMatch(t *testing.T) {
	if root, ok := FindCard("NO-SUCH-LABEL-XYZ"); ok {
		t.Errorf("FindCard found %q for a label no drive has", root)
	}
}

func TestEjectRefusesBadRoot(t *testing.T) {
	for _, root := range []string{"", `D:\x`, "D:; calc", `\\server\share`} {
		if err := Eject(root); err == nil {
			t.Errorf("Eject(%q) should refuse", root)
		}
	}
}
