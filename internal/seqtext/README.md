# internal/seqtext

## Purpose

Turns an MPC sequence into plain text that a person or Claude can read without the grid: a summary, one line per note, and a text step grid. Positions use the MPC's own `BBB.bb.TT` form (bar.beat.tick, 96 ticks per beat), so they match what the MPC 1000 shows on its screen. The MCP sequence tools (Phase 1, Tasks 10–11) return this text.

## Key Functions

| Function | Returns |
|---|---|
| `FormatPos(s, tick)` | `"002.01.24"`: 1-based bar, 1-based quarter-note beat, tick in the beat. Bars come from the clock map (`Sequence.BarStarts`), so 3/4 and mixed meters count correctly. |
| `DivisionTicks(div)` | Step size in ticks for `"1/8"`, `"1/16"`, `"1/32"`, `"1/8T"`, `"1/16T"`, `"1/32T"`; an error listing the valid names otherwise. |
| `NoteLabel(prog, note)` | Pad label (`"A1"`–`"D16"`) and first layer sample of the pad the program maps the note to; `"no pad", ""` with no program or no mapping. |
| `Summary(path, s)` | Name, tempo, bars, loop, version, and one line per track that has notes (program, MIDI channel, note count). |
| `EventsText(s, prog, track, fromBar, toBar)` | One line per note: `002.01.24  T1  A3 snare.wav  note 38 (D2)  vel 100  len 24`. |
| `GridText(s, prog, track, fromBar, toBar, divTicks)` | A text step grid: one row per pad (or note), `.` empty, `x` velocity 1–63, `X` 64–127, `|` before each bar, bar numbers on top. |

Bar ranges are 1-based and inclusive; `toBar <= 0` means "to the end". `track < 0` means all tracks (see `seq.FilterTrack`).

## Related Modules

| Module | Relationship |
|---|---|
| [`internal/seq`](../seq/README.md) | Parses `.SEQ` files; supplies `Sequence`, `PadLabel`, `NoteName`, `FilterTrack`, `TracksWithNotes` |
| [`internal/pgm`](../pgm/README.md) | Supplies the note→pad table and sample names through `Program.PadForNote` and `Pad.Layer` |
