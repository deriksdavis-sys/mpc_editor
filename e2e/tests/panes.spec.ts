import { test, expect, Page } from '@playwright/test';
import path from 'path';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace } from './helpers';

// Every pane can be resized (drag line or bottom edge) and stacked WAV
// sections can fold. Sizes and folds are remembered (localStorage).

let workspace: string;

test.beforeEach(async ({ page }) => {
  workspace = await setupWorkspace();
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto('/');
  await page.evaluate(() => {
    for (const k of Object.keys(localStorage)) if (k.startsWith('pane:')) localStorage.removeItem(k);
  });
});

test.afterEach(async () => {
  await cleanupWorkspace(workspace);
});

async function open(page: Page, name: string, ready: string): Promise<void> {
  await page.locator('#file-nav .browser-entry', { hasText: name }).first().click();
  await page.locator(ready).first().waitFor();
}

async function drag(page: Page, sel: string, dx: number, dy: number): Promise<void> {
  const box = (await page.locator(sel).boundingBox())!;
  const x = box.x + box.width / 2, y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + dx / 2, y + dy / 2, { steps: 4 });
  await page.mouse.move(x + dx, y + dy, { steps: 4 });
  await page.mouse.up();
}

const PGM_LINE = '#detail-panel .pane-split[data-split="pgm"]';

async function padShare(page: Page): Promise<number> {
  return page.evaluate(() => {
    const pads = document.querySelector('#detail-panel .pad-section') as HTMLElement;
    const grid = document.querySelector('#detail-panel .editor-layout') as HTMLElement;
    return pads.getBoundingClientRect().width / grid.getBoundingClientRect().width;
  });
}

async function gridWidth(page: Page): Promise<number> {
  return page.locator('#detail-panel .editor-layout').evaluate(el => el.getBoundingClientRect().width);
}

test('program: dragging the line between pad grid and settings resizes and is remembered', async ({ page }) => {
  await open(page, 'test.pgm', PGM_LINE);
  const before = await padShare(page);
  await drag(page, PGM_LINE, 120, 0);
  const after = await padShare(page);
  expect(after - before).toBeCloseTo(120 / (await gridWidth(page)), 1);
  await page.reload();
  await page.locator(PGM_LINE).waitFor();
  expect(await padShare(page)).toBeCloseTo(after, 2);
});

test('program: double-click on the line resets it', async ({ page }) => {
  await open(page, 'test.pgm', PGM_LINE);
  const before = await padShare(page);
  await drag(page, PGM_LINE, 150, 0);
  await page.locator(PGM_LINE).dblclick();
  expect(await padShare(page)).toBeCloseTo(before, 2);
  expect(await page.evaluate(() => localStorage.getItem('pane:pgm'))).toBeNull();
});

test('program: ArrowRight moves the line by 2%', async ({ page }) => {
  await open(page, 'test.pgm', PGM_LINE);
  const line = page.locator(PGM_LINE);
  await expect(line).toHaveAttribute('tabindex', '0');
  await expect(line).toHaveAttribute('role', 'separator');
  await line.focus();
  await page.keyboard.press('ArrowRight');
  const first = await padShare(page);
  await page.keyboard.press('ArrowRight');
  expect((await padShare(page)) - first).toBeCloseTo(0.02, 2);
});

test('program: a stored size outside 25-75% is ignored', async ({ page }) => {
  await open(page, 'test.pgm', PGM_LINE);
  const def = await padShare(page);
  await page.evaluate(() => localStorage.setItem('pane:pgm', '90'));
  await page.reload();
  await page.locator(PGM_LINE).waitFor();
  expect(await padShare(page)).toBeCloseTo(def, 2);
});

const WAV_EDGE = '#detail-panel .pane-edge[data-resize-height="wav-wave"]';

async function waveHeights(page: Page): Promise<{ box: number; canvas: number }> {
  return page.evaluate(() => {
    const box = document.querySelector('#detail-panel .wav-waveform-container') as HTMLElement;
    const canvas = document.getElementById('wav-waveform-canvas') as HTMLCanvasElement;
    return { box: box.clientHeight, canvas: canvas.height };
  });
}

test('WAV: dragging the bottom edge makes the waveform taller, sharp, and remembered', async ({ page }) => {
  await open(page, 'chh.wav', WAV_EDGE);
  const before = await waveHeights(page);
  await drag(page, WAV_EDGE, 0, 100);
  const after = await waveHeights(page);
  expect(after.box - before.box).toBeGreaterThan(90);
  expect(after.box - before.box).toBeLessThan(110);
  await expect.poll(async () => (await waveHeights(page)).canvas).toBe(after.box);
  await page.reload();
  await page.locator(WAV_EDGE).waitFor();
  await expect.poll(async () => (await waveHeights(page)).box).toBe(after.box);
  await expect.poll(async () => (await waveHeights(page)).canvas).toBe(after.box);
});

test('WAV: a tab opened again by its tab button has the edge', async ({ page }) => {
  await open(page, 'chh.wav', WAV_EDGE);
  await open(page, 'myLoop.wav', '#detail-panel .detail-wav[data-rel-path*="myLoop"]');
  await page.locator('#detail-tabs .detail-tab', { hasText: 'chh' }).click();
  await page.locator('#detail-panel .detail-wav[data-rel-path*="chh"]').waitFor();
  await expect(page.locator(WAV_EDGE)).toBeVisible();
  await expect(page.locator(WAV_EDGE)).toHaveAttribute('tabindex', '0');
});

const INFO = '#detail-panel [data-fold="wav-audio-info"]';

test('WAV: folding Audio Info hides its rows, keeps the heading, and is remembered', async ({ page }) => {
  await open(page, 'chh.wav', INFO);
  const btn = page.locator(`${INFO} .fold-btn`);
  await expect(btn).toHaveAttribute('aria-expanded', 'true');
  await btn.click();
  await expect(btn).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator(`${INFO} h3`)).toBeVisible();
  await expect(page.locator(`${INFO} .detail-row`).first()).toBeHidden();
  await page.reload();
  await page.locator(INFO).waitFor();
  await expect(page.locator(`${INFO} .detail-row`).first()).toBeHidden();
  await page.locator(`${INFO} .fold-btn`).focus();
  await page.keyboard.press('Enter');
  await expect(page.locator(`${INFO} .detail-row`).first()).toBeVisible();
});

test('tags stay folded after adding a tag', async ({ page }) => {
  await open(page, 'chh.wav', '#tags-section .fold-btn');
  await page.locator('#tags-section .fold-btn').click();
  await expect(page.locator('#tags-section .tag-input')).toBeHidden();
  await page.locator('#tags-section .tag-input').evaluate((el: HTMLInputElement) => { el.value = 'kick'; });
  await page.locator('#tags-section').evaluate(el => {
    const b = Array.from(el.querySelectorAll('button')).find(x => x.textContent!.trim() === 'Add') as HTMLButtonElement;
    b.click();
  });
  await expect(page.locator('#tags-section .tag-chip', { hasText: 'kick' })).toBeAttached({ timeout: 5000 });
  await expect(page.locator('#tags-section .fold-btn')).toHaveAttribute('aria-expanded', 'false');
  await expect(page.locator('#tags-section .tag-input')).toBeHidden();
});

test('slicer: dragging the bottom edge makes the waveform taller and sharp', async ({ page }) => {
  await page.goto('/slicer');
  await page.locator('#load-wav-path').fill(path.join(workspace, 'myLoop.wav'));
  await page.locator('button', { hasText: 'Load' }).click();
  const edge = '.pane-edge[data-resize-height="slicer-wave"]';
  await page.locator(edge).waitFor();
  const h = () => page.evaluate(() => {
    const c = document.getElementById('waveform-canvas') as HTMLCanvasElement;
    return { box: c.parentElement!.clientHeight, canvas: c.height };
  });
  const before = await h();
  await drag(page, edge, 0, 80);
  const after = await h();
  expect(after.box - before.box).toBeGreaterThan(70);
  expect(after.canvas).toBe(after.box);
});
