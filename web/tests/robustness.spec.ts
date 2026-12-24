import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { cell, clickText, find, layer, layerLabels, nestedComponentsDoc, openEditor, openWithStored, screenText, stage } from './helpers';

const KEY = 'parfait.document.v1';

function futureDoc(version: number) {
  return {
    format: 'parfait',
    version,
    name: 'From the future',
    screens: [{ id: 's_a', name: 'Main', root: { id: 'n_a', kind: 'text', props: { text: 'saved by a newer parfait' } } }],
  };
}

test('an unreadable saved project is kept, offered for download and never overwritten', async ({ page }) => {
  const raw = JSON.stringify({ doc: futureDoc(99), target: { type: 'screen', id: 's_a' }, size: { w: 80, h: 24 } });
  await openWithStored(page, raw);
  const dialog = page.getByRole('alertdialog');
  await expect(dialog).toContainText('could not be opened');
  await expect(dialog).toContainText('version 99');
  // Nothing was written: not after a while, not after a reload.
  await page.waitForTimeout(400);
  expect(await page.evaluate((k) => localStorage.getItem(k), KEY)).toBe(raw);
  await page.reload();
  await expect(page.getByRole('alertdialog')).toBeVisible();
  // Starting over keeps a copy of the unreadable text.
  await page.getByRole('button', { name: 'Start a new project' }).click();
  await expect(stage(page)).toBeVisible();
  await expect.poll(() => screenText(page)).toContain('Hello from parfait');
  const backups = await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith('parfait.document.v1.unreadable.')).map((k) => localStorage.getItem(k)));
  expect(backups).toEqual([raw]);
});

test('the recovery download is a design that Open reads', async ({ page }) => {
  const raw = JSON.stringify({ doc: futureDoc(99), target: { type: 'screen', id: 's_a' }, size: { w: 80, h: 24 } });
  await openWithStored(page, raw);
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download the saved project' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-rec-'));
  const path = join(dir, download.suggestedFilename());
  await download.saveAs(path);
  const saved = JSON.parse(readFileSync(path, 'utf8'));
  expect(saved).toEqual(futureDoc(99)); // the document itself, not the storage wrapper
  // Open reads it as a design and says why this parfait cannot use it...
  let [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByRole('button', { name: 'Open a file…' }).click()]);
  await chooser.setFiles(path);
  await expect(page.getByRole('alertdialog').getByRole('status')).toContainText('newer than this parfait');
  // ...and opens it once it is a version this parfait reads.
  writeFileSync(path, JSON.stringify({ ...saved, version: 1 }));
  [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByRole('button', { name: 'Open a file…' }).click()]);
  await chooser.setFiles(path);
  await expect(stage(page)).toBeVisible();
  await expect.poll(() => screenText(page)).toContain('saved by a newer parfait');
  await expect(page.getByLabel('Project name')).toHaveValue('From the future');
});

test('Open also reads the text parfait keeps in browser storage', async ({ page }) => {
  await openEditor(page);
  const wrapper = JSON.stringify({ doc: { ...futureDoc(1), name: 'Wrapped' }, target: { type: 'screen', id: 's_a' }, size: { w: 80, h: 24 } });
  const path = join(mkdtempSync(join(tmpdir(), 'parfait-wrap-')), 'storage.json');
  writeFileSync(path, wrapper);
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.keyboard.press('ControlOrMeta+O')]);
  await chooser.setFiles(path);
  await expect(page.getByLabel('Project name')).toHaveValue('Wrapped');
});

test('an edit past a limit is refused and the saved project stays openable', async ({ page }) => {
  await openEditor(page);
  await clickText(page, 'Hello from parfait');
  // Each wrap nests the title one level deeper; parfait handles 64 levels.
  for (let i = 0; i < 66; i++) await page.keyboard.press('ControlOrMeta+G');
  await expect(page.getByRole('status')).toContainText('The wrap was not made');
  await expect(page.getByRole('status')).toContainText('levels deep');
  // The deepest of the tree's rows (it draws those in view: read the depth
  // from the stored document).
  const depth = () =>
    page.evaluate(() => {
      const deepest = (n: { children?: unknown[] }): number => 1 + Math.max(0, ...(n.children ?? []).map((c) => deepest(c as { children?: unknown[] })));
      const saved = localStorage.getItem('parfait.document.v1');
      return saved ? deepest(JSON.parse(saved).doc.screens[0].root) : 0;
    });
  await expect.poll(depth).toBe(64);
  expect(await screenText(page)).toContain('Hello from parfait');
  await page.reload();
  await expect(page.getByRole('alertdialog')).toHaveCount(0);
  await expect.poll(() => screenText(page)).toContain('Hello from parfait');
});

test('opening an invalid file leaves the project as it was', async ({ page }) => {
  await openEditor(page);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-bad-'));
  const cases = [
    ['broken.json', '{ not json'],
    ['other.json', JSON.stringify({ format: 'figma', version: 1, name: 'x', screens: [] })],
    ['badmodule.json', JSON.stringify({ format: 'parfait', version: 1, name: 'x', module: 'a/../b', screens: [{ id: 's', name: 'S', root: { id: 'r', kind: 'text' } }] })],
  ];
  for (const [name, text] of cases) {
    const path = join(dir, name);
    writeFileSync(path, text);
    const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.keyboard.press('ControlOrMeta+O')]);
    await chooser.setFiles(path);
    await expect(page.getByRole('status')).toContainText(`Cannot open ${name}`);
    await expect(page.getByLabel('Project name')).toHaveValue('My app');
    expect(await screenText(page)).toContain('Hello from parfait');
  }
});

test('paste into another window brings the components the block uses', async ({ browser }) => {
  const a = await (await browser.newContext({ permissions: ['clipboard-read', 'clipboard-write'] })).newPage();
  await openEditor(a, nestedComponentsDoc());
  // The first window saves the project it migrated to version 5. Wait for
  // that save: a save landing after the second window opened would make
  // the second window stop saving, and the end of this test wait forever.
  await expect
    .poll(() => a.evaluate(() => (JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc ?? {}).version))
    .toBe(5);
  await clickText(a, 'outer part');
  await expect(a.locator('.inspector .kind')).toContainText('Instance');
  await a.keyboard.press('ControlOrMeta+C');
  await expect(a.getByRole('status')).toContainText('Copied');

  // A second window with its own project: the internal clipboard is empty
  // there, so the paste comes through the system clipboard.
  const b = await a.context().newPage();
  await b.goto('/');
  await expect(stage(b)).toBeVisible();
  await b.getByRole('button', { name: 'New', exact: true }).click();
  await layer(b, 'App').click();
  await b.keyboard.press('ControlOrMeta+V');
  await expect.poll(() => screenText(b)).toContain('outer part');
  expect(await screenText(b)).toContain('inner part');
  await expect(b.locator('.comp')).toHaveCount(2);
  // The first window sees the second one saving and stops saving itself.
  await expect(a.getByRole('alert')).toContainText('changed in another tab');
});

test('shortcuts leave a focused control alone', async ({ page }) => {
  await openEditor(page);
  await clickText(page, 'Hello from parfait');
  await page.getByRole('radio', { name: 'Center' }).first().click();
  await page.keyboard.press('Backspace');
  await page.keyboard.press('ArrowDown');
  await expect(layer(page, 'Title')).toHaveAttribute('aria-selected', 'true');
  await page.locator('.flag-bold').click();
  await page.keyboard.press('Delete');
  await page.keyboard.press('ControlOrMeta+D');
  await expect(layer(page, 'Title')).toHaveCount(1);
  // Back on the canvas the keys work again.
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('Backspace');
  await expect(layer(page, 'Title')).toHaveCount(0);
});

test('the Go module field rejects invalid paths and New clears it', async ({ page }) => {
  await openEditor(page);
  // A click on the empty workspace clears the selection: the project shows.
  const box = (await stage(page).boundingBox())!;
  await clickText(page, 'Hello from parfait');
  await page.mouse.click(box.x + box.width / 2, box.y - 20);
  const field = page.getByLabel('Go module');
  await expect(field).toBeVisible();
  await field.fill('a/../b');
  await expect(page.locator('#module-error')).toBeVisible();
  await field.press('Enter');
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'go.mod' }).click();
  await expect(page.getByTestId('code')).toContainText('module my-app');
  await page.getByRole('button', { name: 'Close' }).click();
  await field.fill('example.com/tui');
  await expect(page.locator('#module-error')).toHaveCount(0);
  await field.press('Enter');
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'go.mod' }).click();
  await expect(page.getByTestId('code')).toContainText('module example.com/tui');
  await page.getByRole('button', { name: 'Close' }).click();
  await page.getByRole('button', { name: 'New', exact: true }).click();
  await expect(page.getByLabel('Go module')).toHaveValue('');
});

test('screens and components: rename and delete', async ({ page }) => {
  await openEditor(page);
  await page.getByRole('button', { name: 'New screen' }).click();
  await page.getByLabel('Screen name').press('Enter');
  await page.getByRole('button', { name: 'Screen', exact: true }).dblclick();
  await page.getByLabel('Screen name').fill('Help');
  await page.getByLabel('Screen name').press('Enter');
  const tab = page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Help' });
  await expect(tab).toHaveClass(/current/);
  await page.getByRole('button', { name: 'Delete screen' }).click();
  await expect(tab).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Delete screen' })).toBeDisabled();

  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  await page.locator('.comp', { hasText: 'Title' }).click();
  await page.locator('#comp-name').fill('Heading');
  await page.locator('#comp-name').press('Enter');
  await expect(page.locator('.comp')).toHaveText(/Heading/);
  await expect(page.locator('.inspector .note')).toContainText('Used once');
  await page.getByRole('button', { name: 'Delete component' }).click();
  await expect(page.getByRole('status')).toContainText('used 1 time');
  await page.getByRole('button', { name: 'Back to screens' }).click();
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+Alt+KeyB');
  await page.locator('.comp', { hasText: 'Heading' }).click();
  await page.getByRole('button', { name: 'Delete component' }).click();
  await expect(page.locator('.comp')).toHaveCount(0);
});

test('overlay anchor and offset', async ({ page }) => {
  await openEditor(page);
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await page.locator('#prop-anchor').selectOption('topLeft');
  await page.locator('#prop-offsetX').fill('3');
  await page.locator('#prop-offsetX').press('Enter');
  await page.locator('#prop-offsetY').fill('2');
  await page.locator('#prop-offsetY').press('Enter');
  await expect.poll(async () => (await screenText(page)).split('\n')[2].indexOf('╭')).toBe(3);
  await page.locator('#prop-anchor').selectOption('bottomRight');
  await page.locator('#prop-offsetX').fill('0');
  await page.locator('#prop-offsetX').press('Enter');
  await page.locator('#prop-offsetY').fill('0');
  await page.locator('#prop-offsetY').press('Enter');
  await expect.poll(async () => (await screenText(page)).split('\n')[23]).toMatch(/╰─+╯$/);
  // Wrapping the overlay keeps it where it is.
  await page.keyboard.press('Escape');
  await layer(page, 'Overlay').click();
  await page.keyboard.press('ControlOrMeta+G');
  await expect.poll(async () => (await screenText(page)).split('\n')[23]).toMatch(/╰─+╯$/);
});

test('export a project with components and overlays from the UI, and it builds', async ({ page }, testInfo) => {
  const gallery = JSON.parse(readFileSync(new URL('../../core/testdata/samples/gallery.json', import.meta.url), 'utf8'));
  await openEditor(page, gallery);
  await page.getByRole('button', { name: 'Export Go' }).click();
  await expect(page.getByRole('button', { name: 'components.go' })).toBeVisible();
  await page.getByRole('button', { name: 'overlays_screen.go' }).click();
  await expect(page.getByTestId('code')).toContainText('lipgloss.NewCompositor(');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-gallery-'));
  await download.saveAs(join(dir, 'g.zip'));
  execFileSync('unzip', ['-q', join(dir, 'g.zip'), '-d', dir]);
  try {
    execFileSync('go', ['version']);
  } catch {
    testInfo.skip(true, 'no Go toolchain');
    return;
  }
  const project = join(dir, 'gallery');
  const env = { ...process.env, GOFLAGS: '-mod=readonly', GOWORK: 'off' };
  execFileSync('go', ['vet', './...'], { cwd: project, env });
  execFileSync('go', ['build', '-o', join(dir, 'app'), '.'], { cwd: project, env });
  expect(readFileSync(join(project, 'go.mod'), 'utf8')).toContain('module example.com/gallery');
});

test('two tabs do not silently overwrite each other', async ({ page }) => {
  await openEditor(page);
  const other = await page.context().newPage();
  await other.goto('/');
  await expect(stage(other)).toBeVisible();
  await clickText(page, 'Hello from parfait');
  await page.locator('#prop-text').fill('From tab one');
  await expect(other.getByRole('alert')).toContainText('changed in another tab');
  // Tab two's edits are not saved while the warning is up...
  await clickText(other, 'Hello from parfait');
  await other.locator('#prop-text').fill('From tab two');
  await other.waitForTimeout(400);
  expect(await page.evaluate((k) => localStorage.getItem(k), KEY)).toContain('From tab one');
  // ...until it chooses to keep its version.
  await other.getByRole('button', { name: 'Keep this one' }).click();
  await expect.poll(() => page.evaluate((k) => localStorage.getItem(k), KEY)).toContain('From tab two');
  await expect(page.getByRole('alert')).toContainText('changed in another tab');
  await page.getByRole('button', { name: 'Load the other version' }).click();
  await expect.poll(() => screenText(page)).toContain('From tab two');
});

test('the last edit is saved even when the page closes at once', async ({ page }) => {
  await openEditor(page);
  await clickText(page, 'Hello from parfait');
  await page.locator('#prop-text').fill('Right before closing');
  await page.reload();
  await expect.poll(() => screenText(page)).toContain('Right before closing');
});

test('a message goes away with the next action', async ({ page }) => {
  await openEditor(page);
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+C');
  await expect(page.getByRole('status')).toContainText('Copied');
  await page.keyboard.press('ArrowDown');
  await expect(page.getByRole('status')).toHaveCount(0);
});

test('drag from the palette into the layer tree', async ({ page }) => {
  await openEditor(page);
  const intro = (await layer(page, 'Intro').boundingBox())!;
  const tile = (await page.locator('[data-kind=divider]').boundingBox())!;
  await page.mouse.move(tile.x + 10, tile.y + 10);
  await page.mouse.down();
  for (let i = 1; i <= 8; i++) await page.mouse.move(tile.x + 10 + ((intro.x + 40 - tile.x) * i) / 8, tile.y + 10 + ((intro.y + intro.height - 3 - tile.y) * i) / 8);
  await page.mouse.up();
  expect(await layerLabels(page)).toEqual(['App', 'Title', 'Intro', 'Divider', 'Spacer', 'Help']);
  const intr = await find(page, 'Drag blocks');
  expect((await screenText(page)).split('\n')[intr.row + 2]).toMatch(/─{10}/);
  void cell;
});

test('clearing the Go module goes back to the module made from the name', async ({ page }) => {
  await openEditor(page);
  const box = (await stage(page).boundingBox())!;
  await page.mouse.click(box.x + box.width / 2, box.y - 20);
  const field = page.getByLabel('Go module');
  await field.click();
  await page.keyboard.type('example.com/tui');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'go.mod' }).click();
  await expect(page.getByTestId('code')).toContainText('module example.com/tui');
  await page.getByRole('button', { name: 'Close' }).click();
  // Clear it with the keyboard.
  await field.click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.press('Backspace');
  await expect(page.locator('#module-error')).toHaveCount(0);
  await page.keyboard.press('Enter');
  await expect(field).toHaveValue('');
  await expect(field).toHaveAttribute('placeholder', 'from the name');
  await expect(field).not.toHaveAttribute('aria-invalid', 'true');
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'go.mod' }).click();
  await expect(page.getByTestId('code')).toContainText('module my-app');
});

test('a stage 1 project in this browser opens, migrated, and its text is kept', async ({ page }) => {
  const v1 = {
    format: 'parfait',
    version: 1,
    name: 'Old',
    screens: [{ id: 's_main', name: 'Main', root: { id: 'n_root', kind: 'text', props: { text: 'from stage one' } } }],
  };
  const raw = JSON.stringify({ doc: v1, target: { type: 'screen', id: 's_main' } });
  await openWithStored(page, raw);
  await expect.poll(() => screenText(page)).toContain('from stage one');
  await page.getByRole('region', { name: 'App keys' }).getByRole('button', { name: /App keys/ }).click();
  const quit = page.getByRole('list', { name: 'App keys' }).locator('.binding').first();
  await expect(quit.getByRole('button', { name: 'Edit the binding Quit' })).toContainText('Quit');
  expect(await page.evaluate(() => localStorage.getItem('parfait.document.v1.before-version-1'))).toBe(raw);
  await page.waitForTimeout(400);
  const saved = JSON.parse((await page.evaluate(() => localStorage.getItem('parfait.document.v1')))!);
  expect(saved.doc.version).toBe(5);
});

test('a project this browser cannot keep says so', async ({ page }) => {
  await openEditor(page);
  await page.evaluate(() => {
    const set = Storage.prototype.setItem;
    Storage.prototype.setItem = function (k: string, v: string) {
      if (k === 'parfait.document.v1') throw new DOMException('full', 'QuotaExceededError');
      return set.call(this, k, v);
    };
  });
  await clickText(page, 'Hello from parfait');
  await page.locator('#prop-text').fill('Too big');
  await expect(page.getByRole('status')).toContainText('did not keep the project');
});

test('a project saved while parfait was called easel opens, and its old copy is left alone', async ({ page }) => {
  const doc = { format: 'easel', version: 5, name: 'Kept', screens: [{ id: 's_a', name: 'Main', root: { id: 'n_a', kind: 'text', props: { text: 'saved under the former name' } } }] };
  const raw = JSON.stringify({ doc, target: { type: 'screen', id: 's_a' }, size: { w: 80, h: 24 } });
  await page.addInitScript((text) => {
    if (sessionStorage.getItem('parfait-test-init')) return;
    sessionStorage.setItem('parfait-test-init', '1');
    localStorage.clear();
    localStorage.setItem('easel.document.v1', text);
  }, raw);
  await page.goto('/');
  await expect.poll(() => screenText(page)).toContain('saved under the former name');
  // New saves under the new key; the former one keeps what it held.
  await page.getByRole('button', { name: 'New', exact: true }).click();
  await expect.poll(() => page.evaluate((k) => localStorage.getItem(k) ?? '', KEY)).toContain('"format":"parfait"');
  expect(await page.evaluate(() => localStorage.getItem('easel.document.v1'))).toBe(raw);
});
