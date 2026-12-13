# MPC Editor

A local editor for Akai MPC1000 programs (.pgm) and sequences (.seq).

## Language

### Sequence page

**Note**:
One played event in a sequence: a pad, a time, a velocity and a length.
_Avoid_: event (in user-facing text), hit

**Step**:
One cell of the step grid: one pad at one grid time. A step is empty or holds a note.

**Change**:
One user action that alters the sequence file, as one unit: a click, one whole drag stroke, one Bulk Edit save, a tempo or bars edit, or the loop switch.

**Undo list**:
The last 50 changes to one sequence, kept until the editor closes. Each sequence has its own list. It is cleared when the file changes outside the editor.

**Pen**:
The mouse tool switch after the sequence name: **Off** (double-click places or erases a note) or **Draw** (left button places, right button erases, by click or drag).

**Selection**:
The notes picked with Ctrl+click. It ends with Escape, a plain click, a click outside the grid, or a Bulk Edit save or delete.

**Event Details**:
The panel that changes one note. **Bulk Edit** is the same panel for all notes in the selection.

### MPC link

**Pad hit**:
A note-on the editor receives from the MPC when you hit a pad there. The editor finds the pad by the note numbers of the program open in the editor.

**Selected pad**:
The one pad the editor acts on. A pad hit makes that pad the selected pad (program page: pad grid; sequence page: the pad's row), but the keyboard focus stays where it is.

**Armed pad**:
The selected pad right after a pad hit. The next Enter on a WAV in the file list opens the WAV and loads it to the armed pad; then the pad is no longer armed. Escape also disarms it.

**Load layer**:
The layer (1–4) that a load from the keyboard goes to. One value for all pads: the layer used last, layer 1 at first.

## Relationships

- A **Change** is the unit of the **Undo list**: one Ctrl+Z puts back the sequence as it was before one change.
- **Bulk Edit** acts on every note in the **Selection**.

## Flagged ambiguities

- "Event" is the code's word; "note" is the user's word. User-facing text says "note"; the panel keeps its title "Event Details".
