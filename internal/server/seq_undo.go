package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"sync"

	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// undoLimit is how many changes each sequence's undo list keeps.
const undoLimit = 50

var (
	errNothingToUndo  = errors.New("nothing to undo")
	errChangedOutside = errors.New("the file changed outside the editor")
)

// undoEntry is one change: the file as it was before, and a hash of the file
// the editor wrote, to see later whether another program changed it.
type undoEntry struct {
	before []byte
	label  string
	after  [sha256.Size]byte
}

// seqUndoStore keeps an undo list for each sequence file, in memory only.
// The zero value is ready to use.
type seqUndoStore struct {
	mu    sync.Mutex
	lists map[string][]undoEntry
}

// begin reads the file before a change. Call the returned commit with a label
// after the file was written; a change that fails is never committed.
func (u *seqUndoStore) begin(path string) (commit func(label string)) {
	before, err := os.ReadFile(path)
	if err != nil {
		return func(string) {}
	}
	return func(label string) {
		after, err := os.ReadFile(path)
		if err != nil {
			return
		}
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.lists == nil {
			u.lists = map[string][]undoEntry{}
		}
		list := append(u.lists[path], undoEntry{before: before, label: label, after: sha256.Sum256(after)})
		if len(list) > undoLimit {
			list = list[len(list)-undoLimit:]
		}
		u.lists[path] = list
	}
}

// undo puts back the file as it was before its last change and returns that
// change's label. If the file is not the one the editor wrote last, another
// program changed it: the list is cleared and nothing is written.
func (u *seqUndoStore) undo(path string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	list := u.lists[path]
	if len(list) == 0 {
		return "", errNothingToUndo
	}
	last := list[len(list)-1]
	now, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if sha256.Sum256(now) != last.after {
		delete(u.lists, path)
		return "", errChangedOutside
	}
	if err := os.WriteFile(path, last.before, 0o644); err != nil {
		return "", err
	}
	u.lists[path] = list[:len(list)-1]
	return last.label, nil
}

// editLabel names a /sequence/event/edit change for the "Undone: ..." message.
func editLabel(action string, n int) string {
	notes := func(verb string) string {
		if n == 1 {
			return "1 note " + verb
		}
		return strconv.Itoa(n) + " notes " + verb
	}
	switch action {
	case "multi_add":
		return notes("drawn")
	case "multi_delete":
		return notes("erased")
	case "multi_move":
		return notes("moved")
	case "multi_update":
		return fmt.Sprintf("Bulk Edit of %d notes", n)
	case "multi_quantize":
		return fmt.Sprintf("quantize of %d notes", n)
	case "delete":
		return "note erased"
	case "move":
		return "note moved"
	case "update":
		return "note details"
	case "quantize":
		return "quantize"
	default:
		return "note change"
	}
}

// handleSequenceUndo serves POST /sequence/undo: it puts back the sequence
// as it was before its last change and returns the grid, with the change's
// label in X-Undo-Label. 409 with the reason when there is nothing to undo
// or the file changed outside the editor.
func (s *Server) handleSequenceUndo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	seqPath := s.resolvePath(r.FormValue("path"))
	if seqPath == "" {
		http.Error(w, "path required", http.StatusBadRequest)
		return
	}
	label, err := s.seqUndo.undo(seqPath)
	if errors.Is(err, errNothingToUndo) {
		http.Error(w, "Nothing to undo", http.StatusConflict)
		return
	}
	if errors.Is(err, errChangedOutside) {
		http.Error(w, "Undo list cleared: the file changed outside the editor", http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sequence, err := seq.Open(seqPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("X-Undo-Label", label)
	s.renderTemplate(w, "sequence_grid.html", s.buildSequenceView(r, sequence, seqPath))
}

// countTargets is the number of notes in a multi-note edit's events list
// (1 for single-note edits).
func countTargets(r *http.Request) int {
	var list []json.RawMessage
	if json.Unmarshal([]byte(r.FormValue("events")), &list) != nil || len(list) == 0 {
		return 1
	}
	return len(list)
}
