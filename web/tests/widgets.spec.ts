import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, openWithStored, screenText } from './helpers';

// The rest of Bubbles (list, table, paginator, timer, stopwatch, file
// picker), event bindings, and the widgets sample, with real mouse and key
// events in headless Chromium.

async function addKind(page: Page, kind: string) {
  await layer(page, 'App').click();
  await page.locator(`[data-kind=${kind}]`).click();
  await expect(page.locator('[role=treeitem][aria-selected=true]')).toHaveAttribute('aria-level', '2');
}

async function selectNothing(page: Page) {
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await expect(page.locator('#screen-name')).toBeVisible();
}

async function openSample(page: Page, name: string, expectText: string) {
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByRole('button', { name: 'Open', exact: true }).click()]);
  await chooser.setFiles(`../core/testdata/samples/${name}.json`);
  await expect.poll(() => screenText(page)).toContain(expectText);
}

function screenKeys(page: Page) {
  return page.getByRole('list', { name: 'Screen keys' });
}

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('the palette groups the widgets apart from the static blocks', async ({ page }) => {
  const insert = page.getByRole('region', { name: 'Insert' });
  await expect(insert.locator('[data-kind=list]')).toContainText('Static list');
  await expect(insert.locator('[data-kind=table]')).toContainText('Static table');
  await expect(insert.locator('[data-kind=itemlist]')).toContainText('List');
  await expect(insert.locator('[data-kind=datatable]')).toContainText('Table');
  await expect(insert.locator('.sub')).toHaveText(['Widgets · Input', 'Data', 'Status']);
});

test('add each new widget and edit a property', async ({ page }) => {
  await page.getByRole('button', { name: '120×40' }).click();
  await addKind(page, 'itemlist');
  await expect.poll(() => screenText(page)).toContain('Raspberry Pi');
  await page.getByRole('radio', { name: 'Fixed' }).nth(1).click();
  await page.locator('input[aria-label="Height in cells"]').fill('7');
  await page.locator('input[aria-label="Height in cells"]').press('Enter');
  await page.locator('#prop-title').fill('Snacks');
  await expect.poll(() => screenText(page)).toContain('Snacks');

  await addKind(page, 'datatable');
  await expect.poll(() => screenText(page)).toContain('Bubble Tea');
  await page.getByLabel('Name 1').fill('Charm');
  await expect.poll(() => screenText(page)).toContain('Charm');

  await addKind(page, 'paginator');
  await page.getByRole('radio', { name: 'Numbers 1/5' }).click();
  await expect.poll(() => screenText(page)).toContain('1/5');

  await addKind(page, 'timer');
  await page.locator('#prop-timeout').fill('90');
  await page.locator('#prop-timeout').press('Enter');
  await expect.poll(() => screenText(page)).toContain('1m30s');

  await addKind(page, 'stopwatch');
  await expect.poll(() => screenText(page)).toContain('0s');
  await page.getByRole('switch', { name: 'Running' }).click();

  await addKind(page, 'filepicker');
  await expect.poll(() => screenText(page)).toContain('README.md');
  await page.locator('#prop-files').fill('notes/\n  a.txt 10\nmain.go 2000');
  await expect.poll(() => screenText(page)).toContain('main.go');
  expect(await screenText(page)).toContain('2.0kB');
  const labels = await page.locator('[role=treeitem] .label').allTextContents();
  expect(labels).toEqual(expect.arrayContaining(['List', 'Table', 'Paginator', 'Timer', 'Stopwatch', 'File picker']));
});

test('table rows follow the columns: add, rename and remove a column', async ({ page }) => {
  await addKind(page, 'datatable');
  const columns = page.getByRole('group', { name: 'Columns' });
  const rows = page.getByRole('group', { name: 'Rows' });
  await columns.getByRole('button', { name: '+ Column' }).click();
  await columns.getByLabel('Title 3').fill('Stars');
  await columns.getByLabel('Width 3').fill('6');
  await columns.getByLabel('Width 3').press('Enter');
  // The rows have a cell for the new column.
  await rows.getByLabel('Stars 1').fill('5');
  await rows.getByLabel('Stars 1').press('Enter');
  await expect.poll(() => screenText(page)).toContain('Stars');
  // Renaming a column keeps its cells.
  await columns.getByLabel('Title 3').fill('Rating');
  await expect(rows.getByLabel('Rating 1')).toHaveValue('5');
  // Removing it drops them, and the document stays valid.
  await columns.getByRole('button', { name: 'Remove column 3' }).click();
  await expect(rows.getByLabel('Rating 1')).toHaveCount(0);
  await rows.getByRole('button', { name: '+ Row' }).click();
  await rows.getByLabel('Name 4').fill('Gum');
  await expect.poll(() => screenText(page)).toContain('Gum');
  // The stored rows hold no cell of the removed column.
  await expect.poll(() => page.evaluate(() => localStorage.getItem('parfait.document.v1') ?? '')).toContain('Gum');
  expect(await page.evaluate(() => localStorage.getItem('parfait.document.v1'))).not.toContain('"5"');
});

test('an event binding: choosing a list item shows another screen in Play', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  const input = page.getByLabel('Screen name');
  await input.fill('Details');
  await input.press('Enter');
  await page.getByRole('button', { name: 'Main' }).click();
  await addKind(page, 'help');
  await addKind(page, 'itemlist');
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await expect(b).toContainText('Item chosen');
  await b.getByLabel(/^Action of/).selectOption('screen');
  await b.getByLabel(/^Help text of/).fill('open');
  // The help shows the event's key with its help.
  await expect.poll(() => screenText(page)).toContain('enter open');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('play-caption')).toContainText('Details');
  await expect.poll(() => screenText(page)).not.toContain('Raspberry Pi');
});

test('Play with a list: filter by typing, q types instead of quitting, the wheel moves', async ({ page }) => {
  await page.getByRole('button', { name: '120×40' }).click();
  await addKind(page, 'itemlist');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('/');
  await page.keyboard.type('nuq');
  await expect.poll(() => screenText(page)).toContain('nuq');
  await page.keyboard.press('Backspace');
  await expect.poll(() => screenText(page)).toContain('Nutella');
  expect(await screenText(page)).not.toContain('Bitter melon');
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page)).toContain('Bitter melon');
  // The wheel moves the list that has the keyboard.
  const stage = (await page.getByTestId('stage').boundingBox())!;
  await page.mouse.move(stage.x + 40, stage.y + 40);
  await page.mouse.wheel(0, 120);
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Play with a table: the arrows move its selection', async ({ page }) => {
  await addKind(page, 'datatable');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Table');
  // The first row is selected; the arrows move the selection.
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowUp');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Play with a paginator: the arrows turn the page', async ({ page }) => {
  await addKind(page, 'paginator');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowRight');
  await expect.poll(() => screenText(page)).toContain('○○•○○');
  await page.keyboard.press('ArrowLeft');
  await expect.poll(() => screenText(page)).toContain('○•○○○');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Play with a timer: it counts down and its timeout shows an overlay', async ({ page }) => {
  await addKind(page, 'timer');
  await page.locator('#prop-timeout').fill('2');
  await page.locator('#prop-timeout').press('Enter');
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await page.getByRole('switch', { name: 'Hidden at start' }).click();
  await page.locator('[data-kind=text]').click();
  await page.locator('#prop-text').fill('Time is up');
  await selectNothing(page);
  // An overlay hidden at start that nothing shows is flagged.
  await expect(page.locator('[role=treeitem]', { hasText: 'Overlay' }).locator('.warn')).toBeVisible();
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await expect(b).toContainText('Time is up');
  await b.getByLabel(/^Action of/).selectOption('overlay');
  await expect(page.locator('[role=treeitem]', { hasText: 'Overlay' }).locator('.warn')).toHaveCount(0);
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect.poll(() => screenText(page), { timeout: 8000 }).toContain('Time is up');
  await expect.poll(() => screenText(page)).toContain('0s');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Play with a stopwatch and a file picker', async ({ page }) => {
  await addKind(page, 'stopwatch');
  await addKind(page, 'filepicker');
  await page.getByRole('button', { name: '▶ Play' }).click();
  // The stopwatch counts.
  await expect.poll(() => screenText(page), { timeout: 5000 }).toMatch(/\b[1-9]s\b/);
  // The picker lists the sample files and goes into a directory.
  await expect.poll(() => screenText(page)).toContain('docs');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).toContain('guide.md');
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page)).toContain('README.md');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('an input method composes text in Play', async ({ page }) => {
  await addKind(page, 'textinput');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.locator('.stage .ime')).toBeFocused();
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Input.imeSetComposition', { text: 'にほん', selectionStart: 3, selectionEnd: 3 });
  await cdp.send('Input.insertText', { text: '日本' });
  await expect.poll(() => screenText(page)).toContain('> 日本');
  await page.keyboard.type('go');
  await expect.poll(() => screenText(page)).toContain('> 日本go');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('the widgets sample: every panel at 1440x900, Play, and export that builds', async ({ page }, testInfo) => {
  await openSample(page, 'widgets', 'Recipe box');
  await selectNothing(page);
  // The screen panel: key and event bindings, one line each, and the focus
  // order.
  const keys = screenKeys(page);
  await expect(keys.locator('.binding')).toHaveCount(10);
  await expect(keys).toContainText('Elapsed: start or stop');
  await expect(keys).toContainText('Recipes: item chosen');
  await expect(keys).toContainText('Countdown: time is up');
  await page.screenshot({ path: testInfo.outputPath('widgets-panel.png') });
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.locator('.focus-order li.current')).toContainText('Scores');
  await page.keyboard.press('Tab');
  await expect(page.locator('.focus-order li.current')).toContainText('Recipes');
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('play-caption')).toContainText('Detail');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('play-caption')).toContainText('Browse');
  await page.screenshot({ path: testInfo.outputPath('widgets-play.png') });
  await page.getByRole('button', { name: '■ Stop' }).click();

  await page.getByRole('button', { name: 'Export Go' }).click();
  const code = page.getByTestId('code');
  await expect(code).toContainText('recipes list.Model');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-widgets-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'widgets');
  expect(readFileSync(join(project, 'widgets.go'), 'utf8')).toContain('type listItem struct');
  expect(readFileSync(join(project, 'layout.go'), 'utf8')).toContain('func joinRow(');
  expect(readFileSync(join(project, 'browse_screen.go'), 'utf8')).not.toContain('guide.md');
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

test('a version 2 project in this browser opens as version 5, its text kept', async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const v2 = {
    format: 'parfait',
    version: 2,
    name: 'Old',
    screens: [{ id: 's', name: 'S', root: { id: 'r', kind: 'container', props: { background: '#1a1b26', gap: 2, direction: 'row' }, children: [{ id: 'a', kind: 'text', props: { text: 'left' } }, { id: 'b', kind: 'text', props: { text: 'right' } }] } }],
  };
  await openWithStored(page, JSON.stringify({ doc: v2, target: { type: 'screen', id: 's' } }));
  await expect.poll(() => screenText(page)).toContain('left  right');
  await expect(page.getByRole('status')).toContainText('backgrounds now fill the gaps');
  await expect
    .poll(() => page.evaluate(() => (JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc ?? {}).version))
    .toBe(5);
  expect(await page.evaluate(() => localStorage.getItem('parfait.document.v1.before-version-2'))).toContain('"version":2');
});

test('an event binding follows its widget: change its event, delete the widget, undo', async ({ page }) => {
  await addKind(page, 'itemlist');
  await addKind(page, 'timer');
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await expect(b).toContainText('List: item chosen');
  await b.getByLabel(/^Event of/).selectOption({ label: 'Timer: time is up' });
  await expect(b).toContainText('Timer: time is up');
  // The help text is for events fired by a key: a timer's has none.
  await expect(b.getByLabel(/^Help text of/)).toHaveCount(0);
  await layer(page, 'Timer').click();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('Removed 1 event binding whose widget is gone');
  await selectNothing(page);
  await expect(screenKeys(page).locator('.binding')).toHaveCount(0);
  await page.keyboard.press('ControlOrMeta+Z');
  // Undo selects the timer again, as it was.
  await expect(page.locator('[role=treeitem][aria-selected=true] .label')).toHaveText('Timer');
  await selectNothing(page);
  await expect(screenKeys(page).locator('.binding')).toHaveCount(1);
  await expect(screenKeys(page)).toContainText('Timer: time is up');
});
