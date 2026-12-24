import { readFileSync } from 'node:fs';
import { expect, test, type Page } from '@playwright/test';
import { layer, openEditor, openFirstVisit, screenText } from './helpers';

// The flows a person can click around motion, with real mouse and key
// events in headless Chromium (from the review of stage 4): number fields,
// undo and redo, copy and paste, delete and Remove with bindings, a moving
// block made a component, the width mode of a block with a width spring,
// Replay pressed again and again, Play after Stop, an overlay opened again
// after it left, the six-module sample's deploy panel opened twice, and
// the bindings panel at 1440x900.

type Node = Record<string, unknown>;

function docOf(children: Node[], keys: Node[] = [], overlays: Node[] = []) {
  return {
    format: 'parfait',
    version: 5,
    name: 'Motion',
    keys: [{ id: 'k_quit', name: 'Quit', keys: ['ctrl+c'], action: 'quit' }],
    screens: [
      {
        id: 's',
        name: 'Main',
        root: { id: 'root', kind: 'container', props: { direction: 'row', width: { mode: 'fill' }, height: { mode: 'fill' } }, children },
        keys,
        overlays,
      },
    ],
  };
}

const sidebar: Node = {
  id: 'side',
  kind: 'container',
  name: 'Sidebar',
  props: { width: { mode: 'fixed', value: 20 }, height: { mode: 'fill' }, border: 'normal' },
  motion: { prop: 'width', frequency: 5, damping: 1 },
  children: [{ id: 'st', kind: 'text', props: { text: 'side' } }],
};
const fold: Node = { id: 'k_fold', name: 'Fold', keys: ['f2'], help: 'fold', action: 'animate', target: 'side', verb: 'toggle', value: 0 };
const main: Node = { id: 'main', kind: 'text', name: 'Main text', props: { text: 'main' } };

async function sidebarWidth(page: Page): Promise<number> {
  const top = (await screenText(page)).split('\n')[0];
  const end = [...top].indexOf('┐');
  return end < 0 ? 0 : end + 1;
}

async function sample(page: Page, ms: number, read: (p: Page) => Promise<number>): Promise<number[]> {
  const out: number[] = [];
  const end = Date.now() + ms;
  while (Date.now() < end) {
    out.push(await read(page));
    await page.waitForTimeout(40);
  }
  return out;
}

async function play(page: Page) {
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
}

async function stop(page: Page) {
  await page.getByRole('button', { name: '■ Stop' }).click();
  await expect(page.getByRole('button', { name: '▶ Play' })).toBeVisible();
}

const stored = (page: Page) => page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc);

/** Types into a field as a person does: select what is there, type, leave with Tab. */
async function typeInto(page: Page, field: ReturnType<Page['locator']>, text: string) {
  await field.click();
  await page.keyboard.press('ControlOrMeta+A');
  if (text === '') await page.keyboard.press('Backspace');
  else await page.keyboard.type(text);
  await page.keyboard.press('Tab');
}

test('number fields: a refused value goes back to the stored one and says why; a decimal comma is a point', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main]));
  await layer(page, 'Sidebar').click();
  const motion = page.getByRole('region', { name: 'Motion' });
  const freq = motion.locator('#motion-frequency');
  const status = page.getByRole('status');
  // Out of range: back to 5, and why.
  await typeInto(page, freq, '100');
  await expect(freq).toHaveValue('5');
  await expect(status).toContainText('That change was not made: The frequency takes 2 to 50.');
  // Empty: the same.
  await typeInto(page, freq, '');
  await expect(freq).toHaveValue('5');
  await expect(status).toContainText('The frequency needs a number');
  // A decimal comma, typed key by key: 7,5 is 7.5, stored.
  await typeInto(page, freq, '7,5');
  await expect(freq).toHaveValue('7.5');
  await expect.poll(async () => (await stored(page)).screens[0].root.children[0].motion.frequency).toBe(7.5);
  const damping = motion.locator('#motion-damping');
  await typeInto(page, damping, '0,35');
  await expect.poll(async () => (await stored(page)).screens[0].root.children[0].motion.damping).toBe(0.35);
  // A whole number field (a padding side): a comma is no whole number.
  await typeInto(page, page.getByLabel('Padding top'), '1,5');
  await expect(page.getByLabel('Padding top')).toHaveValue('0');
  await expect(status).toContainText('takes whole numbers');
  // The terminal size: 0 columns is refused, the canvas keeps its size.
  await typeInto(page, page.getByLabel('Columns'), '0');
  await expect(page.getByLabel('Columns')).toHaveValue('80');
  await expect(status).toContainText('The terminal width takes 1 to 1000');
  // Up and down step it.
  await freq.click();
  await page.keyboard.press('ArrowUp');
  await page.keyboard.press('Tab');
  await expect.poll(async () => (await stored(page)).screens[0].root.children[0].motion.frequency).toBe(8);
});

test('a value typed into a number field is what Save, Export and Play see, from a shortcut or a button; a refused one stores nothing, says why, and the command runs on what is stored', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main]));
  await layer(page, 'Sidebar').click();
  const freq = page.getByRole('region', { name: 'Motion' }).locator('#motion-frequency');
  const status = page.getByRole('status');
  const frequency = async () => (await stored(page)).screens[0].root.children[0].motion.frequency;
  // Typed, the focus left in the field.
  const typed = async (text: string) => {
    await freq.click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.type(text);
  };
  const saved = async (press: () => Promise<void>) => {
    const [file] = await Promise.all([page.waitForEvent('download'), press()]);
    return JSON.parse(readFileSync(await file.path(), 'utf8')).screens[0].root.children[0].motion.frequency;
  };
  const refusal = 'That change was not made: The frequency takes 2 to 50.';

  // Cmd+S: the file holds what was typed; refused, what is stored.
  await typed('30');
  expect(await saved(() => page.keyboard.press('ControlOrMeta+S'))).toBe(30);
  await typed('100');
  expect(await saved(() => page.keyboard.press('ControlOrMeta+S'))).toBe(30);
  await expect(status).toContainText(refusal);
  await expect(status).toContainText('Saved');
  await expect(freq).toHaveValue('30');

  // The Save button: the same.
  await typed('33');
  expect(await saved(() => page.getByRole('button', { name: 'Save', exact: true }).click())).toBe(33);
  await typed('-1');
  expect(await saved(() => page.getByRole('button', { name: 'Save', exact: true }).click())).toBe(33);
  await expect(status).toContainText(refusal);

  // Cmd+E: the code shows what was typed; refused, what is stored.
  const code = page.getByTestId('code');
  const exported = async () => {
    await page.getByRole('button', { name: 'main_screen.go' }).click();
    return (await code.textContent()) ?? '';
  };
  await typed('31');
  await page.keyboard.press('ControlOrMeta+E');
  await expect(page.getByRole('dialog', { name: 'Exported Go code' })).toBeVisible();
  expect(await exported()).toMatch(/newMotion\(\d+, 31, 1\)/);
  await expect.poll(frequency).toBe(31);
  await page.keyboard.press('Escape');
  await typed('0');
  await page.keyboard.press('ControlOrMeta+E');
  await expect(page.getByRole('dialog', { name: 'Exported Go code' })).toBeVisible();
  await expect(status).toContainText(refusal);
  expect(await exported()).toMatch(/newMotion\(\d+, 31, 1\)/);
  await page.keyboard.press('Escape');

  // Cmd+.: Play starts, on what was typed; refused, on what is stored.
  await typed('32');
  await page.keyboard.press('ControlOrMeta+Period');
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await expect.poll(frequency).toBe(32);
  await stop(page);
  await layer(page, 'Sidebar').click();
  await typed('60');
  await page.keyboard.press('ControlOrMeta+Period');
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await expect(status).toContainText(refusal);
  await expect.poll(frequency).toBe(32);
  await stop(page);
});

test('undo and redo walk back and forth across motion edits', async ({ page }) => {
  await openEditor(page, docOf([main]));
  await layer(page, 'Main text').click();
  await page.getByRole('button', { name: '+ Motion' }).click();
  const motion = page.getByRole('region', { name: 'Motion' });
  await motion.locator('#motion-preset').selectOption('bouncy');
  await typeInto(page, motion.locator('#motion-frequency'), '14');
  const m = async () => (await stored(page)).screens[0].root.children[0].motion;
  await expect.poll(m).toMatchObject({ frequency: 14, damping: 0.35 });
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(m).toMatchObject({ frequency: 9, damping: 0.35 });
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(async () => (await m())?.damping).not.toBe(0.35);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(m).toBeUndefined();
  await page.keyboard.press('ControlOrMeta+Shift+Z');
  await page.keyboard.press('ControlOrMeta+Shift+Z');
  await page.keyboard.press('ControlOrMeta+Shift+Z');
  await expect.poll(m).toMatchObject({ frequency: 14, damping: 0.35 });
});

test('a moving block copied and pasted keeps its spring', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main]));
  await layer(page, 'Sidebar').click();
  await page.keyboard.press('ControlOrMeta+C');
  await page.keyboard.press('ControlOrMeta+V');
  const moving = async () => {
    const out: string[] = [];
    const walk = (n: Node) => {
      if ((n.motion as Node | undefined)?.prop === 'width') out.push(n.id as string);
      for (const c of (n.children as Node[] | undefined) ?? []) walk(c);
    };
    walk((await stored(page)).screens[0].root);
    return out;
  };
  await expect.poll(moving).toHaveLength(2);
  const ids = await moving();
  expect(ids[0]).not.toBe(ids[1]);
});

test('deleting a block animate bindings target removes them and says so; undo brings both back', async ({ page }) => {
  const back: Node = { id: 'k_back', name: 'Back', keys: ['f3'], action: 'animate', target: 'side', verb: 'back' };
  await openEditor(page, docOf([sidebar, main], [fold, back]));
  await layer(page, 'Sidebar').click();
  await page.keyboard.press('Backspace');
  await expect(page.getByRole('status')).toContainText('Removed 2 bindings that animated a block without motion');
  await expect.poll(async () => (await stored(page)).screens[0].keys ?? []).toEqual([]);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(async () => ((await stored(page)).screens[0].keys ?? []).map((k: Node) => k.id)).toEqual(['k_fold', 'k_back']);
  await expect.poll(async () => (await stored(page)).screens[0].root.children[0].id).toBe('side');
});

test('Remove on a motion that bindings animate removes them and says so; undo brings them back', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main], [fold]));
  await layer(page, 'Sidebar').click();
  await page.getByRole('region', { name: 'Motion' }).getByRole('button', { name: 'Remove' }).click();
  await expect(page.getByRole('status')).toContainText('Removed 1 binding that animated a block without motion');
  await expect.poll(async () => (await stored(page)).screens[0].keys ?? []).toEqual([]);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(async () => ((await stored(page)).screens[0].keys ?? []).map((k: Node) => k.id)).toEqual(['k_fold']);
  await expect.poll(async () => (await stored(page)).screens[0].root.children[0].motion?.prop).toBe('width');
});

test('a moving block made a component keeps its bindings, and Play still moves it', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main], [fold]));
  await layer(page, 'Sidebar').click();
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  await expect.poll(async () => (await stored(page)).components?.length ?? 0).toBe(1);
  const doc = await stored(page);
  expect(doc.screens[0].root.children[0].kind).toBe('instance');
  expect(doc.screens[0].keys[0].target).toMatch(/\/side$/);
  await play(page);
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await page.keyboard.press('F2');
  const out = await sample(page, 500, sidebarWidth);
  expect(Math.min(...out), `widths ${out}`).toBeLessThan(18);
});

test('the width mode of a block a width spring moves cannot change, and says why', async ({ page }) => {
  await openEditor(page, docOf([sidebar, main]));
  await layer(page, 'Sidebar').click();
  await page.getByRole('radiogroup', { name: 'Width' }).getByRole('radio', { name: 'Fill' }).click();
  await expect(page.getByRole('status')).toContainText('was not made');
  await expect(page.getByRole('radiogroup', { name: 'Width' }).getByRole('radio', { name: 'Fixed' })).toHaveAttribute('aria-checked', 'true');
  expect((await stored(page)).screens[0].root.children[0].props.width).toEqual({ mode: 'fixed', value: 20 });
});

test('Replay pressed again and again, and an edit during a replay, end at the design', async ({ page }) => {
  const appearing = { ...sidebar, motion: { prop: 'width', from: 0, frequency: 5, damping: 1 } };
  await openEditor(page, docOf([appearing, main]));
  await layer(page, 'Sidebar').click();
  const motion = page.getByRole('region', { name: 'Motion' });
  const replay = motion.getByRole('button', { name: '▶ Replay' });
  for (let i = 0; i < 6; i++) {
    await replay.click();
    await page.waitForTimeout(60);
  }
  await typeInto(page, motion.locator('#motion-frequency'), '9');
  await replay.click();
  await page.waitForTimeout(100);
  await typeInto(page, page.getByLabel('Width in cells'), '16');
  await expect.poll(() => sidebarWidth(page), { timeout: 5000 }).toBe(16);
  await page.waitForTimeout(1500);
  expect(await sidebarWidth(page)).toBe(16);
});

test('Play, Stop, Play: the second Play moves the spring again, and Stop leaves the design', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await openEditor(page, docOf([sidebar, main], [fold]));
  await play(page);
  await page.keyboard.press('F2');
  await page.waitForTimeout(200);
  await stop(page);
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await play(page);
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await page.keyboard.press('F2');
  await expect.poll(() => sidebarWidth(page), { timeout: 5000 }).toBe(0);
  await page.keyboard.press('F2');
  await expect.poll(() => sidebarWidth(page), { timeout: 5000 }).toBe(20);
  expect(errors).toEqual([]);
});

test('an overlay that left away, closed by its rest, comes home when opened again', async ({ page }) => {
  const panel: Node = {
    id: 'panel',
    kind: 'container',
    name: 'Panel',
    props: { anchor: 'right', hidden: true, border: 'rounded', padding: [0, 1, 0, 1] },
    motion: { prop: 'x', from: 30, frequency: 12, damping: 1 },
    children: [{ id: 'pt', kind: 'text', props: { text: 'a panel' } }],
  };
  const keys = [
    { id: 'k_show', name: 'Show', keys: ['f3'], action: 'overlay', target: 'panel' },
    { id: 'k_away', name: 'Away', keys: ['f4'], action: 'animate', target: 'panel', verb: 'to', value: 40 },
    { id: 'e_gone', name: 'Gone', event: { path: 'panel', name: 'rest', at: 'away' }, action: 'overlay', target: 'panel' },
  ];
  await openEditor(page, docOf([main], keys, [panel]));
  await play(page);
  for (let round = 0; round < 2; round++) {
    await page.keyboard.press('F3');
    await expect.poll(() => screenText(page)).toContain('│ a panel │');
    await page.waitForTimeout(1500);
    // Still there, at home, not on its way out again.
    expect(await screenText(page)).toContain('│ a panel │');
    await page.keyboard.press('F4');
    await expect.poll(() => screenText(page), { timeout: 5000 }).not.toContain('a pa');
    // Off the screen, it comes to rest there a moment later, and its
    // event hides it.
    await page.waitForTimeout(2500);
  }
});

test("the six-module sample's deploy panel: a choice made while it slides in is kept, it leaves when shipped or on Esc, and opens fresh each time", async ({ page }) => {
  await openFirstVisit(page);
  await expect.poll(() => screenText(page)).toContain('▲ Launch');
  await play(page);
  // Opened, production chosen while it slides in: still production once
  // it has come to rest.
  await page.keyboard.press('Control+d');
  await page.waitForTimeout(80);
  await page.keyboard.press('ArrowRight');
  await page.waitForTimeout(1500);
  expect(await screenText(page)).toContain('← production →');
  // Shipped: it slides out and closes once at rest.
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page), { timeout: 6000 }).not.toContain('Deploy web v2.4');
  await page.waitForTimeout(1500);
  // Opened again: a fresh form.
  await page.keyboard.press('Control+d');
  await expect.poll(() => screenText(page)).toContain('← staging →');
  await page.waitForTimeout(1200);
  // Esc: it goes away as shipping does, and closes (no empty panel left).
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page), { timeout: 6000 }).not.toContain('Deploy web v2.4');
  await page.waitForTimeout(1500);
  expect(await screenText(page)).not.toContain('Deploy web v2.4');
  // A third opening: fresh again.
  await page.keyboard.press('Control+d');
  await expect.poll(() => screenText(page)).toContain('← staging →');
});

test("the six-module sample's deploy panel hidden while it slides out, after Ship or after Esc: opened again, it has its form, and Esc sends it away", async ({ page }) => {
  await openFirstVisit(page);
  await expect.poll(() => screenText(page)).toContain('▲ Launch');
  await play(page);
  // ctrl+d while the panel slides out hides it in flight, and the next
  // opens it. A runner that stalls lets Play catch up by time in one step:
  // the panel may have come to rest away and closed before the first
  // ctrl+d, which then opens it. Either way it must open with its form.
  const hideThenOpen = async () => {
    await page.keyboard.press('Control+d');
    await page.waitForTimeout(800);
    if (!(await screenText(page)).includes('Deploy web v2.4')) await page.keyboard.press('Control+d');
  };
  await page.keyboard.press('Control+d');
  await page.waitForTimeout(1500);
  expect(await screenText(page)).toContain('Ship it?');
  // Shipped, then hidden within 0.15 s, while it slides out: it never
  // comes to rest away.
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(80);
  await hideThenOpen();
  // Opened again: the form is there, fresh.
  await expect.poll(() => screenText(page)).toContain('← staging →');
  expect(await screenText(page)).toContain('Ship it?');
  await page.waitForTimeout(1200);
  // Esc, then hidden in flight again; opened, the form is there.
  await page.keyboard.press('Escape');
  await page.waitForTimeout(80);
  await hideThenOpen();
  await expect.poll(() => screenText(page)).toContain('← staging →');
  expect(await screenText(page)).toContain('Ship it?');
  await page.waitForTimeout(1200);
  // Esc sends it away and closes it.
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page), { timeout: 6000 }).not.toContain('Deploy web v2.4');
  await page.waitForTimeout(1500);
  expect(await screenText(page)).not.toContain('Deploy web v2.4');
});

test('the bindings panel at 1440x900: each row ends inside the panel, cut with an ellipsis, its whole text as its title', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openFirstVisit(page);
  await expect.poll(() => screenText(page)).toContain('▲ Launch');
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  const list = page.getByRole('list', { name: 'Screen keys' });
  await expect(list).toBeVisible();
  const panel = await list.boundingBox();
  const rows = list.locator('.binding .row');
  const n = await rows.count();
  expect(n).toBeGreaterThan(8);
  let cut = 0;
  for (let i = 0; i < n; i++) {
    const row = rows.nth(i);
    const act = row.locator('.act');
    const box = await act.boundingBox();
    expect(box!.x + box!.width, `row ${i}`).toBeLessThanOrEqual(panel!.x + panel!.width + 0.5);
    const style = await act.evaluate((el) => ({ over: el.scrollWidth > el.clientWidth, ellipsis: getComputedStyle(el).textOverflow, text: el.textContent ?? '' }));
    expect(style.ellipsis).toBe('ellipsis');
    if (style.over) cut++;
    expect(await row.getAttribute('title')).toContain(style.text.trim());
  }
  expect(cut, 'rows cut with an ellipsis').toBeGreaterThan(0);
});

test('a number field stores once, as it is left, into the block it was typed for: never a value on the way', async ({ page }) => {
  const warnings: string[] = [];
  page.on('console', (m) => {
    if (m.type() === 'warning' || m.type() === 'error') warnings.push(m.text());
  });
  await openFirstVisit(page);
  await expect.poll(() => screenText(page)).toContain('▲ Launch');
  const doc = () => stored(page);
  const nodeOf = async (id: string) => {
    let out: Node | undefined;
    const walk = (n: Node) => {
      if (n.id === id) out = n;
      for (const c of (n.children as Node[] | undefined) ?? []) walk(c);
    };
    for (const s of (await doc())?.screens ?? []) {
      walk(s.root);
      for (const o of s.overlays ?? []) walk(o);
    }
    return out;
  };
  const freq = async () => ((await nodeOf('n_title'))?.motion as Node | undefined)?.frequency;
  const status = page.getByRole('status');
  const field = page.locator('#motion-frequency');
  const typeOnly = async (text: string) => {
    await field.click();
    await page.keyboard.press('ControlOrMeta+A');
    await page.keyboard.type(text);
  };
  await layer(page, 'Title').click();
  await typeOnly('11');
  await page.keyboard.press('Enter');
  await expect.poll(freq).toBe(11);
  // Typing stores nothing.
  await typeOnly('20');
  await page.waitForTimeout(300);
  expect(await freq()).toBe(11);
  await page.keyboard.press('Enter');
  await expect.poll(freq).toBe(20);
  // A refused number, the field left by a click on another layer: nothing
  // stored (not 10, on the way to 100), and why.
  await typeOnly('100');
  await layer(page, 'Status').click();
  await expect(status).toContainText('The frequency takes 2 to 50');
  await page.waitForTimeout(300);
  expect(await freq()).toBe(20);
  // ... or on the empty canvas.
  await layer(page, 'Title').click();
  await typeOnly('100');
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await page.waitForTimeout(300);
  expect(await freq()).toBe(20);
  // A valid number typed on one block, then another layer clicked: stored on
  // the block it was typed for, not the other.
  await layer(page, 'Title').click();
  await typeOnly('15');
  await layer(page, 'Sidebar').click();
  await expect.poll(freq).toBe(15);
  expect(((await nodeOf('n_side'))?.motion as Node | undefined)?.frequency).toBe(12);
  // Padding top 5000 on the sidebar, then another layer: nothing stored.
  await layer(page, 'Sidebar').click();
  const top = page.getByLabel(/^Padding top$/).first();
  await top.click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('5000');
  await layer(page, 'Main').click();
  await expect(status).toContainText('takes 0 to');
  await page.waitForTimeout(300);
  expect(((await nodeOf('n_side'))?.props as Node).padding).toEqual([1, 1, 0, 1]);
  expect(((await nodeOf('n_main'))?.props as Node).padding).toBeUndefined();
  // Undo steps through the values stored, one at a time: 15, 20, 11.
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(freq).toBe(20);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(freq).toBe(11);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(freq).toBe(9);
  // The columns: the canvas keeps its width while the field is typed into.
  const cols = page.getByLabel('Columns');
  const before = await screenText(page);
  await cols.click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('120');
  await page.waitForTimeout(300);
  expect(await screenText(page)).toBe(before);
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).not.toBe(before);
  expect(warnings.filter((w) => /derived_inert|warn/i.test(w))).toEqual([]);
});

test('+ Event on an event that already has a binding adds another, listed after it', async ({ page }) => {
  const list: Node = { id: 'l', kind: 'itemlist', name: 'Fruit', props: { items: [{ title: 'apple' }] } };
  const keys = [{ id: 'e1', name: 'First', event: { path: 'l', name: 'chosen' }, action: 'none' }];
  await openEditor(page, docOf([list], keys));
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await page.getByRole('button', { name: '+ Event' }).click();
  await expect
    .poll(async () => ((await stored(page)).screens[0].keys ?? []).map((k: Node) => `${(k.event as Node).path} ${(k.event as Node).name}`))
    .toEqual(['l chosen', 'l chosen']);
  const rows = page.getByRole('list', { name: 'Screen keys' }).locator('.binding .row');
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(0)).toContainText('First');
  await expect(page.getByRole('status')).toHaveCount(0);
});

test('an event leaves its screen by one binding only: the panel says why on the binding, and refuses a second one', async ({ page }) => {
  const list: Node = { id: 'l', kind: 'itemlist', name: 'Fruit', props: { items: [{ title: 'apple' }] } };
  const timer: Node = { id: 't', kind: 'timer', name: 'Clock', props: { timeout: 5 } };
  const keys = [
    { id: 'e1', name: 'Done', event: { path: 'l', name: 'chosen' }, action: 'quit' },
    { id: 'e2', name: 'Time', event: { path: 't', name: 'timeout' }, action: 'back' },
  ];
  await openEditor(page, docOf([list, timer], keys));
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  const status = page.getByRole('status');
  // Added on the item chosen, which quits already: the new binding says
  // why it cannot leave the screen, and its action offers no way to.
  await page.getByRole('button', { name: '+ Event' }).click();
  const added = page.getByRole('list', { name: 'Screen keys' }).locator('.binding').nth(2);
  await expect(added.locator('.hint.race')).toHaveText(/“Done” on this event already quits: an event leaves its screen by one binding only/);
  const action = added.getByRole('combobox', { name: /^Action of / });
  for (const leaving of ['screen', 'back', 'quit']) await expect(action.locator(`option[value="${leaving}"]`)).toBeDisabled();
  await expect(action.locator('option[value="focusNext"]')).toBeEnabled();
  // Moving "Time", which goes back, onto the item chosen is refused, and
  // says why; it stays on the timer.
  await page.getByRole('button', { name: 'Edit the binding Time' }).click();
  await page.getByLabel('Event of Time').selectOption('l chosen');
  await expect(status).toContainText('“Done” on this event already quits: an event leaves its screen by one binding only');
  await expect.poll(async () => ((await stored(page)).screens[0].keys as Node[]).find((k) => k.id === 'e2')?.event).toEqual({ path: 't', name: 'timeout' });
});

test("a block's came-to-rest anywhere fires with its came-to-rest at home or away: the panel takes them as one event for leaving the screen", async ({ page }) => {
  const mover: Node = { id: 'mv', kind: 'text', name: 'Mover', props: { text: 'moving' }, motion: { prop: 'x', from: -5, frequency: 20, damping: 1 } };
  const keys = [
    { id: 'e1', name: 'Home', event: { path: 'mv', name: 'rest', at: 'home' }, action: 'quit' },
    { id: 'e2', name: 'Away', event: { path: 'mv', name: 'rest', at: 'away' }, action: 'none' },
  ];
  await openEditor(page, docOf([mover], keys));
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  const status = page.getByRole('status');
  const list = page.getByRole('list', { name: 'Screen keys' });
  const storedKey = async (id: string) => ((await stored(page)).screens[0].keys as Node[]).find((k) => k.id === id);
  // At home and away never fire together: "Away" may go back.
  await page.getByRole('button', { name: 'Edit the binding Away' }).click();
  const away = list.locator('.binding').nth(1);
  await expect(away.locator('.hint.race')).toHaveCount(0);
  await away.getByLabel('Action of Away').selectOption('back');
  await expect.poll(async () => (await storedKey('e2'))?.action).toBe('back');
  // Anywhere fires with at home, which quits: "Away" moved there is refused.
  await away.getByLabel('Where Away fires').selectOption('');
  await expect(status).toContainText('“Home” on a came-to-rest of this block, which fires with it, already quits');
  await expect.poll(async () => (await storedKey('e2'))?.event).toEqual({ path: 'mv', name: 'rest', at: 'away' });
  // A new binding on came-to-rest anywhere: it says why it cannot leave
  // the screen, and offers no way to.
  await page.getByRole('button', { name: '+ Event' }).click();
  const added = list.locator('.binding').nth(2);
  await expect(added.locator('.hint.race')).toContainText('on a came-to-rest of this block, which fires with it, already');
  const action = added.getByRole('combobox', { name: /^Action of / });
  for (const leaving of ['screen', 'back', 'quit']) await expect(action.locator(`option[value="${leaving}"]`)).toBeDisabled();
});
