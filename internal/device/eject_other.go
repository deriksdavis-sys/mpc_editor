//go:build !windows

package device

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Eject unmounts the card at root. macOS only ("diskutil eject").
func Eject(root string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("eject is not supported on %s", runtime.GOOS)
	}
	if root == "" || filepath.Dir(filepath.Clean(root)) != "/Volumes" {
		return fmt.Errorf("eject: %q is not a volume under /Volumes", root)
	}
	if out, err := exec.Command("diskutil", "eject", root).CombinedOutput(); err != nil {
		return fmt.Errorf("eject %s: %v: %s", root, err, strings.TrimSpace(string(out)))
	}
	return nil
}
