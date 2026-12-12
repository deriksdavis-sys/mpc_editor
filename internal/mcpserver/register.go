package mcpserver

import (
	"context"
	"flag"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// Version is reported to MCP clients.
const Version = "0.1.0"

const readOnly = " It only reads files; it does not change them."

type listSequencesIn struct{}

type readSequenceIn struct {
	Path    string `json:"path" jsonschema:"the .SEQ file, relative to the workspace (as list_sequences shows it)"`
	Track   int    `json:"track,omitempty" jsonschema:"track number 1-64; 0 or missing = all tracks"`
	FromBar int    `json:"from_bar,omitempty" jsonschema:"first bar, 1-based; missing = 1"`
	ToBar   int    `json:"to_bar,omitempty" jsonschema:"last bar, inclusive; missing = from_bar + 7"`
}

type showGridIn struct {
	Path     string `json:"path" jsonschema:"the .SEQ file, relative to the workspace"`
	Track    int    `json:"track,omitempty" jsonschema:"track number 1-64; 0 or missing = all tracks"`
	FromBar  int    `json:"from_bar,omitempty" jsonschema:"first bar, 1-based; missing = 1"`
	ToBar    int    `json:"to_bar,omitempty" jsonschema:"last bar, inclusive; missing = from_bar + 7"`
	Division string `json:"division,omitempty" jsonschema:"step size: 1/8, 1/16, 1/32, 1/8T, 1/16T or 1/32T; missing = 1/16"`
}

type readProgramIn struct {
	Path string `json:"path" jsonschema:"the .PGM file, relative to the workspace"`
}

type whatWasPlayedIn struct {
	N       int    `json:"n,omitempty" jsonschema:"how many recent pad hits to show; missing = 5"`
	Program string `json:"program,omitempty" jsonschema:"file name of the program loaded on the MPC, such as Kit01.pgm; remembered for this session"`
}

type nameSoundIn struct {
	Name string `json:"name" jsonschema:"the name to give, such as snare or rock kit"`
	Kind string `json:"kind,omitempty" jsonschema:"sample (default): name the newest hit's sample; program: name the program"`
}

type listSoundsIn struct{}

type playSequenceIn struct {
	Path string `json:"path" jsonschema:"the .SEQ file, relative to the workspace"`
}

type stopPlaybackIn struct{}

type pressButtonsIn struct {
	Keys     string `json:"keys" jsonschema:"button names separated by commas, such as MAIN, F3, CURSOR DOWN x2, 90, ENTER; see list_buttons"`
	FromMain *bool  `json:"from_main,omitempty" jsonschema:"press MAIN first so the MPC starts from a known screen; missing = true"`
}

type listButtonsIn struct{}

type getFromMPCIn struct{}

type sendToMPCIn struct {
	Sequence string            `json:"sequence,omitempty" jsonschema:"workspace sequence to send with its programs and samples; empty = the program open in the editor"`
	Replace  bool              `json:"replace,omitempty" jsonschema:"replace card files that were changed on the MPC; true only after the user said yes"`
	Picks    map[string]string `json:"picks,omitempty" jsonschema:"for a track program name that matches more than one program: name -> workspace path of the program to use"`
}

const getFromMPCDescription = "Copy new and changed files from the MPC 1000's card to the workspace (Get from MPC). " +
	"The editor opens USB mode by button presses, copies, ejects the card and presses MAIN. Before you call it, tell the user: " +
	"\"Hands off the MPC until I say done.\" It does not change or delete files on the card, and it never deletes PC files. When both copies changed, the PC copy stays and the MPC's copy is " +
	"saved beside it as \"name (from MPC)\". Unsaved work on the MPC is not on the card: ask the user to save on the MPC first."

const sendToMPCDescription = "Copy the program open in the editor, or a sequence with its programs, and their samples to the MPC 1000's card " +
	"(Send to MPC). The editor opens USB mode by button presses, copies, ejects and presses MAIN. Before you call it, tell the user: " +
	"\"Hands off the MPC until I say done.\" If card files were changed on the MPC since the last sync, nothing is copied and the " +
	"answer lists them: ask the user, and call again with replace=true only after the user said yes. It does not change PC files, and it never deletes files."

// pressButtonsDescription tells Claude how to press buttons safely. The user
// cannot easily read the MPC's screen, and Claude cannot see it at all.
const pressButtonsDescription = "Press front-panel buttons on the MPC 1000 over MIDI (JJOS note-to-button map on channel 16), in order. " +
	"By default MAIN is pressed first, so the MPC starts from the MAIN screen; set from_main false to continue a command " +
	"you just sent, and for transport buttons (START, PLAY, STOP) during playback, so the screen does not change. " +
	"You cannot see the MPC's screen: count presses from a known screen, prefer number keys and ENTER over DATA +/-, " +
	"and ask the user what the screen shows when you are not sure. Before a list of more than a few presses, tell the user " +
	"\"Hands off the MPC until I say done\", and say \"done\" afterwards: a button the user presses meanwhile makes your count wrong. " +
	"Before any list that loads, saves, deletes, overwrites, " +
	"erases or records (REC, OVER DUB), or that ends with an F key or ENTER on a screen you have not confirmed with the user, " +
	"tell the user exactly which buttons you will press and what they will do, and wait for their yes. " +
	"Needs the MPC Editor running with its MIDI output set. It does not change files on the PC."

// text wraps a tool's text result; an error becomes a tool error the model can read.
func text(s string, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
}

// WorkspaceSource returns the function that finds the workspace for each
// tool call: the --workspace flag when set, else the editor's saved
// preference at the time of the call.
func WorkspaceSource(flagValue string, saved func() string) func() (string, error) {
	return func() (string, error) { return ResolveWorkspace(flagValue, saved()) }
}

// do runs one tool call: one at a time, after reading the workspace again
// (when Refresh is set). A workspace error becomes the tool's answer.
func (t *Tools) do(fn func() (string, error)) (*mcp.CallToolResult, any, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Refresh != nil {
		ws, err := t.Refresh()
		if err != nil {
			return text("", err)
		}
		t.Workspace = ws
	}
	return text(fn())
}

// Register adds the reading tools to srv.
func Register(srv *mcp.Server, t *Tools) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_sequences",
		Description: "List the MPC 1000 sequences (.SEQ files) in the workspace with tempo, bars and tracks." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listSequencesIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ListSequences() })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "read_sequence",
		Description: "Describe an MPC 1000 sequence (tempo, bars, loop, tracks) and list its notes one per line: " +
			"position as bar.beat.tick (96 ticks per beat, as on the MPC screen), track, pad and sample, note, velocity, length. " +
			"Shows 8 bars unless from_bar/to_bar say otherwise." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readSequenceIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ReadSequence(in.Path, in.Track, in.FromBar, in.ToBar) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "show_grid",
		Description: "Draw an MPC 1000 sequence as a text step grid: one row per pad, one column per step, " +
			"X = loud, x = soft, . = no note, | = bar line. Shows 8 bars unless from_bar/to_bar say otherwise." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in showGridIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ShowGrid(in.Path, in.Track, in.FromBar, in.ToBar, in.Division) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_program",
		Description: "List an MPC 1000 program's 64 pads (A1-D16) with each pad's MIDI note and its samples." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readProgramIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ReadProgram(in.Path) })
	})
}

// RegisterLive adds the tools that use the running editor (MIDI) and the
// sound-name list.
func RegisterLive(srv *mcp.Server, t *Tools) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "what_was_played",
		Description: "Show the last pads hit on the MPC 1000, newest first: pad, MIDI note, velocity, sample and program. " +
			"Needs the MPC Editor running with its MIDI input set. If the program is unknown, ask the user which program is loaded " +
			"and pass it as program. It does not change files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in whatWasPlayedIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.WhatWasPlayed(in.N, in.Program) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "name_sound",
		Description: "Give a name to the sound of the newest pad hit on the MPC (\"this one is the snare\"), so it can be found " +
			"later by that name. kind sample (default) saves the sample, program and pad; kind program saves the program. " +
			"It saves to the editor's database only; it does not change MPC files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in nameSoundIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.NameSound(in.Name, in.Kind) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_sounds",
		Description: "List every sound name saved with name_sound, with its sample or program and pad. It does not change files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listSoundsIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ListSounds() })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "play_sequence",
		Description: "Play a workspace sequence on the MPC 1000 over MIDI, with the MPC's own sounds. Needs the MPC Editor " +
			"running with its MIDI output set. It does not change files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in playSequenceIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.PlaySequence(in.Path) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "stop_playback",
		Description: "Stop play_sequence and send all-notes-off to the MPC. It does not change files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ stopPlaybackIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.StopPlayback() })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "press_buttons",
		Description: pressButtonsDescription,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pressButtonsIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.PressButtons(in.Keys, in.FromMain) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_from_mpc",
		Description: getFromMPCDescription,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ getFromMPCIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.GetFromMPC() })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "send_to_mpc",
		Description: sendToMPCDescription,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in sendToMPCIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.SendToMPC(in.Sequence, in.Replace, in.Picks) })
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_buttons",
		Description: "List every MPC 1000 button that press_buttons can press, with its MIDI note, and how to write keys. It does not change anything.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listButtonsIn) (*mcp.CallToolResult, any, error) {
		return t.do(func() (string, error) { return t.ListButtons(), nil })
	})
}

// Main runs "mpc_editor mcp [--workspace DIR] [--editor URL]": an MCP server
// on stdin/stdout. Everything else (logs, errors) goes to stderr, because
// stdout carries the MCP messages. It returns the process exit code.
func Main(args []string, stderr io.Writer) int {
	log.SetOutput(stderr)
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	workspace := fs.String("workspace", "", "workspace folder (default: the editor's saved workspace)")
	editor := fs.String("editor", "http://127.0.0.1:8080", "address of the running editor, for the live tools")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	var queries *db.Queries
	sqlDB, queries, err := db.Open()
	if err != nil {
		log.Printf("mcp: open database: %v", err)
	} else {
		defer func() { _ = sqlDB.Close() }()
	}
	saved := func() string {
		if queries == nil {
			return ""
		}
		prefs, err := queries.GetPreferences(context.Background())
		if err != nil {
			return ""
		}
		return prefs.WorkspacePath
	}

	tools := &Tools{
		EditorURL: *editor,
		HTTP:      &http.Client{Timeout: buttonTimeout + 5*time.Second}, // each call also has its own limit
		DB:        sqlDB,
		Refresh:   WorkspaceSource(*workspace, saved),
	}
	// Start even without a usable workspace: each tool then answers with
	// the reason, which Claude can tell the user.
	if ws, err := tools.Refresh(); err != nil {
		log.Printf("mcp: %v", err)
	} else {
		log.Printf("mcp: workspace %s", ws)
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "mpc_editor", Version: Version}, nil)
	Register(srv, tools)
	RegisterLive(srv, tools)
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Printf("mcp: %v", err)
		return 1
	}
	return 0
}
