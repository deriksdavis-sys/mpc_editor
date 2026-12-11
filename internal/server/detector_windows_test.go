//go:build windows

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// Device detection scans /Volumes (macOS). On Windows it must stay off and
// the status endpoint must report "no device" rather than an error.
func TestDetectorOffOnWindows(t *testing.T) {
	s := testServer(t)
	if s.detectorStarted {
		t.Fatal("device detector started on Windows")
	}

	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/device/status", http.NoBody))
	if w.Code != http.StatusOK {
		t.Fatalf("/device/status = %d, want 200", w.Code)
	}
}
