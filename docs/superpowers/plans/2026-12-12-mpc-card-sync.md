# Get from MPC / Send to MPC — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One-click Get from MPC / Send to MPC in the browser editor (and as Claude tools), driving USB mode by button presses and never losing work on either side.

**Architecture:** A new HTTP-free package `internal/cardsync` decides and performs the copies (three-way compare against a last-sync record in SQLite). `internal/device` gains Windows card detection and eject. `internal/server` runs one transfer job at a time in a goroutine (the request mutex must not be held for the whole job), drives the MPC through `internal/buttons`, and exposes start/status/answer endpoints that the page polls. `internal/mcpserver` adds `get_from_mpc` / `send_to_mpc`.

**Tech Stack:** Go 1.26, net/http + HTMX/vanilla JS, SQLite (database/sql), golang.org/x/sys/windows, Playwright.

**Spec:** docs/superpowers/specs/2026-12-12-mpc-card-sync-design.md

## Global Constraints

- Card volume label: `MPC1000DISK` (FAT32). Skip `System Volume Information` and dot files.
- USB cycle: `buttons.Parse("STOP, LOAD, F3", true)` → wait ≤ 20 s for the card → copy → eject (≤ 3 tries) → `buttons.Parse("MAIN", false)`. On any error after the USB-open step, still eject and press MAIN, then report.
- Never delete files, on the PC or on the card.
- Get: card new → copy; identical → skip; PC unchanged since last sync → overwrite PC; PC changed since last sync or no record → keep PC, write `name (from MPC).ext` beside it.
- Send: card missing → copy; identical → skip; card differs but matches last-sync record → replace; card changed since last sync or no record → conflict: stop before copying anything, list, ask "Replace these on the card?". Free space ≥ bytes to copy + 1 MB.
- Send set: sequence screen → the sequence + each program its tracks name (first 15 chars of base name, case-insensitive; prefer the sequence's folder; several matches elsewhere → ask) + their samples; otherwise the open program (`session.FilePath`) + its samples. Samples go into the program's folder on the card. Missing program → warning "<NAME> is not on the PC; the sequence is sent without it."
- Sample lookup: `pgm.FindSampleInDirs(name, pgmDir, <workspace>/sample_library, workspace)`.
- One transfer at a time (HTTP 409 otherwise); refuse while the editor plays a sequence to the MPC.
- No MIDI output → do not press buttons; status says "Open USB mode on the MPC: MODE, then LOAD, then F3." and wait for the card (same 20 s rule, but 120 s).
- Progress text starts with: `Hands off the MPC until this says "Done".` and ends with `Done.` only when nothing failed.
- Last-sync record keyed by card-relative path (forward slashes): size + SHA-256 of the content at the last Get/Send.
- After Get, if the open program's file was overwritten, reload it into the session.
- Large text: the progress panel must pass the 72 px low-vision checks.

## Review Focus

1. Eject fails (file open in Explorer) → MPC must not be pressed back to MAIN while the card is still mounted? Expected: report "The card could not be ejected; close any window showing drive X: and press Get again", still press MAIN (MPC leaves USB; Windows shows the usual warning). Test: job with a fake ejector that always fails → final status error text, MAIN still pressed.
2. Card does not appear in time (wrong screen, cable out) → status "The card did not appear. Press MAIN on the MPC and try again.", MAIN pressed, nothing copied. Test in Task 4.
3. A `(from MPC)` file already exists → next Get must not overwrite it; use `name (from MPC 2).ext`. Test in Task 1.
4. User cancels a Send conflict → nothing copied at all, card ejected, MAIN pressed. Test in Task 4.
5. Path escape: card file names like `..\x` or absolute → never written outside the workspace/card root. Test in Task 1.

---

### Task 1: `internal/cardsync` — compare and copy rules

**Files:**
- Create: `internal/cardsync/cardsync.go`, `internal/cardsync/records.go`, `internal/cardsync/cardsync_test.go`, `internal/cardsync/README.md`
- Modify: `internal/db/migrate.go` (create table), `CLAUDE.md` (package line)

**Interfaces:**
- Produces:
  - `type Record struct{ Size int64; SHA256 string }`
  - `type Records interface{ Get(cardRel string) (Record, bool); Put(cardRel string, r Record) error }`
  - `func NewSQLRecords(db *sql.DB) *SQLRecords` (table `card_sync (card_path TEXT PRIMARY KEY, size INTEGER, sha256 TEXT)`, created in migrate.go; plain database/sql — sqlc is not installed here)
  - `type Item struct{ PCPath, CardRel string }` (a file to send; CardRel uses `/`)
  - `type GetResult struct{ Copied, Skipped []string; FromMPC map[string]string /*card rel → written PC path*/; Overwritten []string /*PC abs paths*/; Errors []string }`
  - `func Get(cardRoot, pcRoot string, rec Records) GetResult`
  - `type SendPlan struct{ Copy, Replace, Skip, Conflicts []Item; Bytes int64 }`
  - `func PlanSend(cardRoot string, items []Item, rec Records) (SendPlan, error)`
  - `func ApplySend(cardRoot string, p SendPlan, replaceConflicts bool, rec Records) (copied int, errs []string)`
  - `func FreeBytes(path string) (uint64, error)` (x/sys: `GetDiskFreeSpaceEx` on Windows, `Statfs` elsewhere)

- [ ] **Step 1: Write failing tests** (temp dirs, an in-memory `Records` fake, plus one `SQLRecords` test on an in-memory SQLite DB opened the way `internal/db` tests do):
  - `TestGetCopiesNewFile` — card `A/x.wav`, no PC file → PC file equal, record stored.
  - `TestGetSkipsIdentical`
  - `TestGetOverwritesWhenPCUnchanged` — record = old PC content; card changed → PC now has card content; path in `Overwritten`.
  - `TestGetKeepsPCWhenPCChanged` — record = old; PC changed; card changed → PC unchanged; `A/x (from MPC).wav` has card content.
  - `TestGetNoRecordDifferentKeepsPC` — same as above with no record.
  - `TestGetFromMPCNameNotReused` — `x (from MPC).wav` exists → writes `x (from MPC 2).wav`.
  - `TestGetSkipsSystemVolumeInformationAndDotFiles`
  - `TestGetNeverWritesOutsidePCRoot` — card entry named via a symlink/`..` component is refused and listed in Errors.
  - `TestPlanSend` table: missing→Copy, identical→Skip, differs+matches record→Replace, differs+record mismatch→Conflicts, differs+no record→Conflicts; `Bytes` = sum of Copy+Replace(+Conflicts) sizes.
  - `TestApplySendCancelledConflictsCopiesNothingFromConflicts` / `TestApplySendReplacesConflictsWhenTold`; records updated for every written file.
  - `TestSQLRecordsRoundTrip`.
- [ ] **Step 2: Run** `go test ./internal/cardsync/` → FAIL (package missing).
- [ ] **Step 3: Implement.** Writes go to a temp file in the target folder, then rename (no half-written files on the card). Never delete.
- [ ] **Step 4: Run** `go test ./internal/cardsync/ -cover` → PASS, coverage ≥ 80%.
- [ ] **Step 5: Commit** `feat(cardsync): compare and copy rules for Get/Send`.

### Task 2: `internal/device` — find and eject the card on Windows

**Files:**
- Create: `internal/device/volumes_windows.go`, `internal/device/volumes_other.go`, `internal/device/eject_windows.go`, `internal/device/eject_other.go`, `internal/device/volumes_test.go`
- Modify: `internal/device/detector.go`, `internal/device/README.md`, `internal/server/server.go` (start the detector on Windows too), `internal/server/detector_windows_test.go` (expect started)

**Interfaces:**
- Produces:
  - `func FindCard(label string) (root string, ok bool)` — Windows: logical drives + `GetVolumeInformation` label match (case-insensitive) → `"D:\\"`; other OS: scan `/Volumes` (existing heuristics).
  - `func Eject(root string) error` — Windows: open `\\.\D:`, `FSCTL_LOCK_VOLUME`, `FSCTL_DISMOUNT_VOLUME`, `IOCTL_STORAGE_EJECT_MEDIA`; other OS: `diskutil eject` on macOS, error elsewhere.
  - `func WithFinder(f func() *MPCDevice) Option` for tests; the default finder on Windows uses `FindCard("MPC1000DISK")`.
- [ ] **Step 1: Failing tests:** `TestDetectorUsesFinder` (fake finder → `Current()` set/unset), `TestFindCardNoMatch` (label `NO-SUCH-LABEL-XYZ` → ok=false). Update `TestDetectorOffOnWindows` → `TestDetectorOnWindows` (`detectorStarted` true, `/device/status` 200).
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement.** Eject is not unit-tested (hardware); it is exercised in Task 6.
- [ ] **Step 4: Run** `go test ./internal/device/ ./internal/server/` → PASS.
- [ ] **Step 5: Commit** `feat(device): find and eject the MPC card on Windows`.

### Task 3: Send set — what Send sends

**Files:**
- Create: `internal/server/sendset.go`, `internal/server/sendset_test.go`

**Interfaces:**
- Consumes: `cardsync.Item`, `seq.Parse`, `Track.PGMName`, `pgm.OpenProgram`, `pgm.FindSampleInDirs`.
- Produces:
  - `type SendSet struct{ Label string; Items []cardsync.Item; Warnings []string; Choices map[string][]string /*track PGM name → candidate workspace paths*/ }`
  - `func (s *Server) sendSet(seqPath string, picks map[string]string) (SendSet, error)` — `seqPath` "" → open program; `picks` resolves Choices.
  - Label format: program `"<pgm base name> + N samples"`; sequence `"<seq base name> + P programs + N samples"`.
- [ ] **Step 1: Failing tests:** `TestSendSetOpenProgram` (testdata test.pgm in a folder with its WAVs → items = pgm + samples, CardRel = workspace-relative), `TestSendSetSampleFromLibraryGoesBesideProgram` (sample only in `sample_library/` → CardRel in the program's folder), `TestSendSetNoProgramOpen` (error "No program is open."), `TestSendSetSequenceWithPrograms` (seq written with `seq.Create(..., pgmName "TEST", ...)` and `TEST.pgm` beside it), `TestSendSetMissingProgramWarns` (warning text exact), `TestSendSetLongNameMatchesFirst15` (`BoomBap-Kit-Remberin JD 91.pgm` matched by `BoomBap-Kit-Rem`), `TestSendSetAmbiguousNeedsChoice` (two matches in other folders → Choices filled, no items for it until `picks`).
- [ ] **Step 2–4:** run FAIL, implement, run PASS.
- [ ] **Step 5: Commit** `feat(server): build the Send to MPC file set`.

### Task 4: Transfer job + endpoints

**Files:**
- Create: `internal/server/handlers_cardsync.go`, `internal/server/cardjob.go`, `internal/server/handlers_cardsync_test.go`
- Modify: `internal/server/server.go` (routes, fields), `internal/server/README.md` (routes)

**Interfaces:**
- Consumes: Task 1–3; `buttons.Parse`; the existing button send loop (extract from `handleMIDIButtons` into `func (s *Server) pressButtons(presses []buttons.Press) error`, used by both).
- Produces:
  - Seams on `Server` (set in `New`, replaced in tests): `cardFind func() (string, bool)`, `cardEject func(string) error`, `cardWait time.Duration` (20 s; tests 200 ms), `cardPoll time.Duration`.
  - Env `MPC_CARD_DIR` (testing/e2e only): `cardFind` returns that dir, `cardEject` is a no-op, buttons are not pressed.
  - `POST /api/mpc/get` → 202 `{"job":"get"}`; 409 if a job runs; 409 if the player is playing.
  - `POST /api/mpc/send` form `seq` (optional), `pick.<NAME>` → 202; 400 with `{"error":...}` for "No program is open." or unresolved Choices (`{"choices":{...}}`).
  - `GET /api/mpc/job` → `{"kind":"get|send","state":"running|needs_answer|done|failed","steps":[...],"conflicts":[...],"summary":"...","error":"..."}`.
  - `POST /api/mpc/answer` form `replace=yes|no` → 200; 409 when not `needs_answer`.
  - `GET /api/mpc/send-label?seq=` → `{"label":"..."}`.
  - The job goroutine takes `s.mu` only for session reads/writes (open program path, reload after Get), never across waits or copies.
- [ ] **Step 1: Failing tests** (fake finder/ejector/MIDI out, temp card dir):
  - `TestCardGetHappyPath` — steps include `Hands off the MPC…`, buttons `MAIN,STOP,LOAD,F3` then `MAIN` sent on ch16, files copied, summary ends `Done.`, eject called once.
  - `TestCardGetCardNeverAppears` — error `The card did not appear. Press MAIN on the MPC and try again.`, MAIN pressed, nothing copied, state failed.
  - `TestCardEjectFailsStillPressesMain` — eject always errors → 3 tries, MAIN pressed, error mentions the drive.
  - `TestCardSendConflictCancel` — answer `no` → nothing copied, ejected, MAIN, summary says nothing was sent.
  - `TestCardSendConflictReplace` — answer `yes` → conflicts copied.
  - `TestCardJobConflict409`, `TestCardRefusesWhilePlaying`, `TestCardNoMIDIOutputAsksUser` (status text exact, no presses), `TestCardGetReloadsOpenProgram`, method-not-allowed for each POST, `TestSendLabel`.
- [ ] **Step 2–4:** FAIL, implement, PASS (`go test ./internal/server/ -cover` ≥ 80%).
- [ ] **Step 5: Commit** `feat(server): Get from MPC / Send to MPC jobs`.

### Task 5: Page buttons, progress panel, MCP tools

**Files:**
- Create: `web/static/js/card_sync.js`, `e2e/tests/card-sync.spec.ts`
- Modify: `web/templates/layout.html`, `web/templates/sequence_page.html` (or `partials/sequence_controls.html`), `web/static/css/style.css`, `lowvision.css`, `internal/mcpserver/live.go`, `register.go`, `live_test.go`, `README.md`, `CLAUDE.md` (JS table)

**Interfaces:**
- Consumes: Task 4 endpoints.
- Produces: `CardSync.get()`, `CardSync.send(seqPath)`; DOM `#card-get-btn`, `#card-send-btn`, `#card-send-label`, `#card-panel` (role="status", steps list, conflict list with `[Replace these]` / `[Cancel]`, choice list for ambiguous programs, `[Close]`).
  - MCP: `get_from_mpc` (no input), `send_to_mpc {sequence?: string, replace?: bool, picks?: map}`; both start the job and poll `/api/mpc/job` until done/failed/needs_answer (limit 120 s). `send_to_mpc` without `replace` stops at `needs_answer`, answers `no`, and returns the conflict list with "Ask the user; call again with replace=true after their yes." Description includes the "Hands off the MPC" rule from `press_buttons`.
- [ ] **Step 1: Failing tests:** e2e with server started with `MPC_CARD_DIR` set (playwright `webServer.env`): Get copies a card file into the workspace and the panel ends `Done.`; Send label shows `test.pgm + N samples` after opening test.pgm; Send conflict shows the list and Cancel leaves the card file unchanged; 72 px: panel text not clipped/off-screen. Go: `TestGetFromMPCTool`, `TestSendToMPCToolStopsAtConflict`, `TestMCPToolsOverProtocol` expects 13 tools.
- [ ] **Step 2–4:** FAIL, implement, PASS (full `go test ./...` and full e2e).
- [ ] **Step 5: Commit** `feat(ui,mcp): Get from MPC and Send to MPC buttons and tools`.

### Task 6: Real-MPC check (with the user)

- [ ] Tell the user "Hands off the MPC until I say done". Press **Get from MPC** in the real editor: card appears, copies, ejects, MAIN. User confirms the MPC shows MAIN.
- [ ] Send the open program (a test copy, e.g. `BoomBapJD` with one extra sample): user loads it on the MPC and hears the new pad.
- [ ] Record results in `C:\Tools\Claude\MPC1000_ASR10\docs\mpc-editor-windows.md`.

## Final checks

- `go vet ./...` and `go test ./...` → all ok.
- Full e2e (`PW_CHANNEL=chrome npx playwright test`) → all pass.
