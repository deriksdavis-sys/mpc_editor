//go:build !windows

package mcpserver

// IsRemovable always reports false on this system (no drive-type check yet).
func IsRemovable(path string) (bool, error) { return false, nil }
