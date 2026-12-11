package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHandleSettingsGet(t *testing.T) {
	srv := testServer(t)

	req := httptest.NewRequest("GET", "/settings", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestHandleSettingsPost_Profile(t *testing.T) {
	srv := testServer(t)

	form := url.Values{"profile": {"MPC500"}}
	req := httptest.NewRequest("POST", "/settings/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestHandleSettingsPost_Workspace(t *testing.T) {
	srv := testServer(t)
	newWS := t.TempDir()

	form := url.Values{"workspace": {newWS}}
	req := httptest.NewRequest("POST", "/settings/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestHandleSettingsPost_MPC1000Profile(t *testing.T) {
	srv := testServer(t)

	form := url.Values{"profile": {"MPC1000"}}
	req := httptest.NewRequest("POST", "/settings/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}

func TestHandleSettingsPost_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)

	req := httptest.NewRequest("GET", "/settings/save", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

// --- Low-vision mode ---

func lvPost(t *testing.T, srv *Server, form url.Values) {
	t.Helper()
	req := httptest.NewRequest("POST", "/settings/save", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("POST /settings/save status = %d, want 200", w.Code)
	}
}

func lvIndex(t *testing.T, srv *Server) string {
	t.Helper()
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/", http.NoBody))
	if w.Code != 200 {
		t.Fatalf("GET / status = %d, want 200", w.Code)
	}
	return w.Body.String()
}

func TestLowVisionDefaultOn(t *testing.T) {
	body := lvIndex(t, testServer(t))
	if !strings.Contains(body, `class="lv"`) {
		t.Error(`default page has no class="lv"`)
	}
	if !strings.Contains(body, "--ui-scale: 2.154") {
		t.Error("default page has no --ui-scale: 2.154 (28/13)")
	}
}

func TestLowVisionSaveSize(t *testing.T) {
	srv := testServer(t)
	lvPost(t, srv, url.Values{"lowvision": {"on"}, "lowvision_size": {"72"}})
	if body := lvIndex(t, srv); !strings.Contains(body, "--ui-scale: 5.538") {
		t.Error("after saving 72 px, page has no --ui-scale: 5.538")
	}
}

func TestLowVisionOff(t *testing.T) {
	srv := testServer(t)
	lvPost(t, srv, url.Values{"lowvision_size": {"28"}}) // checkbox not ticked
	body := lvIndex(t, srv)
	if strings.Contains(body, `class="lv"`) {
		t.Error(`low-vision off, but page still has class="lv"`)
	}
	if !strings.Contains(body, "--ui-scale: 1") {
		t.Error("low-vision off, but page has no --ui-scale: 1")
	}
}

func TestLowVisionSizeClamped(t *testing.T) {
	srv := testServer(t)
	lvPost(t, srv, url.Values{"lowvision": {"on"}, "lowvision_size": {"200"}})
	if _, size := srv.lowVision(t.Context()); size != 72 {
		t.Errorf("size 200 saved as %d, want 72", size)
	}
}

// Ruling (Task 2): a save without lowvision_size (old callers post only
// workspace or profile) must not switch low-vision mode off.
func TestLowVisionKeptOnProfileSave(t *testing.T) {
	srv := testServer(t)
	lvPost(t, srv, url.Values{"profile": {"MPC1000"}})
	if on, _ := srv.lowVision(t.Context()); !on {
		t.Error("saving only the profile switched low-vision mode off")
	}
}
