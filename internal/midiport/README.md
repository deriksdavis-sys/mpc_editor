# internal/midiport

## Purpose

Lists and opens the computer's MIDI ports without cgo, so the editor stays a single pure-Go binary. On Windows it calls `winmm.dll` through `golang.org/x/sys/windows`; on other systems the port lists are empty and every open returns `ErrNotFound`. The editor uses it to hear the MPC's pads (input) and to play sequences to the MPC (output).

## Key Types and Functions

| Name | What it does |
|---|---|
| `Device{ID, Name}` | One port as the system names it, e.g. `"Studio 1824c MIDI In"` |
| `Inputs()`, `Outputs()` | List the ports |
| `OpenOut(name) (Out, error)` | Open an output by exact name; `Out.Send(msg)` sends one short message (1–3 bytes) |
| `OpenIn(name, onMsg) (In, error)` | Open an input by exact name; `onMsg(msg, at)` runs on a winmm thread for each short message |
| `ErrNotFound` | No port has that name (or MIDI is not supported on this system) |

Notes: winmm calls one shared callback (`syscall.NewCallback` cannot free callbacks), which dispatches to each open input by its instance number. SysEx is not supported yet (planned for ASR-10 control). `TestLoopbackSendReceive` sends a note through the LoopBe1 virtual cable when it is installed.

## Related Modules

| Module | Relationship |
|---|---|
| [`internal/midilink`](../midilink/README.md) | Uses `Out` to play sequences and feeds `In` messages into its recent-hits buffer |
