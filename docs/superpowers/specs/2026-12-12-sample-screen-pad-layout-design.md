# Pad layout on the sample screen — short design

**Date:** 2026-12-12 · **Status:** approved by the user ("yes, go ahead")

## Intent
The user (low vision, no screen reader) wants to put samples on pads while
looking at a sample, without switching to the program screen. On the sample
(WAV) screen, a 16-pad layout with A–D bank buttons sits just below the wave
display; everything else on that screen moves below it. Samples are dragged
onto a pad from the file pane (or from this screen).

## Decisions (user)
- The pads belong to **the program that is open in the editor**. If no
  program file is open, the pad layout asks the user to choose one.
- 16 pads, A/B/C/D bank buttons, directly below the wave display.

## Design (approved)
- Program line above the pads: `Program: <name>  [Change]`.
- Drop on an empty pad assigns at once; drop on a used pad opens the existing
  "pad already has a sample" window (same as the program screen).
- The sample on this screen can itself be dragged onto a pad.
- No program file open (the session's blank, unnamed program): the pads are
  replaced by "Choose a program" with a list of workspace programs.
- A drop changes the program in the editor only. A line "Unsaved changes:
  [Save]" appears; nothing is written to disk until Save.
- Clicking a pad plays it, as on the program screen. "Assign to Pad" stays.

## Approaches considered
1. **Reuse the program screen's pad grid partial and drop handling (chosen).**
   Same pads, same drop rules, little new code.
2. A separate pad widget for the sample screen — duplicates behaviour, drifts.
3. Assign to another program file directly on disk (the existing Pad Picker
   path) — conflicts with the user's choice of "the open program".

## Correction found while building
The editor already **saves the program to disk after every pad assignment**
when a program file is open (`handleAssign`, `handleAssignPath`). So a drop
never leaves unsaved changes, and the "Unsaved changes: [Save]" line and the
"ask before Change" step were dropped. Instead a status line reports each
drop, e.g. "Saved: myLoop on pad A5 in test.pgm". The user is told.

## Builder's calls
- `[Change]`/choose uses `/api/programs` + `POST /program/open`. Changing
  while there are unsaved drops asks first, because opening discards them.
- "Unsaved" is tracked in the page (JS), not on the server (my call: the
  server has no dirty flag today; adding one is a separate change).
- Must pass the low-vision checks at 72 px (no clipped or off-screen text).
