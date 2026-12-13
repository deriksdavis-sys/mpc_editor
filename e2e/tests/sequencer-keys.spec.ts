import { test, expect, Page } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace } from './helpers';

// Sequencer button (opens the last used sequence, else a chooser) and arrow
// keys in the step grid.

let workspace: string;

test.beforeEach(async ({ page }) => {
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
});

test.afterEach(async () => {
  await cleanupWorkspace(workspace);
});

async function openSeq(page: Page, name = 'test.seq'): Promise<void> {
  await page.goto('/sequence?path=' + encodeURIComponent(path.join(workspace, name)));
  await page.locator('#seq-step-grid .step-cell').first().waitFor();
}

// testdata/test.seq is too small to edit, so editing tests use a sequence
// made by the editor's own New sequence.
async function openNewSeq(page: Page, name = 'KEYS'): Promise<void> {
  const res = await page.request.post('/sequence/new', { multipart: { name, dir: workspace } });
  expect(res.ok()).toBeTruthy();
  const { seq_abs } = await res.json();
  await page.goto('/sequence?path=' + encodeURIComponent(seq_abs));
  await page.locator('#seq-step-grid .step-cell').first().waitFor();
}

const cursor = (page: Page) =>
  page.evaluate(() => {
    const el = document.activeElement as HTMLElement;
    if (!el || !el.classList.contains('step-cell')) return null;
    return { pad: el.dataset.pad, bar: el.dataset.bar, step: el.dataset.step, active: el.classList.contains('step-active') };
  });

async function focusCell(page: Page, pad: number, bar: number, step: number): Promise<void> {
  await page.locator(`#seq-step-grid .step-cell[data-pad="${pad}"][data-bar="${bar}"][data-step="${step}"]`).focus();
}

async function firstRowPad(page: Page): Promise<number> {
  return Number(await page.locator('#seq-step-grid tr.pad-row:visible').first().getAttribute('data-pad'));
}

test('the Sequencer button sits next to Slicer and opens the sequence used last', async ({ page }) => {
  await openSeq(page);
  await page.goto('/');
  const links = page.locator('.toolbar-link');
  const texts = await links.allTextContents();
  const i = texts.findIndex(t => t.trim() === 'Slicer');
  expect(texts[i + 1].trim()).toBe('Sequencer');
  await page.locator('.toolbar-link', { hasText: 'Sequencer' }).click();
  await expect(page).toHaveURL(/test\.seq/);
  await expect(page.locator('#seq-step-grid')).toBeVisible();
});

test('a sequence tab on the main page also counts as used', async ({ page }) => {
  fs.copyFileSync(path.join(workspace, 'test.seq'), path.join(workspace, 'tab.seq'));
  await scanWorkspace(page);
  await page.goto('/');
  await page.locator('#file-nav .browser-entry', { hasText: 'tab.seq' }).click();
  await page.locator('#detail-panel #seq-step-grid').waitFor();
  await page.goto('/sequencer');
  await expect(page).toHaveURL(/tab\.seq/);
});

test('when the last sequence is gone, a list of sequences and New sequence show', async ({ page }) => {
  fs.copyFileSync(path.join(workspace, 'test.seq'), path.join(workspace, 'gone.seq'));
  await openSeq(page, 'gone.seq');
  fs.rmSync(path.join(workspace, 'gone.seq'));
  await page.goto('/sequencer');
  await expect(page.locator('.sequencer-choose a', { hasText: 'test.seq' })).toBeVisible();
  await page.locator('#new-seq-name').fill('KEYTEST');
  await page.locator('#new-seq-btn').click();
  await expect(page).toHaveURL(/KEYTEST\.SEQ/);
  await expect(page.locator('#seq-step-grid')).toBeVisible();
});

test('the step grid is one Tab stop and the arrows move the cursor', async ({ page }) => {
  await openSeq(page);
  const cells = page.locator('#seq-step-grid .step-cell');
  await expect(cells.first()).toHaveAttribute('tabindex', '0');
  await expect(cells.nth(1)).toHaveAttribute('tabindex', '-1');
  const pad = await firstRowPad(page);
  await focusCell(page, pad, 1, 0);
  await page.keyboard.press('ArrowRight');
  expect(await cursor(page)).toMatchObject({ pad: String(pad), step: '1' });
  await page.keyboard.press('ArrowLeft');
  expect(await cursor(page)).toMatchObject({ pad: String(pad), step: '0' });
  await page.keyboard.press('ArrowDown');
  const down = await cursor(page);
  expect(down!.pad).not.toBe(String(pad));
  expect(down!.step).toBe('0');
  await page.keyboard.press('ArrowUp');
  expect(await cursor(page)).toMatchObject({ pad: String(pad), step: '0' });
  await page.keyboard.press('End');
  const last = await page.locator(`#seq-step-grid tr.pad-row[data-pad="${pad}"] .step-cell`).last();
  await expect(last).toBeFocused();
  await page.keyboard.press('Home');
  expect(await cursor(page)).toMatchObject({ pad: String(pad), bar: '1', step: '0' });
});

test('Insert mode: Enter adds a note at the cursor, the cursor stays, Delete removes it', async ({ page }) => {
  await openNewSeq(page);
  await page.locator('.seq-mode-btn--insert').click();
  const pad = await firstRowPad(page);
  // Find an empty step in the first row.
  const empty = page.locator(`#seq-step-grid tr.pad-row[data-pad="${pad}"] .step-cell:not(.step-active)`).first();
  const step = Number(await empty.getAttribute('data-step'));
  const bar = Number(await empty.getAttribute('data-bar'));
  await empty.focus();
  await page.keyboard.press('Enter');
  const sel = `#seq-step-grid .step-cell[data-pad="${pad}"][data-bar="${bar}"][data-step="${step}"]`;
  await expect(page.locator(sel)).toHaveClass(/step-active/);
  await expect(page.locator(sel)).toBeFocused();
  await page.keyboard.press('Delete');
  await expect(page.locator(sel)).not.toHaveClass(/step-active/);
  await expect(page.locator(sel)).toBeFocused();
});

test('Edit mode: Enter on a note opens Event Details; Escape gives the focus back', async ({ page }) => {
  await openNewSeq(page);
  await page.locator('.seq-mode-btn--insert').click();
  const pad = await firstRowPad(page);
  const sel = `#seq-step-grid .step-cell[data-pad="${pad}"][data-bar="1"][data-step="0"]`;
  await page.locator(sel).focus();
  await page.keyboard.press('Enter');
  await expect(page.locator(sel)).toHaveClass(/step-active/);
  await page.locator('.seq-mode-btn--edit').click();
  await page.locator(sel).focus();
  await page.keyboard.press('Enter');
  await expect(page.locator('#seq-event-detail')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.locator('#seq-event-detail')).toBeHidden();
  await expect(page.locator(sel)).toBeFocused();
});

test('View mode: Enter changes nothing', async ({ page }) => {
  await openNewSeq(page);
  await page.locator('.seq-mode-btn--view').click();
  const pad = await firstRowPad(page);
  const sel = `#seq-step-grid .step-cell[data-pad="${pad}"][data-bar="1"][data-step="0"]`;
  await page.locator(sel).focus();
  await page.keyboard.press('Enter');
  await page.waitForTimeout(300);
  await expect(page.locator(sel)).not.toHaveClass(/step-active/);
});

test('Up/Down skip the rows of a folded bank', async ({ page }) => {
  await openSeq(page);
  await page.locator('.bank-b-header').click(); // open bank B
  await page.locator('.bank-a-header').click(); // fold bank A
  // The Tab stop left folded bank A for the first row of bank B.
  const stop = page.locator('#seq-step-grid .step-cell[tabindex="0"]');
  await expect(stop).toHaveCount(1);
  await expect(stop).toBeVisible();
  const firstB = await firstRowPad(page);
  expect(firstB).toBeGreaterThanOrEqual(16);
  await stop.focus();
  await page.keyboard.press('ArrowUp'); // nothing visible above: stays
  expect((await cursor(page))!.pad).toBe(String(firstB));
  await page.keyboard.press('ArrowDown');
  expect(Number((await cursor(page))!.pad)).toBeGreaterThan(firstB);
});

test('Space plays the pad of the cursor row; moving plays nothing', async ({ page }) => {
  await openSeq(page);
  // SequenceEditor is a script-level const, so replace its method by name.
  await page.evaluate("window.__previews = []; SequenceEditor.previewPad = function(p) { window.__previews.push(p); }");
  const pad = await firstRowPad(page);
  await focusCell(page, pad, 1, 0);
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowUp');
  expect(await page.evaluate('window.__previews.length')).toBe(0);
  await page.keyboard.press('Space');
  expect(await page.evaluate('window.__previews')).toEqual([pad]);
});

test('in a sequence tab on the main page the grid keys work and Space plays only the row pad', async ({ page }) => {
  await page.goto('/');
  await page.locator('#file-nav .browser-entry', { hasText: 'test.seq' }).click();
  await page.locator('#detail-panel #seq-step-grid .step-cell').first().waitFor();
  await page.evaluate("window.__previews = []; SequenceEditor.previewPad = function(p) { window.__previews.push(p); }; window.__pads = 0; document.querySelectorAll('.pad-btn').forEach(function(b) { b.addEventListener('click', function() { window.__pads++; }); });");
  const pad = await firstRowPad(page);
  await focusCell(page, pad, 1, 0);
  await page.keyboard.press('ArrowRight');
  expect(await cursor(page)).toMatchObject({ pad: String(pad), step: '1' });
  await page.keyboard.press('Space');
  expect(await page.evaluate('window.__previews')).toEqual([pad]);
  expect(await page.evaluate('window.__pads')).toBe(0);
});

test('the Sequencer page has a Main page link at the left of the top bar', async ({ page }) => {
  await openSeq(page);
  const link = page.locator('.app-header a#seq-home-link');
  await expect(link).toHaveText('Main page');
  const linkBox = (await link.boundingBox())!;
  const titleBox = (await page.locator('.app-header h1').boundingBox())!;
  expect(linkBox.x).toBeLessThan(titleBox.x);
  await link.click();
  await expect(page).toHaveURL(/\/$/);
  await page.locator('#file-nav').waitFor();
});

test('Alt+M on the Sequencer page goes to the main page, also from the grid', async ({ page }) => {
  await openSeq(page);
  await page.locator('#seq-step-grid .step-cell').first().focus();
  await page.keyboard.press('Alt+m');
  await expect(page).toHaveURL(/\/$/);
  await page.locator('#file-nav').waitFor();
});
