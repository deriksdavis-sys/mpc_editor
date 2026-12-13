package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

func TestPadForNote_SearchesAll64Pads(t *testing.T) {
	prog := pgm.NewProgram()
	prog.Pad(37).SetMIDINote(90)
	if got := padForNote(prog, 90); got != 37 {
		t.Errorf("note 90 → pad %d, want 37", got)
	}
	n := prog.Pad(5).GetMIDINote()
	if got := padForNote(prog, n); got != 5 {
		t.Errorf("note %d → pad %d, want 5", n, got)
	}
	if got := padForNote(nil, 40); got != -1 {
		t.Errorf("nil program → %d, want -1", got)
	}
}

func TestPadForNote_NoPadHasTheNote(t *testing.T) {
	prog := pgm.NewProgram()
	used := map[int]bool{}
	for i := 0; i < prog.PadCount(); i++ {
		used[prog.Pad(i).GetMIDINote()] = true
	}
	for n := 0; n < 128; n++ {
		if !used[n] && n != 0 {
			if got := padForNote(prog, n); got != -1 {
				t.Errorf("note %d → pad %d, want -1", n, got)
			}
			return
		}
	}
	t.Skip("every note is used")
}

func TestPadLabel(t *testing.T) {
	for pad, want := range map[int]string{0: "A1", 2: "A3", 16: "B1", 63: "D16"} {
		if got := padLabel(pad); got != want {
			t.Errorf("padLabel(%d) = %q, want %q", pad, got, want)
		}
	}
}

// readEvent returns the next "data:" payload of an event stream.
func readEvent(t *testing.T, sc *bufio.Scanner) string {
	t.Helper()
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "data: ") {
			return strings.TrimPrefix(line, "data: ")
		}
	}
	t.Fatal("stream ended")
	return ""
}

func TestHandleMIDIHits_StreamsEachPadHit(t *testing.T) {
	srv := testServer(t)
	srv.session.Program.Pad(2).SetMIDINote(77)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/api/midi/hits", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	sc := bufio.NewScanner(res.Body)
	if !sc.Scan() || sc.Text() != ": ready" { // subscribed
		t.Fatalf("first line = %q", sc.Text())
	}

	srv.recent.Feed([]byte{0x9F, 77, 100}, time.Now()) // channel 16: editor's button notes, ignored
	srv.recent.Feed([]byte{0x90, 77, 100}, time.Now())
	var hit struct {
		Note, Velocity, Pad, SeqPad int
		Label                       string
	}
	if err := json.Unmarshal([]byte(readEvent(t, sc)), &hit); err != nil {
		t.Fatal(err)
	}
	if hit.Note != 77 || hit.Velocity != 100 || hit.Pad != 2 || hit.Label != "A3" {
		t.Fatalf("hit = %+v", hit)
	}
	if got := srv.recent.Last(5); len(got) != 2 {
		t.Errorf("recent hits for Claude = %d, want 2", len(got))
	}
}

func TestHandleMIDIHits_MethodNotAllowed(t *testing.T) {
	srv := testServer(t)
	w := postForm(srv, "/api/midi/hits", url.Values{})
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestAssignPath_LayerModeReplacesOneLayerAndNamesTheOldSample(t *testing.T) {
	srv := testServer(t)
	wav := testdataPath("chh.wav")
	if w := postForm(srv, "/assign/path", url.Values{"pad": {"4"}, "mode": {"layer"}, "layer": {"1"}, "paths": {wav}}); w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	if got := srv.session.Program.Pad(4).Layer(1).GetSampleName(); got != "chh" {
		t.Fatalf("pad 4 layer 2 = %q", got)
	}
	w := postForm(srv, "/assign/path", url.Values{"pad": {"4"}, "mode": {"layer"}, "layer": {"1"}, "paths": {wav}})
	if got := w.Header().Get("X-Loaded"); got != "chh" {
		t.Errorf("X-Loaded = %q, want chh", got)
	}
	if got := w.Header().Get("X-Replaced"); got != "chh" {
		t.Errorf("X-Replaced = %q, want chh", got)
	}
	if got := srv.session.Program.Pad(4).Layer(0).GetSampleName(); got != "" {
		t.Errorf("layer 1 changed to %q", got)
	}
}

func TestAssignPath_LayerModeBadLayer(t *testing.T) {
	srv := testServer(t)
	w := postForm(srv, "/assign/path", url.Values{"pad": {"4"}, "mode": {"layer"}, "layer": {"7"}, "paths": {testdataPath("chh.wav")}})
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}
