package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/cardsync"
	"github.com/maxgarvey/mpc_editor/internal/pgm"
	"github.com/maxgarvey/mpc_editor/internal/seq"
)

// makeProgram writes rel (a .pgm under the workspace) whose pads 1..n play
// the given sample names, and returns its path.
func makeProgram(t *testing.T, ws, rel string, samples ...string) string {
	t.Helper()
	p := pgm.NewProgram()
	for i, name := range samples {
		if err := p.Pad(i).Layer(0).SetSampleName(name); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func makeFile(t *testing.T, ws, rel string) string {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(rel), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func makeSequence(t *testing.T, ws, rel, pgmName string) string {
	t.Helper()
	path := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, seq.Create(120, 2, "Drums", pgmName, true, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// cardRels lists the items' card paths.
func cardRels(items []cardsync.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.CardRel)
	}
	return out
}

func hasRel(items []cardsync.Item, rel string) bool {
	for _, it := range items {
		if it.CardRel == rel {
			return true
		}
	}
	return false
}

func TestSendSetOpenProgram(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	s.session.FilePath = makeProgram(t, ws, "Kit/Kit.pgm", "kick", "snare")
	makeFile(t, ws, "Kit/kick.wav")
	makeFile(t, ws, "Kit/snare.wav")

	set, err := s.sendSet("", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Kit/Kit.pgm", "Kit/kick.wav", "Kit/snare.wav"}
	if got := cardRels(set.Items); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("items = %v, want %v", got, want)
	}
	if set.Label != "Kit.pgm + 2 samples" {
		t.Errorf("Label = %q", set.Label)
	}
}

func TestSendSetSampleFromLibraryGoesBesideProgram(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	s.session.FilePath = makeProgram(t, ws, "Kit/Kit.pgm", "hat")
	lib := makeFile(t, ws, "sample_library/hat.wav")

	set, err := s.sendSet("", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range set.Items {
		if it.CardRel == "Kit/hat.wav" && it.PCPath == lib {
			return
		}
	}
	t.Errorf("items = %+v, want sample_library/hat.wav sent as Kit/hat.wav", set.Items)
}

func TestSendSetMissingSampleWarns(t *testing.T) {
	s := testServer(t)
	s.session.FilePath = makeProgram(t, s.session.WorkspacePath, "Kit/Kit.pgm", "gone")

	set, err := s.sendSet("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Warnings) != 1 || !strings.Contains(set.Warnings[0], "gone") {
		t.Errorf("Warnings = %v", set.Warnings)
	}
}

func TestSendSetNoProgramOpen(t *testing.T) {
	s := testServer(t)
	s.session.FilePath = ""
	if _, err := s.sendSet("", nil); err == nil || err.Error() != "No program is open." {
		t.Errorf("err = %v, want 'No program is open.'", err)
	}
}

func TestSendSetSequenceWithPrograms(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	seqPath := makeSequence(t, ws, "Song/Beat.SEQ", "TEST")
	makeProgram(t, ws, "Song/TEST.pgm", "kick")
	makeFile(t, ws, "Song/kick.wav")

	set, err := s.sendSet(seqPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"Song/Beat.SEQ", "Song/TEST.pgm", "Song/kick.wav"} {
		if !hasRel(set.Items, rel) {
			t.Errorf("items %v missing %s", cardRels(set.Items), rel)
		}
	}
	if set.Label != "Beat.SEQ + 1 program + 1 sample" {
		t.Errorf("Label = %q", set.Label)
	}
}

func TestSendSetMissingProgramWarns(t *testing.T) {
	s := testServer(t)
	seqPath := makeSequence(t, s.session.WorkspacePath, "Beat.SEQ", "TAMA2")

	set, err := s.sendSet(seqPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "TAMA2 is not on the PC; the sequence is sent without it."
	if len(set.Warnings) != 1 || set.Warnings[0] != want {
		t.Errorf("Warnings = %q, want %q", set.Warnings, want)
	}
	if len(set.Items) != 1 {
		t.Errorf("items = %v, want only the sequence", cardRels(set.Items))
	}
}

func TestSendSetLongNameMatchesFirst15(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	seqPath := makeSequence(t, ws, "SEQUENCES/Beat.SEQ", "BoomBap-Kit-Rem")
	makeProgram(t, ws, "BoomBapJD/BoomBap-Kit-Remberin JD 91.pgm")

	set, err := s.sendSet(seqPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRel(set.Items, "BoomBapJD/BoomBap-Kit-Remberin JD 91.pgm") {
		t.Errorf("items = %v, want the long-named program", cardRels(set.Items))
	}
}

func TestSendSetPrefersSequenceFolder(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	seqPath := makeSequence(t, ws, "Song/Beat.SEQ", "KIT")
	makeProgram(t, ws, "Song/KIT.pgm")
	makeProgram(t, ws, "Other/KIT.pgm")

	set, err := s.sendSet(seqPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRel(set.Items, "Song/KIT.pgm") || hasRel(set.Items, "Other/KIT.pgm") || len(set.Choices) != 0 {
		t.Errorf("items = %v, choices = %v", cardRels(set.Items), set.Choices)
	}
}

func TestSendSetAmbiguousNeedsChoice(t *testing.T) {
	s := testServer(t)
	ws := s.session.WorkspacePath
	seqPath := makeSequence(t, ws, "SEQUENCES/Beat.SEQ", "KIT")
	a := makeProgram(t, ws, "A/KIT.pgm")
	makeProgram(t, ws, "B/kit.pgm")

	set, err := s.sendSet(seqPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Choices["KIT"]) != 2 || hasRel(set.Items, "A/KIT.pgm") || hasRel(set.Items, "B/kit.pgm") {
		t.Fatalf("choices = %v, items = %v", set.Choices, cardRels(set.Items))
	}

	set, err = s.sendSet(seqPath, map[string]string{"KIT": a})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Choices) != 0 || !hasRel(set.Items, "A/KIT.pgm") || hasRel(set.Items, "B/kit.pgm") {
		t.Errorf("after pick: choices = %v, items = %v", set.Choices, cardRels(set.Items))
	}
}

func TestSendSetProgramOutsideWorkspace(t *testing.T) {
	s := testServer(t)
	s.session.FilePath = makeProgram(t, t.TempDir(), "Elsewhere.pgm")
	if _, err := s.sendSet("", nil); err == nil {
		t.Error("a program outside the workspace cannot be placed on the card")
	}
}
