# Sequence undo, Draw with right-erase, Bulk Edit selection, MPC pad focus

Approved by the user on 2026-12-12 after two grilling sessions. Words are defined in `CONTEXT.md`.

## Why

The user is visually impaired and works mostly from the keyboard. They want to fix mistakes fast (undo), draw and erase without changing tools, change many notes at once, and use the MPC's own pads to point at a pad in the editor so that they can load samples without the mouse. Claude must stay able to hear the MPC's MIDI (the `what_was_played` MCP tool reads `GET /api/midi/recent`).

## Part 1 — sequence page

### Undo (Ctrl+Z)
- One **change** = one write of the sequence file from the sequence page: a click, one drag stroke, one Bulk Edit save, a tempo or bars edit, the loop switch.
- Each sequence has its own **undo list** of the last 50 changes, in memory until the editor closes.
- Ctrl+Z puts back the file as it was before the last change and redraws the grid (the header with tempo and bars is part of the grid partial).
- If the file changed outside the editor since the editor's last write, the list is cleared and the page says "Undo list cleared: the file changed outside the editor".
- The big bottom message (`lvBanner`) says what was undone ("Undone: 4 notes drawn") or "Nothing to undo".
- In a text box (input, select, textarea) Ctrl+Z is left to the browser.
- Works while the sequence plays. No redo, no Undo button.

### Pen: Off and Draw only
- The Erase button is removed.
- Draw: left click / drag places notes; right click / drag erases notes, shown red while dragging; one change per stroke.
- Enter in Draw places a note on an empty step, erases the note on a full step.
- Off: double-click places or erases; right-click opens Event Details (as before).
- Piano roll view: unchanged.

### Selection and Bulk Edit
- Ctrl+click selects notes in every mode, Draw too. Ctrl+Space selects / unselects the note under the grid cursor.
- A line under the switch shows "N notes selected – right-click one to edit all" (hidden when none).
- Right-click on a selected note opens Bulk Edit for all selected notes in every mode; in Draw, right-click on a note that is not selected erases it.
- Enter with a selection opens Bulk Edit.
- Selection ends with Escape, a plain click on the grid, a click outside the grid, or a Bulk Edit save or delete.
- Bulk Edit fields unchanged (velocity, length, quantize, delete).

## Part 2 — MPC pad focus

- The editor already opens the MIDI input at start and feeds the recent-hits buffer. A second consumer sends each **pad hit** to the open pages (server-sent events). The recent-hits buffer stays as it is.
- The pad is found by note number in the program open in the editor, all 64 pads. No match: no pad is selected; big message "Note 61: no pad has this note. Open the same program as on the MPC."
- Program page: the pad becomes the **selected pad** (thick yellow frame), changing bank if needed.
- Sequence page: the grid cursor goes to the pad's row (unfolding its bank). Keyboard focus never moves.
- A pad hit **arms** the pad. The top bar shows "Next Enter loads to A3, layer 1". The next Enter on a WAV in the file list opens it and loads it to that pad on the **load layer**, saves the program, says "Loaded KICK01 to pad A3, layer 1 (was SNARE02)", and disarms. Escape disarms.
- Keys 1–4 in the pad grid set the load layer: one value for all pads, remembered, layer 1 at first.
- Top bar check box "Play sound": when on, the computer also plays the pad's sound for each hit. Off at first, remembered.
- The focus move is always on while the MIDI input is connected; no switch.

## Approaches

- **Undo storage.** (a) Server keeps a copy of the file bytes before each write — chosen: every sequence write already goes through three handlers, so one helper covers all change types exactly, including tempo and loop. (b) Browser sends inverse edits — rejected: needs an inverse for every action (quantize, move of off-grid notes) and misses tempo/loop.
- **Outside-change detection.** Server stores a hash of the file after its own write and compares at undo time — chosen over hooking the page's live-view poll, because it also catches changes made while no page was open.
- **Pad hits to the page.** Server-sent events — chosen over polling `/api/midi/recent`, which would add up to a second of delay and a request per second per page.

## Builder's calls

- Undo of a tempo/bars/loop change also returns the grid partial; the page reads the loop state from it.
- Load from the keyboard reuses the existing pad-assign code path (the same one the drag-to-pad uses).
