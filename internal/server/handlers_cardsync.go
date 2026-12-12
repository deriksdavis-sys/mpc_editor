package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
)

// Get from MPC / Send to MPC (see cardjob.go and internal/cardsync).
//
//	POST /api/mpc/get         start a Get           → 202 {"job":"get"}
//	POST /api/mpc/send        start a Send          → 202 {"job":"send","label":…}
//	     form seq (optional), pick.<NAME>=<program path>
//	GET  /api/mpc/job         job state (polled by the page and by Claude)
//	POST /api/mpc/answer      form replace=yes|no, while state is needs_answer
//	GET  /api/mpc/send-label  {"label": what Send would send}; form seq (optional)

func (s *Server) cardBusy(w http.ResponseWriter) bool {
	s.midiMu.Lock()
	player := s.player
	s.midiMu.Unlock()
	if player != nil && player.Status().Playing {
		jsonError(w, http.StatusConflict, msgStopPlaying)
		return true
	}
	return false
}

func (s *Server) handleMPCGet(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || s.cardBusy(w) {
		return
	}
	if _, err := s.startCardJob("get", r.FormValue("by"), s.getWork); err != nil {
		jsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": "get"})
}

func (s *Server) handleMPCSend(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || s.cardBusy(w) {
		return
	}
	if err := r.ParseForm(); err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	picks := map[string]string{}
	for k, v := range r.Form {
		if name, ok := strings.CutPrefix(k, "pick."); ok && len(v) > 0 {
			picks[name] = s.resolvePath(v[0])
		}
	}
	seqPath := r.FormValue("seq")
	set, err := s.sendSet(seqPath, picks)
	if err != nil {
		jsonError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(set.Choices) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":   s.choicesMessage(set.Choices),
			"choices": set.Choices,
		})
		return
	}
	hint := "On the MPC: LOAD the program, then on MAIN choose it for the track."
	if seqPath != "" {
		hint = "On the MPC: LOAD the sequence to use it."
	}
	if _, err := s.startCardJob("send", r.FormValue("by"), s.sendWork(set, hint)); err != nil {
		jsonError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job": "send", "label": set.Label})
}

// choicesMessage says, in one sentence per program, which workspace
// programs a track's program name could mean.
func (s *Server) choicesMessage(choices map[string][]string) string {
	names := make([]string, 0, len(choices))
	for name := range choices {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("Choose which program the sequence uses.")
	for _, name := range names {
		var rels []string
		for _, p := range choices[name] {
			if rel, err := filepath.Rel(s.session.WorkspacePath, p); err == nil {
				p = filepath.ToSlash(rel)
			}
			rels = append(rels, p)
		}
		fmt.Fprintf(&b, " %s could be %s.", name, strings.Join(rels, " or "))
	}
	return b.String()
}

func (s *Server) handleMPCJob(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	s.cardMu.Lock()
	j := s.cardJob
	s.cardMu.Unlock()
	if j == nil {
		writeJSON(w, http.StatusOK, map[string]any{"state": "idle", "steps": []string{}, "conflicts": []string{}})
		return
	}
	writeJSON(w, http.StatusOK, j.snapshot())
}

func (s *Server) handleMPCAnswer(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	s.cardMu.Lock()
	j := s.cardJob
	s.cardMu.Unlock()
	if j == nil || j.snapshot()["state"] != "needs_answer" {
		jsonError(w, http.StatusConflict, "There is no question waiting for an answer.")
		return
	}
	// Back to "running" at once, so a poll right after the answer does not
	// show the question again.
	j.setState("running")
	select {
	case j.answer <- r.FormValue("replace") == "yes":
	default: // already answered
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMPCSendLabel(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}
	set, err := s.sendSet(r.FormValue("seq"), nil)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"label": "", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"label": set.Label, "warnings": set.Warnings})
}
