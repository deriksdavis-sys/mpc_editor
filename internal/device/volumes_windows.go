//go:build windows

package device

import (
	"strings"

	"golang.org/x/sys/windows"
)

// CardLabel is the volume label of the MPC1000's card in USB mode.
const CardLabel = "MPC1000DISK"

// defaultFinder on Windows looks for a removable drive labelled CardLabel.
func defaultFinder(_ *Detector) func() *MPCDevice {
	return func() *MPCDevice {
		root, ok := FindCard(CardLabel)
		if !ok {
			return nil
		}
		dev := detectVolume(CardLabel, root)
		return &dev
	}
}

// FindCard returns the root ("D:\") of a removable drive whose volume label
// is label (case ignored).
func FindCard(label string) (string, bool) {
	// No "insert a disk" dialog for empty card readers.
	old := windows.SetErrorMode(windows.SEM_FAILCRITICALERRORS | windows.SEM_NOOPENFILEERRORBOX)
	defer windows.SetErrorMode(old)

	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return "", false
	}
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		rootPtr, _ := windows.UTF16PtrFromString(root)
		if windows.GetDriveType(rootPtr) != windows.DRIVE_REMOVABLE {
			continue
		}
		name := make([]uint16, windows.MAX_PATH+1)
		if err := windows.GetVolumeInformation(rootPtr, &name[0], uint32(len(name)), nil, nil, nil, nil, 0); err != nil {
			continue
		}
		if strings.EqualFold(windows.UTF16ToString(name), label) {
			return root, true
		}
	}
	return "", false
}
