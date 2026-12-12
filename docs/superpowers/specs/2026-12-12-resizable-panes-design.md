# Resizable and foldable panes — design (approved 2026-12-12)

## Intent

The user has low vision and uses large text. They want to give the screen
space to the part they work on: every pane can be resized by dragging its
edge (like the file pane), and stacked sections can fold shut.

## Goals

- **Drag lines between side-by-side panes:** file pane | right side (exists),
  pad grid | pad settings (Program screen).
- **Drag edge at the bottom** of the WAV waveform and the slicer waveform, to
  make them taller. The waveform is redrawn sharp at the new height.
- **Fold button (▼ open / ► folded)** on each WAV section heading (Pad layout,
  Audio Info, Library Origin, Workspace Copies, Used by Programs) and on Tags
  (WAV, Program, Sequence). The heading stays visible when folded.
- Every size and fold is remembered after a reload (localStorage).
- Double-click on a drag line or drag edge resets it to the default.
- Keyboard: a drag line/edge takes focus with Tab; arrow keys move it
  (2 % for lines, 20 px for edges). A fold button is a real button
  (Enter/Space), with aria-expanded.
- Low-vision mode: drag lines/edges are wide (12 px × scale) and turn yellow
  on hover and drag; fold buttons are large.

## Non-goals

- The sequence Event Details box is a pop-up, not a pane: no drag line.
- No drag lines between stacked text sections (user chose fold buttons).
- No server-side storage of sizes.

## Approaches

1. **One shared script (`panes.js`) that finds marked elements**
   (`data-split`, `data-resize-height`, `data-fold`) on load and after each
   HTMX swap. — Chosen: one behaviour everywhere, works for content that HTMX
   loads later, the file pane uses it too.
2. Copy the file-pane code into each screen. — Rejected: five copies drift.
3. CSS `resize:` property. — Rejected: tiny corner grip, no keyboard, not
   remembered, no low-vision styling.

## Rules for the builder

- Limits: side-by-side lines 15–60 % (file pane, unchanged) and 25–75 %
  (pad grid). Heights 80–600 px.
- Storage keys: existing `workspace-panel-width` stays; new keys start with
  `pane:`.
- The waveform modules listen for a `pane-resize` event and set the canvas
  height from the container, then redraw.
- Folded state hides everything in the section except the heading.
- Existing page tests must keep passing (89 + the new ones).

## Left to the builder

Exact markup of handles, CSS class names, event wiring.
