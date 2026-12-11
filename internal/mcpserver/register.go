package mcpserver

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/maxgarvey/mpc_editor/internal/db"
)

// Version is reported to MCP clients.
const Version = "0.1.0"

const readOnly = " It only reads files; it never changes them."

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

// text wraps a tool's text result; an error becomes a tool error the model can read.
func text(s string, err error) (*mcp.CallToolResult, any, error) {
	if err != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}, nil, nil
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}, nil, nil
}

// Register adds the reading tools to srv.
func Register(srv *mcp.Server, t *Tools) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_sequences",
		Description: "List the MPC 1000 sequences (.SEQ files) in the workspace with tempo, bars and tracks." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ listSequencesIn) (*mcp.CallToolResult, any, error) {
		return text(t.ListSequences())
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "read_sequence",
		Description: "Describe an MPC 1000 sequence (tempo, bars, loop, tracks) and list its notes one per line: " +
			"position as bar.beat.tick (96 ticks per beat, as on the MPC screen), track, pad and sample, note, velocity, length. " +
			"Shows 8 bars unless from_bar/to_bar say otherwise." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readSequenceIn) (*mcp.CallToolResult, any, error) {
		return text(t.ReadSequence(in.Path, in.Track, in.FromBar, in.ToBar))
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name: "show_grid",
		Description: "Draw an MPC 1000 sequence as a text step grid: one row per pad, one column per step, " +
			"X = loud, x = soft, . = no note, | = bar line. Shows 8 bars unless from_bar/to_bar say otherwise." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in showGridIn) (*mcp.CallToolResult, any, error) {
		return text(t.ShowGrid(in.Path, in.Track, in.FromBar, in.ToBar, in.Division))
	})
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "read_program",
		Description: "List an MPC 1000 program's 64 pads (A1-D16) with each pad's MIDI note and its samples." + readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readProgramIn) (*mcp.CallToolResult, any, error) {
		return text(t.ReadProgram(in.Path))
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

	var saved string
	sqlDB, queries, err := db.Open()
	if err != nil {
		log.Printf("mcp: open database: %v", err)
	} else {
		defer func() { _ = sqlDB.Close() }()
		if prefs, err := queries.GetPreferences(context.Background()); err == nil {
			saved = prefs.WorkspacePath
		}
	}
	ws, err := ResolveWorkspace(*workspace, saved)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "mpc_editor mcp:", err)
		return 1
	}

	tools := &Tools{
		Workspace: ws,
		EditorURL: *editor,
		HTTP:      &http.Client{Timeout: 5 * time.Second},
		DB:        sqlDB,
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "mpc_editor", Version: Version}, nil)
	Register(srv, tools)
	log.Printf("mcp: workspace %s", ws)
	if err := srv.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Printf("mcp: %v", err)
		return 1
	}
	return 0
}
