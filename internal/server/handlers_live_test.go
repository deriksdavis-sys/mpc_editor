package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// liveSeqCopy copies testdata/seq/Sequence01.SEQ into the test workspace.
func liveSeqCopy(t *testing.T, srv *Server) string {
	t.Helper()
	data, err := os.ReadFile(testdataPath(filepath.Join("seq", "Sequence01.SEQ")))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(srv.session.WorkspacePath, "Live.SEQ")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func getStamp(t *testing.T, srv *Server, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/file/stamp?path="+url.QueryEscape(path), http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		return w.Code, ""
	}
	var body struct {
		Stamp string `json:"stamp"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("bad JSON %q: %v", w.Body.String(), err)
	}
	return w.Code, body.Stamp
}

func TestFileStampChanges(t *testing.T) {
	srv := testServer(t)
	p := liveSeqCopy(t, srv)

	code, first := getStamp(t, srv, p)
	if code != 200 || first == "" {
		t.Fatalf("first stamp: status %d, stamp %q", code, first)
	}
	data, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append(data, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	_, second := getStamp(t, srv, p)
	if second == first {
		t.Errorf("stamp did not change after rewrite: %q", second)
	}
}

func TestFileStampMissingParam(t *testing.T) {
	srv := testServer(t)
	if code, _ := getStamp(t, srv, ""); code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", code)
	}
}

func TestFileStampOutsideWorkspace(t *testing.T) {
	srv := testServer(t)
	outside := filepath.Join(t.TempDir(), "Other.SEQ")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _ := getStamp(t, srv, outside); code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", code)
	}
}

func TestFileStampMissing(t *testing.T) {
	srv := testServer(t)
	missing := filepath.Join(srv.session.WorkspacePath, "Nope.SEQ")
	if code, _ := getStamp(t, srv, missing); code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", code)
	}
}

// A file caught half-written (another program is still copying it) gets a
// stamp; the grid request then shows an error message instead of failing.
func TestFileStampPartialFile(t *testing.T) {
	srv := testServer(t)
	p := liveSeqCopy(t, srv)
	if err := os.Truncate(p, 10); err != nil {
		t.Fatal(err)
	}
	if code, stamp := getStamp(t, srv, p); code != 200 || stamp == "" {
		t.Fatalf("stamp: status %d, stamp %q; want 200 and a stamp", code, stamp)
	}

	req := httptest.NewRequest("GET", "/sequence?path="+url.QueryEscape(p), http.NoBody)
	req.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("grid status = %d, want 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), "sequence-error") {
		t.Errorf("grid for a partial file shows no error message: %.200s", w.Body.String())
	}
}

func TestFileStampMethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	req := httptest.NewRequest("POST", "/api/file/stamp?path=x", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}
