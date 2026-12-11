package mcpserver

import (
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// fakeEditor fakes the editor's /api/midi endpoints. hits are returned by
// /api/midi/recent; program is the program the editor knows ("" = none).
type fakeEditor struct {
	mu        sync.Mutex
	hits      []map[string]any
	program   string
	queries   []string // raw query strings seen by /api/midi/recent
	played    []string
	stopped   int
	noOutput  bool
	workspace string // when set, play refuses paths outside it (403), like the editor
}

func (f *fakeEditor) start(t *testing.T) *Tools {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/midi/recent", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.queries = append(f.queries, r.URL.RawQuery)
		prog := f.program
		if q := r.URL.Query().Get("program"); q != "" && prog == "" {
			prog = q
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"hits": f.hits, "program": prog})
	})
	mux.HandleFunc("/api/midi/play", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.noOutput {
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "No MIDI output chosen."})
			return
		}
		if f.workspace != "" && !strings.HasPrefix(r.FormValue("path"), f.workspace) {
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "path is outside the workspace"})
			return
		}
		f.played = append(f.played, r.FormValue("path"))
		_ = json.NewEncoder(w).Encode(map[string]any{"playing": true, "pos": "001.01.00"})
	})
	mux.HandleFunc("/api/midi/stop", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.stopped++
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"playing": false})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	tools := workspaceWith(t)
	tools.EditorURL = srv.URL
	tools.HTTP = srv.Client()
	tools.DB = memDB(t)
	return tools
}

func memDB(t *testing.T) *sql.DB {
	t.Helper()
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = d.Close() })
	if err := db.ExecSchema(d); err != nil {
		t.Fatal(err)
	}
	return d
}

func hit(pad, sample, program string, note, vel int) map[string]any {
	return map[string]any{"at": "2026-12-11T10:00:00Z", "channel": 1, "note": note, "velocity": vel,
		"pad": pad, "sample": sample, "program": program}
}

func TestWhatWasPlayedAsksForProgram(t *testing.T) {
	f := &fakeEditor{hits: []map[string]any{hit("", "", "", 38, 100)}}
	tools := f.start(t)
	out, err := tools.WhatWasPlayed(5, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Which program is loaded on the MPC?") {
		t.Errorf("output does not ask for the program:\n%s", out)
	}
}

func TestWhatWasPlayedRemembersProgram(t *testing.T) {
	f := &fakeEditor{hits: []map[string]any{hit("A3", "snare.wav", "Kit01.pgm", 38, 100)}}
	tools := f.start(t)
	out, err := tools.WhatWasPlayed(5, "Kit01.pgm")
	if err != nil {
		t.Fatal(err)
	}
	want := "Pad A3 · note 38 (D2) · velocity 100 · sample snare.wav · program Kit01.pgm"
	if !strings.Contains(out, want) {
		t.Errorf("output has no %q:\n%s", want, out)
	}
	if _, err := tools.WhatWasPlayed(0, ""); err != nil {
		t.Fatal(err)
	}
	if len(f.queries) != 2 || !strings.Contains(f.queries[1], "program=Kit01.pgm") {
		t.Errorf("second call should send the remembered program; queries %q", f.queries)
	}
}

func TestNameSoundSample(t *testing.T) {
	f := &fakeEditor{hits: []map[string]any{hit("A3", "snare.wav", "Kit01.pgm", 38, 100)}}
	tools := f.start(t)
	out, err := tools.NameSound("snare", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := `Saved: "snare" = snare.wav (heard on A3 in Kit01.pgm).`; out != want {
		t.Errorf("NameSound = %q, want %q", out, want)
	}
	list, err := tools.ListSounds()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(list, "snare") || !strings.Contains(list, "snare.wav") || !strings.Contains(list, "A3") {
		t.Errorf("ListSounds has no saved name:\n%s", list)
	}
	out, err = tools.NameSound("rock kit", "program")
	if err != nil || !strings.Contains(out, "Kit01.pgm") {
		t.Errorf("NameSound program = %q, %v", out, err)
	}
}

func TestNameSoundNoSampleRefused(t *testing.T) {
	f := &fakeEditor{hits: []map[string]any{hit("", "", "", 38, 100)}}
	tools := f.start(t)
	if _, err := tools.NameSound("snare", "sample"); err == nil {
		t.Error("naming a hit without a sample should be refused")
	}
	f2 := &fakeEditor{}
	tools2 := f2.start(t)
	if _, err := tools2.NameSound("snare", ""); err == nil {
		t.Error("naming with no hits should be refused")
	}
	if _, err := tools2.NameSound("snare", "drum"); err == nil {
		t.Error("an unknown kind should be refused")
	}
}

func TestPlayAndStopSequence(t *testing.T) {
	f := &fakeEditor{}
	tools := f.start(t)
	if _, err := tools.PlaySequence("Song.SEQ"); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.StopPlayback(); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(tools.Workspace, "Song.SEQ")
	if len(f.played) != 1 || f.played[0] != want || f.stopped != 1 {
		t.Errorf("played %q, stopped %d", f.played, f.stopped)
	}
	f.workspace = filepath.Join(t.TempDir(), "editor-ws")
	if _, err := tools.PlaySequence("Song.SEQ"); err == nil ||
		!strings.Contains(err.Error(), "different workspace") || !strings.Contains(err.Error(), tools.Workspace) {
		t.Errorf("workspace mismatch error = %v, want an explanation naming %s", err, tools.Workspace)
	}
	f.workspace = ""
	f.noOutput = true
	if _, err := tools.PlaySequence("Song.SEQ"); err == nil || !strings.Contains(err.Error(), "No MIDI output") {
		t.Errorf("play without output error = %v, want the editor's message", err)
	}
}

func TestLiveToolsEditorDown(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	tools := workspaceWith(t)
	tools.EditorURL = "http://" + addr
	tools.DB = memDB(t)
	start := time.Now()
	_, err = tools.WhatWasPlayed(5, "")
	if err == nil || err.Error() != msgEditorDown {
		t.Errorf("error = %v, want %q", err, msgEditorDown)
	}
	if d := time.Since(start); d > 3500*time.Millisecond {
		t.Errorf("took %v, want < 3.5 s", d)
	}
	if _, err := tools.PlaySequence("x.SEQ"); err == nil || err.Error() != msgEditorDown {
		t.Errorf("play error = %v", err)
	}
}

func TestWhatWasPlayedShowsWorkspaceProgram(t *testing.T) {
	f := &fakeEditor{}
	tools := f.start(t)
	copyFile(t, testdata("test.pgm"), filepath.Join(tools.Workspace, "Kit01.pgm"))
	full := filepath.Join(tools.Workspace, "Kit01.pgm")
	f.hits = []map[string]any{hit("A1", "kick.wav", full, 37, 90)}
	out, err := tools.WhatWasPlayed(1, "kit01")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.queries[0], url.QueryEscape(full)) {
		t.Errorf("program should be sent as the full path; query %q", f.queries[0])
	}
	if !strings.Contains(out, "program Kit01.pgm") || strings.Contains(out, full) {
		t.Errorf("program should show as Kit01.pgm:\n%s", out)
	}
}
