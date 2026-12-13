# internal/midilink

## Purpose

The MIDI link between the editor and the MPC. It remembers the last pads hit on the MPC, so you (or Claude) can say "this one" and name the sound, and it plays a `.SEQ` sequence to a MIDI output with the right timing.

## Key Types and Functions

| Name | What it does |
|---|---|
| `Hit{At, Channel, Note, Velocity}` | One pad hit: a note-on with velocity > 0, channel 1–16 |
| `NewRecent(capacity)` / `Feed(msg, at)` / `Last(n)` | Ring buffer of the last hits (32 by default), newest first; safe to feed from the MIDI driver's thread |
| `Subscribe() (hits, cancel)` | A channel of each new hit, beside the ring buffer; `Feed` never waits for a slow listener (the hit is dropped for it) |
| `Schedule(s, defaultChannel) []Timed` | The note-on and note-off messages of a sequence in time order. Channel = the track's MIDI channel, else `defaultChannel`. Time = tick × 60 / (BPM × 96) s. At equal times note-offs come first. |
| `NewPlayer(out)` / `Play(s, ch)` / `Stop()` / `Status()` | Plays in a goroutine; a second `Play` stops the first. `Stop` sends note-off for sounding notes and CC 123 on every channel used. `Status` gives `Playing`, `Tick` and `Pos` (`"BBB.bb.TT"`). |

## Related Modules

| Module | Relationship |
|---|---|
| [`internal/midiport`](../midiport/README.md) | Supplies the `Out` port and incoming messages |
| [`internal/seq`](../seq/README.md) | Supplies the `Sequence` to play |
| [`internal/seqtext`](../seqtext/README.md) | `FormatPos` for the play position |
