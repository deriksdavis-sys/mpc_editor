package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxgarvey/mpc_editor/internal/seq"
)

func testdata(parts ...string) string {
	return filepath.Join(append([]string{"..", "..", "testdata"}, parts...)...)
}

// workspaceWith copies testdata files into a new temp workspace.
func workspaceWith(t *testing.T, files ...string) *Tools {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		data, err := os.ReadFile(testdata(filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return &Tools{Workspace: dir}
}

func TestWorkspaceMissing(t *testing.T) {
	_, err := ResolveWorkspace("", "")
	if err == nil || err.Error() != "Set the workspace in the editor's Settings first." {
		t.Errorf("empty workspace error = %v", err)
	}
	missing := filepath.Join(t.TempDir(), "nope")
	_, err = ResolveWorkspace("", missing)
	if err == nil || !strings.Contains(err.Error(), "Set the workspace in the editor's Settings first.") ||
		!strings.Contains(err.Error(), missing) {
		t.Errorf("missing folder error = %v, want the message and the path", err)
	}
	dir := t.TempDir()
	if got, err := ResolveWorkspace(dir, missing); err != nil || got != dir {
		t.Errorf("flag should win over the saved preference: %q, %v", got, err)
	}
}

func TestResolveRefusesOutside(t *testing.T) {
	tools := workspaceWith(t)
	for _, p := range []string{`..\x.SEQ`, "../x.SEQ", filepath.Join(t.TempDir(), "Other.SEQ")} {
		if _, err := tools.Resolve(p); err == nil || err.Error() != "That path is outside the workspace." {
			t.Errorf("Resolve(%q) error = %v, want refusal", p, err)
		}
	}
	if got, err := tools.Resolve("Sub/A.SEQ"); err != nil || !strings.HasPrefix(got, tools.Workspace) {
		t.Errorf("Resolve(Sub/A.SEQ) = %q, %v", got, err)
	}
}

func TestListSequences(t *testing.T) {
	tools := workspaceWith(t, "seq/Sequence01.SEQ", "seq/BasicDrumsSeq.SEQ")
	out, err := tools.ListSequences()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Sequence01.SEQ", "BasicDrumsSeq.SEQ", "120 BPM", "2 bars"} {
		if !strings.Contains(out, want) {
			t.Errorf("list has no %q:\n%s", want, out)
		}
	}
}

func TestReadSequenceProgramMissing(t *testing.T) {
	tools := workspaceWith(t, "seq/BasicDrumsSeq.SEQ")
	out, err := tools.ReadSequence("BasicDrumsSeq.SEQ", 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "not found in the workspace") {
		t.Errorf("output does not say the program is missing:\n%s", out)
	}
	if !strings.Contains(out, "001.01.00") {
		t.Errorf("output has no note lines:\n%s", out)
	}
}

func TestShowGridDefaultBars(t *testing.T) {
	tools := workspaceWith(t, "seq/general_quarter_notes.SEQ")
	p := filepath.Join(tools.Workspace, "general_quarter_notes.SEQ")
	s, err := seq.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := seq.PatchFile(p, s.BPM, 16); err != nil {
		t.Fatal(err)
	}
	out, err := tools.ShowGrid("general_quarter_notes.SEQ", 0, 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	var header string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "|1") {
			header = line
			break
		}
	}
	if !strings.Contains(header, "|8") || strings.Contains(header, "|9") {
		t.Errorf("default grid should show bars 1–8 only; header %q", header)
	}
}

func TestReadSequenceTruncated(t *testing.T) {
	tools := workspaceWith(t, "seq/Sequence01.SEQ")
	if err := os.Truncate(filepath.Join(tools.Workspace, "Sequence01.SEQ"), 100); err != nil {
		t.Fatal(err)
	}
	_, err := tools.ReadSequence("Sequence01.SEQ", 0, 0, 0)
	if err == nil || !strings.Contains(err.Error(), "Sequence01.SEQ") {
		t.Errorf("truncated file error = %v, want a message naming the file", err)
	}
}

func TestReadProgramPads(t *testing.T) {
	tools := workspaceWith(t, "test.pgm")
	out, err := tools.ReadProgram("test.pgm")
	if err != nil {
		t.Fatal(err)
	}
	var pads []string
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && len(f[0]) >= 2 && f[0][0] >= 'A' && f[0][0] <= 'D' && strings.Contains(line, "note ") {
			pads = append(pads, line)
		}
	}
	if len(pads) != 64 {
		t.Fatalf("got %d pad lines, want 64:\n%s", len(pads), out)
	}
	if !strings.HasPrefix(pads[0], "A1 ") || !strings.HasPrefix(pads[63], "D16 ") {
		t.Errorf("first/last pad lines = %q / %q", pads[0], pads[63])
	}
	for _, l := range pads {
		if !strings.Contains(l, "(empty)") && len(strings.Fields(l)) < 4 {
			t.Errorf("pad line has neither a sample nor (empty): %q", l)
		}
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
