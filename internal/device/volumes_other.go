//go:build !windows

package device

// CardLabel is the volume label of the MPC1000's card in USB mode.
const CardLabel = "MPC1000DISK"

// defaultFinder scans the detector's base path (/Volumes on macOS).
func defaultFinder(d *Detector) func() *MPCDevice {
	return func() *MPCDevice { return detectMPC(d.basePath) }
}

// FindCard returns the mount path of a volume named label under /Volumes.
func FindCard(label string) (string, bool) {
	dev := detectMPC("/Volumes")
	if dev == nil || dev.VolumeName != label {
		return "", false
	}
	return dev.MountPath, true
}
