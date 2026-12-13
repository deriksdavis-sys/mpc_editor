# internal/server

HTTP server, request handlers, session state, and template rendering for the MPC Editor web UI.

## Purpose

Ties everything together: serves the single-page HTMX application, handles all user actions (edit pad parameters, slice audio, manage sequences, browse files), and owns the one global in-memory session.

## Architecture

```
server.go          Server struct, route registration, template func map
session.go         Session: in-memory state (active program, slicer, workspace path)
preferences.go     Persistent user prefs (profile, last paths) — load/save via DB
template_data.go   Shared structs passed to Go html/template files
workspace.go       Workspace path validation and resolution helpers
library.go         Sample-library provenance: record/check sample_links rows (copy ↔ sample_library source, checksum sync status)

handlers_pad.go        Pad parameter read/write, batch copy
handlers_edit.go       Program-level edits (chromatic layout, copy-to-all, profile switch)
handlers_audio.go      WAV audition (stream PCM to browser), waveform peak data
handlers_slicer.go     Beat detection UI: load WAV, adjust sensitivity, export slices
handlers_sequence.go   Sequence step grid: view, insert, edit, delete, multi-select, playback events
handlers_browse.go     Workspace file browser, search, context-menu actions
handlers_file.go       File operations: rename, move, delete, new-folder
handlers_program.go    Open/save/new .pgm file, session program management
handlers_assign.go     Drag-and-drop sample assignment to pads
handlers_import.go     Import samples from external directories
handlers_device.go     MPC USB device status + use-as-workspace action; polls return 204 when unchanged
handlers_scan.go       Trigger workspace rescan
handlers_library.go    Library link sync check / re-copy actions for linked samples
handlers_settings.go   Settings modal (profile, workspace path, preferences)
handlers_api.go        JSON API endpoints consumed by JS
handlers_detail.go     Detail panel rendering; renderDetailPGM / renderCurrentPGMDetail helpers
```

## Session (`session.go`)

A single `Session` is created at startup and holds:

| Field | Type | Purpose |
|-------|------|---------|
| `Program` | `*pgm.Program` | The active program binary (always non-nil) |
| `Matrix` | `pgm.SampleMatrix` | Pad×layer → filesystem path map |
| `FilePath` | `string` | Path to the current `.pgm` file |
| `WorkspacePath` | `string` | Root of the MPC workspace directory tree |
| `Slicer` | `*audio.Slicer` | Active slicer instance (nil when no WAV is loaded) |
| `SlicerPath` | `string` | Path of the WAV loaded in the slicer |
| `Profile` | `pgm.Profile` | MPC1000 or MPC500 hardware variant |
| `SelectedPad` | `int` | Currently selected pad index (0–63) |
| `SampleDir` | `string` | Directory samples are resolved from (usually the program's directory) |
| `SelectedDetailPath` | `string` | Path of the file shown in the detail panel |
| `Prefs` | `Preferences` | Persisted settings loaded from SQLite on startup |

On startup, the session restores the last-opened program and workspace from `Preferences`. If the file still exists, it is re-opened and the sample matrix is rebuilt.

## Route Map (summary)

| Path | Handler |
|------|---------|
| `GET /` | Main layout + detail panel |
| `GET /sequence?path=...` | Sequence step grid (HTMX partial or full page) |
| `GET /sequencer` | Sequencer button: 303 to the sequence used last (app setting `sequencer.last`, set when a sequence opens as a page or a tab); otherwise a page listing the workspace's sequences with a New sequence box |
| `POST /sequence/event/edit` | Toggle / move / delete / multi-select operations on events; `multi_add` places notes on empty steps only (Draw tool); `multi_delete` targets may carry a raw `tick` for off-grid notes |
| `POST /sequence/toggle-loop` | Toggle the loop flag; returns JSON `{"loop":bool}` |
| `POST /sequence/undo` | Put back the sequence as it was before its last change (note edits, tempo/bars, loop; 50 per file, in memory); returns the grid with `X-Undo-Label`; 409 "Nothing to undo" or when the file changed outside the editor (the list is then cleared) |
| `GET /sequence/events` | JSON event list for JS playback engine |
| `GET /api/file/stamp` | `{"stamp":"<modtime>-<size>"}` for a workspace file; the live view polls it to redraw a sequence another program changed (403 outside the workspace) |
| `GET /api/midi/devices` | MIDI ports, the saved input/output and whether they are connected (`inFound`, `outFound`), the default channel |
| `POST /api/midi/select` | Save and open the MIDI input/output (`in`, `out`, `channel`); `""` closes a port |
| `GET /api/midi/recent?n=5` | Last pad hits from the MPC, newest first, with pad and sample from the current view's program |
| `GET /api/midi/hits` | Server-sent events, one JSON `{note, velocity, pad, label, seqPad, seqLabel}` per pad hit (pad −1 when no pad has the note; channel 16 ignored). Runs outside the session lock. The pages use it to move the focus (`mpc_link.js`); `/api/midi/recent` is not changed by it |
| `POST /api/midi/play` / `POST /api/midi/stop` / `GET /api/midi/status` | Play a workspace sequence on the MPC over MIDI (409 when no output is chosen), stop it, and report `playing`/`pos` |
| `POST /api/midi/buttons` | Press MPC buttons through the JJOS note-to-button map on channel 16 (form `keys`, e.g. `MAIN, F3, CURSOR DOWN x2`; `from_main=false` skips the leading MAIN). 400 for a bad key list (nothing is sent), 409 with no output or while a Get/Send runs. See `internal/buttons` |
| `POST /api/mpc/get` | Start **Get from MPC** (form `by=claude` from the MCP tools, else `page`): open USB mode by buttons (`STOP, LOAD, F3`), copy new/changed card files into the workspace (`internal/cardsync`), eject, press MAIN. 202; 409 while a job runs or the editor plays a sequence |
| `POST /api/mpc/send` | Start **Send to MPC** (form `seq` optional, `pick.<NAME>`=program path for ambiguous track programs). Sends the open program, or the sequence + its programs, + samples. 202 with `label`; 400 `No program is open.` or `{"choices":…}` |
| `GET /api/mpc/job` | Job state: `kind`, `by`, `state` (`idle`/`running`/`needs_answer`/`done`/`failed`), `steps`, `conflicts`, `summary`, `error` |
| `POST /api/mpc/answer` | Answer a Send conflict question (`replace=yes|no`); 409 when no question waits |
| `GET /api/mpc/send-label` | What Send would send (`seq` optional), e.g. `Kit.pgm + 16 samples` |
| `POST /sequence/update` | Update BPM/bars; re-renders grid partial |
| `GET /browse` | Workspace file tree (HTMX partial) |
| `GET /browse/search` | Catalog search: `q` text, repeatable `chips` (subcategory filters), `favorites=1` |
| `POST /workspace/organize` | Move labeled WAVs in a directory into per-subcategory subdirectories |
| `POST /file/color` `/file/label` `/file/favorite` | Set per-file display color, label, favorite star |
| `POST /library/check` `/library/update` | Check / re-copy a sample-library linked WAV |
| `POST /library/check-source` | Check sync status of every workspace copy of a library source |
| `POST /edit/pad` | Write a pad parameter |
| `POST /edit/profile` | Switch MPC profile |
| `GET /audio/stream` | Stream WAV PCM to Web Audio API |
| `GET /audio/waveform` | Downsampled peak pairs for canvas |
| `POST /slicer/load` | Load WAV into slicer |
| `POST /slicer/export` | Export slices + generate MIDI |

## Template Rendering

Templates are parsed from the embedded `web/templates/` FS at startup with a `template.FuncMap` that adds helpers: `add`, `mul`, `mod`, `seq`, `upper`, `padBankLabel`, `padDisplayIndex`, `velocityColor`, `velocityOpacity`. All handler responses call `s.renderTemplate(w, name, data)`.

HTMX requests (`HX-Request: true`) receive partial HTML; full-page requests receive the complete layout.

### HX-Trigger events

Handlers that affect audio state set `HX-Trigger` response headers so JS reacts without path-checking:

| Header value | Set by | JS effect |
|---|---|---|
| `clearAudioCache` | `renderDetailPGM`, `renderCurrentPGMDetail` | `AudioPlayer.clearCache()` |
| `{"invalidatePad":N}` | `handlePadParams`, `handleLayerUpdate` | `AudioPlayer.invalidatePad(N)` |
| `{"invalidatePad":N,"programSaved":true}` | same handlers, when the program file was written | also pulses the "Saved" indicator |

### Edit toolbar partial swaps

The three edit-toolbar actions (`/edit/remove-all-samples`, `/edit/chromatic-layout`, `/edit/copy-settings-to-all`) return the re-rendered `detail_pgm.html` partial via `renderCurrentPGMDetail`, targeting `#detail-tab-content` — no full-page reload. `/edit/profile` keeps `HX-Redirect: /` because it changes the global header.

## Security Notes

All user-supplied paths are validated via `s.resolvePath()` and `s.validateWithinWorkspace()` before any file I/O to prevent directory traversal. File rename/move/delete operations are also workspace-scoped.

## Related Modules

| Module | Relationship |
|--------|-------------|
| [`internal/pgm`](../pgm/README.md) | `Session.Program` is a `*pgm.Program`; pad/layer handlers read and write it directly |
| [`internal/seq`](../seq/README.md) | Sequence handlers open `.seq` files, call `BuildGrid`, `WriteEvents`, `PatchLoop`, `PatchFile` |
| [`internal/audio`](../audio/README.md) | `Session.Slicer` is an `*audio.Slicer`; audio stream and waveform handlers use `OpenWAV` and `DownsamplePeaks` |
| [`internal/midi`](../midi/README.md) | Slicer export handler calls `midi.WriteSMF` to produce a `.mid` file |
| [`internal/command`](../command/README.md) | Assignment handlers delegate to `command.ImportSamples`, `SimpleAssign`, `MultisampleAssign` |
| [`internal/db`](../db/README.md) | `Server.queries` is a `*db.Queries`; all catalog reads/writes (preferences, file tags, seq meta) go through it |
| [`internal/scanner`](../scanner/README.md) | `Server.scanner` is called after file writes to keep the catalog fresh |
| [`internal/device`](../device/README.md) | `Server.detector` polls for USB MPC devices; `handlers_device.go` exposes the result to the UI |
| [`web`](../../web/README.md) | Templates and static assets are embedded via `web.TemplateFS` / `web.StaticFS` and served by the server |
