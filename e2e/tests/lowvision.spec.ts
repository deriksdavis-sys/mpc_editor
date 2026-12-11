import { test, expect, Page } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import os from 'os';
import { setWorkspace } from './helpers';

// Low-vision mode (Task 3). The server keeps settings in the user's real
// database, so afterAll puts low-vision mode back to its default (on, 28 px).

const SEQ_FIXTURE = path.resolve(__dirname, '..', '..', 'testdata', 'seq', 'Sequence01.SEQ');

let workspace: string;
let seqPath: string;

async function setLowVision(page: Page, on: boolean, size: number): Promise<void> {
  const form: Record<string, string> = { lowvision_size: String(size) };
  if (on) form.lowvision = 'on';
  const res = await page.request.post('/settings/save', { form });
  expect(res.ok()).toBeTruthy();
}

async function openSequence(page: Page): Promise<void> {
  await page.goto('/sequence?path=' + encodeURIComponent(seqPath));
  await page.locator('#seq-step-grid').waitFor();
}

test.beforeAll(async () => {
  // Fixed folder name: the page shows the file path, and the screenshot
  // baseline must not change from run to run.
  workspace = path.join(os.tmpdir(), 'mpc-e2e-lowvision');
  fs.rmSync(workspace, { recursive: true, force: true });
  fs.mkdirSync(workspace, { recursive: true });
  seqPath = path.join(workspace, 'Sequence01.SEQ');
  fs.copyFileSync(SEQ_FIXTURE, seqPath);
});

test.afterAll(async ({ request }) => {
  await request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '28' } });
  fs.rmSync(workspace, { recursive: true, force: true });
});

test('low-vision at 72px has no page side-scroll', async ({ page }) => {
  await setWorkspace(page, workspace);
  await setLowVision(page, true, 72);
  await openSequence(page);

  await expect(page.locator('body')).toHaveClass(/\blv\b/);

  const pageFits = await page.evaluate(
    () => document.documentElement.scrollWidth <= window.innerWidth);
  expect(pageFits, 'page scrolls sideways').toBeTruthy();

  const gridScrollsItself = await page.evaluate(() => {
    const el = document.getElementById('seq-grid-scroll')!;
    return el.scrollWidth > el.clientWidth;
  });
  expect(gridScrollsItself, 'step grid does not scroll inside its own box').toBeTruthy();

  const titleFits = await page.evaluate(() => {
    const el = document.querySelector('.sequence-title') as HTMLElement;
    return !!el && el.scrollWidth <= el.clientWidth;
  });
  expect(titleFits, 'header title is cut off').toBeTruthy();
});

test('normal mode is unchanged', async ({ page }) => {
  await setWorkspace(page, workspace);
  await setLowVision(page, false, 28);
  await page.setViewportSize({ width: 1280, height: 800 });
  await openSequence(page);
  await expect(page.locator('body')).not.toHaveClass(/\blv\b/);
  // Baseline taken on the upstream commit (no low-vision code), see Task 3.
  // Controls added later on purpose (Task 4 track picker, Task 9 MPC buttons) are hidden, so the
  // rest of the page must still match upstream.
  await page.addStyleTag({
    content: '#seq-track-select, label[for="seq-track-select"], #seq-mpc-play, #seq-mpc-stop, .seq-mpc-sep' +
      ' { visibility: hidden !important; }',
  });
  await expect(page).toHaveScreenshot('sequence-normal-mode.png', { fullPage: true, maxDiffPixels: 50 });
});

// Review focus 3: a file caught half-written by the live view shows a
// message, and the grid comes back when the file is complete again.
test('live view recovers after a part-written file', async ({ page }) => {
  await setWorkspace(page, workspace);
  await setLowVision(page, true, 28);
  await openSequence(page);
  const full = fs.readFileSync(seqPath);
  await page.waitForTimeout(1500); // first poll takes the baseline
  try {
    fs.writeFileSync(seqPath, full.subarray(0, 10));
    await expect(page.locator('#sequence-grid .sequence-error')).toBeVisible({ timeout: 5000 });
    await expect(page.locator('script[src*="lowvision.js"]')).toHaveCount(1);
    fs.writeFileSync(seqPath, full);
    await expect(page.locator('#seq-step-grid')).toBeVisible({ timeout: 5000 });
  } finally {
    fs.writeFileSync(seqPath, full);
  }
});
