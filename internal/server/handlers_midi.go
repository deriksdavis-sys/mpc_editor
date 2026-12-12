package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/buttons"
	"github.com/maxgarvey/mpc_editor/internal/db"
	"github.com/maxgarvey/mpc_editor/internal/midilink"
	"github.com/maxgarvey/mpc_editor/internal/midiport"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
	"github.com/maxgarvey/mpc_editor/internal/seqtext"
)

// msgNoOutput is the error when no MIDI output port is open.
const msgNoOutput = "No MIDI output chosen. Choose the 1824c MIDI port in Settings."

// recentCapacity is how many pad hits the MIDI link remembers.
const recentCapacity = 32

// midiState is the MIDI link's part of the server: the open ports and the
// player. The port functions default to the system's ports; tests replace them.
type midiState struct {
	openIn  func(name string, on func([]byte, time.Time)) (midiport.In, error)
	openOut func(name string) (midiport.Out, error)
	listIn  func() ([]midiport.Device, error)
	listOut func() ([]midiport.Device, error)

	recent *midilink.Recent

	midiMu  sync.Mutex // guards midiIn, midiOut, player
	midiIn  midiport.In
	midiOut midiport.Out
	player  *midilink.Player

	// buttonHold is how long a button note is held; buttonGap is the pause
	// after each press, so the MPC can redraw. Tests set both to 0.
	buttonHold time.Duration
	buttonGap  time.Duration

	view currentView
}

// currentView is the sequence the editor shows now. Every grid render sets
// it, so "the pad I just hit" resolves with the program on screen.
type currentView struct {
	mu      sync.Mutex
	SeqPath string
	PGMPath string
	Track   int
}

func (v *currentView) set(seqPath, pgmPath string, track int) {
	v.mu.Lock()
	v.SeqPath, v.PGMPath, v.Track = seqPath, pgmPath, track
	v.mu.Unlock()
}

func (v *currentView) get() (seqPath, pgmPath string, track int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.SeqPath, v.PGMPath, v.Track
}

// initMIDI sets the default port functions and opens the saved ports. A saved
// port that is not connected is logged, not fatal.
func (s *Server) initMIDI() {
	s.openIn = midiport.OpenIn
	s.openOut = midiport.OpenOut
	s.listIn = midiport.Inputs
	s.listOut = midiport.Outputs
	s.recent = midilink.NewRecent(recentCapacity)
	s.view.Track = -1
	s.buttonHold = 80 * time.Millisecond
	s.buttonGap = 120 * time.Millisecond

	ctx := context.Background()
	if name, ok, _ := db.GetSetting(ctx, s.sqlDB, db.KeyMIDIIn); ok && name != "" {
		if err := s.reopenIn(name); err != nil {
			log.Printf("midi: input %q: %v", name, err)
		}
	}
	if name, ok, _ := db.GetSetting(ctx, s.sqlDB, db.KeyMIDIOut); ok && name != "" {
		if err := s.reopenOut(name); err != nil {
			log.Printf("midi: output %q: %v", name, err)
		}
	}
}

// reopenIn closes the open input and opens name ("" leaves it closed).
func (s *Server) reopenIn(name string) error {
	s.midiMu.Lock()
	defer s.midiMu.Unlock()
	if s.midiIn != nil {
		_ = s.midiIn.Close()
		s.midiIn = nil
	}
	if name == "" {
		return nil
	}
	in, err := s.openIn(name, s.recent.Feed)
	if err != nil {
		return err
	}
	s.midiIn = in
	return nil
}

// reopenOut stops playback, closes the open output and opens name ("" leaves it closed).
func (s *Server) reopenOut(name string) error {
	s.midiMu.Lock()
	defer s.midiMu.Unlock()
	if s.player != nil {
		s.player.Stop()
		s.player = nil
	}
	if s.midiOut != nil {
		_ = s.midiOut.Close()
		s.midiOut = nil
	}
	if name == "" {
		return nil
	}
	out, err := s.openOut(name)
	if err != nil {
		return err
	}
	s.midiOut = out
	s.player = midilink.NewPlayer(out)
	return nil
}

// midiChannel is the saved default output channel, 1–16 (1 if unset).
func (s *Server) midiChannel(ctx context.Context) int {
	v, _, _ := db.GetSetting(ctx, s.sqlDB, db.KeyMIDIChannel)
	ch, err := strconv.Atoi(v)
	if err != nil || ch < 1 || ch > 16 {
		return 1
	}
	return ch
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		jsonError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	return true
}

func deviceNames(devs []midiport.Device) ([]string, map[string]bool) {
	names := make([]string, 0, len(devs))
	found := map[string]bool{}
	for _, d := range devs {
		names = append(names, d.Name)
		found[d.Name] = true
	}
	return names, found
}

// devicesJSON describes the ports and the saved choices.
func (s *Server) devicesJSON(ctx context.Context) (map[string]any, error) {
	ins, err := s.listIn()
	if err != nil {
		return nil, fmt.Errorf("list MIDI inputs: %w", err)
	}
	outs, err := s.listOut()
	if err != nil {
		return nil, fmt.Errorf("list MIDI outputs: %w", err)
	}
	inNames, inSet := deviceNames(ins)
	outNames, outSet := deviceNames(outs)
	savedIn, _, _ := db.GetSetting(ctx, s.sqlDB, db.KeyMIDIIn)
	savedOut, _, _ := db.GetSetting(ctx, s.sqlDB, db.KeyMIDIOut)
	return map[string]any{
		"inputs":   inNames,
		"outputs":  outNames,
		"in":       savedIn,
		"out":      savedOut,
		"inFound":  savedIn != "" && inSet[savedIn],
		"outFound": savedOut != "" && outSet[savedOut],
		"channel":  s.midiChannel(ctx),
	}, nil
}

// handleMIDIDevices serves GET /api/midi/devices.
func (s *Server) handleMIDIDevices(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	s.writeDevices(w, r.Context())
}

// writeDevices writes devicesJSON, or a JSON error if the ports cannot be listed.
func (s *Server) writeDevices(w http.ResponseWriter, ctx context.Context) {
	body, err := s.devicesJSON(ctx)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, body)
}

// handleMIDISelect serves POST /api/midi/select (form in, out, channel):
// saves the choices, then reopens the ports. "" closes a port.
func (s *Server) handleMIDISelect(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	ctx := r.Context()
	in, out := r.FormValue("in"), r.FormValue("out")
	ch, err := strconv.Atoi(r.FormValue("channel"))
	if err != nil || ch < 1 || ch > 16 {
		ch = 1
	}
	if ch == buttons.Channel {
		jsonError(w, http.StatusBadRequest, fmt.Sprintf("Channel %d is the MPC's button channel: music on it would press buttons. Choose a channel from 1 to 15.", buttons.Channel))
		return
	}
	for key, val := range map[string]string{db.KeyMIDIIn: in, db.KeyMIDIOut: out, db.KeyMIDIChannel: strconv.Itoa(ch)} {
		if err := db.SetSetting(ctx, s.sqlDB, key, val); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := s.reopenIn(in); err != nil {
		jsonError(w, portErrStatus(err), fmt.Sprintf("MIDI input %q: %v", in, err))
		return
	}
	if err := s.reopenOut(out); err != nil {
		jsonError(w, portErrStatus(err), fmt.Sprintf("MIDI output %q: %v", out, err))
		return
	}
	s.writeDevices(w, ctx)
}

func portErrStatus(err error) int {
	if errors.Is(err, midiport.ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

// hitJSON is one pad hit in /api/midi/recent.
type hitJSON struct {
	At       string `json:"at"`
	Channel  int    `json:"channel"`
	Note     int    `json:"note"`
	Velocity int    `json:"velocity"`
	Pad      string `json:"pad"`
	Sample   string `json:"sample"`
	Program  string `json:"program"`
}

// handleMIDIRecent serves GET /api/midi/recent?n=5: the last pad hits, newest
// first, with the pad and sample from the program of the current view (else
// the "program" query value). Pad is "no pad" when the program does not map
// the note; program is "" when none is known.
func (s *Server) handleMIDIRecent(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	n, err := strconv.Atoi(r.FormValue("n"))
	if err != nil || n < 1 {
		n = 5
	}
	n = min(n, recentCapacity)

	_, program, _ := s.view.get()
	if program == "" {
		program = r.FormValue("program")
	}
	var prog *pgm.Program
	if program != "" {
		p, err := pgm.OpenProgram(s.resolvePath(program))
		if err != nil {
			program = "" // unreadable: report no program rather than wrong pads
		} else {
			prog = p
		}
	}

	hits := []hitJSON{}
	for _, h := range s.recent.Last(n) {
		pad, sample := seqtext.NoteLabel(prog, byte(h.Note))
		hits = append(hits, hitJSON{
			At: h.At.Format(time.RFC3339Nano), Channel: h.Channel, Note: h.Note, Velocity: h.Velocity,
			Pad: pad, Sample: sample, Program: program,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"hits": hits, "program": program})
}

func statusJSON(st midilink.PlayStatus) map[string]any {
	return map[string]any{"playing": st.Playing, "tick": st.Tick, "pos": st.Pos}
}

// handleMIDIPlay serves POST /api/midi/play (form path): plays the sequence
// on the MIDI output. 403 outside the workspace, 409 with no output port.
func (s *Server) handleMIDIPlay(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	path := s.resolvePath(r.FormValue("path"))
	if path == "" {
		jsonError(w, http.StatusBadRequest, "path is required")
		return
	}
	if err := s.validateWithinWorkspace(path); err != nil {
		jsonError(w, http.StatusForbidden, "path is outside the workspace")
		return
	}
	s.midiMu.Lock()
	player := s.player
	s.midiMu.Unlock()
	if player == nil {
		jsonError(w, http.StatusConflict, msgNoOutput)
		return
	}
	sequence, err := seq.Open(path)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := player.Play(sequence, s.midiChannel(r.Context())); err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, statusJSON(player.Status()))
}

// handleMIDIStop serves POST /api/midi/stop.
func (s *Server) handleMIDIStop(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	s.midiMu.Lock()
	player := s.player
	s.midiMu.Unlock()
	if player != nil {
		player.Stop()
	}
	writeJSON(w, http.StatusOK, statusJSON(midilink.PlayStatus{}))
}

// handleMIDIStatus serves GET /api/midi/status: {"playing","tick","pos"}.
func (s *Server) handleMIDIStatus(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	s.midiMu.Lock()
	player := s.player
	s.midiMu.Unlock()
	st := midilink.PlayStatus{}
	if player != nil {
		st = player.Status()
	}
	writeJSON(w, http.StatusOK, statusJSON(st))
}

// handleMIDIButtons serves POST /api/midi/buttons (form keys, from_main):
// presses MPC buttons through the JJOS note-to-button map on channel 16.
// from_main "false" skips the leading MAIN. 400 for a bad key list (nothing
// is sent), 409 with no output port. Reply: {"pressed": [names]}.
func (s *Server) handleMIDIButtons(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	presses, err := buttons.Parse(r.FormValue("keys"), r.FormValue("from_main") != "false")
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.midiMu.Lock()
	out := s.midiOut
	s.midiMu.Unlock()
	if out == nil {
		jsonError(w, http.StatusConflict, msgNoOutput)
		return
	}
	names := make([]string, 0, len(presses))
	for _, p := range presses {
		if err := out.Send(p.On()); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		time.Sleep(s.buttonHold)
		if err := out.Send(p.Off()); err != nil {
			jsonError(w, http.StatusInternalServerError, err.Error())
			return
		}
		names = append(names, p.Name)
		time.Sleep(s.buttonGap)
	}
	writeJSON(w, http.StatusOK, map[string]any{"pressed": names})
}
