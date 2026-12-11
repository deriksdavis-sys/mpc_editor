package seqtext

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

func openSeq(t *testing.T, name string) *seq.Sequence {
	t.Helper()
	s, err := seq.Open(filepath.Join("..", "..", "testdata", "seq", name))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func noteCount(s *seq.Sequence) int {
	n := 0
	for _, ev := range s.Events {
		if ev.IsNote() {
			n++
		}
	}
	return n
}

func TestFormatPos(t *testing.T) {
	s := openSeq(t, "general_quarter_notes.SEQ")
	if got := FormatPos(s, 0); got != "001.01.00" {
		t.Errorf("FormatPos(0) = %q, want 001.01.00", got)
	}
	if got := FormatPos(s, 408); got != "002.01.24" {
		t.Errorf("FormatPos(408) = %q, want 002.01.24", got)
	}
}

func TestDivisionTicks(t *testing.T) {
	want := map[string]int{"1/8": 48, "1/16": 24, "1/32": 12, "1/8T": 32, "1/16T": 16, "1/32T": 8}
	for div, ticks := range want {
		got, err := DivisionTicks(div)
		if err != nil || got != ticks {
			t.Errorf("DivisionTicks(%q) = %d, %v; want %d", div, got, err, ticks)
		}
	}
	_, err := DivisionTicks("1/12")
	if err == nil {
		t.Fatal(`DivisionTicks("1/12") gave no error`)
	}
	if !strings.Contains(err.Error(), "1/16T") {
		t.Errorf("error %q does not list the valid values", err)
	}
}

func TestNoteLabelNoProgram(t *testing.T) {
	pad, sample := NoteLabel(nil, 38)
	if pad != "no pad" || sample != "" {
		t.Errorf("NoteLabel(nil, 38) = %q, %q; want \"no pad\", \"\"", pad, sample)
	}
}

func TestSummaryMentionsTempoAndTracks(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "seq", "Sequence01.SEQ")
	s := openSeq(t, "Sequence01.SEQ")
	got := Summary(path, s)
	bpm := strconv.FormatFloat(s.BPM, 'f', -1, 64)
	if !strings.Contains(got, bpm+" BPM") {
		t.Errorf("summary has no %q:\n%s", bpm+" BPM", got)
	}
	if !strings.Contains(got, "Track 1") {
		t.Errorf("summary has no \"Track 1\":\n%s", got)
	}
	if !strings.Contains(got, "Sequence01.SEQ") {
		t.Errorf("summary has no file name:\n%s", got)
	}
}

func TestEventsTextCount(t *testing.T) {
	s := openSeq(t, "general_quarter_notes.SEQ")
	got := EventsText(s, nil, -1, 1, 0)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != noteCount(s) {
		t.Errorf("got %d lines, want %d (one per note):\n%s", len(lines), noteCount(s), got)
	}
	if !strings.HasPrefix(lines[0], "001.01.00  T") || !strings.Contains(lines[0], "no pad") {
		t.Errorf("first line = %q", lines[0])
	}
}

func TestGridTextQuarterNotes(t *testing.T) {
	s := openSeq(t, "general_quarter_notes.SEQ")
	got := GridText(s, nil, -1, 1, 1, 24)
	var row string
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "X") || strings.Contains(line, "x") {
			row = line
			break
		}
	}
	if row == "" {
		t.Fatalf("no row with notes:\n%s", got)
	}
	bar := row[strings.Index(row, "|")+1:]
	if len(bar) < 16 {
		t.Fatalf("bar 1 has %d steps, want 16: %q", len(bar), row)
	}
	for step := 0; step < 16; step++ {
		want := byte('.')
		if step%4 == 0 {
			want = 'X'
		}
		if bar[step] != want {
			t.Errorf("step %d = %q, want %q (row %q)", step, bar[step], want, row)
		}
	}
}

func openProgram(t *testing.T) *pgm.Program {
	t.Helper()
	p, err := pgm.OpenProgram(filepath.Join("..", "..", "testdata", "test.pgm"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNoteLabelWithProgram(t *testing.T) {
	p := openProgram(t)
	idx := p.PadForNote(36)
	if idx < 0 {
		t.Skip("test.pgm does not map note 36")
	}
	pad, _ := NoteLabel(p, 36)
	if pad != seq.PadLabel(idx) {
		t.Errorf("NoteLabel(p, 36) pad = %q, want %q", pad, seq.PadLabel(idx))
	}
}

// Bar ranges are 1-based and inclusive; rows are in pad order.
func TestEventsAndGridBarRange(t *testing.T) {
	s := openSeq(t, "BasicDrumsSeq.SEQ")
	p := openProgram(t)

	events := strings.Split(strings.TrimRight(EventsText(s, p, -1, 2, 2), "\n"), "\n")
	if len(events) == 0 || events[0] == "" {
		t.Fatal("no events in bar 2")
	}
	for _, line := range events {
		if !strings.HasPrefix(line, "002.") {
			t.Errorf("line outside bar 2: %q", line)
		}
	}
	if all := EventsText(s, p, -1, 1, 0); strings.Count(all, "\n") != noteCount(s) {
		t.Errorf("toBar 0 should list every note")
	}

	grid := strings.Split(strings.TrimRight(GridText(s, p, -1, 1, 2, 24), "\n"), "\n")
	if !strings.Contains(grid[0], "|1") || !strings.Contains(grid[0], "|2") {
		t.Errorf("header %q lacks bar numbers", grid[0])
	}
	prev := -1
	for _, row := range grid[1:] {
		o := padOrder(strings.Fields(row)[0])
		if o < prev {
			t.Errorf("rows not in pad order: %q", row)
		}
		prev = o
	}
}
