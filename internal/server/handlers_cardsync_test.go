package server

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// fakeCard is a card folder that "appears" when F3 (USB mode) is pressed
// and "disappears" when ejected.
type fakeCard struct {
	mu          sync.Mutex
	dir         string
	present     bool
	appearOnF3  bool
	ejects      int
	ejectErr    error
	midi        *fakeMIDI
	seenF3Count int
}

func (c *fakeCard) find() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.present && c.appearOnF3 && c.midi != nil {
		for _, m := range c.midi.messages() {
			if len(m) == 3 && m[0] == 0x9F && m[1] == 95 { // F3 on channel 16
				c.present = true
			}
		}
	}
	return c.dir, c.present
}

func (c *fakeCard) eject(root string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ejects++
	if c.ejectErr != nil {
		return c.ejectErr
	}
	c.present = false
	c.appearOnF3 = false
	return nil
}

// cardTestServer returns a server with fake MIDI out (button presses are
// recorded) and a fake card that appears when F3 is pressed.
func cardTestServer(t *testing.T) (*Server, *fakeMIDI, *fakeCard) {
	t.Helper()
	srv, f := buttonTestServer(t)
	card := &fakeCard{dir: t.TempDir(), appearOnF3: true, midi: f}
	srv.cardFind = card.find
	srv.cardEject = card.eject
	srv.cardWait = 300 * time.Millisecond
	srv.cardPoll = 5 * time.Millisecond
	return srv, f, card
}

// waitJob polls /api/mpc/job until it leaves "running".
func waitJob(t *testing.T, srv *Server) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, body := doMIDI(t, srv, "GET", "/api/mpc/job", nil)
		if body["state"] != "running" {
			return body
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return nil
}

// pressedNotes lists the button notes pressed (note-ons on channel 16).
func pressedNotes(f *fakeMIDI) []byte {
	var out []byte
	for _, m := range f.messages() {
		if len(m) == 3 && m[0] == 0x9F {
			out = append(out, m[1])
		}
	}
	return out
}

func steps(body map[string]any) string {
	var lines []string
	for _, s := range body["steps"].([]any) {
		lines = append(lines, s.(string))
	}
	return strings.Join(lines, "\n")
}

const (
	noteMAIN = 77
	noteSTOP = 3
	noteLOAD = 15
	noteF3   = 95
)

func TestCardGetHappyPath(t *testing.T) {
	srv, f, card := cardTestServer(t)
	if err := os.WriteFile(filepath.Join(card.dir, "NEW.SEQ"), []byte("seq"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _ := doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	if code != 202 {
		t.Fatalf("start = %d, want 202", code)
	}
	body := waitJob(t, srv)

	if body["state"] != "done" {
		t.Fatalf("state = %v, body %v", body["state"], body)
	}
	if got := string(pressedNotes(f)); got != string([]byte{noteMAIN, noteSTOP, noteLOAD, noteF3, noteMAIN}) {
		t.Errorf("pressed %v, want MAIN STOP LOAD F3 then MAIN", pressedNotes(f))
	}
	if !strings.HasPrefix(steps(body), `Hands off the MPC until this says "Done".`) {
		t.Errorf("steps = %q", steps(body))
	}
	if !strings.HasSuffix(body["summary"].(string), "Done.") {
		t.Errorf("summary = %q, want it to end with Done.", body["summary"])
	}
	if b, err := os.ReadFile(filepath.Join(srv.session.WorkspacePath, "NEW.SEQ")); err != nil || string(b) != "seq" {
		t.Errorf("file not copied: %v", err)
	}
	if card.ejects != 1 {
		t.Errorf("ejects = %d, want 1", card.ejects)
	}
}

func TestCardGetCardNeverAppears(t *testing.T) {
	srv, f, card := cardTestServer(t)
	card.appearOnF3 = false

	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	body := waitJob(t, srv)

	if body["state"] != "failed" || body["error"] != "The card did not appear. Press MAIN on the MPC and try again." {
		t.Fatalf("body = %v", body)
	}
	notes := pressedNotes(f)
	if notes[len(notes)-1] != noteMAIN {
		t.Errorf("last press = %d, want MAIN", notes[len(notes)-1])
	}
	if card.ejects != 0 {
		t.Error("nothing to eject when the card never appeared")
	}
}

func TestCardEjectFailsStillPressesMain(t *testing.T) {
	srv, f, card := cardTestServer(t)
	card.ejectErr = errors.New("in use")

	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	body := waitJob(t, srv)

	if body["state"] != "failed" || !strings.Contains(body["error"].(string), "could not be ejected") {
		t.Fatalf("body = %v", body)
	}
	if card.ejects != 3 {
		t.Errorf("eject tries = %d, want 3", card.ejects)
	}
	notes := pressedNotes(f)
	if notes[len(notes)-1] != noteMAIN {
		t.Error("MAIN must still be pressed after a failed eject")
	}
}

// sendFixture opens a program with one sample and puts a different copy of
// the program on the card (changed on the MPC: no record).
func sendFixture(t *testing.T, srv *Server, card *fakeCard) {
	t.Helper()
	ws := srv.session.WorkspacePath
	srv.session.FilePath = makeProgram(t, ws, "Kit/Kit.pgm", "kick")
	makeFile(t, ws, "Kit/kick.wav")
	if err := os.MkdirAll(filepath.Join(card.dir, "Kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(card.dir, "Kit", "Kit.pgm"), []byte("changed on the MPC"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCardSendConflictCancel(t *testing.T) {
	srv, f, card := cardTestServer(t)
	sendFixture(t, srv, card)

	if code, body := doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{}); code != 202 {
		t.Fatalf("start = %d %v", code, body)
	}
	body := waitJob(t, srv)
	if body["state"] != "needs_answer" {
		t.Fatalf("state = %v", body)
	}
	if c := body["conflicts"].([]any); len(c) != 1 || c[0] != "Kit/Kit.pgm" {
		t.Fatalf("conflicts = %v", c)
	}
	if code, _ := doMIDI(t, srv, "POST", "/api/mpc/answer", url.Values{"replace": {"no"}}); code != 200 {
		t.Fatalf("answer = %d", code)
	}
	body = waitJob(t, srv)

	if b, _ := os.ReadFile(filepath.Join(card.dir, "Kit", "Kit.pgm")); string(b) != "changed on the MPC" {
		t.Error("the MPC's file was replaced after Cancel")
	}
	if _, err := os.Stat(filepath.Join(card.dir, "Kit", "kick.wav")); !os.IsNotExist(err) {
		t.Error("Cancel must copy nothing at all")
	}
	if !strings.Contains(body["summary"].(string), "Nothing was sent.") || card.ejects != 1 {
		t.Errorf("summary = %q, ejects = %d", body["summary"], card.ejects)
	}
	if notes := pressedNotes(f); notes[len(notes)-1] != noteMAIN {
		t.Error("MAIN not pressed after Cancel")
	}
}

func TestCardSendConflictReplace(t *testing.T) {
	srv, _, card := cardTestServer(t)
	sendFixture(t, srv, card)

	doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{})
	waitJob(t, srv)
	doMIDI(t, srv, "POST", "/api/mpc/answer", url.Values{"replace": {"yes"}})
	body := waitJob(t, srv)

	if body["state"] != "done" {
		t.Fatalf("body = %v", body)
	}
	pc, _ := os.ReadFile(srv.session.FilePath)
	onCard, _ := os.ReadFile(filepath.Join(card.dir, "Kit", "Kit.pgm"))
	if string(pc) != string(onCard) {
		t.Error("conflict not replaced after yes")
	}
	if !strings.Contains(body["summary"].(string), "On the MPC: LOAD the program, then on MAIN choose it for the track.") {
		t.Errorf("summary = %q", body["summary"])
	}
}

func TestCardSendNoProgramOpen(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	srv.session.FilePath = ""
	code, body := doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{})
	if code != 400 || body["error"] != "No program is open." {
		t.Errorf("code %d body %v", code, body)
	}
}

func TestCardSendAmbiguousProgramReturnsChoices(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	ws := srv.session.WorkspacePath
	seqPath := makeSequence(t, ws, "SEQUENCES/Beat.SEQ", "KIT")
	makeProgram(t, ws, "A/KIT.pgm")
	makeProgram(t, ws, "B/KIT.pgm")

	code, body := doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{"seq": {seqPath}})
	if code != 400 || body["choices"] == nil {
		t.Errorf("code %d body %v", code, body)
	}
	want := "Choose which program the sequence uses. KIT could be A/KIT.pgm or B/KIT.pgm."
	if body["error"] != want {
		t.Errorf("error = %q, want %q", body["error"], want)
	}
}

func TestCardJobConflict409(t *testing.T) {
	srv, _, card := cardTestServer(t)
	sendFixture(t, srv, card)
	doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{})
	waitJob(t, srv) // waiting for an answer: still running

	if code, _ := doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{}); code != 409 {
		t.Errorf("second job = %d, want 409", code)
	}
	doMIDI(t, srv, "POST", "/api/mpc/answer", url.Values{"replace": {"no"}})
	waitJob(t, srv)
}

func TestCardRefusesWhilePlaying(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	notes := []seq.Event{{Tick: 3000, Type: seq.EventNoteOn, Note: 36, Velocity: 100, Duration: 10}}
	sq, err := seq.Parse(seq.Create(120, 8, "Drums", "", true, notes))
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.player.Play(sq, 1); err != nil {
		t.Fatal(err)
	}
	defer srv.player.Stop()

	code, body := doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	if code != 409 || !strings.Contains(body["error"].(string), "Stop") {
		t.Errorf("code %d body %v", code, body)
	}
}

func TestCardNoMIDIOutputAsksUser(t *testing.T) {
	srv := testServer(t) // no MIDI output selected
	card := &fakeCard{dir: t.TempDir()}
	srv.cardFind = card.find
	srv.cardEject = card.eject
	srv.cardWait, srv.cardPoll = 200*time.Millisecond, 5*time.Millisecond
	srv.cardWaitByHand = 200 * time.Millisecond

	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	time.Sleep(50 * time.Millisecond)
	_, body := doMIDI(t, srv, "GET", "/api/mpc/job", nil)
	if !strings.Contains(steps(body), "Open USB mode on the MPC: MODE, then LOAD, then F3.") {
		t.Errorf("steps = %q", steps(body))
	}
	card.mu.Lock()
	card.present = true
	card.mu.Unlock()
	body = waitJob(t, srv)
	if body["state"] != "done" {
		t.Errorf("body = %v", body)
	}
}

func TestCardGetReloadsOpenProgram(t *testing.T) {
	srv, _, card := cardTestServer(t)
	ws := srv.session.WorkspacePath
	path := makeProgram(t, ws, "Kit/Kit.pgm", "old")
	srv.session.FilePath = path
	// Last sync recorded the PC copy as in step with the card.
	srv.cardFind = func() (string, bool) { return card.dir, true }
	if err := os.MkdirAll(filepath.Join(card.dir, "Kit"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	cardPath := filepath.Join(card.dir, "Kit", "Kit.pgm")
	if err := os.WriteFile(cardPath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{}) // records the state
	waitJob(t, srv)
	makeProgram(t, card.dir, "Kit/Kit.pgm", "new on MPC")
	if err := os.Chtimes(cardPath, time.Now().Add(time.Hour), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	waitJob(t, srv)

	srv.mu.Lock()
	name := srv.session.Program.Pad(0).Layer(0).GetSampleName()
	srv.mu.Unlock()
	if name != "new on MPC" {
		t.Errorf("open program pad 1 = %q, want the MPC's version", name)
	}
}

func TestCardEndpointsMethodNotAllowed(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	for _, target := range []string{"/api/mpc/get", "/api/mpc/send", "/api/mpc/answer"} {
		if code, _ := doMIDI(t, srv, "GET", target, nil); code != 405 {
			t.Errorf("GET %s = %d, want 405", target, code)
		}
	}
	if code, _ := doMIDI(t, srv, "POST", "/api/mpc/job", url.Values{}); code != 405 {
		t.Errorf("POST /api/mpc/job = %d, want 405", code)
	}
}

func TestCardAnswerWithoutQuestion409(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	if code, _ := doMIDI(t, srv, "POST", "/api/mpc/answer", url.Values{"replace": {"yes"}}); code != 409 {
		t.Errorf("answer with no question = %d, want 409", code)
	}
}

func TestSendLabel(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	ws := srv.session.WorkspacePath
	srv.session.FilePath = makeProgram(t, ws, "Kit/Kit.pgm", "kick")
	makeFile(t, ws, "Kit/kick.wav")

	code, body := doMIDI(t, srv, "GET", "/api/mpc/send-label", nil)
	if code != 200 || body["label"] != "Kit.pgm + 1 sample" {
		t.Errorf("code %d body %v", code, body)
	}
	srv.session.FilePath = ""
	if _, body := doMIDI(t, srv, "GET", "/api/mpc/send-label", nil); body["label"] != "" {
		t.Errorf("no program: label = %v, want empty", body["label"])
	}
}

func TestCardJobIdleState(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	if _, body := doMIDI(t, srv, "GET", "/api/mpc/job", nil); body["state"] != "idle" {
		t.Errorf("state = %v, want idle", body["state"])
	}
}

// MPC_CARD_DIR makes a plain folder the card (e2e tests): no buttons are
// pressed and the job does not wait for the folder to disappear on eject.
func TestCardFolderModeFinishesWithoutButtons(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MPC_CARD_DIR", dir)
	srv, f := buttonTestServer(t)
	srv.initCardSync()
	srv.cardWait = 2 * time.Second
	if err := os.WriteFile(filepath.Join(dir, "A.SEQ"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	body := waitJob(t, srv)

	if body["state"] != "done" {
		t.Fatalf("body = %v", body)
	}
	if time.Since(start) > time.Second {
		t.Errorf("took %v: the job waited for the folder to go away", time.Since(start))
	}
	if n := len(pressedNotes(f)); n != 0 {
		t.Errorf("pressed %d buttons in folder mode", n)
	}
}

// While a Get or Send runs, nothing else may press MPC buttons or play to
// the MPC: on channel 16 a note is a button press.
func TestMIDIRefusedDuringCardJob(t *testing.T) {
	srv, f, card := cardTestServer(t)
	sendFixture(t, srv, card)
	doMIDI(t, srv, "POST", "/api/mpc/send", url.Values{})
	waitJob(t, srv) // stops at the question: the job is still active
	before := len(f.messages())

	if code, body := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"MAIN"}}); code != 409 ||
		body["error"] != msgCardJobActive {
		t.Errorf("buttons: code %d body %v", code, body)
	}
	seqPath := makeSequence(t, srv.session.WorkspacePath, "SEQUENCES/Beat.SEQ", "KIT")
	if code, body := doMIDI(t, srv, "POST", "/api/midi/play", url.Values{"path": {seqPath}}); code != 409 ||
		body["error"] != msgCardJobActive {
		t.Errorf("play: code %d body %v", code, body)
	}
	if len(f.messages()) != before {
		t.Error("MIDI was sent during the card job")
	}
	doMIDI(t, srv, "POST", "/api/mpc/answer", url.Values{"replace": {"no"}})
	waitJob(t, srv)
	if code, _ := doMIDI(t, srv, "POST", "/api/midi/buttons", url.Values{"keys": {"MAIN"}}); code != 200 {
		t.Errorf("buttons after the job = %d, want 200", code)
	}
}

// The job says who started it, so Claude's tools never answer the page's question.
func TestCardJobRecordsWhoStartedIt(t *testing.T) {
	srv, _, _ := cardTestServer(t)
	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{"by": {"claude"}})
	if body := waitJob(t, srv); body["by"] != "claude" {
		t.Errorf("by = %v, want claude", body["by"])
	}
	doMIDI(t, srv, "POST", "/api/mpc/get", url.Values{})
	if body := waitJob(t, srv); body["by"] != "page" {
		t.Errorf("by = %v, want page", body["by"])
	}
}
