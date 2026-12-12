# Pad layout on the sample screen — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (inline). Steps use `- [ ]`.

**Goal:** Show the open program's 16 pads with A–D bank buttons below the wave display on the WAV screen, so samples can be dragged onto pads there.
**Architecture:** `renderDetailWAV` adds the pad grid data the program screen already uses; `detail_wav.html` renders the existing `pad_grid.html` partial; the existing document-level pad drop handler does the assigning. A small JS module `WavPads` handles bank switching, the program chooser and the "Unsaved changes" line.
**Tech Stack:** Go html/template + HTMX, vanilla JS, Playwright.
**Spec:** docs/superpowers/specs/2026-12-12-sample-screen-pad-layout-design.md

## Global Constraints
- Pads = the program open in the editor (`session.FilePath`); empty FilePath → "Choose a program" list instead of pads.
- Layout order: wave display, Play/Stop/Assign, program line, bank buttons, pads, unsaved line, then Audio Info and the rest.
- Nothing written to disk by a drop; "Unsaved changes: [Save]" calls the existing `openSaveConfirm()`.
- Low-vision checks at 72 px must still pass.

## Review Focus
1. Changing program with unsaved drops → asks first (open discards changes).
2. Drop on a used pad → existing assign window, not silent overwrite (pinned by drag_drop.js; e2e covers empty pad).
3. WAV with no catalog metadata → pads still shown.
4. Bank switch on the WAV screen must not change the program screen's selected pad params target (no #pad-params on this page).
5. 72 px: pad names and program line not clipped.

### Task 1: Server data + template
**Files:** Modify `internal/server/handlers_detail.go` (renderDetailWAV), `web/templates/partials/detail_wav.html`, `web/static/css/style.css`, `lowvision.css`. Test: `internal/server/handlers_detail_test.go`.
**Produces:** data keys `PadGrid` (padGridData(ctx, bank)), `Banks` []int{0..3}, `Bank` int, `ProgramName` string (base of FilePath, "" if none); DOM ids `wav-pads`, `wav-pad-grid`, `wav-pad-program`, `wav-pads-unsaved`, `wav-pads-choose`; bank buttons `.wav-bank-btn[data-bank]`.
- [ ] Test `TestRenderDetailWAV_ShowsPadsForOpenProgram`: session.FilePath set → body contains `id="wav-pads"`, `pad-btn`, the program file name, `Bank A`…`Bank D`; and the pads come before `Audio Info`.
- [ ] Test `TestRenderDetailWAV_NoProgramAsksToChoose`: FilePath "" → contains `wav-pads-choose`, no `pad-btn`.
- [ ] Run, see FAIL; implement; run, see PASS; commit.

### Task 2: JS + browser test
**Files:** Create `web/static/js/wav_pads.js` (loaded in layout.html after pad_assignment.js); Modify `drag_drop.js` (mark unsaved after a successful assign: call `WavPads.markUnsaved()` if defined), `pad_assignment.js` assignPathToPad success. Test: `e2e/tests/wav-pads.spec.ts`.
**Produces:** `WavPads.bank(n)`, `WavPads.choose(path)`, `WavPads.markUnsaved()`.
- [ ] e2e: open a program, open a WAV → 16 pads visible below the canvas and above "Audio Info"; click Bank B → pads 17–32; drag WAV from file pane onto an empty pad → pad shows the sample name and "Unsaved changes" visible; with no program file open → choose list, picking one shows pads; 72 px low-vision: no off-screen/clipped text in `#wav-pads`.
- [ ] Run, see FAIL; implement; run full e2e + go test; commit.
