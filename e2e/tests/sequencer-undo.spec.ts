import { test, expect, Page } from '@playwright/test';
import * as fs from 'fs';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace, quietMidiHits } from './helpers';

// Ctrl+Z on the sequence page, and Bulk Edit of a Ctrl+click selection.

let workspace: string;
let seqPath: string;

test.beforeEach(async ({ page }) => {
  await quietMidiHits(page);
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
  const res = await page.request.post('/sequence/new', { multipart: { name: 'UNDO', dir: workspace } });
  expect(res.ok()).toBeTruthy();
  seqPath = (await res.json()).seq_abs;
  await page.goto('/sequence?path=' + encodeURIComponent(seqPath));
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

async function settle(page: Page): Promise<void> {
  await page.waitForLoadState('networkidle');
}

async function draw(page: Page, pad: number, steps: number[]): Promise<void> {
  await page.locator('.seq-pen-btn--draw').click();
  for (const s of steps) {
    await cell(page, pad, s).click();
    await expect(cell(page, pad, s)).toHaveClass(/step-active/);
    await settle(page);
  }
}

const banner = (page: Page) => page.locator('#lv-banner');

test.describe('undo', () => {
  test('Ctrl+Z undoes a whole drag stroke and says what it undid', async ({ page }) => {
    await page.locator('.seq-pen-btn--draw').click();
    const pad = await rowPad(page);
    const a = (await cell(page, pad, 0).boundingBox())!;
    const d = (await cell(page, pad, 3).boundingBox())!;
    await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
    await page.mouse.down();
    await page.mouse.move(d.x + d.width / 2, d.y + d.height / 2, { steps: 12 });
    await page.mouse.up();
    await expect(cell(page, pad, 3)).toHaveClass(/step-active/);
    await settle(page);
    await page.keyboard.press('Control+z');
    for (const s of [0, 1, 2, 3]) await expect(cell(page, pad, s)).not.toHaveClass(/step-active/);
    await expect(banner(page)).toHaveText('Undone: 4 notes drawn');
  });

  test('Ctrl+Z goes back one change at a time, also from the grid cursor', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [0, 5]);
    await cell(page, pad, 9).focus();
    await page.keyboard.press('Control+z');
    await expect(cell(page, pad, 5)).not.toHaveClass(/step-active/);
    await expect(cell(page, pad, 0)).toHaveClass(/step-active/);
    await settle(page);
    await page.keyboard.press('Control+z');
    await expect(cell(page, pad, 0)).not.toHaveClass(/step-active/);
  });

  test('Ctrl+Z with an empty list says Nothing to undo', async ({ page }) => {
    await page.keyboard.press('Control+z');
    await expect(banner(page)).toHaveText('Nothing to undo');
  });

  test('Ctrl+Z in the tempo box does not undo notes', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [2]);
    await page.locator('#seq-bpm-input').focus();
    await page.keyboard.press('Control+z');
    await page.waitForTimeout(400);
    await expect(cell(page, pad, 2)).toHaveClass(/step-active/);
  });

  test('a change from outside the editor clears the undo list', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [2]);
    fs.appendFileSync(seqPath, Buffer.from([0]));
    await page.keyboard.press('Control+z');
    await expect(banner(page)).toHaveText('Undo list cleared: the file changed outside the editor');
  });
});

test.describe('selection and Bulk Edit', () => {
  test('Ctrl+click in Draw selects; right-click on a selected note opens Bulk Edit for all', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [0, 1, 2]);
    await cell(page, pad, 0).click({ modifiers: ['Control'] });
    await cell(page, pad, 2).click({ modifiers: ['Control'] });
    await expect(page.locator('#seq-sel-hint')).toHaveText('2 notes selected – right-click one to edit all');
    await cell(page, pad, 2).click({ button: 'right' });
    await expect(page.locator('#seq-event-detail')).toBeVisible();
    await expect(page.locator('.seq-event-detail-title')).toHaveText('Bulk Edit (2 events)');
    await expect(cell(page, pad, 2)).toHaveClass(/step-active/); // not erased
    await page.locator('#seq-detail-vel').evaluate((el: HTMLInputElement) => { el.value = '50'; });
    await page.locator('#seq-event-detail button', { hasText: 'Save' }).click();
    await expect(cell(page, pad, 0)).toHaveAttribute('data-vel', '50');
    await expect(cell(page, pad, 2)).toHaveAttribute('data-vel', '50');
    await expect(cell(page, pad, 1)).not.toHaveAttribute('data-vel', '50');
    await expect(page.locator('#seq-sel-hint')).toBeHidden();
  });

  test('Draw: right-click on a note that is not selected erases it', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [0, 1]);
    await cell(page, pad, 0).click({ modifiers: ['Control'] });
    await cell(page, pad, 1).click({ button: 'right' });
    await expect(cell(page, pad, 1)).not.toHaveClass(/step-active/);
    await expect(page.locator('#seq-event-detail')).toBeHidden();
  });

  test('Ctrl+Space selects the note under the cursor and Enter opens Bulk Edit', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [0, 1]);
    await page.locator('.seq-pen-btn--off').click();
    await cell(page, pad, 0).focus();
    await page.keyboard.press('Control+Space');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('Control+Space');
    await expect(page.locator('#seq-sel-hint')).toContainText('2 notes selected');
    await page.keyboard.press('Enter');
    await expect(page.locator('.seq-event-detail-title')).toHaveText('Bulk Edit (2 events)');
  });

  test('Escape ends the selection', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [0]);
    await cell(page, pad, 0).click({ modifiers: ['Control'] });
    await expect(page.locator('#seq-sel-hint')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('#seq-sel-hint')).toBeHidden();
    await expect(cell(page, pad, 0)).not.toHaveClass(/step-selected/);
  });

  test('Off: right-click on a note opens Event Details', async ({ page }) => {
    const pad = await rowPad(page);
    await draw(page, pad, [4]);
    await page.locator('.seq-pen-btn--off').click();
    await cell(page, pad, 4).click({ button: 'right' });
    await expect(page.locator('.seq-event-detail-title')).toHaveText('Event Details');
  });
});
