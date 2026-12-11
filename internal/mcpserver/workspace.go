package mcpserver

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	msgSetWorkspace = "Set the workspace in the editor's Settings first."
	msgRemovable    = "The workspace is on a removable drive. Use a folder on the PC; copy files to the MPC card afterwards."
	msgOutside      = "That path is outside the workspace."
)

// ResolveWorkspace picks the workspace folder: the --workspace flag when set,
// else the editor's saved preference. It must be an existing folder that is
// not on a removable drive (the MPC's card): Claude works on copies on the PC.
func ResolveWorkspace(flagValue, savedPref string) (string, error) {
	ws := strings.TrimSpace(flagValue)
	if ws == "" {
		ws = strings.TrimSpace(savedPref)
	}
	if ws == "" {
		return "", errors.New(msgSetWorkspace)
	}
	abs, err := filepath.Abs(ws)
	if err != nil {
		return "", fmt.Errorf("%s (%s: %v)", msgSetWorkspace, ws, err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s The folder %s does not exist.", msgSetWorkspace, abs)
	}
	if removable, err := IsRemovable(abs); err == nil && removable {
		return "", errors.New(msgRemovable)
	}
	return abs, nil
}

// Resolve turns a path from Claude (relative to the workspace, or absolute)
// into a clean absolute path, and refuses any path that is not inside the
// workspace, also through symbolic links. Backslashes count as separators on
// every system, so "..\x.SEQ" cannot escape on Linux either.
func (t *Tools) Resolve(rel string) (string, error) {
	p := filepath.FromSlash(strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/"))
	if p == "" {
		return "", errors.New("A path is required.")
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(t.Workspace, p)
	}
	p = filepath.Clean(p)

	ws, err := evalExisting(t.Workspace)
	if err != nil {
		return "", err
	}
	real, err := evalExisting(p)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(ws, real)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", errors.New(msgOutside)
	}
	return p, nil
}

// evalExisting resolves symbolic links in the longest part of p that exists
// and appends the rest, so paths to files not yet made can still be checked.
func evalExisting(p string) (string, error) {
	rest := ""
	cur := p
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(real, rest), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}
