package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// copySeq puts a real, parseable sequence into the workspace.
func copySeq(t *testing.T, srv *Server, name string) string {
	t.Helper()
	data, err := os.ReadFile(testdataPath("test.seq"))
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(srv.session.WorkspacePath, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func get(srv *Server, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, http.NoBody))
	return w
}

func TestSequencerOpensLastSequence(t *testing.T) {
	srv := testServer(t)
	p := copySeq(t, srv, "beat.seq")
	if w := get(srv, "/sequence?path="+url.QueryEscape(p)); w.Code != 200 {
		t.Fatalf("open sequence: %d", w.Code)
	}
	w := get(srv, "/sequencer")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/sequence?path="+url.QueryEscape(p) {
		t.Errorf("Location = %q", loc)
	}
}

func TestSequencerRemembersSequenceTab(t *testing.T) {
	srv := testServer(t)
	p := copySeq(t, srv, "tab.seq")
	if w := get(srv, "/detail?path="+url.QueryEscape(p)); w.Code != 200 {
		t.Fatalf("detail: %d", w.Code)
	}
	v, ok, _ := db.GetSetting(context.Background(), srv.sqlDB, db.KeySequencerLast)
	if !ok || v != p {
		t.Errorf("stored = %q, %v; want %q", v, ok, p)
	}
}

func TestSequencerListsSequencesWhenLastIsGone(t *testing.T) {
	srv := testServer(t)
	copySeq(t, srv, "keep.seq")
	ctx := context.Background()
	if _, err := srv.queries.UpsertFile(ctx, db.UpsertFileParams{Path: "keep.seq", FileType: "seq", Size: 1, ModTime: 1, ScannedAt: 1}); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(srv.session.WorkspacePath, "gone.seq")
	if err := db.SetSetting(ctx, srv.sqlDB, db.KeySequencerLast, gone); err != nil {
		t.Fatal(err)
	}
	w := get(srv, "/sequencer")
	if w.Code != 200 {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"sequencer-choose", "keep.seq", `id="new-seq-name"`, `id="new-seq-btn"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
	if strings.Contains(body, "gone.seq") {
		t.Error("body lists the missing sequence")
	}
}

func TestSequencerWithNothingStored(t *testing.T) {
	srv := testServer(t)
	w := get(srv, "/sequencer")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `id="new-seq-btn"`) {
		t.Fatalf("status = %d; want the chooser page", w.Code)
	}
}

func TestSequencerMethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/sequencer", http.NoBody))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestIndexHasSequencerButtonAfterSlicer(t *testing.T) {
	srv := testServer(t)
	body := get(srv, "/").Body.String()
	i := strings.Index(body, `href="/slicer"`)
	j := strings.Index(body, `href="/sequencer"`)
	if i < 0 || j < i {
		t.Errorf("Sequencer link missing or before Slicer (slicer %d, sequencer %d)", i, j)
	}
}

// New sequence puts the file next to the current program; when that program
// is outside the workspace (the workspace was changed), it uses the workspace.
func TestSequenceNewFallsBackToWorkspace(t *testing.T) {
	srv := testServer(t)
	srv.session.FilePath = filepath.Join(t.TempDir(), "elsewhere.pgm")
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/sequence/new", strings.NewReader("name=FALLBACK"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(srv.session.WorkspacePath, "FALLBACK.SEQ")); err != nil {
		t.Errorf("sequence not in workspace: %v", err)
	}
}
