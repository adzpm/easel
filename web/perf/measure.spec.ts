import { expect, test, type Page } from '@playwright/test';
import { largeDoc } from './large';

async function open(page: Page, doc: unknown) {
  await page.addInitScript((state) => {
    if (sessionStorage.getItem('easel-test-init')) return;
    sessionStorage.setItem('easel-test-init', '1');
    localStorage.clear();
    localStorage.setItem('easel.document.v1', state);
  }, JSON.stringify({ doc, target: { type: 'screen', id: 's_main' } }));
  await page.goto('/');
  await expect(page.getByTestId('stage')).toBeVisible({ timeout: 120_000 });
}

const frame = (page: Page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0))));

function median(xs: number[]) {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)];
}

for (const blocks of [5000, 10000, 20000]) {
  test(`${blocks} blocks`, async ({ page }) => {
    const per = 99;
    const t0 = Date.now();
    await open(page, largeDoc(Math.round(blocks / (per + 1)), per));
    const load = Date.now() - t0;
    // Select a text block through its layer row.
    const row = page.locator('[role=treeitem][data-id="t5"]');
    await row.click();
    const field = page.locator('#prop-text');
    await field.click();
    await frame(page);
    const keys: number[] = [];
    for (const c of 'abcdefghijkl') {
      const s = performance.now();
      await page.keyboard.press(c);
      await frame(page);
      keys.push(performance.now() - s);
    }
    await expect(page.getByTestId('screen-text')).toContainText('abcdefghijkl', { timeout: 60_000 });
    // Duplicate a group of blocks.
    await page.locator('[role=treeitem][data-id="g1"]').click();
    const before = await page.evaluate(() => JSON.parse(localStorage.getItem('easel.document.v1')!).doc.screens[0].root.children.length);
    const s = performance.now();
    await page.keyboard.press('ControlOrMeta+d');
    await frame(page);
    const dup = performance.now() - s;
    await page.waitForTimeout(500);
    const after = await page.evaluate(() => JSON.parse(localStorage.getItem('easel.document.v1')!).doc.screens[0].root.children.length);
    expect(after).toBe(before + 1);
    console.log(`PERF ${blocks} blocks: load ${load} ms, keystroke median ${median(keys).toFixed(0)} ms (max ${Math.max(...keys).toFixed(0)}), duplicate ${dup.toFixed(0)} ms`);
  });
}
