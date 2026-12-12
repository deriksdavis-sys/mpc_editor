import { test, expect, Page } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace, openProgram } from './helpers';
import { CARD_DIR } from '../card-dir';

// Get from MPC / Send to MPC. The server runs with MPC_CARD_DIR=CARD_DIR
// (playwright.config.ts), so that folder is "the card": always present,
// never ejected, and no MPC buttons are pressed.

let workspace: string;

function resetCard(): void {
  fs.rmSync(CARD_DIR, { recursive: true, force: true });
  fs.mkdirSync(CARD_DIR, { recursive: true });
}

async function panelDone(page: Page): Promise<void> {
  await expect(page.locator('#card-summary')).toContainText('Done.', { timeout: 15_000 });
}

test.beforeEach(async ({ page }) => {
  resetCard();
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
});

test.afterEach(async ({ request }) => {
  await request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '28' } });
  await cleanupWorkspace(workspace);
});

test('Get from MPC copies a new card file into the workspace', async ({ page }) => {
  // A new name each run: the last-sync record stays in the database.
  const name = `E2E${Date.now()}.SEQ`;
  fs.writeFileSync(path.join(CARD_DIR, name), 'from the card');

  await page.goto('/');
  await page.locator('#card-get-btn').click();

  const panel = page.locator('#card-panel');
  await expect(panel).toBeVisible();
  await expect(panel).toHaveAttribute('role', 'status');
  await expect(page.locator('#card-steps li').first()).toHaveText('Hands off the MPC until this says "Done".');
  await panelDone(page);
  expect(fs.readFileSync(path.join(workspace, name), 'utf8')).toBe('from the card');

  await page.locator('#card-close-btn').click();
  await expect(panel).toBeHidden();
});

test('Send label names the open program and its samples', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await page.goto('/');
  await expect(page.locator('#card-send-label')).toHaveText(/^test\.pgm \+ \d+ samples?$/);
});

test('Send label asks for a program when none is open', async ({ page }) => {
  await page.request.post('/program/new');
  await page.goto('/');
  await expect(page.locator('#card-send-label')).toHaveText('No program is open.');
});

test('Send copies the open program to the card', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await page.goto('/');
  await page.locator('#card-send-btn').click();
  await panelDone(page);
  expect(fs.existsSync(path.join(CARD_DIR, 'test.pgm'))).toBeTruthy();
  await expect(page.locator('#card-summary')).toContainText('On the MPC: LOAD the program, then on MAIN choose it for the track.');
});

test('Send conflict lists the files; Cancel leaves the card unchanged', async ({ page }) => {
  // A card file with no last-sync record counts as changed on the MPC.
  fs.writeFileSync(path.join(CARD_DIR, 'test.pgm'), 'changed on the MPC');
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await page.goto('/');
  await page.locator('#card-send-btn').click();

  await expect(page.locator('#card-conflicts')).toBeVisible({ timeout: 15_000 });
  await expect(page.locator('#card-conflicts')).toContainText('Replace these on the card?');
  await expect(page.locator('#card-conflict-list li')).toHaveText(['test.pgm']);
  // The safe answer has the focus: one Enter press must not replace MPC work.
  await expect(page.locator('#card-cancel-btn')).toBeFocused();
  await page.keyboard.press('Enter');

  await panelDone(page);
  await expect(page.locator('#card-summary')).toContainText('Nothing was sent.');
  expect(fs.readFileSync(path.join(CARD_DIR, 'test.pgm'), 'utf8')).toBe('changed on the MPC');
});

test('sequence page has a Send to MPC button', async ({ page }) => {
  const seq = fs.readdirSync(workspace).find(f => /\.seq$/i.test(f));
  test.skip(!seq, 'no sequence in testdata');
  await page.goto('/sequence?path=' + encodeURIComponent(path.join(workspace, seq!)));
  await expect(page.locator('#seq-card-send')).toBeVisible();
});

test('low-vision at 72px: the progress panel fits the window', async ({ page }) => {
  await page.request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '72' } });
  fs.writeFileSync(path.join(CARD_DIR, `E2E${Date.now()}.SEQ`), 'x');
  await page.goto('/');
  await page.locator('#card-get-btn').click();
  await panelDone(page);

  const problems = await page.evaluate(() => {
    const out: string[] = [];
    const panel = document.getElementById('card-panel')!;
    const w = window.innerWidth;
    const p = panel.getBoundingClientRect();
    if (p.left < -1 || p.right > w + 1) out.push(`panel left ${p.left} right ${p.right} (window ${w})`);
    if (panel.scrollWidth > panel.clientWidth + 1) out.push('panel scrolls sideways');
    for (const el of Array.from(panel.querySelectorAll('*')) as HTMLElement[]) {
      const r = el.getBoundingClientRect();
      if (r.width === 0) continue;
      if (r.right > p.right + 1) out.push(`${el.tagName} "${el.textContent!.trim().slice(0, 20)}" past the panel edge`);
      if (el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX !== 'visible') {
        out.push(`${el.tagName} "${el.textContent!.trim().slice(0, 20)}" cut off`);
      }
    }
    return out;
  });
  expect(problems).toEqual([]);
});
