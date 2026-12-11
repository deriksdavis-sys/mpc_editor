// Package seqtext turns MPC sequences into plain text that a person or Claude
// can read: a summary, one line per note, and a text step grid. Positions use
// the MPC's own "BBB.bb.TT" form (bar.beat.tick), so they match the MPC screen.
package seqtext

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// beatTicks is one quarter-note beat; MPC positions count beats of this size.
const beatTicks = seq.PPQN

// labelWidth is the width of the row label column in GridText.
const labelWidth = 12

// validMap reports whether the sequence's clock map can be used.
func validMap(s *seq.Sequence) bool {
	return s.Bars > 0 && len(s.BarStarts) == s.Bars+1
}

// barStart returns the start tick of the 1-based bar. Bars past the end of
// the clock map continue at the last bar's length (4/4 without a map).
func barStart(s *seq.Sequence, bar int) int {
	if bar < 1 {
		bar = 1
	}
	if validMap(s) {
		if bar <= s.Bars+1 {
			return int(s.BarStarts[bar-1])
		}
		return int(s.BarStarts[s.Bars]) + (bar-s.Bars-1)*s.BarLength(s.Bars)
	}
	return (bar - 1) * seq.TicksPerBar
}

// barOf returns the 1-based bar that contains tick.
func barOf(s *seq.Sequence, tick int) int {
	if validMap(s) {
		end := int(s.BarStarts[s.Bars])
		if tick < end {
			// Last bar start <= tick.
			i := sort.Search(s.Bars, func(i int) bool { return int(s.BarStarts[i+1]) > tick })
			return i + 1
		}
		return s.Bars + 1 + (tick-end)/s.BarLength(s.Bars)
	}
	return tick/seq.TicksPerBar + 1
}

// FormatPos returns the MPC position of tick: "BBB.bb.TT" with a 1-based bar,
// a 1-based quarter-note beat from the bar start, and the tick within the beat.
// Tick 0 is "001.01.00"; tick 408 in 4/4 is "002.01.24".
func FormatPos(s *seq.Sequence, tick uint32) string {
	t := int(tick)
	bar := barOf(s, t)
	off := t - barStart(s, bar)
	return fmt.Sprintf("%03d.%02d.%02d", bar, off/beatTicks+1, off%beatTicks)
}

// divisions are the step sizes DivisionTicks accepts, in display order.
var divisions = []struct {
	name  string
	ticks int
}{
	{"1/8", 48}, {"1/16", 24}, {"1/32", 12}, {"1/8T", 32}, {"1/16T", 16}, {"1/32T", 8},
}

// DivisionTicks converts a step size such as "1/16" or "1/16T" to ticks.
func DivisionTicks(div string) (int, error) {
	names := make([]string, len(divisions))
	for i, d := range divisions {
		if strings.EqualFold(strings.TrimSpace(div), d.name) {
			return d.ticks, nil
		}
		names[i] = d.name
	}
	return 0, fmt.Errorf("unknown division %q: use one of %s", div, strings.Join(names, ", "))
}

// NoteLabel returns the pad ("A1"–"D16") the program assigns to note and that
// pad's first non-empty layer sample. It returns "no pad", "" when prog is nil
// or the program does not map the note.
func NoteLabel(prog *pgm.Program, note byte) (pad, sample string) {
	if prog == nil {
		return "no pad", ""
	}
	idx := prog.PadForNote(int(note))
	if idx < 0 || idx >= prog.PadCount() {
		return "no pad", ""
	}
	p := prog.Pad(idx)
	for i := range p.LayerCount() {
		if name := strings.TrimSpace(p.Layer(i).GetSampleName()); name != "" {
			sample = name
			break
		}
	}
	return seq.PadLabel(idx), sample
}

// trackLabel is "Track 1 – Drums", or "Track 1" for a track with no name.
func trackLabel(t seq.Track, index int) string {
	label := "Track " + strconv.Itoa(index+1)
	if name := strings.TrimSpace(t.Name); name != "" {
		label += " – " + name
	}
	return label
}

// Summary describes the sequence: file name, tempo, bars, loop, version, and
// one line per track that has notes.
func Summary(path string, s *seq.Sequence) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Sequence: %s\n", filepath.Base(path))
	fmt.Fprintf(&b, "Tempo: %s BPM\n", strconv.FormatFloat(s.BPM, 'f', -1, 64))
	fmt.Fprintf(&b, "Bars: %d\n", s.Bars)
	loop := "off"
	if s.Loop {
		loop = "on"
	}
	fmt.Fprintf(&b, "Loop: %s\n", loop)
	fmt.Fprintf(&b, "Version: %s\n", strings.TrimSpace(s.Version))

	counts := make(map[int]int)
	for _, ev := range s.Events {
		if ev.IsNote() {
			counts[ev.Track]++
		}
	}
	tracks := seq.TracksWithNotes(s)
	if len(tracks) == 0 {
		b.WriteString("Tracks with notes: none\n")
		return b.String()
	}
	b.WriteString("Tracks with notes:\n")
	for _, t := range tracks {
		program := strings.TrimSpace(t.PGMName)
		if program == "" {
			program = "no program"
		}
		channel := "MIDI off"
		if t.MIDIChannel > 0 {
			channel = "MIDI channel " + strconv.Itoa(t.MIDIChannel)
		}
		notes := "notes"
		if counts[t.Index] == 1 {
			notes = "note"
		}
		fmt.Fprintf(&b, "  %s: program %s, %s, %d %s\n",
			trackLabel(t, t.Index), program, channel, counts[t.Index], notes)
	}
	return b.String()
}

// notesInRange returns the note events of track (track < 0 = all) in bars
// fromBar..toBar (1-based, inclusive; toBar <= 0 = to the end), sorted by tick.
func notesInRange(s *seq.Sequence, track, fromBar, toBar int) (notes []seq.Event, from, to int) {
	if fromBar < 1 {
		fromBar = 1
	}
	from = barStart(s, fromBar)
	to = -1 // no end
	if toBar > 0 {
		if toBar < fromBar {
			toBar = fromBar
		}
		to = barStart(s, toBar+1)
	}
	for _, ev := range seq.FilterTrack(s, track).Events {
		t := int(ev.Tick)
		if !ev.IsNote() || t < from || (to >= 0 && t >= to) {
			continue
		}
		notes = append(notes, ev)
	}
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].Tick < notes[j].Tick })
	return notes, from, to
}

// EventsText lists one line per note in bars fromBar..toBar (1-based,
// inclusive; toBar <= 0 = to the end) of track (track < 0 = all), e.g.
//
//	002.01.24  T1  A3 snare.wav  note 38 (D2)  vel 100  len 24
func EventsText(s *seq.Sequence, prog *pgm.Program, track int, fromBar, toBar int) string {
	notes, _, _ := notesInRange(s, track, fromBar, toBar)
	var b strings.Builder
	for _, ev := range notes {
		pad, sample := NoteLabel(prog, ev.Note)
		who := pad
		if sample != "" {
			who += " " + sample
		}
		fmt.Fprintf(&b, "%s  T%d  %s  note %d (%s)  vel %d  len %d",
			FormatPos(s, ev.Tick), ev.Track+1, who, ev.Note, seq.NoteName(ev.Note), ev.Velocity, ev.Duration)
		if v := seq.VariationLabel(ev.VariationType, ev.VariationValue); v != "" {
			b.WriteString("  " + v)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// gridRow is one row of GridText: a pad (when the program maps the note) or a note.
type gridRow struct {
	label string
	order int          // pads first in pad order, then unmapped notes by number
	vel   map[int]byte // global step → highest velocity in that step
}

// GridText draws bars fromBar..toBar (1-based, inclusive; toBar <= 0 = to the
// end) as a text step grid with steps of divTicks. One row per pad (or note,
// when the program does not map it) that has notes; "." empty, "x" velocity
// 1–63, "X" 64–127; "|" before each bar; a header row with bar numbers.
func GridText(s *seq.Sequence, prog *pgm.Program, track int, fromBar, toBar int, divTicks int) string {
	if divTicks <= 0 {
		divTicks = seq.TicksPerStep
	}
	if fromBar < 1 {
		fromBar = 1
	}
	if toBar <= 0 {
		toBar = max(s.Bars, 1)
	}
	if toBar < fromBar {
		toBar = fromBar
	}
	notes, _, _ := notesInRange(s, track, fromBar, toBar)

	// Steps of each bar, and the first global step of each bar.
	nBars := toBar - fromBar + 1
	steps := make([]int, nBars)
	first := make([]int, nBars+1)
	for i := range nBars {
		bar := fromBar + i
		length := barStart(s, bar+1) - barStart(s, bar)
		steps[i] = max(1, (length+divTicks/2)/divTicks)
		first[i+1] = first[i] + steps[i]
	}

	rows := map[string]*gridRow{}
	for _, ev := range notes {
		pad, sample := NoteLabel(prog, ev.Note)
		key, label, order := pad, pad, 0
		if pad == "no pad" {
			key = "n" + strconv.Itoa(int(ev.Note))
			label = fmt.Sprintf("note %d", ev.Note)
			order = 1000 + int(ev.Note)
		} else {
			if sample != "" {
				label += " " + sample
			}
			order = padOrder(pad)
		}
		r := rows[key]
		if r == nil {
			r = &gridRow{label: label, order: order, vel: map[int]byte{}}
			rows[key] = r
		}
		bar := barOf(s, int(ev.Tick))
		i := bar - fromBar
		step := (int(ev.Tick) - barStart(s, bar)) / divTicks
		if i < 0 || i >= nBars || step >= steps[i] {
			continue
		}
		g := first[i] + step
		if ev.Velocity > r.vel[g] {
			r.vel[g] = ev.Velocity
		}
	}

	var b strings.Builder
	// Header: bar numbers above each "|".
	b.WriteString(strings.Repeat(" ", labelWidth))
	for i := range nBars {
		num := strconv.Itoa(fromBar + i)
		cell := "|" + num
		if len(cell) < steps[i]+1 {
			cell += strings.Repeat(" ", steps[i]+1-len(cell))
		}
		b.WriteString(cell[:steps[i]+1])
	}
	b.WriteByte('\n')

	ordered := make([]*gridRow, 0, len(rows))
	for _, r := range rows {
		ordered = append(ordered, r)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].order < ordered[j].order })
	for _, r := range ordered {
		label := r.label
		if len(label) > labelWidth {
			label = label[:labelWidth]
		}
		b.WriteString(label + strings.Repeat(" ", labelWidth-len(label)))
		for i := range nBars {
			b.WriteByte('|')
			for st := range steps[i] {
				switch v := r.vel[first[i]+st]; {
				case v == 0:
					b.WriteByte('.')
				case v < 64:
					b.WriteByte('x')
				default:
					b.WriteByte('X')
				}
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// padOrder sorts pad labels "A1".."D16" in pad order.
func padOrder(label string) int {
	if len(label) < 2 {
		return 999
	}
	n, err := strconv.Atoi(label[1:])
	if err != nil {
		return 999
	}
	return int(label[0]-'A')*16 + n - 1
}
