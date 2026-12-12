import { test, expect, Page } from '@playwright/test';

// The file pane can be made wider or narrower by dragging the line between
// it and the right side. The width is remembered (localStorage).

async function setLowVision(page: Page, on: boolean, size: number): Promise<void> {
  const form: Record<string, string> = { lowvision_size: String(size) };
  if (on) form.lowvision = 'on';
  expect((await page.request.post('/settings/save', { form })).ok()).toBeTruthy();
}

async function freshPage(page: Page): Promise<void> {
  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto('/');
  await page.evaluate(() => localStorage.removeItem('workspace-panel-width'));
  await page.reload();
  await page.locator('#panel-resizer').waitFor();
}

async function paneShare(page: Page): Promise<number> {
  return page.evaluate(() => {
    const aside = document.querySelector('.browser-panel') as HTMLElement;
    const layout = document.getElementById('browser-layout') as HTMLElement;
    return aside.getBoundingClientRect().width / layout.getBoundingClientRect().width;
  });
}

async function dragResizer(page: Page, dx: number): Promise<void> {
  const box = (await page.locator('#panel-resizer').boundingBox())!;
  const x = box.x + box.width / 2, y = box.y + 200;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + dx / 2, y, { steps: 4 });
  await page.mouse.move(x + dx, y, { steps: 4 });
  await page.mouse.up();
}

test.afterAll(async ({ request }) => {
  await request.post('/settings/save', { form: { lowvision: 'on', lowvision_size: '28' } });
});

test('low-vision: pane starts at 28% and shows a resize pointer', async ({ page }) => {
  await setLowVision(page, true, 28);
  await freshPage(page);
  expect(await paneShare(page)).toBeCloseTo(0.28, 2);
  const cursor = await page.locator('#panel-resizer').evaluate(el => getComputedStyle(el).cursor);
  expect(cursor).toBe('col-resize');
});

test('low-vision: dragging the line resizes the pane and is remembered', async ({ page }) => {
  await setLowVision(page, true, 28);
  await freshPage(page);
  const before = await paneShare(page);
  await dragResizer(page, 196);
  const after = await paneShare(page);
  expect(after - before).toBeCloseTo(196 / 1400, 2);
  await page.reload();
  await page.locator('#panel-resizer').waitFor();
  // The stored width is applied on the next frame and then animates in.
  await expect.poll(async () => Math.abs((await paneShare(page)) - after), { timeout: 2000 }).toBeLessThan(0.005);
});

test('the pane cannot be dragged below 15% or above 60%', async ({ page }) => {
  await setLowVision(page, true, 28);
  await freshPage(page);
  await dragResizer(page, -1000);
  expect(await paneShare(page)).toBeCloseTo(0.15, 2);
  await dragResizer(page, 2000);
  expect(await paneShare(page)).toBeCloseTo(0.60, 2);
});

test('normal mode: dragging the line resizes the pane too', async ({ page }) => {
  await setLowVision(page, false, 28);
  await freshPage(page);
  const before = await paneShare(page);
  await dragResizer(page, 140);
  expect((await paneShare(page)) - before).toBeCloseTo(140 / 1400, 2);
});

test('the line is hidden while the pane is folded', async ({ page }) => {
  await setLowVision(page, true, 28);
  await freshPage(page);
  await page.locator('#panel-collapse-btn').click();
  await expect(page.locator('#panel-resizer')).toBeHidden();
  await page.locator('#panel-collapse-btn').click();
  await expect(page.locator('#panel-resizer')).toBeVisible();
});
