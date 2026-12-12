# internal/cardsync

Decides and performs the copies for "Get from MPC" and "Send to MPC" between the workspace on the PC and the MPC's card. It never deletes anything. A last-sync record per card file (size, mod time, SHA-256) tells "changed on the MPC" from "changed on the PC" without trusting either clock, and lets an unchanged card file be recognised without reading it over the MPC's slow USB link. No HTTP; used by `internal/server`.

## Key types and functions

| Name | Role |
|------|------|
| `Record`, `Records` | Last-sync state of one card file; store interface keyed by card-relative path (`A/x.wav`) |
| `SQLRecords` / `NewSQLRecords(db)` | `Records` in the editor's SQLite DB, table `card_sync` (created on first use) |
| `Get(cardRoot, pcRoot, rec)` | Card → PC. New → copy; same → skip; PC unchanged since last sync → overwrite; real conflict → keep PC, write `name (from MPC).ext` (then `(from MPC 2)`, …) |
| `PlanSend(cardRoot, items, rec)` | PC → card, writes nothing: `Copy`, `Replace` (card untouched since last sync), `Skip`, `Conflicts` (changed on the MPC, or no record) |
| `ApplySend(cardRoot, plan, replaceConflicts, rec)` | Writes Copy + Replace, and Conflicts only on the user's yes |
| `FreeBytes(path)` | Free space on the drive holding `path` |

Writes go through a temporary file and a rename, so a failed copy never leaves a half-written file. `System Volume Information`, dot files and links on the card are skipped.

## Related

- [`internal/device`](../device/README.md) — finds and ejects the card
- [`internal/server`](../server/README.md) — runs the Get/Send job
- Design: `docs/superpowers/specs/2026-12-12-mpc-card-sync-design.md`
