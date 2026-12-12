# buttons

Turns a list of MPC 1000 button names into the MIDI notes that press those buttons through JJOS's "Midi Note/CC To Button" map. The note table is the map in JJ's MPC Controller settings file (`MPC1K_SETUPS.SYS`), which the user loads on the MPC with its channel changed to 16. The package does no I/O; the editor's `POST /api/midi/buttons` (`internal/server/handlers_midi.go`) sends the presses, and the MCP tools `press_buttons` and `list_buttons` (`internal/mcpserver`) call that endpoint.

## Key types and functions

- `Parse(keys string, fromMain bool) ([]Press, error)` — `"MAIN, F3, CURSOR DOWN x2, 90, ENTER"` → presses. Keys are separated by commas, semicolons or new lines; case and spaces do not matter; `x3` repeats; a number is one press per digit. With `fromMain`, MAIN comes first. Any bad key fails the whole list, so nothing half-done is sent. "RECORD" is refused as unclear (REC button or RECORD MODE screen).
- `List() []Press` — every button in note order.
- `Press.On()` / `Press.Off()` — note-on (velocity 100) and note-off on channel 16.
- `Channel` (16), `MaxPresses` (64).

Why channel 16 and not ALL: with ALL, the drum notes of a sequence played on channel 1 would also press buttons (note 36 is TRACK 8).
