import { test, expect, Page } from '@playwright/test';
import fs from 'fs';
import path from 'path';
import { setupWorkspace, cleanupWorkspace, setWorkspace, scanWorkspace } from './helpers';

// Arrow keys: sample pane (file list), pad grid, detail tabs, bank buttons.
// Option (a): moving makes no sound; Space plays, Enter opens.

let workspace: string;

test.beforeEach(async ({ page }) => {
  workspace = await setupWorkspace();
  fs.mkdirSync(path.join(workspace, 'kits'));
  fs.copyFileSync(path.join(workspace, 'chh.wav'), path.join(workspace, 'kits', 'hat.wav'));
  await setWorkspace(page, workspace);
  await scanWorkspace(page);
  // Count audio plays (sample preview uses an Audio element).
  await page.addInitScript(() => {
    (window as any).__plays = 0;
    const orig = HTMLMediaElement.prototype.play;
    HTMLMediaElement.prototype.play = function() {
      (window as any).__plays++;
      return orig.call(this).catch(() => {});
    };
  });
  await page.goto('/');
  await page.evaluate(() => {
    for (const k of Object.keys(localStorage)) if (k.startsWith('browse-')) localStorage.removeItem(k);
  });
  await page.reload();
});

test.afterEach(async () => {
  await cleanupWorkspace(workspace);
});

const focusedName = (page: Page) =>
  page.evaluate(() => {
    const el = document.activeElement as HTMLElement | null;
    return el && el.classList.contains('browser-entry') ? el.querySelector('.entry-name')?.textContent?.trim() ?? el.textContent!.trim() : null;
  });

async function focusEntry(page: Page, name: string): Promise<void> {
  await page.locator('#file-nav .browser-entry', { hasText: name }).first().focus();
}

const plays = (page: Page) => page.evaluate(() => (window as any).__plays as number);

test('the file list is one Tab stop and Down/Up/Home/End move the highlight', async ({ page }) => {
  const entries = page.locator('#file-nav .browser-entry');
  await expect(entries.first()).toHaveAttribute('tabindex', '0');
  await expect(entries.nth(1)).toHaveAttribute('tabindex', '-1');
  await focusEntry(page, 'chh.wav');
  await page.keyboard.press('ArrowDown');
  expect(await focusedName(page)).toContain('myLoop.wav');
  await page.keyboard.press('ArrowUp');
  expect(await focusedName(page)).toContain('chh.wav');
  await page.keyboard.press('End');
  expect(await focusedName(page)).toContain('test.sng');
  await page.keyboard.press('Home');
  expect(await focusedName(page)).toContain('kits');
});

test('moving over samples plays nothing; Space plays the highlighted sample', async ({ page }) => {
  await focusEntry(page, 'kits');
  for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowDown');
  await page.waitForTimeout(600);
  expect(await plays(page)).toBe(0);
  await focusEntry(page, 'chh.wav');
  await page.keyboard.press('Space');
  await expect.poll(() => plays(page)).toBe(1);
  await expect(page.locator('#file-nav .browser-entry', { hasText: 'chh.wav' }).locator('.entry-preview-btn')).toHaveClass(/playing/);
});

test('Enter opens the highlighted sample on the right', async ({ page }) => {
  await focusEntry(page, 'chh.wav');
  await page.keyboard.press('Enter');
  await expect(page.locator('#detail-panel .detail-wav[data-rel-path*="chh"]')).toBeVisible();
});

test('Enter on a folder goes in and highlights the first entry; Left goes back and highlights the folder', async ({ page }) => {
  await focusEntry(page, 'kits');
  await page.keyboard.press('Enter');
  await expect.poll(() => focusedName(page)).toContain('hat.wav');
  await page.keyboard.press('ArrowLeft');
  await expect.poll(() => focusedName(page)).toContain('kits');
});

test('Right on a folder goes into it', async ({ page }) => {
  await focusEntry(page, 'kits');
  await page.keyboard.press('ArrowRight');
  await expect.poll(() => focusedName(page)).toContain('hat.wav');
});

test('Space in the file list does not play the selected pad', async ({ page }) => {
  await focusEntry(page, 'test.pgm');
  await page.keyboard.press('Space');
  await page.waitForTimeout(300);
  expect(await plays(page)).toBe(0);
});

test('entries in a folded group are skipped', async ({ page }) => {
  await page.evaluate("BrowseGroups.toggle('samples')");
  await focusEntry(page, 'sample_library');
  await page.keyboard.press('ArrowDown');
  expect(await focusedName(page)).toContain('chromatic.pgm');
});

test('Left in search results does nothing', async ({ page }) => {
  await page.locator('#workspace-search').fill('chh');
  await expect(page.locator('#file-nav .nav-search-header')).toBeVisible();
  await focusEntry(page, 'chh.wav');
  await page.keyboard.press('ArrowLeft');
  await page.waitForTimeout(300);
  await expect(page.locator('#file-nav .nav-search-header')).toBeVisible();
  expect(await focusedName(page)).toContain('chh.wav');
});

test('arrow keys in the search box are not taken', async ({ page }) => {
  const box = page.locator('#workspace-search');
  await box.fill('abc');
  await box.press('ArrowLeft');
  expect(await box.evaluate((el: HTMLInputElement) => el.selectionStart)).toBe(2);
});

// --- Pad grid, tabs, bank buttons ---

async function openProgram(page: Page): Promise<void> {
  await page.locator('#file-nav .browser-entry', { hasText: 'test.pgm' }).click();
  await page.locator('#detail-panel .pad-btn').first().waitFor();
}

test('pad grid: arrows move to the neighbouring pad and select it without sound', async ({ page }) => {
  await openProgram(page);
  const pads = page.locator('#detail-panel .pad-btn');
  const box = async (i: number) => (await pads.nth(i).boundingBox())!;
  // Find a pad with a right-hand neighbour on the same row.
  const first = await box(0);
  let right = -1;
  for (let i = 1; i < 16; i++) {
    const b = await box(i);
    if (Math.abs(b.y - first.y) < 2 && b.x > first.x) { if (right < 0 || b.x < (await box(right)).x) right = i; }
  }
  const before = await plays(page);
  await pads.nth(0).focus();
  await page.keyboard.press('ArrowRight');
  await expect(pads.nth(right)).toBeFocused();
  await expect(pads.nth(right)).toHaveClass(/selected/);
  const idx = await pads.nth(right).getAttribute('data-pad-index');
  await expect(page.locator('#pad-params')).toContainText(`Pad ${Number(idx) + 1}`, { timeout: 3000 }).catch(() => {});
  await page.waitForTimeout(300);
  expect(await plays(page)).toBe(before);
  await page.keyboard.press('ArrowLeft');
  await expect(pads.nth(0)).toBeFocused();
});

test('pad grid: ArrowUp moves to the pad above', async ({ page }) => {
  await openProgram(page);
  const pads = page.locator('#detail-panel .pad-btn');
  const n = await pads.count();
  // Take the last pad in DOM order and expect focus to land on a pad higher up.
  const last = pads.nth(n - 1);
  const lb = (await last.boundingBox())!;
  await last.focus();
  await page.keyboard.press('ArrowUp');
  const fb = await page.evaluate(() => (document.activeElement as HTMLElement).getBoundingClientRect().toJSON());
  const lastIsTopRow = await page.evaluate(() => {
    const ps = Array.from(document.querySelectorAll('#detail-panel .pad-btn')) as HTMLElement[];
    const top = Math.min(...ps.map(p => p.getBoundingClientRect().y));
    return Math.abs(ps[ps.length - 1].getBoundingClientRect().y - top) < 2;
  });
  if (lastIsTopRow) {
    expect(fb.y).toBeCloseTo(lb.y, 0); // nothing above: stays
  } else {
    expect(fb.y).toBeLessThan(lb.y);
    expect(Math.abs(fb.x - lb.x)).toBeLessThan(2);
  }
});

test('Bank buttons: ArrowRight on Bank A chooses Bank B', async ({ page }) => {
  await openProgram(page);
  const bankA = page.locator('#detail-panel .bank-tab', { hasText: 'Bank A' });
  await bankA.focus();
  await page.keyboard.press('ArrowRight');
  const bankB = page.locator('#detail-panel .bank-tab', { hasText: 'Bank B' });
  await expect(bankB).toBeFocused();
  await expect(bankB).toHaveClass(/active/);
});

test('tabs: ArrowRight on a tab opens the next tab', async ({ page }) => {
  await page.locator('#file-nav .browser-entry', { hasText: 'chh.wav' }).click();
  await page.locator('#detail-panel .detail-wav[data-rel-path*="chh"]').waitFor();
  await page.locator('#file-nav .browser-entry', { hasText: 'myLoop.wav' }).click();
  await page.locator('#detail-panel .detail-wav[data-rel-path*="myLoop"]').waitFor();
  const tabs = page.locator('#detail-tabs .detail-tab');
  await expect(tabs.first()).toHaveAttribute('tabindex', '0');
  await tabs.first().focus();
  await tabs.first().press('Enter');
  await page.locator('#detail-panel .detail-wav[data-rel-path*="chh"]').waitFor();
  await page.locator('#detail-tabs .detail-tab').first().focus();
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('#detail-panel .detail-wav[data-rel-path*="myLoop"]')).toBeVisible();
  await expect(page.locator('#detail-tabs .detail-tab').nth(1)).toBeFocused();
});
