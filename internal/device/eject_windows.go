//go:build windows

package device

import (
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

var driveRoot = regexp.MustCompile(`^([A-Za-z]):\\?$`)

// Eject asks Windows to eject the drive at root ("D:\"), the same way as
// "Eject" in File Explorer (tested with the MPC1000 on 2026-12-12). It
// returns when Windows has answered; the caller checks that the card is gone.
func Eject(root string) error {
	m := driveRoot.FindStringSubmatch(root)
	if m == nil {
		return fmt.Errorf("eject: %q is not a drive root", root)
	}
	drive := strings.ToUpper(m[1]) + ":"
	script := fmt.Sprintf(`(New-Object -ComObject Shell.Application).Namespace(17).ParseName('%s').InvokeVerb('Eject')`, drive)
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("eject %s: %v: %s", drive, err, strings.TrimSpace(string(out)))
	}
	return nil
}
