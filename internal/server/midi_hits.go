package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
)

// buttonChannel is the MIDI channel of JJOS's note-to-button notes; hits on
// it are the editor's own button presses coming back, not pads.
const buttonChannel = 16

// padForNote returns the pad (0–63) whose MIDI note is note, or -1 when no
// pad has it. A pad with note 0 (never set) counts as the chromatic default
// 35+pad, as in padForNoteFunc.
func padForNote(prog *pgm.Program, note int) int {
	if prog == nil {
		return -1
	}
	for i := 0; i < prog.PadCount(); i++ {
		n := prog.Pad(i).GetMIDINote()
		if n == 0 {
			n = 35 + i
		}
		if n == note {
			return i
		}
	}
	return -1
}

// padLabel names a pad as the MPC does: bank letter and number, e.g. A3.
func padLabel(pad int) string {
	return fmt.Sprintf("%c%d", 'A'+pad/16, pad%16+1)
}

// hitEvent is one pad hit sent to the pages. Pad is found in the program open
// on the program page, SeqPad in the program of the sequence on screen; -1
// when no pad has the note.
type hitEvent struct {
	Note     int    `json:"note"`
	Velocity int    `json:"velocity"`
	Pad      int    `json:"pad"`
	Label    string `json:"label"`
	SeqPad   int    `json:"seqPad"`
	SeqLabel string `json:"seqLabel"`
}

// handleMIDIHits serves GET /api/midi/hits: a server-sent event stream with
// one "data:" JSON hitEvent per pad hit from the MPC. The recent-hits list
// (GET /api/midi/recent, Claude's what_was_played) is not changed by it.
func (s *Server) handleMIDIHits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}
	hits, cancel := s.recent.Subscribe()
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, ": ready\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case h, ok := <-hits:
			if !ok {
				return
			}
			if h.Channel == buttonChannel {
				continue
			}
			ev := hitEvent{Note: h.Note, Velocity: h.Velocity, Pad: -1, SeqPad: -1}
			s.mu.Lock() // this route runs outside Handler's lock
			ev.Pad = padForNote(s.session.Program, h.Note)
			ev.SeqPad = ev.Pad
			if _, pgmPath, _ := s.view.get(); pgmPath != "" {
				ev.SeqPad = padForNote(s.loadProgramFor(pgmPath), h.Note)
			}
			s.mu.Unlock()
			if ev.Pad >= 0 {
				ev.Label = padLabel(ev.Pad)
			}
			if ev.SeqPad >= 0 {
				ev.SeqLabel = padLabel(ev.SeqPad)
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}
