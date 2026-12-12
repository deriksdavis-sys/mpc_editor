# Get from MPC / Send to MPC — design

**Date:** 2026-12-12 · **Status:** draft for the user's approval (builder check done)

## Intent and why

The user is visually impaired (large text, high contrast, no screen reader).
The MPC1000's small screen is hard for them to read. They make music on the
MPC and want to see and edit it on the PC in large text, and send work done
on the PC (programs with new samples on pads, sequences) back to the MPC —
each with one click, without working the MPC's screen.

Claude must be able to do the same steps (MCP tools), so the user can ask
Claude "get my work from the MPC".

## What the user sees

Two large buttons in the editor header (main page and sequence page):

```
 [ Get from MPC ]   [ Send to MPC ]  BoomBap-Kit-Remberin JD 91 + 16 samples
```

- **The Send button label always says exactly what will be sent** (see
  "What Send sends"). It updates when the open program or shown sequence
  changes.
- Pressing either button opens a large progress panel:

```
  Hands off the MPC until this says "Done".
  ✓ USB mode opened
  ✓ 1 program, 3 new samples copied (13 already on the card)
  ✓ Card ejected, MPC back on MAIN
  Done. On the MPC: LOAD the program to use it.
```

- Every failure is one plain sentence that says what to do, e.g. "The card
  did not appear. Press MAIN on the MPC and try again."

## Decisions made with the user

1. **The user saves on the MPC first.** Get does not press SAVE. (The SAVE
   screen's questions cannot be seen by the editor.)
2. **Get copies every new or changed file** from the card to the workspace,
   sequences included.
3. **Get never overwrites a file changed on the PC since the last sync.**
   Only then (a real conflict) the card's version is written next to it as
   `name (from MPC).ext`.
4. **Get and Send never delete anything** (PC or card).
5. **What Send sends:**
   - On a sequence screen: the sequence, plus each program its tracks name
     (the 15-character `pgm_name` per track, `internal/seq` `Track.PGMName`),
     plus those programs' samples.
   - On any other screen: the program open in the editor
     (`session.FilePath`) plus its samples.
   - A track names a program that is not in the workspace → warning
     "TAMA2 is not on the PC; the sequence is sent without it." and the rest
     is sent.
6. **Send safety (user's rule: "ask if MPC changed"):** a card file
   identical to the PC file is skipped. A card file that differs but still
   matches the last-sync record (nobody changed it on the MPC) is replaced
   without asking. If any card file **was changed on the MPC since the last
   sync** (or has no record), Send stops before copying anything, lists
   those files, and asks "Replace these on the card?". Nothing changed on
   the MPC is replaced without the user's yes. Free space on the card is
   checked first.
7. **The USB cycle is done by button presses** (JJOS button map, channel 16,
   `internal/buttons`): tested on the real MPC on 2026-12-12 — `LOAD, F3`
   (after MAIN) opens USB mode, card appears as `MPC1000DISK` in ~4 s; PC
   eject works; then `MAIN` returns the MPC to the MAIN screen with the USB
   cable still connected.
8. Claude gets the same operations as MCP tools: `get_from_mpc`,
   `send_to_mpc`.

## Goals

- One click each way; the user never touches the MPC during the cycle.
- No lost work on either side, ever.
- Works on Windows (the user's machine); the Mac path keeps working.

## Non-goals

- Pressing SAVE or LOAD on the MPC (later, once those screens are mapped).
- Two-way merge of program contents; deleting files; syncing the whole
  workspace to the card.
- Reading the MPC's screen (not possible; no LCD tap).

## Anti-goals (failure even if it "works")

- Any file overwritten without the user's yes (card) or silently (PC).
- The MPC left stuck in USB mode, or the card left mounted, after an error.
- The user told "Done" when something was skipped or failed.

## Constraints

- Card: FAT32, volume label `MPC1000DISK`, 8 GB; long file names work
  (e.g. "BoomBap-Kit-Remberin JD 91.pgm").
- Button presses need the editor's MIDI output set (1824c). Without it the
  editor asks the user to open USB mode by hand (MODE → LOAD → F3) and waits
  for the card.
- One transfer at a time; MIDI music must not play during a transfer
  (pressing buttons while a sequence plays from the editor is undefined).
- Claude's file tools refuse removable drives; all card access is in the
  editor (Go), never through Claude's MCP file access.
- Before a button list, the user is told "Hands off the MPC until … Done".

## The cycle (both directions)

1. Refuse to start if a transfer is running (409) or the editor is playing
   a sequence to the MPC (ask to stop it first).
2. If the card is already mounted, skip to step 4.
3. Press `STOP, LOAD, F3` (MAIN prepended). Wait up to 20 s for a volume
   labelled `MPC1000DISK`.
4. Copy (Get or Send rules below). For Send, the "differs" check happens
   before any copy; if it needs the user's yes, the panel shows the list
   with [Replace these] / [Cancel], and the card stays mounted while
   waiting (cancel → straight to step 5).
5. Flush and eject the volume. Retry up to 3 times.
6. Press `MAIN` (from_main=false). Report "Done" with counts, warnings and
   the LOAD hint (Send).
7. On any error after step 3: still try 5 and 6, then report the error.

## Get rules

- Walk the card (skip `System Volume Information` and dot files).
- Per file, compare with the workspace and the **last-sync record** (path,
  size, mod time, SHA-256 at the last Get/Send, per file, stored in SQLite):
  - not in workspace → copy.
  - identical content → skip.
  - PC file unchanged since the last sync → overwrite with the card's.
  - PC file changed since the last sync, or no record → keep PC file,
    write `name (from MPC).ext` beside it, and list it in the report.
- Update the last-sync record; rescan the workspace.
- If the open program's file was overwritten, reload it into the editor
  (the editor saves every pad change at once, so memory holds nothing that
  is not already on disk).

## Send rules

- Build the file list (decision 5). Sample lookup: the program's sample
  names resolved the way the editor already resolves them (`SampleMatrix`,
  program folder). Paths on the card mirror the workspace-relative paths.
- Compare each with the card: missing → copy; identical → skip; differs
  and matches the last-sync record → replace; differs and changed on the
  MPC (or no record) → conflict list (ask, decision 6).
- Unsaved editor changes: none possible — pad and layer edits save the
  program at once (`handlePadParams`, `handleLayerUpdate`, assign handlers).
- Check free space ≥ bytes to copy + 1 MB.
- Copy, update the last-sync record.

## Builder-check answers (my calls, 2026-12-12)

- **Samples outside the program's folder** (`sample_library/`, workspace
  root — `pgm.FindSampleInDirs`): the MPC1000 loads samples from beside the
  `.pgm`, so Send copies them into the program's folder on the card. The
  last-sync record is keyed by the **card** path. A later Get brings them
  back into the program folder on the PC, the same place the editor itself
  copies samples on assignment. Cost if wrong: a duplicate sample on the PC.
- **Track program name → workspace file:** match the first 15 characters
  of the file's base name (no extension), case-insensitive. Prefer a match
  in the sequence's own folder; if several match elsewhere, the Send panel
  asks which one. No match → the "not on the PC" warning.
- **First sync (no record for a file):** treated as "changed" on that side
  — Get writes `(from MPC)` on difference, Send asks. Safe; the record then
  exists for next time.

## Approaches considered

1. **Extend the existing device-transfer code in `internal/server`
   (handlers_device.go) and `internal/device` (chosen).** It already copies
   between workspace and card with path-escape checks; it needs Windows
   detection, eject, the compare rules and a job runner.
2. A separate sync tool run by Claude — rejected: Claude cannot touch
   removable drives, and the user wants the button in the browser.
3. Copy via the MPC's MIDI (SysEx) — rejected: the MPC1000 has no file
   transfer over MIDI.

## Left to the builder

- Package layout for the sync logic (suggest `internal/cardsync`, no HTTP).
- Windows volume detection and eject (golang.org/x/sys/windows is already a
  dependency: volume label lookup, lock/dismount/eject IOCTLs).
- Progress delivery to the page (polling a status endpoint is fine).
- MCP tool wording, following `press_buttons`' safety style: `send_to_mpc`
  never replaces card files unless called again with `replace=true` after
  the user said yes.
