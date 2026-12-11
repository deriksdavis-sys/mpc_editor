package main

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"

	"github.com/maxgarvey/mpc_editor/internal/db"
	"github.com/maxgarvey/mpc_editor/internal/mcpserver"
	"github.com/maxgarvey/mpc_editor/internal/server"
	"github.com/maxgarvey/mpc_editor/web"
)

func main() {
	// "mpc_editor mcp …" runs the MCP server for Claude instead of the editor.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(mcpserver.Main(os.Args[2:], os.Stderr))
	}

	port := "8080"
	if p := os.Getenv("PORT"); p != "" {
		port = p
	}

	sqlDB, queries, err := db.Open()
	if err != nil {
		log.Fatal(err)
	}

	templateFS, staticFS := web.FS()
	srv := server.New(templateFS, staticFS, sqlDB, queries)

	addr := "127.0.0.1:" + port
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		_ = sqlDB.Close()
		log.Fatal(err)
	}

	url := "http://" + addr
	fmt.Printf("MPC Editor running at %s\n", url)

	if runtime.GOOS == "darwin" && os.Getenv("NO_BROWSER") == "" {
		go exec.Command("open", url).Start() //nolint:errcheck // fire-and-forget browser open
	}

	log.Fatal(http.Serve(ln, srv.Handler())) //nolint:gosec // local-only app, timeouts unnecessary
}
