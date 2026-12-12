package server

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// rememberSequence stores path as the sequence used last, for the
// Sequencer button on the top bar.
func (s *Server) rememberSequence(ctx context.Context, path string) {
	if err := db.SetSetting(ctx, s.sqlDB, db.KeySequencerLast, path); err != nil {
		log.Printf("remember sequence: %v", err)
	}
}

// SequencerChoice is one sequence on the chooser page.
type SequencerChoice struct {
	Name string
	URL  string
}

// SequencerChooseData feeds sequencer_choose.html.
type SequencerChooseData struct {
	Sequences []SequencerChoice
	LowVision bool
	UIScale   string
}

// handleSequencer is the Sequencer button: it opens the sequence used last,
// or, when there is none or it is gone, lists the workspace's sequences
// with a New sequence box.
func (s *Server) handleSequencer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx := r.Context()
	if last, ok, _ := db.GetSetting(ctx, s.sqlDB, db.KeySequencerLast); ok && last != "" {
		if info, err := os.Stat(last); err == nil && !info.IsDir() {
			http.Redirect(w, r, "/sequence?path="+url.QueryEscape(last), http.StatusSeeOther)
			return
		}
	}
	files, err := s.queries.ListFilesByType(ctx, "seq")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime > files[j].ModTime })
	data := SequencerChooseData{}
	data.LowVision, data.UIScale = s.pageLowVision(ctx)
	for _, f := range files {
		abs := f.Path // the catalogue keeps paths relative to the workspace
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(s.session.WorkspacePath, abs)
		}
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		data.Sequences = append(data.Sequences, SequencerChoice{
			Name: filepath.Base(abs),
			URL:  "/sequence?path=" + url.QueryEscape(abs),
		})
	}
	s.renderTemplate(w, "sequencer_choose.html", data)
}
