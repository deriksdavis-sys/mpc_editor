# Arrow keys — design (approved 2026-12-12)

## Intent

The user has low vision. They want to browse and audition samples with the
keyboard instead of aiming the mouse at small rows, and to use the arrow
keys wherever they help.

## Sample pane (file list)

- The list is one Tab stop; the highlighted entry has the focus (roving
  tabindex). The highlight is clearly visible (thick yellow frame in
  low-vision mode) and scrolled into view.
- **Up / Down:** move the highlight; entries in folded groups are skipped.
- **Home / End:** first / last entry.
- **Space:** opens the highlighted entry (folder: go into it; file: open it
  on the right, like a click). Enter does nothing here (user's choice).
- **Right** on a folder: go into it. **Left:** go up one folder.
- After going into a folder, the first entry is highlighted; after going up,
  the folder you came from is highlighted.
- **Sound (option b):** when the highlight rests 0.3 s on a WAV, the sample
  plays (the row's preview). Moving on stops it. Holding an arrow key plays
  nothing until the highlight stops.
- Keys typed in a text box (search, rename, tag input) are never taken.

## Elsewhere

- **Pad grid** (Program and WAV screens): arrows move the focus to the pad
  that is visually above/below/left/right. After 0.3 s rest, the pad is
  clicked (selects it and plays it, as a mouse click does).
- **Tabs on the right side:** focusable; Left / Right move to the
  neighbouring tab and open it.
- **Bank A–D buttons** (Program screen and WAV pad layout): Left / Right move
  to the neighbouring bank and choose it.

## Non-goals

- Sequence step grid (Edit/Insert/View modes): a later, separate step.
- No new global shortcuts.

## Approaches

1. **One new script `keys.js` with delegated keydown handlers** per area,
   added after the existing scripts. — Chosen: works with HTMX-swapped
   content, no template logic.
2. Per-template inline handlers. — Rejected: repeats code, misses swapped
   content.
3. A keyboard library. — Rejected: the project has no bundler and no
   dependencies for UI.

## Left to the builder

Exact markup changes (tabindex), CSS for the focus frame, timing details.
