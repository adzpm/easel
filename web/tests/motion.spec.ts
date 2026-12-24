import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, openFirstVisit, openWithStored, screenText } from './helpers';

// Motion (Harmonica): a block's spring, the animate action, the came-to-rest
// event, the progress bar's verbs, the replay on the canvas, Play's clock
// and the six-module sample, with real mouse and key events in headless
// Chromium.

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

/** A sidebar with a border, 20 cells wide, whose width a spring moves; f2 folds it away and back. */
const sidebar: Node = {
  id: 'side',
  kind: 'container',
  name: 'Sidebar',
  props: { width: { mode: 'fixed', value: 20 }, height: { mode: 'fill' }, border: 'normal' },
  motion: { prop: 'width', frequency: 5, damping: 1 },
  children: [{ id: 'st', kind: 'text', props: { text: 'side' } }],
};
const fold: Node = { id: 'k_fold', name: 'Fold', keys: ['f2'], help: 'fold', action: 'animate', target: 'side', verb: 'toggle', value: 0 };

/** The width of the sidebar on the canvas: where its top border ends (0 when it draws nothing). */
async function sidebarWidth(page: Page): Promise<number> {
  const top = (await screenText(page)).split('\n')[0];
  const end = [...top].indexOf('┐');
  return end < 0 ? 0 : end + 1;
}

/** Samples a number off the canvas every few frames for ms milliseconds. */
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

async function selectNothing(page: Page) {
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await expect(page.locator('#screen-name')).toBeVisible();
}

function screenKeys(page: Page) {
  return page.getByRole('list', { name: 'Screen keys' });
}

test('a first visit shows the six-module sample: every panel at 1440x900, Play, and an export that builds', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openFirstVisit(page);
  await expect.poll(() => screenText(page)).toContain('▲ Launch');
  await expect.poll(() => screenText(page)).toContain('Rollout of web v2.4');
  // The sidebar's motion group, quiet in its properties.
  await layer(page, 'Sidebar').click();
  const motion = page.getByRole('region', { name: 'Motion' });
  await expect(motion.locator('#motion-prop')).toHaveValue('width');
  await expect(motion.locator('#motion-preset')).toHaveValue('snappy');
  await expect(motion.getByRole('button', { name: '▶ Replay' })).toBeEnabled();
  await page.screenshot({ path: testInfo.outputPath('launch-motion.png') });
  // The screen's bindings: the animate action, a verb with a value, the
  // came-to-rest event where it fires.
  await selectNothing(page);
  const keys = screenKeys(page);
  await expect(keys).toContainText('↝ Sidebar ⇄ 0');
  await expect(keys).toContainText('Rollout: increase by 10%');
  await expect(keys).toContainText('Deploy: came to rest away from it');
  await page.screenshot({ path: testInfo.outputPath('launch-bindings.png') });
  // Play: the deploy panel slides in, its form ships, it slides out and
  // closes once it came to rest.
  await play(page);
  await page.keyboard.press('Control+d');
  await expect.poll(() => screenText(page)).toContain('Deploy web v2.4');
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('Enter');
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page), { timeout: 5000 }).not.toContain('Deploy web v2.4');
  await page.screenshot({ path: testInfo.outputPath('launch-play.png') });
  await page.getByRole('button', { name: '■ Stop' }).click();

  await page.getByRole('button', { name: 'Export Go' }).click();
  await expect(page.getByTestId('code')).toContainText('sidebarWidth motion');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-launch-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'launch');
  expect(readFileSync(join(project, 'motion.go'), 'utf8')).toContain('harmonica.NewSpring');
  try {
    execFileSync('go', ['version']);
  } catch {
    testInfo.skip(true, 'no Go toolchain to build the export');
    return;
  }
  const env = { ...process.env, GOFLAGS: '-mod=readonly', GOWORK: 'off' };
  execFileSync('go', ['vet', './...'], { cwd: project, env });
  execFileSync('go', ['build', '-o', join(dir, 'app'), '.'], { cwd: project, env });
});

test('motion is off until turned on; each of its properties edits the spring; Remove takes it away', async ({ page }) => {
  await openEditor(page);
  await layer(page, 'Title').click();
  const add = page.getByRole('button', { name: '+ Motion' });
  await expect(add).toBeVisible();
  await expect(page.getByRole('region', { name: 'Motion' })).toHaveCount(0);
  await add.click();
  const motion = page.getByRole('region', { name: 'Motion' });
  await expect(motion.locator('#motion-prop')).toHaveValue('x');
  // An offset: its designed value, where it appears from.
  await motion.locator('#motion-value').fill('3');
  await motion.locator('#motion-value').press('Enter');
  // Moved inside the place it takes: its end is cut.
  await expect.poll(() => screenText(page)).toContain('\n     Hello from parf');
  await motion.getByLabel('Appears from somewhere').check();
  await motion.locator('#motion-from').fill('-6');
  await motion.locator('#motion-from').press('Enter');
  // A preset sets the numbers; a number of one's own says so.
  await motion.locator('#motion-preset').selectOption('bouncy');
  await expect(motion.locator('#motion-frequency')).toHaveValue('9');
  await expect(motion.locator('#motion-damping')).toHaveValue('0.35');
  await motion.locator('#motion-frequency').fill('14');
  await motion.locator('#motion-frequency').press('Enter');
  await expect(motion.locator('#motion-preset')).toHaveValue('');
  await motion.locator('#motion-damping').fill('0.8');
  await motion.locator('#motion-damping').press('Enter');
  // Out of range: kept as it was.
  await motion.locator('#motion-damping').fill('7');
  await motion.locator('#motion-damping').press('Enter');
  const stored = async () => (await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}'))).doc.screens[0].root.children[0].motion;
  await expect.poll(stored).toEqual({ prop: 'x', value: 3, from: -6, frequency: 14, damping: 0.8 });
  // A width: the block gets a fixed width as drawn (at its place again).
  await motion.locator('#motion-value').fill('0');
  await motion.locator('#motion-value').press('Enter');
  await expect.poll(stored).toEqual({ prop: 'x', from: -6, frequency: 14, damping: 0.8 });
  await motion.locator('#motion-prop').selectOption('width');
  await expect(motion.locator('#motion-value')).toHaveValue('18');
  await expect.poll(stored).toEqual({ prop: 'width', from: -6, frequency: 14, damping: 0.8 });
  await expect(page.getByRole('radiogroup', { name: 'Width' }).getByRole('radio', { name: 'Fixed' })).toHaveAttribute('aria-checked', 'true');
  await motion.getByRole('button', { name: 'Remove' }).click();
  await expect(add).toBeVisible();
  await expect.poll(stored).toBeUndefined();
});

test('the replay plays a spring on the canvas, without Play, frame after frame', async ({ page }) => {
  const appearing = { ...sidebar, motion: { prop: 'width', from: 0, frequency: 5, damping: 1 } };
  await openEditor(page, docOf([appearing, { id: 'main', kind: 'text', props: { text: 'main' } }]));
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await layer(page, 'Sidebar').click();
  await page.getByRole('region', { name: 'Motion' }).getByRole('button', { name: '▶ Replay' }).click();
  const widths = await sample(page, 1400, sidebarWidth);
  // It starts from nothing, goes through widths in between, never back, and
  // ends designed: no Play.
  const seen = new Set(widths.filter((w) => w > 0 && w < 20));
  expect(seen.size, `widths ${widths}`).toBeGreaterThanOrEqual(4);
  for (let i = 1; i < widths.length; i++) expect(widths[i], `widths ${widths}`).toBeGreaterThanOrEqual(widths[i - 1]);
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await expect(page.getByRole('button', { name: '▶ Play' })).toBeVisible();
});

test('Play: an animate binding moves a block over time, and pressed again in flight it turns round', async ({ page }) => {
  await openEditor(page, docOf([sidebar, { id: 'main', kind: 'text', props: { text: 'main' } }], [fold]));
  await play(page);
  await expect.poll(() => sidebarWidth(page)).toBe(20);
  await page.keyboard.press('F2');
  const out = await sample(page, 400, sidebarWidth);
  // On its way: narrower and narrower, through widths in between.
  expect(out[out.length - 1], `widths ${out}`).toBeLessThan(18);
  expect(out[out.length - 1], `widths ${out}`).toBeGreaterThan(0);
  expect(new Set(out).size, `widths ${out}`).toBeGreaterThanOrEqual(3);
  for (let i = 1; i < out.length; i++) expect(out[i], `widths ${out}`).toBeLessThanOrEqual(out[i - 1]);
  // Again, in flight: it turns round from where it is and opens again.
  await page.keyboard.press('F2');
  const back = await sample(page, 2500, sidebarWidth);
  expect(back[0], `widths ${back}`).toBeLessThanOrEqual(out[out.length - 1] + 2);
  expect(back[back.length - 1]).toBe(20);
  expect(Math.min(...back), `widths ${back}`).toBeGreaterThan(0);
});

test('Play: the came-to-rest event closes an overlay once its exit animation is done', async ({ page }) => {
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
  await openEditor(page, docOf([{ id: 'main', kind: 'text', props: { text: 'main' } }], keys, [panel]));
  await play(page);
  await page.keyboard.press('F3');
  await expect.poll(() => screenText(page)).toContain('│ a panel │');
  await page.waitForTimeout(1500);
  await page.keyboard.press('F4');
  // On its way out it is cut at the screen's edge: its left part shows.
  const cut = await sample(page, 600, async (p) => ((await screenText(p)).includes('│ a') && !(await screenText(p)).includes('│ a panel │') ? 1 : 0));
  expect(cut).toContain(1);
  // Once it came to rest away, the event hides it: F3 shows it again, and
  // it slides in from where it appears from (a hidden overlay's, not one
  // still in flight off the screen, which F3 would hide).
  await page.waitForTimeout(2500);
  await page.keyboard.press('F3');
  await expect.poll(() => screenText(page)).toContain('│ a panel │');
});

test('Play: the progress verbs set the bar and move it up and down with its spring', async ({ page }) => {
  const bar: Node = { id: 'bar', kind: 'progress', name: 'Bar', props: { percent: 40, width: { mode: 'fixed', value: 30 } } };
  const keys = [
    { id: 'k_set', name: 'Set', keys: ['f2'], action: 'widget', target: 'bar', verb: 'set', value: 80 },
    { id: 'k_up', name: 'Up', keys: ['f3'], action: 'widget', target: 'bar', verb: 'increase', value: 10 },
    { id: 'k_down', name: 'Down', keys: ['f4'], action: 'widget', target: 'bar', verb: 'decrease', value: 50 },
  ];
  await openEditor(page, docOf([bar], keys));
  // The canvas shows the design at rest: 40%.
  await expect.poll(() => screenText(page)).toContain(' 40%');
  await play(page);
  const percent = async (p: Page) => Number(/(\d+)%/.exec(await screenText(p))?.[1] ?? -1);
  await expect.poll(() => percent(page)).toBe(40);
  await page.keyboard.press('F2');
  const up = await sample(page, 700, percent);
  expect(up.some((v) => v > 40 && v < 80), `percents ${up}`).toBe(true);
  await expect.poll(() => percent(page)).toBe(80);
  await page.keyboard.press('F3');
  await expect.poll(() => percent(page)).toBe(90);
  await page.keyboard.press('F4');
  await expect.poll(() => percent(page)).toBe(40);
});

test('the bindings panel: the animate action, its verbs and its value, a verb value, and the came-to-rest event', async ({ page }) => {
  const bar: Node = { id: 'bar', kind: 'progress', name: 'Bar', props: { percent: 40 } };
  await openEditor(page, docOf([sidebar, bar]));
  await selectNothing(page);
  const keys = screenKeys(page);
  // A key binding that animates.
  await page.getByRole('button', { name: '+ Key binding' }).click();
  const b = keys.locator('.binding.open');
  await b.getByLabel(/^Action of /).selectOption('animate');
  await expect(b.getByLabel(/^Block .* moves$/)).toHaveValue('side');
  await b.getByLabel(/^How .* moves it$/).selectOption('to');
  await b.getByLabel(/^Cells .* moves it to$/).fill('6');
  await b.getByLabel(/^Cells .* moves it to$/).press('Enter');
  await expect(keys).toContainText('↝ Sidebar → 6');
  await b.getByLabel(/^How .* moves it$/).selectOption('back');
  await expect(b.getByLabel(/^Cells .* moves it to$/)).toHaveCount(0);
  await expect(keys).toContainText('↝ Sidebar back');
  // Tell a widget, with a value.
  await b.getByLabel(/^Action of /).selectOption('widget');
  await b.getByLabel(/^What .* tells$/).selectOption('bar set');
  await b.getByLabel(/^Value of /).fill('75');
  await b.getByLabel(/^Value of /).press('Enter');
  await expect(keys).toContainText('Bar: set to 75%');
  // The came-to-rest event, and where it fires.
  await page.getByRole('button', { name: '+ Event' }).click();
  const e = keys.locator('.binding.open');
  await expect(e.getByLabel(/^Event of /)).toHaveValue('side rest');
  await e.getByLabel(/^Where .* fires$/).selectOption('away');
  await expect(keys).toContainText('Sidebar: came to rest away from it');
  const stored = async () => (await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}'))).doc.screens[0].keys;
  await expect.poll(stored).toEqual([
    expect.objectContaining({ action: 'widget', target: 'bar', verb: 'set', value: 75 }),
    expect.objectContaining({ event: { path: 'side', name: 'rest', at: 'away' }, action: 'none' }),
  ]);
});

test('a version 4 project in this browser opens as version 5, its text kept, and says its bars now fill with their spring', async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const v4 = {
    format: 'parfait',
    version: 4,
    name: 'Old',
    screens: [{ id: 's', name: 'S', root: { id: 'r', kind: 'container', children: [{ id: 'b', kind: 'progress', props: { percent: 60, width: { mode: 'fixed', value: 30 } } }] } }],
  };
  const raw = JSON.stringify({ doc: v4, target: { type: 'screen', id: 's' } });
  await openWithStored(page, raw);
  await expect.poll(() => screenText(page)).toContain(' 60%');
  await expect(page.getByRole('status')).toContainText('progress bars now fill to their percent with their own spring');
  await expect
    .poll(() => page.evaluate(() => (JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc ?? {}).version))
    .toBe(5);
  expect(await page.evaluate(() => localStorage.getItem('parfait.document.v1.before-version-4'))).toBe(raw);
});
