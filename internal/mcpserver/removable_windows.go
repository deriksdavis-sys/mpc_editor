//go:build windows

package mcpserver

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// IsRemovable reports whether path is on a removable drive (an SD card or a
// USB stick, such as the MPC's card in a reader).
func IsRemovable(path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	vol := filepath.VolumeName(abs)
	if vol == "" {
		return false, nil
	}
	root, err := windows.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return false, err
	}
	return windows.GetDriveType(root) == windows.DRIVE_REMOVABLE, nil
}
