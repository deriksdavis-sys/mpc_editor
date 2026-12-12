package mcpserver

import (
	"bytes"
	"context"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect runs the MCP server with all tools over in-memory transports and
// returns a connected client session.
func connect(t *testing.T, tools *Tools) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "mpc_editor", Version: Version}, nil)
	Register(srv, tools)
	RegisterLive(srv, tools)
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

func TestMCPToolsOverProtocol(t *testing.T) {
	f := &fakeEditor{hits: []map[string]any{hit("A3", "snare.wav", "Kit01.pgm", 38, 100)}}
	tools := f.start(t)
	for _, name := range []string{"seq/BasicDrumsSeq.SEQ", "test.pgm"} {
		src := workspaceWith(t, name)
		copyFile(t, filepath.Join(src.Workspace, filepath.Base(name)), filepath.Join(tools.Workspace, filepath.Base(name)))
	}
	cs := connect(t, tools)

	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		if !strings.Contains(tool.Description, "not change") {
			t.Errorf("%s description does not say it does not change files: %q", tool.Name, tool.Description)
		}
	}
	sort.Strings(names)
	want := "get_from_mpc list_buttons list_sequences list_sounds name_sound play_sequence press_buttons read_program read_sequence send_to_mpc show_grid stop_playback what_was_played"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("tools = %s\nwant    %s", got, want)
	}

	cases := []struct {
		tool    string
		args    map[string]any
		want    string
		isError bool
	}{
		{"list_sequences", nil, "BasicDrumsSeq.SEQ", false},
		{"read_sequence", map[string]any{"path": "BasicDrumsSeq.SEQ", "track": 1}, "001.01.00", false},
		{"show_grid", map[string]any{"path": "BasicDrumsSeq.SEQ", "division": "1/8"}, "steps of 1/8", false},
		{"read_program", map[string]any{"path": "test.pgm"}, "A1 ", false},
		{"read_program", map[string]any{"path": "../x.pgm"}, msgOutside, true},
		{"what_was_played", map[string]any{"n": 3}, "Pad A3", false},
		{"name_sound", map[string]any{"name": "snare"}, `Saved: "snare"`, false},
		{"list_sounds", nil, "snare.wav", false},
		{"play_sequence", map[string]any{"path": "BasicDrumsSeq.SEQ"}, "Playing BasicDrumsSeq.SEQ", false},
		{"stop_playback", nil, "Stopped", false},
	}
	for _, c := range cases {
		out, isErr := call(t, cs, c.tool, c.args)
		if isErr != c.isError || !strings.Contains(out, c.want) {
			t.Errorf("%s(%v) = %q (error %v), want %q (error %v)", c.tool, c.args, out, isErr, c.want, c.isError)
		}
	}
}

func TestMainBadFlag(t *testing.T) {
	var stderr bytes.Buffer
	if code := Main([]string{"--nope"}, &stderr); code != 2 {
		t.Errorf("bad flag exit = %d, want 2", code)
	}
}

// The server starts even without a usable workspace; each tool call reads
// the workspace again and answers with the reason when it is not usable, so
// Claude can tell the user, and a later Settings change works at once.
func TestToolsFollowWorkspaceSetting(t *testing.T) {
	saved := ""
	good := workspaceWith(t, "seq/BasicDrumsSeq.SEQ").Workspace
	tools := &Tools{Refresh: WorkspaceSource("", func() string { return saved })}
	cs := connect(t, tools)

	out, isErr := call(t, cs, "list_sequences", nil)
	if !isErr || out != msgSetWorkspace {
		t.Errorf("no workspace: %q (error %v), want %q", out, isErr, msgSetWorkspace)
	}
	saved = good
	out, isErr = call(t, cs, "list_sequences", nil)
	if isErr || !strings.Contains(out, "BasicDrumsSeq.SEQ") {
		t.Errorf("after setting the workspace: %q (error %v)", out, isErr)
	}
}

func TestWorkspaceSourceFlagWins(t *testing.T) {
	dir := t.TempDir()
	src := WorkspaceSource(dir, func() string { return "" })
	if got, err := src(); err != nil || got != dir {
		t.Errorf("flag workspace = %q, %v", got, err)
	}
}

// Claude cannot see the MPC's screen, so the confirm rule must cover every
// press that can lose work, including a final F key or ENTER.
func TestPressButtonsDescriptionSafety(t *testing.T) {
	for _, want := range []string{"loads", "saves", "deletes", "records", "REC", "OVER DUB", "F key or ENTER", "wait for their yes", "from_main false", "Hands off the MPC"} {
		if !strings.Contains(pressButtonsDescription, want) {
			t.Errorf("description lacks %q", want)
		}
	}
}
