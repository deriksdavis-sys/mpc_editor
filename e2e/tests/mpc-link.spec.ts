import { test, expect, Page } from '@playwright/test';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace } from './helpers';

// Pad hits from the MPC move the editor's focus: the pad becomes the selected
// and armed pad; the next Enter on a WAV loads it to that pad. A "Play sound"
// box in the top bar makes the computer play the pad too.

let workspace: string;

test.beforeEach(async ({ page }) => {
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
  await page.goto('/');
  await page.locator('#file-nav .browser-entry', { hasText: 'test.pgm' }).click();
  await page.locator('#detail-panel .pad-btn').first().waitFor();
});

test.afterEach(async () => {
  await cleanupWorkspace(workspace);
});

type Hit = { note: number; velocity: number; pad: number; label: string; seqPad: number; seqLabel: string };
const hitFor = (pad: number, label: string, note = 40): Hit =>
  ({ note, velocity: 100, pad, label, seqPad: pad, seqLabel: label });

async function hit(page: Page, h: Hit): Promise<void> {
  await page.evaluate((h) => (window as any).MpcLink.hit(h), h);
}

const pad = (page: Page, i: number) => page.locator(`#detail-panel .pad-btn[data-pad-index="${i}"]`);
const status = (page: Page) => page.locator('#mpc-armed');
const banner = (page: Page) => page.locator('#lv-banner');

async function focusWav(page: Page): Promise<void> {
  await page.locator('#file-nav .browser-entry', { hasText: 'chh.wav' }).first().focus();
}

test('the top bar has a Play sound box, off at first and remembered', async ({ page }) => {
  const box = page.locator('#mpc-sound');
  await expect(box).toBeVisible();
  await expect(box).not.toBeChecked();
  await box.check();
  await page.reload();
  await expect(page.locator('#mpc-sound')).toBeChecked();
});

test('a pad hit selects and arms the pad; the keyboard focus stays in the file list', async ({ page }) => {
  await focusWav(page);
  await hit(page, hitFor(2, 'A3'));
  await expect(pad(page, 2)).toHaveClass(/selected/);
  await expect(pad(page, 2)).toHaveClass(/armed/);
  await expect(status(page)).toHaveText('Next Enter loads to A3, layer 1');
  await expect(page.locator('#file-nav .browser-entry', { hasText: 'chh.wav' }).first()).toBeFocused();
});

test('a hit on a pad in another bank changes the bank', async ({ page }) => {
  await hit(page, hitFor(20, 'B5'));
  await expect(pad(page, 20)).toHaveClass(/selected/);
  await expect(page.locator('.bank-tab.active')).toContainText('Bank B');
});

test('a note that no pad has selects nothing and says so', async ({ page }) => {
  await hit(page, { note: 61, velocity: 90, pad: -1, label: '', seqPad: -1, seqLabel: '' });
  await expect(banner(page)).toHaveText('Note 61: no pad has this note. Open the same program as on the MPC.');
  await expect(status(page)).toBeHidden();
});

test('Enter on a WAV loads it to the armed pad once, then only opens', async ({ page }) => {
  await focusWav(page);
  await hit(page, hitFor(2, 'A3'));
  const loads: string[] = [];
  page.on('request', r => { if (r.url().includes('/assign/path')) loads.push(r.postData() || ''); });
  await page.keyboard.press('Enter');
  await expect(banner(page)).toHaveText(/^Loaded chh to pad A3, layer 1/);
  expect(loads).toHaveLength(1);
  expect(loads[0]).toContain('pad=2');
  expect(loads[0]).toContain('mode=layer');
  expect(loads[0]).toContain('layer=0');
  await expect(status(page)).toBeHidden();
  await expect(pad(page, 2)).toHaveClass(/has-sample/);
  await focusWav(page);
  await page.keyboard.press('Enter');
  await page.waitForTimeout(500);
  expect(loads).toHaveLength(1);
});

test('keys 1 to 4 on a pad set the load layer for all pads', async ({ page }) => {
  await pad(page, 0).focus();
  await page.keyboard.press('3');
  await hit(page, hitFor(5, 'A6'));
  await expect(status(page)).toHaveText('Next Enter loads to A6, layer 3');
  const loads: string[] = [];
  page.on('request', r => { if (r.url().includes('/assign/path')) loads.push(r.postData() || ''); });
  await focusWav(page);
  await page.keyboard.press('Enter');
  await expect(banner(page)).toHaveText(/layer 3/);
  expect(loads[0]).toContain('layer=2');
});

test('Escape disarms the pad', async ({ page }) => {
  await focusWav(page);
  await hit(page, hitFor(2, 'A3'));
  await expect(status(page)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(status(page)).toBeHidden();
  await expect(pad(page, 2)).not.toHaveClass(/armed/);
});

test('with Play sound on, a hit also plays the pad', async ({ page }) => {
  // AudioPlayer is a const global, not a window property.
  await page.evaluate('window.__padPlays = []; AudioPlayer.playAllPadLayers = function(i) { window.__padPlays.push(i); };');
  await hit(page, hitFor(2, 'A3'));
  expect(await page.evaluate(() => (window as any).__padPlays.length)).toBe(0);
  await page.locator('#mpc-sound').check();
  await hit(page, hitFor(2, 'A3'));
  expect(await page.evaluate(() => (window as any).__padPlays)).toEqual([2]);
});

test('hits arrive from the editor through /api/midi/hits', async ({ page }) => {
  await page.route('**/api/midi/hits', route => route.fulfill({
    status: 200,
    headers: { 'Content-Type': 'text/event-stream' },
    body: 'retry: 3600000\n\ndata: ' + JSON.stringify(hitFor(7, 'A8')) + '\n\n',
  }));
  await page.reload();
  await page.locator('#file-nav .browser-entry', { hasText: 'test.pgm' }).click();
  await page.locator('#detail-panel .pad-btn').first().waitFor();
  await page.evaluate(() => (window as any).MpcLink.reconnect());
  await expect(pad(page, 7)).toHaveClass(/selected/);
});

test('sequence page: a hit moves the grid cursor to the pad row and opens a folded bank', async ({ page }) => {
  const res = await page.request.post('/sequence/new', { multipart: { name: 'LINK', dir: workspace } });
  const { seq_abs } = await res.json();
  await page.goto('/sequence?path=' + encodeURIComponent(seq_abs));
  await page.locator('#seq-step-grid .step-cell').first().waitFor();
  await expect(page.locator('#seq-step-grid tr.pad-row[data-pad="18"]')).toBeHidden();
  await page.locator('#seq-bpm-input').focus();
  await hit(page, hitFor(18, 'B3'));
  const row = page.locator('#seq-step-grid tr.pad-row[data-pad="18"]');
  await expect(row).toBeVisible();
  await expect(row).toHaveClass(/pad-row-hit/);
  await expect(row.locator('.step-cell[tabindex="0"]')).toHaveCount(1);
  await expect(page.locator('#seq-bpm-input')).toBeFocused();
});
