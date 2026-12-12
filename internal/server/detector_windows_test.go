//go:build windows

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// On Windows the detector looks for a drive labelled MPC1000DISK, so it runs
// there too; with no card the status endpoint reports "no device", not an error.
func TestDetectorOnWindows(t *testing.T) {
	s := testServer(t)
	if !s.detectorStarted {
		t.Fatal("device detector not started on Windows")
	}

	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/device/status", http.NoBody))
	if w.Code != http.StatusOK {
		t.Fatalf("/device/status = %d, want 200", w.Code)
	}
}
