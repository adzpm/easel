import { expect, test, type Page } from '@playwright/test';
import { largeDoc } from './large';

async function open(page: Page, doc: unknown) {
  await page.addInitScript((state) => {
    if (sessionStorage.getItem('parfait-test-init')) return;
    sessionStorage.setItem('parfait-test-init', '1');
    localStorage.clear();
    localStorage.setItem('parfait.document.v1', state);
  }, JSON.stringify({ doc, target: { type: 'screen', id: 's_main' } }));
  await page.goto('/');
  await expect(page.getByTestId('stage')).toBeVisible({ timeout: 120_000 });
}

/** Scrolls the layer tree (which draws only the rows in view) to a row. */
async function row(page: Page, id: string) {
  const r = page.locator(`[role=treeitem][data-id="${id}"]`);
  for (let i = 0; i < 400 && !(await r.count()); i++) {
    await page.locator('.tree').evaluate((el) => (el.scrollTop += el.clientHeight / 2));
  }
  return r;
}

const frame = (page: Page) => page.evaluate(() => new Promise((r) => requestAnimationFrame(() => setTimeout(r, 0))));


function median(xs: number[]) {
  const s = [...xs].sort((a, b) => a - b);
  return s[Math.floor(s.length / 2)];
}

// The largest is just under the limit of 20000 blocks (the groups and the
// root count too). The limits are several times what a laptop measures
// (5000 blocks: 22 ms to show a key in the field, 180 ms for the canvas,
// 190 ms to duplicate a group), so that a slower CI machine passes and a
// regression of the kind this check exists for (an editor that walks the
// whole document for each layer row took seconds) fails.
const limits: Record<number, { key: number; canvas: number; duplicate: number }> = {
  5000: { key: 150, canvas: 1500, duplicate: 1500 },
  10000: { key: 300, canvas: 3000, duplicate: 3000 },
  19500: { key: 600, canvas: 6000, duplicate: 8000 },
};

for (const blocks of [5000, 10000, 19500]) {
  test(`${blocks} blocks`, async ({ page }) => {
    const per = 99;
    const t0 = Date.now();
    await open(page, largeDoc(Math.round(blocks / (per + 1)), per));
    const load = Date.now() - t0;
    // Select a text block through its layer row.
    await (await row(page, 't5')).click();
    const field = page.locator('#prop-text');
    await field.click();
    await frame(page);
    // A key typed in the field: until the frame that shows it in the field
    // (measured in the page, from the key press to the frame after the
    // field took the key), and until the canvas shows it.
    await page.evaluate(() => {
      const w = window as unknown as { parfaitKeys: number[] };
      w.parfaitKeys = [];
      let down = 0;
      addEventListener('keydown', () => (down = performance.now()), true);
      addEventListener('input', () => requestAnimationFrame(() => w.parfaitKeys.push(performance.now() - down)), true);
    });
    const keys: number[] = [];
    const canvas: number[] = [];
    let typed = '';
    for (const c of 'abcdefghijkl') {
      typed += c;
      const s = performance.now();
      await page.keyboard.press(c);
      await page.waitForFunction((t) => document.querySelector('[data-testid=screen-text]')?.textContent?.includes(t), typed, { polling: 'raf' });
      canvas.push(performance.now() - s);
    }
    keys.push(...(await page.evaluate(() => (window as unknown as { parfaitKeys: number[] }).parfaitKeys)));
    // Duplicate a group of blocks: the second, reached with the arrow keys
    // (out to the first group, fold it, down to the next).
    await page.keyboard.press('Escape'); // leave the field
    await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('ArrowLeft');
    await page.keyboard.press('ArrowDown');
    await expect(page.locator('[role=treeitem][aria-selected=true]')).toHaveAttribute('data-id', 'g1');
    const before = await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1')!).doc.screens[0].root.children.length);
    const rowsBefore = await page.evaluate(() => document.querySelector('.tree')!.scrollHeight);
    const s = performance.now();
    await page.keyboard.press('ControlOrMeta+d');
    await page.waitForFunction((h) => document.querySelector('.tree')!.scrollHeight > h, rowsBefore, { polling: 'raf' });
    const dup = performance.now() - s;
    await page.waitForTimeout(500);
    const after = await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1')!).doc.screens[0].root.children.length);
    expect(after).toBe(before + 1);
    console.log(
      `PERF ${blocks} blocks: load ${load} ms, keystroke median ${median(keys).toFixed(0)} ms (max ${Math.max(...keys).toFixed(0)}), canvas after a key median ${median(canvas).toFixed(0)} ms, duplicate ${dup.toFixed(0)} ms`,
    );
    expect(median(keys), 'a key typed in a field').toBeLessThan(limits[blocks].key);
    expect(median(canvas), 'the canvas after a key').toBeLessThan(limits[blocks].canvas);
    expect(dup, 'duplicating a group').toBeLessThan(limits[blocks].duplicate);
  });
}
