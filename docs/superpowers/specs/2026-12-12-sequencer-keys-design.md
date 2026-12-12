# Sequencer button and step-grid arrow keys — design (approved 2026-12-12)

## Intent

The user has low vision and wants to reach the sequencer quickly and edit
beats with the keyboard instead of aiming the mouse at small step cells.

## Sequencer button (option a, user's choice)

- A **Sequencer** link on the main page's top bar, next to **Slicer**, same
  style. It goes to `GET /sequencer`.
- `/sequencer` opens the sequence used last (`/sequence?path=…`, 303). "Used"
  = opened on the sequence page or in a sequence tab on the main page; kept in
  app_settings key `sequencer.last` (absolute path).
- If there is none, or the file is gone: a page with the workspace's sequences
  (newest first, each a link) and a **New sequence** name box + button
  (existing `POST /sequence/new`, then go to the new sequence).

## Step grid keys (sequence page and sequence tab)

- The grid is one Tab stop; a cursor frame shows one step cell (thick yellow
  in low-vision mode); the grid scrolls to keep it visible.
- **Left / Right:** previous / next step in the row. **Up / Down:** previous /
  next pad row; rows of folded banks are skipped. **Home / End:** first / last
  step of the row.
- **Enter:** Insert mode — add a note at the cursor, or remove the note there
  (same as a click). Edit mode — open Event Details for the note at the
  cursor (same as a right-click). View mode — nothing.
- **Delete:** removes the note at the cursor (when no notes are selected;
  the existing Delete for a selection stays).
- **Space:** plays the pad sound of the cursor row. Moving makes no sound.
- After an edit the grid is redrawn; the cursor returns to the same pad, bar
  and step.
- Keys typed in text boxes are never taken.

## Non-goals

Piano-roll view keys; transport shortcuts.

## Approaches

1. **Keys inside `sequencer.js`** (loaded on both the sequence page and the
   main page), reusing its edit and detail functions. — Chosen.
2. Extend `keys.js`. — Rejected: keys.js is not loaded on the sequence page,
   and the edit logic lives in sequencer.js.
3. Sequencer button opens a sequence in a main-page tab. — Rejected: the user
   asked for a button like Slicer, which is a separate page.
