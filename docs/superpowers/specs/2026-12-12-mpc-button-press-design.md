# Claude presses MPC 1000 buttons — short design

Date: 2026-12-12. Approved by the user in conversation ("Sounds right, go ahead").

## Intent

The user is visually impaired and cannot easily read the MPC 1000's small screen. They want Claude to have "as close to full access as we can get" to the MPC. JJOS2XL can map MIDI notes to front-panel buttons. On the user's MPC this map is now loaded from JJ's `MPC1K_SETUPS.SYS`, changed to channel 16 (see the project's `docs/jjos-button-map.md`). Tested: a note on channel 16 presses the button; the same note on channel 1 does nothing.

## Goals

- An MCP tool `press_buttons`: Claude passes a list of button names; the editor sends one note-on/note-off per press on channel 16, with a short pause between presses.
- By default every list starts with MAIN, so Claude starts from a known screen. Claude can turn this off for a follow-up command.
- Repeat counts ("CURSOR DOWN x3") and digit strings for number entry.
- An MCP tool `list_buttons` that lists every name Claude can press.
- Tool description tells Claude: before a press that saves, deletes or overwrites anything on the MPC, tell the user what will be pressed and wait for their yes.

## Non-goals (now)

- A button panel in the editor's web page (the user talks to Claude).
- Track mute/solo, SHIFT, UNDO, ERASE, TAP TEMPO, AFTER: not in JJ's map; added later after a test of their codes.
- Screen routes ("set tempo to 90"): written later with the user, as documents Claude reads.
- Reading the MPC's screen (the Teensy tap is out of the project).

## Anti-goals

- A press must never go out on the music channel (1) or on ALL; button notes are on channel 16 only.
- No press while a sequence plays from the editor? — No: STOP and transport must work during playback. Presses and playback share the output port safely.

## Approaches considered

1. **Hand entry on the MPC's button screen** — not possible on this MPC (cursor cannot enter the note list, v3.25 and v3.90).
2. **JJ's settings file, edited on the PC (chosen)** — one load on the MPC, full map, documented by JJ's MPC Controller.
3. **JJ's own MPC Controller program** — a mouse-driven picture of the MPC; no use to Claude, and it needs the same file anyway.

## How (builder's choices, stated)

- New package `internal/buttons`: the name→note table (from JJ's map), name parsing (case-insensitive, aliases such as `UP`, `REC`, `DUB`, `F3`, digits `0`–`9`, `x3` repeats), and `Messages(names) → []midi bytes`. Pure, no I/O.
- Editor endpoint `POST /api/midi/buttons` (form `keys`, `from_main`): parses, then sends through the open MIDI output, 80 ms note length and 120 ms between presses (MPC needs time to redraw). Error when no output is open, as for play.
- MCP tools in `internal/mcpserver/live.go`: `press_buttons(keys, from_main)` and `list_buttons()`, through the editor like the other live tools.
- Limit: at most 64 presses per call (a guard against a runaway list).
