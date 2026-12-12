// Package mcpserver is the editor's MCP mode ("mpc_editor mcp"): tools that
// let Claude read MPC sequences and programs as text, and (Task 11) see and
// play what is happening on the MPC through the running editor.
package mcpserver

import (
	"database/sql"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
	"github.com/maxgarvey/mpc_editor/internal/seqtext"
)

// defaultBars is how many bars read_sequence and show_grid show when no range is given.
const defaultBars = 8

// maxListed caps list_sequences on very large workspaces.
const maxListed = 500

// Tools holds what the MCP tools need. The reading tools never change files.
type Tools struct {
	Workspace string       // absolute workspace folder
	EditorURL string       // running editor, for the live tools (Task 11)
	HTTP      *http.Client // client for EditorURL
	DB        *sql.DB      // editor database (sound names)

	// Refresh, when set, finds the workspace again before each tool call
	// (see WorkspaceSource), so a Settings change works without a restart.
	Refresh func() (string, error)

	mu sync.Mutex // one tool call at a time

	loadedProgram string // program the user said is loaded on the MPC (what_was_played)

	cardPoll time.Duration // how often get_from_mpc/send_to_mpc poll the job; 0 = 500 ms
}

// rel returns p relative to the workspace, with forward slashes, for output.
func (t *Tools) rel(p string) string {
	if r, err := filepath.Rel(t.Workspace, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

// findFiles lists workspace files whose extension matches ext (without case), sorted.
func (t *Tools) findFiles(ext string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(t.Workspace, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable folders
		}
		if d.IsDir() {
			if p != t.Workspace && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ext) {
			out = append(out, p)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// ListSequences lists the workspace's .SEQ files with tempo, bars and tracks.
func (t *Tools) ListSequences() (string, error) {
	files, err := t.findFiles(".seq")
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "No sequences (.SEQ files) in the workspace " + t.Workspace + ".\n", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s in %s:\n", plural(len(files), "sequence", "sequences"), t.Workspace)
	for i, p := range files {
		if i == maxListed {
			fmt.Fprintf(&b, "… and %d more.\n", len(files)-maxListed)
			break
		}
		s, err := seq.Open(p)
		if err != nil {
			fmt.Fprintf(&b, "%s — cannot read: %v\n", t.rel(p), err)
			continue
		}
		fmt.Fprintf(&b, "%s — %s BPM, %s, %s with notes\n", t.rel(p),
			strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", s.BPM), "0"), "."),
			plural(s.Bars, "bar", "bars"), plural(len(seq.TracksWithNotes(s)), "track", "tracks"))
	}
	return b.String(), nil
}

// openSequence resolves and parses a sequence; errors name the file.
func (t *Tools) openSequence(path string) (*seq.Sequence, string, error) {
	p, err := t.Resolve(path)
	if err != nil {
		return nil, "", err
	}
	s, err := seq.Open(p)
	if err != nil {
		return nil, "", fmt.Errorf("Cannot read %s: %v", t.rel(p), err)
	}
	return s, p, nil
}

// trackIndex converts the tools' 1-based track (0 = all) to seq's index (-1 = all).
func trackIndex(track int) (int, error) {
	if track < 0 || track > 64 {
		return 0, fmt.Errorf("Track must be 1–64, or 0 for all tracks; got %d.", track)
	}
	return track - 1, nil
}

// barRange applies the defaults: from bar 1, at most defaultBars bars, never past the end.
func barRange(s *seq.Sequence, fromBar, toBar int) (int, int) {
	last := max(s.Bars, 1)
	if fromBar < 1 {
		fromBar = 1
	}
	fromBar = min(fromBar, last)
	if toBar < 1 {
		toBar = fromBar + defaultBars - 1
	}
	return fromBar, min(max(toBar, fromBar), last)
}

// programFor finds the program that a track (or, for all tracks, the first
// track with notes) uses, by file name in the workspace. note explains which
// program gives the pad names, or that it is missing.
func (t *Tools) programFor(s *seq.Sequence, track int) (prog *pgm.Program, note string) {
	var name string
	var from int
	if track >= 0 {
		name, from = strings.TrimSpace(s.Tracks[track].PGMName), track
	} else {
		for _, tr := range seq.TracksWithNotes(s) {
			if n := strings.TrimSpace(tr.PGMName); n != "" {
				name, from = n, tr.Index
				break
			}
		}
	}
	if name == "" {
		return nil, "The sequence names no program — notes are shown without pad names."
	}
	files, _ := t.findFiles(".pgm")
	for _, p := range files {
		base := filepath.Base(p)
		if strings.EqualFold(base, name) || strings.EqualFold(strings.TrimSuffix(base, filepath.Ext(base)), name) {
			pr, err := pgm.OpenProgram(p)
			if err != nil {
				return nil, fmt.Sprintf("Program %s cannot be read (%v) — notes are shown without pad names.", t.rel(p), err)
			}
			return pr, fmt.Sprintf("Pad names from program %s (track %d).", t.rel(p), from+1)
		}
	}
	return nil, fmt.Sprintf("Program %s not found in the workspace — notes are shown without pad names.", name)
}

func trackWords(track int) string {
	if track < 0 {
		return "all tracks"
	}
	return fmt.Sprintf("track %d", track+1)
}

// ReadSequence describes a sequence and lists its notes, one line each, in
// bars fromBar..toBar (default 1–8) of track (1-based; 0 = all tracks).
func (t *Tools) ReadSequence(path string, track, fromBar, toBar int) (string, error) {
	ti, err := trackIndex(track)
	if err != nil {
		return "", err
	}
	s, p, err := t.openSequence(path)
	if err != nil {
		return "", err
	}
	from, to := barRange(s, fromBar, toBar)
	prog, note := t.programFor(s, ti)

	var b strings.Builder
	b.WriteString(seqtext.Summary(p, s))
	b.WriteString(note + "\n")
	fmt.Fprintf(&b, "Notes in bars %d–%d, %s (position bar.beat.tick, track, pad, note, velocity, length):\n",
		from, to, trackWords(ti))
	events := seqtext.EventsText(s, prog, ti, from, to)
	if events == "" {
		events = "No notes in these bars.\n"
	}
	b.WriteString(events)
	if to < s.Bars {
		fmt.Fprintf(&b, "(Bars %d–%d not shown. Ask for from_bar and to_bar to see them.)\n", to+1, s.Bars)
	}
	return b.String(), nil
}

// ShowGrid draws bars fromBar..toBar (default 1–8) as a text step grid with
// steps of division (default "1/16").
func (t *Tools) ShowGrid(path string, track, fromBar, toBar int, division string) (string, error) {
	ti, err := trackIndex(track)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(division) == "" {
		division = "1/16"
	}
	divTicks, err := seqtext.DivisionTicks(division)
	if err != nil {
		return "", err
	}
	s, p, err := t.openSequence(path)
	if err != nil {
		return "", err
	}
	from, to := barRange(s, fromBar, toBar)
	prog, note := t.programFor(s, ti)

	var b strings.Builder
	fmt.Fprintf(&b, "%s, bars %d–%d, %s, steps of %s. X = loud (velocity 64–127), x = soft (1–63), . = no note.\n",
		t.rel(p), from, to, trackWords(ti), division)
	b.WriteString(note + "\n")
	b.WriteString(seqtext.GridText(s, prog, ti, from, to, divTicks))
	return b.String(), nil
}

// ReadProgram lists a program's 64 pads with MIDI note and samples.
func (t *Tools) ReadProgram(path string) (string, error) {
	p, err := t.Resolve(path)
	if err != nil {
		return "", err
	}
	prog, err := pgm.OpenProgram(p)
	if err != nil {
		return "", fmt.Errorf("Cannot read %s: %v", t.rel(p), err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Program %s: %d pads (pad, MIDI note, samples by layer):\n", t.rel(p), prog.PadCount())
	for i := range prog.PadCount() {
		pad := prog.Pad(i)
		note := pad.GetMIDINote()
		var samples []string
		for l := range pad.LayerCount() {
			if name := strings.TrimSpace(pad.Layer(l).GetSampleName()); name != "" {
				samples = append(samples, name)
			}
		}
		list := "(empty)"
		if len(samples) > 0 {
			list = strings.Join(samples, " / ")
		}
		fmt.Fprintf(&b, "%s  note %d (%s)  %s\n", seq.PadLabel(i), note, seq.NoteName(byte(note)), list)
	}
	return b.String(), nil
}
