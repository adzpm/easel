import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, screenText } from './helpers';

// The review of stage 2b, with real mouse, key, wheel and clipboard events
// in headless Chromium: what each fix promises, as a user meets it.

type Node = { id: string; kind: string; name?: string; props?: Record<string, unknown>; children?: Node[] };

/** A document of one screen whose column holds the given blocks. */
function docOf(children: Node[], extra: Record<string, unknown> = {}, screenExtra: Record<string, unknown> = {}) {
  return {
    format: 'parfait',
    version: 3,
    name: 'Review',
    screens: [
      {
        id: 's',
        name: 'Main',
        root: { id: 'root', kind: 'container', props: { width: { mode: 'fill' }, height: { mode: 'fill' }, gap: 1 }, children },
        ...screenExtra,
      },
    ],
    ...extra,
  };
}

const fruit = [
  { title: 'Raspberry Pi', description: 'A small computer' },
  { title: 'Nutella', description: 'A spread' },
  { title: 'Bitter melon', description: 'A vegetable' },
];

const table4: Node = {
  id: 't',
  kind: 'datatable',
  name: 'Scores',
  props: {
    columns: [
      { id: 'a', title: 'Player', width: 10 },
      { id: 'b', title: 'Score', width: 6 },
      { id: 'c', title: 'When', width: 10 },
      { id: 'd', title: 'Where', width: 10 },
    ],
    rows: [
      { a: 'Ada', b: '120', c: 'Monday', d: 'London' },
      { a: 'Alan', b: '95', c: 'Friday', d: 'Bletchley' },
    ],
  },
};

async function play(page: Page) {
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
}

async function stopPlay(page: Page) {
  await page.getByRole('button', { name: '■ Stop' }).click();
}

function screenKeys(page: Page) {
  return page.getByRole('list', { name: 'Screen keys' });
}

async function selectNothing(page: Page) {
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await expect(page.locator('#screen-name')).toBeVisible();
}

test('a table of four columns: the rows grid fits the panel, and its cells follow a column moved up', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await openEditor(page, docOf([table4]));
  await layer(page, 'Scores').click();
  const panel = (await page.locator('.inspector').boundingBox())!;
  for (const name of ['Remove row 1', 'Move row 2 up', 'Remove row 2']) {
    const b = (await page.getByRole('button', { name, exact: true }).boundingBox())!;
    expect(b.x + b.width, `${name} is inside the panel`).toBeLessThanOrEqual(panel.x + panel.width);
  }
  const where = (await page.getByLabel('Where 1', { exact: true }).boundingBox())!;
  expect(where.x + where.width).toBeLessThanOrEqual(panel.x + panel.width);
  await expect(page.getByLabel('Where 1', { exact: true })).toHaveValue('London');
  // Moving the fourth column up keeps each cell with its column.
  await page.getByRole('button', { name: 'Move column 4 up' }).click();
  await expect(page.getByLabel('Where 1', { exact: true })).toHaveValue('London');
  await expect(page.getByLabel('When 1', { exact: true })).toHaveValue('Monday');
  await expect.poll(() => screenText(page)).toMatch(/Player\s+Score\s+Where\s+When/);
  const remove = (await page.getByRole('button', { name: 'Remove row 2', exact: true }).boundingBox())!;
  expect(remove.x + remove.width).toBeLessThanOrEqual(panel.x + panel.width);
});

test('undo of list edits follows the gestures: typing in a cell is one step, + Row and Remove are one each', async ({ page }) => {
  await openEditor(page, docOf([table4]));
  await layer(page, 'Scores').click();
  const cell = page.getByLabel('Player 1', { exact: true });
  await cell.click();
  await cell.press('End');
  await page.keyboard.type(' L.');
  await expect(cell).toHaveValue('Ada L.');
  await page.getByRole('button', { name: '+ Row' }).click();
  await expect(page.getByLabel('Player 3', { exact: true })).toHaveValue('');
  await page.getByRole('button', { name: 'Remove row 1', exact: true }).click();
  await expect(page.getByLabel('Player 1', { exact: true })).toHaveValue('Alan');
  await page.keyboard.press('Escape');
  // Remove comes back alone...
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(page.getByLabel('Player 1', { exact: true })).toHaveValue('Ada L.');
  await expect(page.getByLabel('Player 3', { exact: true })).toHaveCount(1);
  // ...then + Row...
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(page.getByLabel('Player 3', { exact: true })).toHaveCount(0);
  await expect(page.getByLabel('Player 1', { exact: true })).toHaveValue('Ada L.');
  // ...then the three typed characters, as one step.
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(page.getByLabel('Player 1', { exact: true })).toHaveValue('Ada');
});

test('sample files that are not valid are kept as typed, said under the field, and survive a reload', async ({ page }) => {
  await openEditor(page, docOf([{ id: 'p', kind: 'filepicker', name: 'Files', props: { files: 'README.md 4100' } }]));
  await layer(page, 'Files').click();
  const field = page.locator('#prop-files');
  await field.click();
  await field.press('ControlOrMeta+End');
  // Every keystroke is taken, even through "src/m", which is not a name.
  await page.keyboard.type('\nsrc/main.go 12');
  await expect(field).toHaveValue('README.md 4100\nsrc/main.go 12');
  await expect(page.locator('.field-warning')).toContainText('Line 2');
  await expect(page.locator('.field-warning')).toContainText('slash');
  await expect(page.getByText('was not made')).toHaveCount(0);
  // The valid line still shows; the node is marked in the layers.
  await expect.poll(() => screenText(page)).toContain('README.md');
  await page.waitForTimeout(400);
  await page.reload();
  await layer(page, 'Files').click();
  await expect(page.locator('#prop-files')).toHaveValue('README.md 4100\nsrc/main.go 12');
  await expect(page.locator('.field-warning')).toContainText('Line 2');
  // Fixed as a directory, it applies.
  const f2 = page.locator('#prop-files');
  await f2.fill('README.md 4100\nsrc/\n  main.go 12');
  await expect(page.locator('.field-warning')).toHaveCount(0);
  await expect.poll(() => screenText(page)).toContain('src');
});

test("changing a binding's event renames it while it has the event's name, not after the user named it", async ({ page }) => {
  await openEditor(
    page,
    docOf([
      { id: 'l', kind: 'itemlist', name: 'Fruit', props: { items: fruit } },
      { id: 'tm', kind: 'timer', name: 'Clock' },
    ]),
  );
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await expect(b.getByLabel('Binding name')).toHaveValue('Item chosen');
  await b.getByLabel(/^Event of/).selectOption({ label: 'Clock: time is up' });
  await expect(b.getByLabel('Binding name')).toHaveValue('Time is up');
  await b.getByLabel('Binding name').fill('Ring');
  await b.getByLabel(/^Event of/).selectOption({ label: 'Fruit: item chosen (enter)' });
  await expect(b.getByLabel('Binding name')).toHaveValue('Ring');
});

test('two copies of a component, each with its own event binding; detach one and both bindings stay', async ({ page }) => {
  const doc = docOf(
    [
      { id: 'i1', kind: 'instance', props: { component: 'c' } },
      { id: 'i2', kind: 'instance', props: { component: 'c' } },
    ],
    { components: [{ id: 'c', name: 'Picker', root: { id: 'cr', kind: 'container', children: [{ id: 'cl', kind: 'itemlist', name: 'Fruit' }] } }] },
    {
      keys: [
        { id: 'k1', name: 'First', event: { path: 'i1/cl', name: 'chosen' }, action: 'quit' },
        { id: 'k2', name: 'Second', event: { path: 'i2/cl', name: 'chosen' }, action: 'none' },
      ],
    },
  );
  await openEditor(page, doc);
  await selectNothing(page);
  await expect(screenKeys(page).locator('.binding')).toHaveCount(2);
  // Detach the second copy: its binding now points at the detached list.
  await page.locator('[role=treeitem]').filter({ hasText: 'Picker' }).nth(1).click();
  await page.getByRole('button', { name: 'Detach' }).click();
  await selectNothing(page);
  await expect(screenKeys(page).locator('.binding')).toHaveCount(2);
  await expect(screenKeys(page)).toContainText('Second');
  // In Play, enter on the second list runs its own binding (none), not the
  // first's (quit): the program keeps running.
  await play(page);
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await stopPlay(page);
});

test('Play: the mouse wheel scrolls a table and a viewport on screen', async ({ page }) => {
  const rows = Array.from({ length: 30 }, (_, i) => ({ a: `row ${i + 1}` }));
  const lines = Array.from({ length: 30 }, (_, i) => ({ id: `v${i}`, kind: 'text', props: { text: `line ${i + 1}` } }));
  await openEditor(
    page,
    docOf([
      { id: 't', kind: 'datatable', name: 'Rows', props: { columns: [{ id: 'a', title: 'Name', width: 10 }], rows, height: { mode: 'fixed', value: 6 } } },
      { id: 'v', kind: 'viewport', name: 'Lines', props: { height: { mode: 'fixed', value: 4 } }, children: lines },
    ], {}, { keys: [{ id: 'kn', name: 'Next', keys: ['tab'], action: 'focusNext' }] }),
  );
  await play(page);
  const stage = (await page.getByTestId('stage').boundingBox())!;
  await page.mouse.move(stage.x + 40, stage.y + 40);
  // The table has the keyboard: the wheel moves its selection.
  for (let i = 0; i < 8; i++) await page.mouse.wheel(0, 120);
  await expect.poll(() => screenText(page)).not.toMatch(/ row 1\s*\n/);
  // The viewport takes the keyboard, and the wheel scrolls it.
  await page.keyboard.press('Tab');
  for (let i = 0; i < 5; i++) await page.mouse.wheel(0, 120);
  await expect.poll(() => screenText(page)).not.toContain('line 1\n');
  await stopPlay(page);
});

test('Play: a timer with a 10 ms interval keeps real time', async ({ page }) => {
  await openEditor(page, docOf([{ id: 'tm', kind: 'timer', name: 'Clock', props: { timeout: 5, interval: 10 } }]));
  await play(page);
  const start = Date.now();
  await page.waitForTimeout(2000);
  const text = await screenText(page);
  const elapsed = (Date.now() - start) / 1000;
  const left = Number(/(\d+(?:\.\d+)?)s/.exec(text)?.[1]);
  // Real time: 5 s minus what passed, within a quarter of a second (the
  // poll, the frame).
  expect(Math.abs(5 - elapsed - left), `${left}s left after ${elapsed}s`).toBeLessThan(0.35);
  await stopPlay(page);
});

test('Play: a paste goes into the filter of a list being filtered', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await openEditor(page, docOf([{ id: 'l', kind: 'itemlist', name: 'Fruit', props: { items: fruit } }]));
  await play(page);
  await page.keyboard.press('/');
  await page.evaluate(() => navigator.clipboard.writeText('Rasp'));
  await page.keyboard.press('ControlOrMeta+V');
  await expect.poll(() => screenText(page)).toContain('Rasp');
  await expect.poll(() => screenText(page)).toContain('Raspberry Pi');
  await stopPlay(page);
});

test('Play: two lists, each filtered; the matches reach the list that asked', async ({ page }) => {
  await openEditor(
    page,
    docOf([
      { id: 'l1', kind: 'itemlist', name: 'One', props: { items: fruit, width: { mode: 'fixed', value: 30 }, height: { mode: 'fixed', value: 12 } } },
      { id: 'l2', kind: 'itemlist', name: 'Two', props: { items: fruit, width: { mode: 'fixed', value: 30 }, height: { mode: 'fixed', value: 12 } } },
    ], {}, { keys: [{ id: 'kn', name: 'Next', keys: ['tab'], action: 'focusNext' }] }),
  );
  await play(page);
  await page.keyboard.press('/');
  await page.keyboard.type('nu');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Tab');
  await page.keyboard.press('/');
  await page.keyboard.type('ras');
  await page.keyboard.press('Enter');
  // Each list shows its own matches: the first's did not go to the second.
  await expect.poll(() => screenText(page)).toContain('Nutella');
  await expect.poll(() => screenText(page)).toContain('Raspberry Pi');
  expect(await screenText(page)).not.toContain('Bitter melon');
  await stopPlay(page);
});

test('a binding tells a stopwatch to start and stop, in Play and in an export that builds', async ({ page }, testInfo) => {
  await openEditor(page, docOf([{ id: 'w', kind: 'stopwatch', name: 'Lap', props: { running: false, interval: 100 } }]));
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Key binding' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await b.getByLabel(/^Add a key to/).click();
  await page.keyboard.press('s');
  await b.getByLabel(/^Action of/).selectOption({ label: 'Tell a widget' });
  await b.getByLabel(/^What .* tells$/).selectOption({ label: 'Lap: start or stop' });
  await expect(b).toContainText('Lap: start or stop');

  await play(page);
  await expect.poll(() => screenText(page)).toContain('0s');
  await page.keyboard.press('s');
  await expect.poll(() => screenText(page), { timeout: 4000 }).toMatch(/[1-9]\d*(\.\d+)?s|0\.[1-9]s/);
  await page.keyboard.press('s');
  const stopped = await screenText(page);
  await page.waitForTimeout(500);
  expect(await screenText(page)).toBe(stopped);
  await stopPlay(page);

  await page.getByRole('button', { name: 'Export Go' }).click();
  await expect(page.getByTestId('code')).toBeVisible();
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-verb-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'review');
  expect(readFileSync(join(project, 'main_screen.go'), 'utf8')).toContain('.Toggle()');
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

test('a table of eight columns: the rows grid scrolls sideways, its cells stay readable, its buttons in reach', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const cols = 'abcdefgh'.split('').map((id, i) => ({ id, title: `Col${i + 1}`, width: 6 }));
  const row = Object.fromEntries(cols.map((c) => [c.id, c.title.toLowerCase()]));
  await openEditor(page, docOf([{ id: 't', kind: 'datatable', name: 'Wide', props: { columns: cols, rows: [row, row] } }]));
  await layer(page, 'Wide').click();
  const cell = page.getByLabel('Col8 1', { exact: true });
  expect((await cell.boundingBox())!.width).toBeGreaterThanOrEqual(60);
  const remove = page.getByRole('button', { name: 'Remove row 2', exact: true });
  await remove.scrollIntoViewIfNeeded();
  const panel = (await page.locator('.inspector').boundingBox())!;
  const b = (await remove.boundingBox())!;
  expect(b.x + b.width).toBeLessThanOrEqual(panel.x + panel.width);
  await remove.click();
  await expect(page.getByLabel('Col1 2', { exact: true })).toHaveCount(0);
  await cell.fill('typed');
  await expect.poll(() => screenText(page)).toContain('typed');
});
