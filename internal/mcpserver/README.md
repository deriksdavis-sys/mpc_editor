# internal/mcpserver

## Purpose

The editor's MCP mode: `mpc_editor mcp [--workspace DIR] [--editor URL]` runs a Model Context Protocol server on stdin/stdout, so Claude can read MPC 1000 sequences and programs as plain text. Logs go to stderr only (stdout carries MCP messages). It uses the official Go SDK (`github.com/modelcontextprotocol/go-sdk`).

## Safety

- The workspace comes from `--workspace`, else the editor's saved workspace. It must exist, and it must **not** be on a removable drive (the MPC's card): Claude works on copies on the PC (`ResolveWorkspace`, `IsRemovable`).
- Every path from Claude goes through `Tools.Resolve`, which refuses anything outside the workspace, also through symbolic links or `..\` (backslashes count as separators on every system).
- The reading tools never change files; each tool description says so.

## Tools

| Tool | Returns |
|---|---|
| `list_sequences` | Every `.SEQ` in the workspace with tempo, bars and tracks with notes |
| `read_sequence` | Summary plus one line per note (`bar.beat.tick`, track, pad and sample, note, velocity, length); 8 bars by default |
| `show_grid` | A text step grid (`X` loud, `x` soft, `.` none, `|` bar line); 8 bars and 1/16 steps by default |
| `read_program` | A program's 64 pads with MIDI note and samples |

`track` is 1-based (0 or missing = all tracks) because JSON cannot tell a missing number from 0. Pad names come from the program the track names (`Track.PGMName`), found by file name in the workspace; when it is missing, the output says so.

## Related Modules

| Module | Relationship |
|---|---|
| [`internal/seqtext`](../seqtext/README.md) | Formats the sequence text |
| [`internal/seq`](../seq/README.md), [`internal/pgm`](../pgm/README.md) | Parse the files |
| [`internal/db`](../db/README.md) | Saved workspace preference (and sound names, Task 11) |
