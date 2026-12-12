import { test, expect, Page } from '@playwright/test';
import path from 'path';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace, openProgram } from './helpers';

// The sample (WAV) screen shows the pads of the program open in the editor,
// below the wave display, so samples can be dragged onto pads there.

let workspace: string;

async function openWav(page: Page, name: string): Promise<void> {
  await page.goto('/');
  await page.locator('#file-nav .browser-entry', { hasText: name }).first().click();
  await page.locator('.detail-wav').waitFor();
}

test.beforeEach(async ({ page }) => {
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
});

test.afterEach(async ({ request }) => {
  await request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '28' } });
  await cleanupWorkspace(workspace);
});

test('pads of the open program sit below the wave display, above Audio Info', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await openWav(page, 'chh.wav');

  const pads = page.locator('#wav-pads .pad-btn');
  await expect(pads).toHaveCount(16);
  await expect(page.locator('#wav-pad-program')).toHaveText('test.pgm');

  const canvasBox = (await page.locator('#wav-waveform-canvas').boundingBox())!;
  const padsBox = (await page.locator('#wav-pad-grid').boundingBox())!;
  const infoBox = (await page.getByRole('heading', { name: 'Audio Info' }).boundingBox())!;
  expect(padsBox.y).toBeGreaterThan(canvasBox.y + canvasBox.height - 1);
  expect(infoBox.y).toBeGreaterThan(padsBox.y + padsBox.height - 1);
});

test('bank buttons switch to the other 16 pads', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await openWav(page, 'chh.wav');

  // Pads are laid out like the MPC (13-16 on top), so compare the sorted set.
  const indexes = async () => (await page.locator('#wav-pads .pad-btn')
    .evaluateAll(els => els.map(e => Number(e.getAttribute('data-pad-index'))))).sort((x, y) => x - y);
  const range = (from: number) => Array.from({ length: 16 }, (_, i) => from + i);
  expect(await indexes()).toEqual(range(0));
  await page.locator('#wav-pads .wav-bank-btn', { hasText: 'Bank B' }).click();
  await expect.poll(indexes).toEqual(range(16));
  await expect(page.locator('#wav-pads .wav-bank-btn', { hasText: 'Bank B' })).toHaveClass(/active/);
  await expect(page.locator('#wav-pads .pad-btn')).toHaveCount(16);
});

test('dragging a sample from the file pane onto an empty pad assigns it and says it was saved', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await openWav(page, 'chh.wav');

  const empty = page.locator('#wav-pads .pad-btn:not(.has-sample)').first();
  const index = await empty.getAttribute('data-pad-index');

  await page.locator('#file-nav .browser-entry', { hasText: 'myLoop.wav' }).first()
    .dragTo(page.locator(`#wav-pads .pad-btn[data-pad-index="${index}"]`));

  const pad = page.locator(`#wav-pads .pad-btn[data-pad-index="${index}"]`);
  await expect(pad).toHaveClass(/has-sample/);
  await expect(pad).toContainText('myLoop');
  const label = String.fromCharCode(65 + Math.floor(Number(index) / 16)) + (Number(index) % 16 + 1);
  await expect(page.locator('#wav-pads-status')).toHaveText(`Saved: myLoop on pad ${label} in test.pgm`);
});

test('with no program file open, choosing one shows its pads', async ({ page }) => {
  await page.request.post('/program/new');
  await openWav(page, 'chh.wav');

  await expect(page.locator('#wav-pads-choose')).toBeVisible();
  await expect(page.locator('#wav-pads .pad-btn')).toHaveCount(0);
  await page.locator('#wav-pads-picker button', { hasText: 'test.pgm' }).click();

  await expect(page.locator('#wav-pads .pad-btn')).toHaveCount(16);
  await expect(page.locator('#wav-pad-program')).toHaveText('test.pgm');
});

test('Change opens another program and shows its pads', async ({ page }) => {
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await openWav(page, 'chh.wav');

  await page.locator('#wav-pads button', { hasText: 'Change' }).click();
  await page.locator('#wav-pads-picker button', { hasText: 'chromatic.pgm' }).click();

  await expect(page.locator('#wav-pad-program')).toHaveText('chromatic.pgm');
  await expect(page.locator('#wav-pads .pad-btn')).toHaveCount(16);
  // The wave display is not reloaded: only the pad layout changes.
  await expect(page.locator('#wav-waveform-canvas')).toBeVisible();
});

test('low-vision 72px: pad layout text is not cut off', async ({ page }) => {
  await page.request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '72' } });
  await openProgram(page, path.join(workspace, 'test.pgm'));
  await page.setViewportSize({ width: 1400, height: 900 });
  await openWav(page, 'chh.wav');

  const problems = await page.evaluate(() => {
    const out: string[] = [];
    const vw = document.documentElement.clientWidth;
    document.querySelectorAll('#wav-pads button, #wav-pads span').forEach(el => {
      const r = el.getBoundingClientRect();
      if (r.width === 0) return;
      if (r.right > vw + 1 || r.left < -1) out.push('off-screen: ' + (el.textContent || '').trim());
      const h = el as HTMLElement;
      const cs = getComputedStyle(h);
      if (cs.overflow !== 'visible' && h.scrollWidth > h.clientWidth + 1 && !h.classList.contains('pad-name'))
        out.push('clipped: ' + (el.textContent || '').trim());
    });
    return out;
  });
  expect(problems).toEqual([]);
});
