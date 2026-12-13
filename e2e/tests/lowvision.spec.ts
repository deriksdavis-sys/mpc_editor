import { test, expect, Page } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import os from 'os';
import { setWorkspace, setupWorkspace, cleanupWorkspace, scanWorkspace, waitForHtmxOrTimeout } from './helpers';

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

// offScreen lists visible elements that reach past the left or right edge
// of the window, outside any box that scrolls (or clips) on its own, such as
// the step grid's box. It does not use the page's scroll width: body.lv has
// overflow-x hidden, so the page never scrolls and the width always "fits".
async function offScreen(page: Page): Promise<string[]> {
  return page.evaluate(() => {
    const w = window.innerWidth;
    const out: string[] = [];
    const ownBox = (el: Element): boolean => {
      for (let a = el.parentElement; a && a !== document.body; a = a.parentElement) {
        const ox = getComputedStyle(a).overflowX;
        if (ox === 'auto' || ox === 'scroll' || ox === 'hidden' || ox === 'clip') return true;
      }
      return false;
    };
    for (const el of Array.from(document.body.querySelectorAll('*'))) {
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      const cs = getComputedStyle(el);
      if (cs.visibility === 'hidden' || cs.display === 'none' || cs.position === 'fixed') continue;
      if ((r.right > w + 1 || r.left < -1) && !ownBox(el)) {
        out.push(`${el.tagName.toLowerCase()}${el.id ? '#' + el.id : ''}.${(el as HTMLElement).className} ` +
          `left ${Math.round(r.left)} right ${Math.round(r.right)} (window ${w})`);
      }
    }
    return out;
  });
}

// clippedText lists elements under selector whose own text is cut off
// (wider than the element, with overflow hidden or clip).
async function clippedText(page: Page, selector: string): Promise<string[]> {
  return page.evaluate((sel) => {
    const out: string[] = [];
    for (const root of Array.from(document.querySelectorAll(sel))) {
      for (const el of [root, ...Array.from(root.querySelectorAll('*'))] as HTMLElement[]) {
        const hasText = Array.from(el.childNodes).some(n => n.nodeType === 3 && n.textContent!.trim() !== '');
        if (!hasText || el.clientWidth === 0) continue;
        const ox = getComputedStyle(el).overflowX;
        if ((ox === 'hidden' || ox === 'clip') && el.scrollWidth > el.clientWidth + 1) {
          out.push(`${el.tagName.toLowerCase()}.${el.className} "${el.textContent!.trim().slice(0, 30)}"`);
        }
      }
    }
    return out;
  }, selector);
}

test('low-vision at 72px has no page side-scroll', async ({ page }) => {
  await setWorkspace(page, workspace);
  await setLowVision(page, true, 72);
  await openSequence(page);

  await expect(page.locator('body')).toHaveClass(/\blv\b/);

  // The measure must be able to fail: a too-wide element outside the grid is found.
  await page.evaluate(() => {
    const d = document.createElement('div');
    d.id = 'lv-test-wide';
    d.style.width = '4000px';
    d.style.height = '10px';
    document.querySelector('.sequence-content')!.prepend(d);
  });
  expect((await offScreen(page)).some(x => x.includes('lv-test-wide')), 'offScreen misses a 4000px element').toBeTruthy();
  await page.evaluate(() => document.getElementById('lv-test-wide')!.remove());

  expect(await offScreen(page), 'elements past the window edge (cannot be reached)').toEqual([]);

  const gridScrollsItself = await page.evaluate(() => {
    const el = document.getElementById('seq-grid-scroll')!;
    return el.scrollWidth > el.clientWidth;
  });
  expect(gridScrollsItself, 'step grid does not scroll inside its own box').toBeTruthy();

  expect(await clippedText(page, '.sequence-header, .app-header'), 'header text cut off').toEqual([]);
});

test('low-vision at 72px: program page header and pad grid fit', async ({ page }) => {
  const pgmWs = await setupWorkspace();
  try {
    await setWorkspace(page, pgmWs);
    await setLowVision(page, true, 72);
    await scanWorkspace(page);
    await page.goto('/');
    const pgmEntry = page.locator('#file-nav .browser-entry', { hasText: '.pgm' }).first();
    const htmxDone = waitForHtmxOrTimeout(page);
    await pgmEntry.click();
    await htmxDone;
    await page.locator('.pad-btn').first().waitFor();

    expect(await offScreen(page), 'elements past the window edge (cannot be reached)').toEqual([]);
    expect(await clippedText(page, '.app-header, #pad-grid'), 'header or pad text cut off').toEqual([]);
  } finally {
    await cleanupWorkspace(pgmWs);
  }
});

test('normal mode is unchanged', async ({ page }) => {
  await setWorkspace(page, workspace);
  await setLowVision(page, false, 28);
  // No program is chosen on the page, so the rows come from the session's
  // program; a new blank one keeps them the same whatever ran before.
  expect((await page.request.post('/program/new')).ok()).toBeTruthy();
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
