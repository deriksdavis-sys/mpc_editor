package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
)

// handleFileStamp serves GET /api/file/stamp?path=<path>: {"stamp":"<modtime-unixnano>-<size>"}.
// The live view (LiveView.watch in lowvision.js) polls it and redraws the grid
// when the stamp changes, for example when another program writes the file.
// 400 if path is empty, 403 if it is outside the workspace, 404 if it is missing.
func (s *Server) handleFileStamp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		http.Error(w, "path is required", http.StatusBadRequest)
		return
	}
	if err := s.validateWithinWorkspace(path); err != nil {
		http.Error(w, "path is outside the workspace", http.StatusForbidden)
		return
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "file not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if info.IsDir() {
		http.Error(w, "path is a folder", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"stamp": fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size()),
	})
}
