//go:build !windows

package cardsync

import "golang.org/x/sys/unix"

// FreeBytes returns the free space, in bytes, on the drive holding path.
func FreeBytes(path string) (uint64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil //nolint:gosec,unconvert // Bsize is positive
}
