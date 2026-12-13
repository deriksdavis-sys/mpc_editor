package server

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// change simulates one editor write through the store.
func change(t *testing.T, u *seqUndoStore, path, content, label string) {
	t.Helper()
	commit := u.begin(path)
	writeFile(t, path, content)
	commit(label)
}

func TestSeqUndo_PutsBackTheFileBeforeTheLastChange(t *testing.T) {
	p := filepath.Join(t.TempDir(), "A.SEQ")
	writeFile(t, p, "v0")
	var u seqUndoStore
	change(t, &u, p, "v1", "first")
	change(t, &u, p, "v2", "second")

	label, err := u.undo(p)
	if err != nil || label != "second" || readFile(t, p) != "v1" {
		t.Fatalf("undo 1 = %q, %v, file %q", label, err, readFile(t, p))
	}
	label, err = u.undo(p)
	if err != nil || label != "first" || readFile(t, p) != "v0" {
		t.Fatalf("undo 2 = %q, %v, file %q", label, err, readFile(t, p))
	}
	if _, err = u.undo(p); !errors.Is(err, errNothingToUndo) {
		t.Fatalf("undo 3 err = %v, want errNothingToUndo", err)
	}
}

func TestSeqUndo_ListsAreKeptPerSequence(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "A.SEQ"), filepath.Join(dir, "B.SEQ")
	writeFile(t, a, "a0")
	writeFile(t, b, "b0")
	var u seqUndoStore
	change(t, &u, a, "a1", "on A")
	if _, err := u.undo(b); !errors.Is(err, errNothingToUndo) {
		t.Fatalf("undo on B err = %v, want errNothingToUndo", err)
	}
	if readFile(t, a) != "a1" {
		t.Fatal("undo on B changed A")
	}
}

func TestSeqUndo_KeepsOnlyTheLast50Changes(t *testing.T) {
	p := filepath.Join(t.TempDir(), "A.SEQ")
	writeFile(t, p, "v0")
	var u seqUndoStore
	for i := 1; i <= 55; i++ {
		change(t, &u, p, "v"+string(rune('a'+i%26))+strings.Repeat("x", i), "c")
	}
	n := 0
	for {
		if _, err := u.undo(p); err != nil {
			break
		}
		n++
	}
	if n != undoLimit {
		t.Fatalf("undone %d changes, want %d", n, undoLimit)
	}
}

func TestSeqUndo_ClearsTheListWhenTheFileChangedOutside(t *testing.T) {
	p := filepath.Join(t.TempDir(), "A.SEQ")
	writeFile(t, p, "v0")
	var u seqUndoStore
	change(t, &u, p, "v1", "first")
	writeFile(t, p, "from the MPC")

	if _, err := u.undo(p); !errors.Is(err, errChangedOutside) {
		t.Fatalf("err = %v, want errChangedOutside", err)
	}
	if readFile(t, p) != "from the MPC" {
		t.Fatal("undo overwrote the outside version")
	}
	if _, err := u.undo(p); !errors.Is(err, errNothingToUndo) {
		t.Fatalf("second err = %v, want errNothingToUndo (list cleared)", err)
	}
}

func TestSeqUndo_FailedWriteRecordsNothing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "A.SEQ")
	writeFile(t, p, "v0")
	var u seqUndoStore
	_ = u.begin(p) // the handler failed before commit
	if _, err := u.undo(p); !errors.Is(err, errNothingToUndo) {
		t.Fatalf("err = %v, want errNothingToUndo", err)
	}
}

func TestEditLabel(t *testing.T) {
	for _, c := range []struct {
		action string
		n      int
		want   string
	}{
		{"multi_add", 4, "4 notes drawn"},
		{"multi_add", 1, "1 note drawn"},
		{"multi_delete", 3, "3 notes erased"},
		{"delete", 1, "note erased"},
		{"multi_update", 2, "Bulk Edit of 2 notes"},
		{"toggle", 1, "note change"},
		{"multi_move", 5, "5 notes moved"},
		{"move", 1, "note moved"},
	} {
		if got := editLabel(c.action, c.n); got != c.want {
			t.Errorf("editLabel(%q, %d) = %q, want %q", c.action, c.n, got, c.want)
		}
	}
}

func postForm(srv *Server, route string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", route, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	return w
}

func TestHandleSequenceUndo_UndoesANoteEdit(t *testing.T) {
	srv := testServer(t)
	tmp := makeTestSeq(t)
	before, _ := os.ReadFile(tmp)
	w := postForm(srv, "/sequence/event/edit", url.Values{
		"path": {tmp}, "action": {"multi_add"},
		"events": {`[{"pad":0,"global_step":3},{"pad":1,"global_step":4}]`},
	})
	if w.Code != 200 {
		t.Fatalf("edit status = %d: %s", w.Code, w.Body.String())
	}
	w = postForm(srv, "/sequence/undo", url.Values{"path": {tmp}})
	if w.Code != 200 {
		t.Fatalf("undo status = %d: %s", w.Code, w.Body.String())
	}
	if got := w.Header().Get("X-Undo-Label"); got != "2 notes drawn" {
		t.Errorf("X-Undo-Label = %q", got)
	}
	if !strings.Contains(w.Body.String(), "seq-step-grid") {
		t.Error("undo did not return the grid")
	}
	after, _ := os.ReadFile(tmp)
	if !bytes.Equal(before, after) {
		t.Error("file not put back")
	}
}

func TestHandleSequenceUndo_UndoesTempoAndLoop(t *testing.T) {
	srv := testServer(t)
	tmp := makeTestSeq(t)
	before, _ := os.ReadFile(tmp)
	if w := postForm(srv, "/sequence/update", url.Values{"path": {tmp}, "bpm": {"133"}}); w.Code != 200 {
		t.Fatalf("update status = %d", w.Code)
	}
	if w := postForm(srv, "/sequence/toggle-loop", url.Values{"path": {tmp}}); w.Code != 200 {
		t.Fatalf("loop status = %d", w.Code)
	}
	w := postForm(srv, "/sequence/undo", url.Values{"path": {tmp}})
	if got := w.Header().Get("X-Undo-Label"); w.Code != 200 || got != "loop switch" {
		t.Fatalf("undo 1 = %d %q", w.Code, got)
	}
	w = postForm(srv, "/sequence/undo", url.Values{"path": {tmp}})
	if got := w.Header().Get("X-Undo-Label"); w.Code != 200 || got != "tempo or bars change" {
		t.Fatalf("undo 2 = %d %q", w.Code, got)
	}
	after, _ := os.ReadFile(tmp)
	if !bytes.Equal(before, after) {
		t.Error("file not put back")
	}
}

func TestHandleSequenceUndo_NothingToUndo(t *testing.T) {
	srv := testServer(t)
	tmp := makeTestSeq(t)
	w := postForm(srv, "/sequence/undo", url.Values{"path": {tmp}})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Nothing to undo") {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}

func TestHandleSequenceUndo_ChangedOutside(t *testing.T) {
	srv := testServer(t)
	tmp := makeTestSeq(t)
	postForm(srv, "/sequence/toggle-loop", url.Values{"path": {tmp}})
	b, _ := os.ReadFile(tmp)
	b = append(b, 0) // another program writes the file
	_ = os.WriteFile(tmp, b, 0o644)
	w := postForm(srv, "/sequence/undo", url.Values{"path": {tmp}})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "changed outside the editor") {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
}

func TestHandleSequenceUndo_MethodAndPath(t *testing.T) {
	srv := testServer(t)
	req := httptest.NewRequest("GET", "/sequence/undo", nil)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET status = %d, want 405", w.Code)
	}
	if w := postForm(srv, "/sequence/undo", url.Values{}); w.Code != http.StatusBadRequest {
		t.Errorf("no path status = %d, want 400", w.Code)
	}
}
