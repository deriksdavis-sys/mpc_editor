package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/db"
	"github.com/maxgarvey/mpc_editor/internal/midiport"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seqtext"
)

// fakeMIDI stands in for the system's MIDI ports.
type fakeMIDI struct {
	mu   sync.Mutex
	on   func([]byte, time.Time) // callback of the open input
	sent [][]byte                // messages sent to the open output
}

type fakeIn struct{}

func (fakeIn) Close() error { return nil }

type fakeOutPort struct{ f *fakeMIDI }

func (o fakeOutPort) Send(msg []byte) error {
	o.f.mu.Lock()
	defer o.f.mu.Unlock()
	o.f.sent = append(o.f.sent, append([]byte(nil), msg...))
	return nil
}
func (fakeOutPort) Close() error { return nil }

func (f *fakeMIDI) messages() [][]byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]byte(nil), f.sent...)
}

// midiTestServer is a test server whose MIDI ports are fakes.
func midiTestServer(t *testing.T) (*Server, *fakeMIDI) {
	t.Helper()
	srv := testServer(t)
	f := &fakeMIDI{}
	srv.openIn = func(name string, on func([]byte, time.Time)) (midiport.In, error) {
		f.mu.Lock()
		f.on = on
		f.mu.Unlock()
		return fakeIn{}, nil
	}
	srv.openOut = func(name string) (midiport.Out, error) { return fakeOutPort{f}, nil }
	srv.listIn = func() ([]midiport.Device, error) { return []midiport.Device{{ID: 0, Name: "Fake In"}}, nil }
	srv.listOut = func() ([]midiport.Device, error) { return []midiport.Device{{ID: 0, Name: "Fake Out"}}, nil }
	return srv, f
}

func doMIDI(t *testing.T, srv *Server, method, target string, form url.Values) (int, map[string]any) {
	t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, target, http.NoBody)
	}
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body
}

func selectPorts(t *testing.T, srv *Server, in, out string) {
	t.Helper()
	code, body := doMIDI(t, srv, "POST", "/api/midi/select", url.Values{"in": {in}, "out": {out}, "channel": {"10"}})
	if code != 200 {
		t.Fatalf("select: status %d, body %v", code, body)
	}
}

func TestMIDIRecentResolvesPad(t *testing.T) {
	srv, f := midiTestServer(t)
	selectPorts(t, srv, "Fake In", "")

	pgmPath := testdataPath("test.pgm")
	prog, err := pgm.OpenProgram(pgmPath)
	if err != nil {
		t.Fatal(err)
	}
	note := -1
	for n := 0; n < 128; n++ {
		if prog.PadForNote(n) >= 0 {
			note = n
			break
		}
	}
	if note < 0 {
		t.Fatal("test.pgm maps no note")
	}
	wantPad, wantSample := seqtext.NoteLabel(prog, byte(note))

	// Showing a sequence with this program makes it the current view's program.
	seqPath := testdataPath(filepath.Join("seq", "Sequence01.SEQ"))
	req := httptest.NewRequest("GET", "/sequence?path="+url.QueryEscape(seqPath)+"&pgm="+url.QueryEscape(pgmPath), http.NoBody)
	req.Header.Set("HX-Request", "true")
	srv.Handler().ServeHTTP(httptest.NewRecorder(), req)

	f.mu.Lock()
	on := f.on
	f.mu.Unlock()
	if on == nil {
		t.Fatal("input was not opened")
	}
	on([]byte{0x90, byte(note), 100}, time.Now())

	code, body := doMIDI(t, srv, "GET", "/api/midi/recent?n=5", nil)
	if code != 200 {
		t.Fatalf("status %d, body %v", code, body)
	}
	hits, _ := body["hits"].([]any)
	if len(hits) != 1 {
		t.Fatalf("hits = %v, want 1", body["hits"])
	}
	hit := hits[0].(map[string]any)
	if hit["pad"] != wantPad || hit["sample"] != wantSample {
		t.Errorf("hit pad/sample = %v/%v, want %v/%v", hit["pad"], hit["sample"], wantPad, wantSample)
	}
	if hit["note"] != float64(note) || hit["velocity"] != float64(100) || hit["channel"] != float64(1) {
		t.Errorf("hit = %v", hit)
	}
	if body["program"] != pgmPath {
		t.Errorf("program = %v, want %v", body["program"], pgmPath)
	}
}

func TestMIDIRecentNoProgram(t *testing.T) {
	srv, f := midiTestServer(t)
	selectPorts(t, srv, "Fake In", "")
	f.mu.Lock()
	on := f.on
	f.mu.Unlock()
	on([]byte{0x90, 38, 90}, time.Now())

	code, body := doMIDI(t, srv, "GET", "/api/midi/recent", nil)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if body["program"] != "" {
		t.Errorf("program = %v, want \"\"", body["program"])
	}
	hits, _ := body["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["pad"] != "no pad" {
		t.Errorf("hits = %v, want one hit with pad \"no pad\"", body["hits"])
	}
}

func TestMIDIPlayNeedsOutput(t *testing.T) {
	srv, _ := midiTestServer(t)
	p := liveSeqCopy(t, srv)
	code, body := doMIDI(t, srv, "POST", "/api/midi/play", url.Values{"path": {p}})
	if code != http.StatusConflict {
		t.Fatalf("status %d, want 409", code)
	}
	if body["error"] != "No MIDI output chosen. Choose the 1824c MIDI port in Settings." {
		t.Errorf("error = %v", body["error"])
	}
}

func TestMIDIPlayAndStop(t *testing.T) {
	srv, f := midiTestServer(t)
	selectPorts(t, srv, "", "Fake Out")
	p := liveSeqCopy(t, srv)

	code, body := doMIDI(t, srv, "POST", "/api/midi/play", url.Values{"path": {p}})
	if code != 200 {
		t.Fatalf("play: status %d, body %v", code, body)
	}
	if _, st := doMIDI(t, srv, "GET", "/api/midi/status", nil); st["playing"] != true {
		t.Errorf("status after play = %v, want playing", st)
	}
	if code, _ := doMIDI(t, srv, "POST", "/api/midi/stop", url.Values{}); code != 200 {
		t.Fatalf("stop: status %d", code)
	}
	if _, st := doMIDI(t, srv, "GET", "/api/midi/status", nil); st["playing"] != false {
		t.Errorf("status after stop = %v, want not playing", st)
	}
	found := false
	for _, m := range f.messages() {
		if len(m) == 3 && m[0]&0xF0 == 0xB0 && m[1] == 123 {
			found = true
		}
	}
	if !found {
		t.Errorf("no CC 123 after stop; sent % x", f.messages())
	}
}

func TestMIDIPlayOutsideWorkspace(t *testing.T) {
	srv, _ := midiTestServer(t)
	selectPorts(t, srv, "", "Fake Out")
	outside := filepath.Join(t.TempDir(), "Other.SEQ")
	data, _ := os.ReadFile(testdataPath(filepath.Join("seq", "Sequence01.SEQ")))
	_ = os.WriteFile(outside, data, 0o644)
	if code, _ := doMIDI(t, srv, "POST", "/api/midi/play", url.Values{"path": {outside}}); code != http.StatusForbidden {
		t.Errorf("status %d, want 403", code)
	}
}

func TestMIDIEndpointsNoDevice(t *testing.T) {
	srv, _ := midiTestServer(t)
	srv.listIn = func() ([]midiport.Device, error) { return nil, nil }
	srv.listOut = func() ([]midiport.Device, error) { return nil, nil }
	ctx := context.Background()
	_ = db.SetSetting(ctx, srv.sqlDB, db.KeyMIDIIn, "Studio 1824c MIDI In")
	_ = db.SetSetting(ctx, srv.sqlDB, db.KeyMIDIOut, "Studio 1824c MIDI Out")

	code, body := doMIDI(t, srv, "GET", "/api/midi/devices", nil)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if body["in"] != "Studio 1824c MIDI In" || body["inFound"] != false || body["outFound"] != false {
		t.Errorf("devices = %v, want saved names with inFound/outFound false", body)
	}
	req := httptest.NewRequest("GET", "/", http.NoBody)
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Errorf("GET / = %d, want 200", w.Code)
	}
}

func TestMIDIMethodNotAllowed(t *testing.T) {
	srv, _ := midiTestServer(t)
	for _, c := range []struct{ method, path string }{
		{"POST", "/api/midi/devices"}, {"GET", "/api/midi/select"}, {"POST", "/api/midi/recent"},
		{"GET", "/api/midi/play"}, {"GET", "/api/midi/stop"}, {"POST", "/api/midi/status"},
		{"GET", "/api/midi/buttons"},
	} {
		if code, _ := doMIDI(t, srv, c.method, c.path, nil); code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", c.method, c.path, code)
		}
	}
}

// buttonTestServer is a MIDI test server with an open output and no button
// timing pauses.
func buttonTestServer(t *testing.T) (*Server, *fakeMIDI) {
	t.Helper()
	srv, f := midiTestServer(t)
	srv.buttonHold, srv.buttonGap = 0, 0
	selectPorts(t, srv, "", "Fake Out")
	return srv, f
}

func TestMIDIButtonsSends(t *testing.T) {
	srv, f := buttonTestServer(t)
	code, body := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"STOP"}})
	if code != 200 {
		t.Fatalf("status %d, body %v", code, body)
	}
	want := [][]byte{{0x9F, 77, 100}, {0x8F, 77, 0}, {0x9F, 3, 100}, {0x8F, 3, 0}}
	got := f.messages()
	if len(got) != len(want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	for i := range want {
		if string(got[i]) != string(want[i]) {
			t.Fatalf("message %d = % X, want % X", i, got[i], want[i])
		}
	}
	pressed, _ := body["pressed"].([]any)
	if len(pressed) != 2 || pressed[0] != "MAIN" || pressed[1] != "STOP" {
		t.Fatalf("pressed = %v", body["pressed"])
	}
}

func TestMIDIButtonsFromMainOff(t *testing.T) {
	srv, f := buttonTestServer(t)
	code, _ := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"F3"}, "from_main": {"false"}})
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	if got := f.messages(); len(got) != 2 || got[0][1] != 95 {
		t.Fatalf("sent %v, want F3 (note 95) only", got)
	}
}

func TestMIDIButtonsBadKeySendsNothing(t *testing.T) {
	srv, f := buttonTestServer(t)
	for _, keys := range []string{"MAIN, CURSOR DWN", ""} {
		code, body := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {keys}})
		if code != http.StatusBadRequest {
			t.Fatalf("%q: status %d, want 400", keys, code)
		}
		if e, _ := body["error"].(string); e == "" {
			t.Fatalf("%q: no error message", keys)
		}
	}
	if got := f.messages(); len(got) != 0 {
		t.Fatalf("sent %v, want nothing", got)
	}
}

func TestMIDIButtonsNeedsOutput(t *testing.T) {
	srv, f := midiTestServer(t)
	code, body := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"STOP"}})
	if code != http.StatusConflict || body["error"] != msgNoOutput {
		t.Fatalf("status %d, body %v", code, body)
	}
	if len(f.messages()) != 0 {
		t.Fatal("sent with no output")
	}
}

func TestMIDISelectRefusesButtonChannel(t *testing.T) {
	srv, _ := midiTestServer(t)
	selectPorts(t, srv, "", "Fake Out") // saves channel 10
	code, body := doMIDI(t, srv, "POST", "/api/midi/select", url.Values{"out": {"Fake Out"}, "channel": {"16"}})
	if code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", code)
	}
	if e, _ := body["error"].(string); !strings.Contains(e, "button") {
		t.Errorf("error = %q", e)
	}
	if ch := srv.midiChannel(context.Background()); ch != 10 {
		t.Errorf("saved channel = %d, want 10 unchanged", ch)
	}
}

func TestMIDIButtonsOnlyChannel16(t *testing.T) {
	srv, f := buttonTestServer(t)
	if code, _ := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"F3, 90, ENTER, track 16"}}); code != 200 {
		t.Fatalf("status %d", code)
	}
	for _, m := range f.messages() {
		if m[0]&0x0F != 15 {
			t.Fatalf("message % X is not on channel 16", m)
		}
	}
}
