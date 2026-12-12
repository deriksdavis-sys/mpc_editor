# internal/mcpserver

## Purpose

The editor's MCP mode: `mpc_editor mcp [--workspace DIR] [--editor URL]` runs a Model Context Protocol server on stdin/stdout, so Claude can read MPC 1000 sequences and programs as plain text, and — through the running editor's MIDI link — hear which pads are hit, name sounds, and play sequences on the MPC. Logs go to stderr only (stdout carries MCP messages). It uses the official Go SDK (`github.com/modelcontextprotocol/go-sdk`).

## Safety

- The workspace comes from `--workspace`, else the editor's saved workspace, read again before each tool call (`WorkspaceSource`), so a Settings change works without a restart. It must exist, and it must **not** be on a removable drive (the MPC's card): Claude works on copies on the PC (`ResolveWorkspace`, `IsRemovable`). The server starts even when the workspace is not usable; each tool then answers with the reason, so Claude can tell the user.
- Tool calls run one at a time.
- Every path from Claude goes through `Tools.Resolve`, which refuses anything outside the workspace, also through symbolic links or `..\` (backslashes count as separators on every system).
- No tool changes MPC files; each tool description says so. `name_sound` writes only to the editor's database.
- The live tools call the running editor (`--editor`, default `http://127.0.0.1:8080`; if the editor runs with another `PORT`, pass the matching `--editor`) with a 3-second limit. When it is not running they answer "The MPC Editor is not running. Start mpc_editor.exe first." They send full paths, because the editor resolves relative paths against its own workspace; if the editor refuses a path, the answer says the two workspaces differ.

## Tools

| Tool | Returns |
|---|---|
| `list_sequences` | Every `.SEQ` in the workspace with tempo, bars and tracks with notes |
| `read_sequence` | Summary plus one line per note (`bar.beat.tick`, track, pad and sample, note, velocity, length); 8 bars by default |
| `show_grid` | A text step grid (`X` loud, `x` soft, `.` none, `|` bar line); 8 bars and 1/16 steps by default |
| `read_program` | A program's 64 pads with MIDI note and samples |
| `what_was_played` | The last pad hits on the MPC (pad, note, velocity, sample, program). A `program` argument is remembered for the session; with no program known, it asks the user which one is loaded |
| `name_sound` | Names the newest hit's sample (`kind` sample, the default) or program (`kind` program) in the sound-name list |
| `list_sounds` | Every saved sound name |
| `play_sequence` / `stop_playback` | Play a workspace sequence on the MPC over MIDI / stop it with all notes off |
| `press_buttons` / `list_buttons` | Press MPC front-panel buttons through the JJOS note-to-button map on channel 16 (MAIN first by default; see `internal/buttons`) / list the button names. press_buttons has its own 20 s limit, because the editor pauses between presses |
| `get_from_mpc` / `send_to_mpc` | Run Get from MPC / Send to MPC in the editor (`/api/mpc/*`) and wait up to 120 s; calling again joins a job that still runs. `send_to_mpc` (`sequence`, `replace`, `picks`) answers "no" to a conflict unless `replace` is true, and returns the conflict list so Claude asks the user first |

`track` is 1-based (0 or missing = all tracks) because JSON cannot tell a missing number from 0. Pad names come from the program the track names (`Track.PGMName`), found by file name in the workspace; when it is missing, the output says so.

## Related Modules

| Module | Relationship |
|---|---|
| [`internal/seqtext`](../seqtext/README.md) | Formats the sequence text |
| [`internal/seq`](../seq/README.md), [`internal/pgm`](../pgm/README.md) | Parse the files |
| [`internal/db`](../db/README.md) | Saved workspace preference and the sound-name list |
| [`internal/server`](../server/README.md) | The `/api/midi/*` endpoints the live tools call |
