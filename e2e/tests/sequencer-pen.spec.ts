import { test, expect, Page } from '@playwright/test';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace, quietMidiHits } from './helpers';

// Mouse note drawing: the Off / Draw switch after the sequence name.
// Off (default): double-click places or erases a note. Draw: left button
// places, right button erases, by click or drag; one saved change per stroke.

let workspace: string;

test.beforeEach(async ({ page }) => {
  await quietMidiHits(page);
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
  const res = await page.request.post('/sequence/new', { multipart: { name: 'PEN', dir: workspace } });
  expect(res.ok()).toBeTruthy();
  const { seq_abs } = await res.json();
  await page.goto('/sequence?path=' + encodeURIComponent(seq_abs));
  await page.locator('#seq-step-grid .step-cell').first().waitFor();
});

test.afterEach(async () => {
  await cleanupWorkspace(workspace);
});

async function rowPad(page: Page): Promise<number> {
  return Number(await page.locator('#seq-step-grid tr.pad-row:visible').first().getAttribute('data-pad'));
}

function cell(page: Page, pad: number, step: number) {
  return page.locator(`#seq-step-grid .step-cell[data-pad="${pad}"][data-bar="1"][data-step="${step}"]`);
}

async function countEdits(page: Page): Promise<() => number> {
  let n = 0;
  page.on('request', r => { if (r.url().includes('/sequence/event/edit')) n++; });
  return () => n;
}

async function settle(page: Page): Promise<void> {
  await page.waitForLoadState('networkidle');
}

test('the switch sits right after the sequence name and starts at Off', async ({ page }) => {
  const sw = page.locator('.sequence-title + .seq-pen');
  await expect(sw).toBeVisible();
  await expect(sw.locator('button')).toHaveText(['Off', 'Draw']);
  await expect(sw.locator('.seq-pen-btn--off')).toHaveClass(/active/);
});

test('Off: double-click places a note, double-click again erases it', async ({ page }) => {
  const pad = await rowPad(page);
  await cell(page, pad, 2).dblclick();
  await expect(cell(page, pad, 2)).toHaveClass(/step-active/);
  await settle(page);
  await cell(page, pad, 2).dblclick();
  await expect(cell(page, pad, 2)).not.toHaveClass(/step-active/);
});

test('Off: a single click changes nothing', async ({ page }) => {
  const pad = await rowPad(page);
  await cell(page, pad, 2).click();
  await page.waitForTimeout(400);
  await expect(cell(page, pad, 2)).not.toHaveClass(/step-active/);
});

test('Off: double-click also works in Edit mode', async ({ page }) => {
  await page.locator('.seq-mode-btn--edit').click();
  const pad = await rowPad(page);
  await cell(page, pad, 1).dblclick();
  await expect(cell(page, pad, 1)).toHaveClass(/step-active/);
});

test('Draw: click places a note; clicking a note keeps it', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  await expect(page.locator('.seq-mode-btn--insert')).toHaveClass(/active/);
  const pad = await rowPad(page);
  await cell(page, pad, 0).click();
  await expect(cell(page, pad, 0)).toHaveClass(/step-active/);
  await settle(page);
  await cell(page, pad, 0).click();
  await page.waitForTimeout(400);
  await expect(cell(page, pad, 0)).toHaveClass(/step-active/);
});

test('Draw: dragging over steps places a note on each, saved as one change', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  const edits = await countEdits(page);
  const pad = await rowPad(page);
  const a = (await cell(page, pad, 0).boundingBox())!;
  const d = (await cell(page, pad, 3).boundingBox())!;
  await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
  await page.mouse.down();
  await page.mouse.move(d.x + d.width / 2, d.y + d.height / 2, { steps: 12 });
  await page.mouse.up();
  for (const s of [0, 1, 2, 3]) await expect(cell(page, pad, s)).toHaveClass(/step-active/);
  await settle(page);
  expect(edits()).toBe(1);
});

test('Draw: right-dragging over notes erases them as one change', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  const pad = await rowPad(page);
  for (const s of [0, 1, 2]) { await cell(page, pad, s).click(); await expect(cell(page, pad, s)).toHaveClass(/step-active/); await settle(page); }
  const edits = await countEdits(page);
  const a = (await cell(page, pad, 0).boundingBox())!;
  const c = (await cell(page, pad, 1).boundingBox())!;
  await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
  await page.mouse.down({ button: 'right' });
  await page.mouse.move(c.x + c.width / 2, c.y + c.height / 2, { steps: 8 });
  await page.mouse.up({ button: 'right' });
  await expect(cell(page, pad, 0)).not.toHaveClass(/step-active/);
  await expect(cell(page, pad, 1)).not.toHaveClass(/step-active/);
  await expect(cell(page, pad, 2)).toHaveClass(/step-active/);
  await settle(page);
  expect(edits()).toBe(1);
  await expect(page.locator('#seq-event-detail')).toBeHidden();
});

test('Draw: right-click erases one note; right-click on an empty step does nothing', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  const pad = await rowPad(page);
  await cell(page, pad, 3).click();
  await expect(cell(page, pad, 3)).toHaveClass(/step-active/);
  await settle(page);
  await cell(page, pad, 3).click({ button: 'right' });
  await expect(cell(page, pad, 3)).not.toHaveClass(/step-active/);
  await settle(page);
  await cell(page, pad, 6).click({ button: 'right' });
  await page.waitForTimeout(400);
  await expect(cell(page, pad, 6)).not.toHaveClass(/step-active/);
});

test('Off sets View mode; the Insert button selects Draw', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  await page.locator('.seq-pen-btn--off').click();
  await expect(page.locator('.seq-mode-btn--view')).toHaveClass(/active/);
  await page.locator('.seq-mode-btn--insert').click();
  await expect(page.locator('.seq-pen-btn--draw')).toHaveClass(/active/);
});

test('keyboard: Enter in Draw places a note on an empty step and erases a note', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  const pad = await rowPad(page);
  await cell(page, pad, 4).focus();
  await page.keyboard.press('Enter');
  await expect(cell(page, pad, 4)).toHaveClass(/step-active/);
  await settle(page);
  await page.keyboard.press('Enter');
  await expect(cell(page, pad, 4)).not.toHaveClass(/step-active/);
});

test('the switch starts at Off again after a reload', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  await page.reload();
  await page.locator('#seq-step-grid .step-cell').first().waitFor();
  await expect(page.locator('.seq-pen-btn--off')).toHaveClass(/active/);
  await expect(page.locator('.seq-mode-btn--view')).toHaveClass(/active/);
});

test('a grid redraw in the middle of a drag does not lose the drag', async ({ page }) => {
  await page.locator('.seq-pen-btn--draw').click();
  const pad = await rowPad(page);
  for (const s of [0, 1, 2]) { await cell(page, pad, s).click(); await expect(cell(page, pad, s)).toHaveClass(/step-active/); await settle(page); }
  const edits = await countEdits(page);
  const a = (await cell(page, pad, 0).boundingBox())!;
  const c = (await cell(page, pad, 1).boundingBox())!;
  await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
  await page.mouse.down({ button: 'right' });
  // The grid of the previous change arrives now (postEdit swaps it a frame later).
  await page.evaluate('var g = document.getElementById("sequence-grid"); g.innerHTML = g.innerHTML; ' +
    'g.querySelectorAll(".step-erasing, .step-pending").forEach(function(c) { c.classList.remove("step-erasing", "step-pending"); }); ' +
    'SequencePlayer.afterDetailSwap();');
  await expect(cell(page, pad, 0)).toHaveClass(/step-erasing/); // still shown as being erased
  await page.mouse.move(c.x + c.width / 2, c.y + c.height / 2, { steps: 8 });
  await page.mouse.up({ button: 'right' });
  await expect(cell(page, pad, 0)).not.toHaveClass(/step-active/);
  await expect(cell(page, pad, 1)).not.toHaveClass(/step-active/);
  await expect(cell(page, pad, 2)).toHaveClass(/step-active/);
  await settle(page);
  expect(edits()).toBe(1);
});
