# Claude presses MPC buttons — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Claude can press MPC 1000 front-panel buttons through JJOS's note-to-button map on MIDI channel 16.

**Architecture:** A pure package `internal/buttons` turns a key list ("MAIN, F3, CURSOR DOWN x2, 90, ENTER") into presses (note numbers). The editor sends them on its open MIDI output (`POST /api/midi/buttons`). Two MCP tools call that endpoint, like the other live tools.

**Tech Stack:** Go, net/http, official MCP Go SDK (already used).

**Spec:** `docs/superpowers/specs/2026-12-12-mpc-button-press-design.md`

## Global Constraints

- Button notes go on channel 16 only: note-on `0x9F note 100`, note-off `0x8F note 0`.
- Default: every key list starts with MAIN (`from_main` true), unless its first press is already MAIN.
- At most 64 presses per call.
- Timing: note held 80 ms, 120 ms gap between presses (injectable; tests use 0).
- Note table = JJ's MPC Controller map (project doc `docs/jjos-button-map.md`): START 1, PLAY 2, STOP 3, OVER DUB 4, REC 5, NEXT BAR 6, PREV BAR 7, NEXT STEP 8, PREV STEP 9, CURSOR UP 10, CURSOR DOWN 11, CURSOR RIGHT 12, CURSOR LEFT 13, SLIDER 14, LOAD 15, SAVE 16, TRACK MIXER 17, RECORD MODE 18, TRIM 19, PROGRAM 20, PAD MIXER 21, OTHER 23, EFFECT 24, SEQ EDIT 25, STEP EDIT 26, GRID 27, SONG 28, TRACK 1–16 = 29–44, MAIN 77, WINDOW 78, FULL LEVEL 85, 16 LEVELS 86, NEXT SEQ 87, TRACK MUTE 88, BANK A–D 89–92, F1–F6 93–98, digits 0–9 = 101–110, + 111, − 112, ENTER 113, DATA + 114, DATA − 115, LOOPER 116.
- Messages to Claude/user in plain English sentences (STE style), as in the existing live tools.

## Review Focus

1. "RECORD" is ambiguous (REC button vs RECORD mode screen) → refused with a message naming both; test in Task 1.
2. A typo in one key ("CURSOR DWN") → nothing is sent at all, and the error names the bad key; tests in Tasks 1 and 2.
3. A list over 64 presses after repeats ("CURSOR DOWN x100") → refused before sending; test in Task 1.
4. Number entry "90" → two presses 9, 0 (not note 90); "F3" stays F3; test in Task 1.
5. No MIDI output chosen → 409 with the existing "No MIDI output chosen" message; nothing sent; test in Task 2.

---

### Task 1: `internal/buttons` package

**Files:**
- Create: `internal/buttons/buttons.go`, `internal/buttons/buttons_test.go`, `internal/buttons/README.md`

**Interfaces:**
- Produces:
  - `const Channel = 16`, `const MaxPresses = 64`
  - `type Press struct{ Name string; Note byte }`
  - `func Parse(keys string, fromMain bool) ([]Press, error)` — keys separated by `,` `;` or newline; names case-insensitive, extra spaces ignored; suffix `x3` / `×3` repeats; a token of only digits gives one press per digit; aliases: `UP/DOWN/LEFT/RIGHT` → CURSOR …, `DUB`/`OVERDUB` → OVER DUB, `PLAY START` → START, `BAR>>`/`<<BAR`/`STEP>>`/`<<STEP`, `TRACK SELECT n` → TRACK n, `DATA PLUS/MINUS`, `-` and `−`. Empty list → error.
  - `func List() []Press` — every canonical button in note order (for list_buttons).
  - `func (p Press) On() []byte` / `func (p Press) Off() []byte`

- [ ] **Step 1: Write failing tests** `TestParseBasic` (`"MAIN, F3, cursor down x2, 90, enter"`, fromMain false → notes `[77 95 11 11 110 101 113]`), `TestParseFromMain` (`"STOP"` true → `[77 3]`; `"main, stop"` true → `[77 3]`), `TestParseRecordAmbiguous` (error contains "REC" and "RECORD MODE"), `TestParseUnknownKey` (`"MAIN, CURSOR DWN"` → error contains `CURSOR DWN`), `TestParseTooMany` (`"CURSOR DOWN x100"` → error contains "64"), `TestParseEmpty`, `TestPressMessages` (STOP → `{0x9F,3,100}` / `{0x8F,3,0}`), `TestListUniqueNotes` (no two canonical names share a note; contains MAIN 77 and LOOPER 116).
- [ ] **Step 2: Run** `go test ./internal/buttons/` — Expected: FAIL (package missing).
- [ ] **Step 3: Implement** `buttons.go` from the table in Global Constraints; README per CLAUDE.md package rule.
- [ ] **Step 4: Run** `go test -cover ./internal/buttons/` — Expected: PASS, coverage ≥ 80%.
- [ ] **Step 5: Commit** `feat(buttons): parse key lists into JJOS button notes`

### Task 2: `POST /api/midi/buttons`

**Files:**
- Modify: `internal/server/handlers_midi.go` (handler + `buttonHold`, `buttonGap time.Duration` fields on `midiState`, defaults 80 ms / 120 ms set in `initMIDI`), `internal/server/server.go` (route), `internal/server/README.md` (route list)
- Test: `internal/server/handlers_midi_test.go`

**Interfaces:**
- Consumes: `buttons.Parse`, `Press.On/Off`
- Produces: `POST /api/midi/buttons`, form `keys`, `from_main` (`"false"` turns it off; anything else/missing = true). 200 → `{"pressed": ["MAIN","F3",…]}`. 400 parse error (message from Parse), 405 wrong method, 409 no output (`msgNoOutput`). Sends on the output taken under `midiMu`; the lock is not held while sending.

- [ ] **Step 1: Write failing tests** `TestMIDIButtonsSends` (after selecting ports, keys `"STOP"` → fake out got `9F 4D 64, 8F 4D 00, 9F 03 64, 8F 03 00`; reply pressed `["MAIN","STOP"]`), `TestMIDIButtonsFromMainOff`, `TestMIDIButtonsBadKeySendsNothing` (400, zero messages), `TestMIDIButtonsNeedsOutput` (409), add `/api/midi/buttons` to `TestMIDIMethodNotAllowed`.
- [ ] **Step 2: Run** `go test -run MIDIButtons ./internal/server/` — Expected: FAIL (404).
- [ ] **Step 3: Implement** the handler; tests set `buttonHold`/`buttonGap` to 0.
- [ ] **Step 4: Run** `go test ./internal/server/` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(server): POST /api/midi/buttons presses MPC buttons`

### Task 3: MCP tools `press_buttons`, `list_buttons`

**Files:**
- Modify: `internal/mcpserver/live.go` (`PressButtons(keys string, fromMain *bool) (string, error)`, `ListButtons() string`), `internal/mcpserver/register.go` (tools in `RegisterLive`), `internal/mcpserver/README.md`, `CLAUDE.md` (mention tools)
- Test: `internal/mcpserver/live_test.go` (fakeEditor gains `/api/midi/buttons`), `internal/mcpserver/register_test.go` (tool count 11)

**Interfaces:**
- Consumes: `/api/midi/buttons`; `buttons.List`
- Produces: tool `press_buttons` (args `keys` string, `from_main` bool optional, default true); reply "Pressed on the MPC: MAIN, F3, …." Tool `list_buttons`: one line per button, "NAME — note N", plus the input rules. Description of press_buttons: JJOS map on channel 16; starts with MAIN by default; cannot see the MPC screen; **before pressing anything that saves, deletes or overwrites on the MPC, tell the user exactly what will be pressed and wait for their yes**; does not change files on the PC.

- [ ] **Step 1: Write failing tests** `TestPressButtonsSendsKeys` (fake receives keys and from_main), `TestPressButtonsEditorError` (400 message passed through), `TestListButtons` (contains "MAIN — note 77" and "F3 — note 95"), update `TestMCPToolsOverProtocol` tool count.
- [ ] **Step 2: Run** `go test ./internal/mcpserver/` — Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && go vet ./...` — Expected: PASS.
- [ ] **Step 5: Commit** `feat(mcp): press_buttons and list_buttons tools`
- [ ] **Step 6: Hardware check with the user:** rebuild `mpc_editor.exe`, restart the editor, press "PROGRAM" then "MAIN" through the MCP tool; user confirms the screens change.
