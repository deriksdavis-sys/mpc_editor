# Arrow Keys Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Arrow-key movement in the sample pane, pad grid, detail tabs and bank buttons.

**Architecture:** New `web/static/js/keys.js` (global `Keys`), loaded last in `layout.html`. Delegated `keydown` listeners on `document`, scoped by `closest()`; roving tabindex refreshed on `DOMContentLoaded` and `htmx:afterSettle`. Handlers call `stopPropagation()` so app.js's global Space handler does not also fire.

**Tech Stack:** Vanilla JS, Go templates, CSS, Playwright e2e.

**Spec:** `docs/superpowers/specs/2026-12-12-arrow-keys-design.md`

## Global Constraints

- Pad grid: rest delay before the pad is clicked: 300 ms (`Keys.REST_MS`).
- Never act when the event target is INPUT, SELECT or TEXTAREA.
- Sample pane: Enter opens, Space plays a WAV; no sound on highlight moves.

## Review Focus

1. Moving the highlight over WAVs plays nothing — Task 1 test.
2. Space in the sample pane must not also play the selected pad — Task 1 test.
3. Search results (no breadcrumbs): Left does nothing, no error — Task 1 test.
4. Folded groups are skipped — Task 1 test.
5. Pad grid on MPC500 profile (4×3) moves by geometry — covered by geometry rule; not tested separately.

---

### Task 1: Sample pane

**Files:** Create `web/static/js/keys.js`; modify `web/templates/layout.html`, `web/static/css/style.css`, `web/static/css/lowvision.css`, `CLAUDE.md`; test `e2e/tests/keys.spec.ts`.

- [ ] Tests: `Down/Up/Home/End move the highlight`; `Enter opens a WAV on the right`; `Space plays the WAV`; `Enter on a folder goes in and highlights the first entry`; `Left goes up and highlights the folder`; `moving over WAVs plays nothing` (count plays via a page hook on `HTMLMediaElement.prototype.play`); `Space does not play the selected pad`; `Left in search results does nothing`; `folded group entries are skipped`; `typing in the search box is not taken`.
- [ ] Run → FAIL. Implement. Run → PASS. Commit.

### Task 2: Pad grid, tabs, bank buttons

**Files:** `keys.js`, `web/static/js/tabs.js` (tab elements get `tabindex="0"`), test `keys.spec.ts`.

- [ ] Tests: `ArrowRight on a pad focuses the pad to its right and selects it after rest`; `ArrowUp moves to the pad above`; `ArrowRight on a tab opens the next tab`; `ArrowRight on Bank A chooses Bank B`.
- [ ] Run → FAIL. Implement. Full e2e suite → PASS. Commit.
