# Resizable and Foldable Panes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Drag lines, drag edges and fold buttons for the editor's panes, remembered across reloads.

**Architecture:** One new script `web/static/js/panes.js` (global `Panes`) finds marked elements (`data-split`, `data-resize-height`, `data-fold`) and wires them. It runs on DOMContentLoaded, on `htmx:afterSettle`, and from `initDetailContent` (tabs.js loads detail content by fetch, without HTMX events). It is idempotent (`data-panes-ready`). Templates only add the markers; CSS styles the handles.

**Tech Stack:** Vanilla JS (no bundler), Go html/template, CSS, Playwright e2e (`PW_CHANNEL=chrome npx playwright test` from `e2e/`).

**Spec:** `docs/superpowers/specs/2026-12-12-resizable-panes-design.md`

## Global Constraints

- Limits: file pane 15–60 % (unchanged), pad grid 25–75 %, heights 80–600 px.
- Keys: `workspace-panel-width` and `workspace-panel-collapsed` stay; new keys start with `pane:`.
- Double-click resets to the default (removes the stored key).
- Keyboard: handles have `tabindex="0"`, `role="separator"`, `aria-orientation`, `aria-valuenow` (percent or px); arrows move 2 % / 20 px.
- Fold buttons: `<button>` with `aria-expanded`, text ▼ (open) / ► (folded), inside the heading.
- Low-vision mode: handles 12 px × `--ui-scale`, yellow (#ffd400) on hover/drag/focus.
- All existing e2e tests keep passing.

## Review Focus

1. An HTMX swap of the tags section (OOB) must keep its folded state — test in Task 3.
2. Opening a second WAV/program tab (fetch path, no HTMX event) gets handles — test in Task 2.
3. A stored value outside the limits (old or hand-edited) is ignored, not applied — test in Task 1.
4. The waveform redraws sharp after a height change (canvas height = container height) — test in Task 2.
5. Folding the file pane hides its drag line (existing test) still passes after the refactor — Task 1.

---

### Task 1: `Panes` core + file pane and Program split

**Files:**
- Create: `web/static/js/panes.js`
- Modify: `web/static/js/app.js` (WorkspacePanel uses `Panes.split`; `initDetailContent` calls `Panes.scan`), `web/templates/layout.html` (load panes.js before app.js; handle gets tabindex), `web/templates/partials/detail_pgm.html` (handle between `.pad-section` and `.params-section`), `web/static/css/style.css`, `web/static/css/lowvision.css`, `CLAUDE.md` (JS table row)
- Test: `e2e/tests/panes.spec.ts`

**Interfaces:**
- Produces: `Panes.scan(root?: Element): void`; `Panes.split(handle, {container, cssVar, key, min, max, def})`; markup `<div class="pane-split" data-split="pgm" data-min="25" data-max="75">` inside a container whose CSS uses `var(--split-pgm, …)`.

- [ ] Step 1: tests — `program screen: dragging the line between pad grid and settings resizes and is remembered`; `double-click resets`; `ArrowRight moves the line 2%`; `a stored value of 90 is ignored`.
- [ ] Step 2: run, expect FAIL (no handle).
- [ ] Step 3: implement; `.editor-layout` columns become `minmax(0, var(--split-pgm, 360px)) 8px minmax(0, 1fr)`.
- [ ] Step 4: run panes.spec.ts and pane-resize.spec.ts, expect PASS.
- [ ] Step 5: commit `feat(ui): drag line between pad grid and pad settings`.

### Task 2: Height edges for waveforms

**Files:** `panes.js` (`Panes.height`), `detail_wav.html`, `slicer.html`, `slicer_page.html` (load panes.js), `wav_waveform.js`, `waveform.js`, CSS. Test: `panes.spec.ts`.

**Interfaces:** markup `<div class="pane-edge" data-resize-height="wav-wave" data-min="80" data-max="600">` after the container; Panes sets `container.style.height` and dispatches `pane-resize` on window; waveform modules set `canvas.height = container.clientHeight` and render.

- [ ] Step 1: tests — `WAV waveform: dragging the bottom edge makes it taller, canvas height follows, remembered`; `second WAV tab opened by tab click has the edge`.
- [ ] Step 2: FAIL. Step 3: implement. Step 4: PASS. Step 5: commit.

### Task 3: Fold buttons

**Files:** `panes.js` (`Panes.fold`), `detail_wav.html` (sections get `data-fold`; Pad layout section gets `<h3>Pad layout</h3>`), `tags_section.html`, CSS. Test: `panes.spec.ts`.

**Interfaces:** `<div class="detail-section" data-fold="wav-audio-info">` with an `h3` first child; folded = class `is-folded`, children other than the h3 hidden.

- [ ] Step 1: tests — `fold Audio Info: content hidden, heading stays, button aria-expanded=false, remembered`; `Enter on the fold button toggles`; `tags stay folded after adding a tag (OOB swap)`.
- [ ] Step 2: FAIL. Step 3: implement. Step 4: full e2e suite PASS. Step 5: commit.
