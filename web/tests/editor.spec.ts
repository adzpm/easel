import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { cell, cellSize, center, clickText, drag, find, layer, layerLabels, openEditor, screenText, stage } from './helpers';

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('the starter screen renders on the canvas', async ({ page }) => {
  const text = await screenText(page);
  expect(text).toContain('Hello from parfait');
  expect(text).toContain('q quit');
  await expect(stage(page)).toHaveAttribute('data-cols', '80');
  await expect(stage(page)).toHaveAttribute('data-rows', '24');
});

test('drag a block from the palette onto the canvas', async ({ page }) => {
  const before = (await layerLabels(page)).length;
  const help = await find(page, 'q quit');
  // Drop just above the help line, inside the root column.
  await drag(page, await center(page.locator('[data-kind=table]')), await cell(page, 20, help.row - 1));
  await expect.poll(async () => (await layerLabels(page)).length).toBe(before + 1);
  await expect.poll(() => screenText(page)).toContain('Linus');
  await expect(page.locator('.inspector .kind')).toContainText('Static table');
});

test('nest a block in a new container', async ({ page }) => {
  await layer(page, 'App').click();
  await page.locator('[data-kind=container]').click();
  const column = page.locator('[role=treeitem][aria-selected=true]');
  await expect(column).toHaveAttribute('aria-level', '2');
  // Make it a bordered row so it is easy to aim at.
  await page.getByRole('radio', { name: 'Row' }).click();
  await page.locator('#prop-border').selectOption('rounded');
  const box = await page.getByTestId('selection').boundingBox();
  await drag(page, await center(page.locator('[data-kind=text]')), { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 });
  const nested = page.locator('[role=treeitem][aria-selected=true]');
  await expect(nested).toHaveAttribute('aria-level', '3');
  await expect(nested.locator('.label')).toHaveText('Text');
  expect(await screenText(page)).toMatch(/╭─+╮\n\s*│Text\s*│/);
});

test('edit a property and see the canvas follow', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await expect(page.locator('.inspector .name')).toHaveValue('Title');
  const field = page.locator('#prop-text');
  await field.click();
  await page.keyboard.press('ControlOrMeta+A');
  await page.keyboard.type('Inbox zero');
  await expect.poll(() => screenText(page)).toContain('Inbox zero');
  // Turn italic off and on, and pick a color from the palette.
  await page.locator('.flag-italic').click();
  await expect(page.locator('.flag-italic')).toHaveAttribute('aria-pressed', 'true');
  await page.locator('#prop-foreground').fill('#ff0000');
  await page.keyboard.press('Escape');
  // Undo goes back over the color, the attribute and the text in three steps.
  await page.keyboard.press('ControlOrMeta+Z');
  await page.keyboard.press('ControlOrMeta+Z');
  await page.keyboard.press('ControlOrMeta+Z');
  await expect.poll(() => screenText(page)).toContain('Hello from parfait');
});

test('resize a block in whole cells with the handle', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  const handle = page.locator('[data-handle=e]');
  await expect(handle).toBeVisible();
  const { w } = await cellSize(page);
  const from = await center(handle);
  await drag(page, from, { x: from.x + 10 * w + 2, y: from.y });
  await expect(page.getByRole('radio', { name: 'Fixed' }).first()).toHaveAttribute('aria-checked', 'true');
  await expect(page.locator('input[aria-label="Width in cells"]')).toHaveValue('28');
  await expect(page.getByTestId('selection-size')).toContainText('28×1');
  // The bottom handle sets a fixed height.
  const s = await center(page.locator('[data-handle=s]'));
  const { h } = await cellSize(page);
  await drag(page, s, { x: s.x, y: s.y + 2 * h });
  await expect(page.locator('input[aria-label="Height in cells"]')).toHaveValue('3');
});

test('copy, paste, undo and redo with the keyboard', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+C');
  await page.keyboard.press('ControlOrMeta+V');
  await expect(layer(page, 'Title')).toHaveCount(2);
  expect((await screenText(page)).match(/Hello from parfait/g)).toHaveLength(2);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(layer(page, 'Title')).toHaveCount(1);
  await page.keyboard.press('ControlOrMeta+Shift+Z');
  await expect(layer(page, 'Title')).toHaveCount(2);
  // Cut takes it out; paste puts it back after the selection.
  await page.keyboard.press('ControlOrMeta+X');
  await expect(layer(page, 'Title')).toHaveCount(1);
  await page.keyboard.press('ControlOrMeta+V');
  await expect(layer(page, 'Title')).toHaveCount(2);
  // Duplicate and delete.
  await page.keyboard.press('ControlOrMeta+D');
  await expect(layer(page, 'Title')).toHaveCount(3);
  await page.keyboard.press('Delete');
  await expect(layer(page, 'Title')).toHaveCount(2);
});

test('move through the layers with the arrow keys and rename', async ({ page }) => {
  await layer(page, 'Title').click();
  await page.keyboard.press('ArrowDown');
  await expect(layer(page, 'Intro')).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ArrowLeft');
  await expect(layer(page, 'App')).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ArrowRight');
  await expect(layer(page, 'Title')).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('Alt+ArrowDown');
  expect((await layerLabels(page)).slice(0, 3)).toEqual(['App', 'Intro', 'Title']);
  await page.keyboard.press('Enter');
  await page.keyboard.type('Heading');
  await page.keyboard.press('Enter');
  await expect(layer(page, 'Heading')).toHaveAttribute('aria-selected', 'true');
});

test('reorder and reparent by dragging in the layer tree', async ({ page }) => {
  await drag(page, await center(layer(page, 'Help')), { ...(await center(layer(page, 'Title'))), y: (await layer(page, 'Title').boundingBox())!.y + 3 });
  expect(await layerLabels(page)).toEqual(['App', 'Help', 'Title', 'Intro', 'Spacer']);
  expect((await find(page, 'q quit')).row).toBeLessThan((await find(page, 'Hello from parfait')).row);
});

test('move a block on the canvas by dragging it', async ({ page }) => {
  const help = await find(page, 'q quit');
  const title = await find(page, 'Hello from parfait');
  // Dropped on the lower half of the title, it lands right after it.
  await drag(page, await cell(page, help.col + 1, help.row), await cell(page, title.col + 4, title.row));
  expect(await layerLabels(page)).toEqual(['App', 'Title', 'Help', 'Intro', 'Spacer']);
  expect((await find(page, 'q quit')).row).toBe(title.row + 1);
});

test('switch the preview size', async ({ page }) => {
  await page.getByRole('button', { name: '120×40' }).click();
  await expect(stage(page)).toHaveAttribute('data-cols', '120');
  await expect(stage(page)).toHaveAttribute('data-rows', '40');
  await page.getByLabel('Columns').fill('50');
  await page.getByLabel('Columns').press('Enter');
  await page.getByLabel('Rows').fill('12');
  await page.getByLabel('Rows').press('Enter');
  await expect(stage(page)).toHaveAttribute('data-cols', '50');
  // The intro wraps in the narrow terminal and the help line stays at the bottom.
  await expect.poll(async () => (await screenText(page)).split('\n').length).toBe(12);
  const lines = (await screenText(page)).split('\n');
  expect(lines[10]).toContain('q quit');
});

test('make a component, place it, edit it and detach a copy', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  const comp = page.locator('.comp', { hasText: 'Title' });
  await expect(comp).toBeVisible();
  await expect(comp.locator('.uses')).toHaveText('1');
  // Drag a second copy above the help line.
  const help = await find(page, 'q quit');
  await drag(page, await center(comp), await cell(page, 10, help.row - 1));
  await expect(comp.locator('.uses')).toHaveText('2');
  // Edit the component: both copies follow.
  await comp.click();
  await expect(page.locator('.tab.component')).toContainText('Title');
  await layer(page, 'Title').click();
  await page.locator('#prop-text').fill('Shared title');
  await page.getByRole('button', { name: 'Main' }).click();
  await expect.poll(async () => (await screenText(page)).match(/Shared title/g)?.length).toBe(2);
  // Detach one copy and change it alone.
  await clickText(page, 'Shared title');
  await page.keyboard.press('ControlOrMeta+Alt+KeyB');
  await page.locator('#prop-text').fill('Only here');
  await expect.poll(() => screenText(page)).toContain('Only here');
  expect(await screenText(page)).toContain('Shared title');
});

test('wrap, unwrap and add an overlay', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await page.keyboard.press('ControlOrMeta+G');
  await expect(layer(page, 'Column')).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('ControlOrMeta+Shift+G');
  await expect(layer(page, 'Column')).toHaveCount(0);
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await expect(layer(page, 'Overlay')).toHaveAttribute('aria-selected', 'true');
  await expect(page.locator('#prop-anchor')).toHaveValue('center');
  expect(await screenText(page)).toMatch(/╭─+╮/);
});

test('export the Go code: copy, download, and it builds', async ({ page }, testInfo) => {
  await page.getByRole('button', { name: 'Export Go' }).click();
  const code = page.getByTestId('code');
  await expect(code).toContainText('func (m mainModel) View() string');
  await expect(code).toContainText('"Hello from parfait"');
  await page.getByRole('button', { name: 'Copy file' }).click();
  await expect(page.getByRole('button', { name: 'Copied' })).toBeVisible();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain('package main');
  await page.getByRole('button', { name: 'main.go' }).click();
  await expect(code).toContainText('tea.NewProgram');

  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  expect(download.suggestedFilename()).toBe('my-app.zip');
  const dir = mkdtempSync(join(tmpdir(), 'parfait-export-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'my-app');
  expect(readFileSync(join(project, 'go.mod'), 'utf8')).toContain('charm.land/lipgloss/v2');
  try {
    execFileSync('go', ['version']);
  } catch {
    testInfo.skip(true, 'no Go toolchain to build the export');
    return;
  }
  const env = { ...process.env, GOFLAGS: '-mod=readonly', GOWORK: 'off' };
  execFileSync('go', ['vet', './...'], { cwd: project, env });
  execFileSync('go', ['build', '-o', join(dir, 'app'), '.'], { cwd: project, env });
  await page.keyboard.press('Escape');
  await expect(code).toHaveCount(0);
});

test('save the design and open it again', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await page.locator('#prop-text').fill('Saved title');
  await page.locator('#prop-text').blur();
  const [download] = await Promise.all([page.waitForEvent('download'), page.keyboard.press('ControlOrMeta+S')]);
  expect(download.suggestedFilename()).toBe('my-app.parfait.json');
  const path = join(mkdtempSync(join(tmpdir(), 'parfait-save-')), 'design.json');
  await download.saveAs(path);
  const doc = JSON.parse(readFileSync(path, 'utf8'));
  expect(doc.format).toBe('parfait');
  doc.name = 'Reopened';
  writeFileSync(path, JSON.stringify(doc));

  await page.getByRole('button', { name: 'New', exact: true }).click();
  await expect.poll(() => screenText(page)).toContain('Hello from parfait');
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.keyboard.press('ControlOrMeta+O')]);
  await chooser.setFiles(path);
  await expect(page.getByLabel('Project name')).toHaveValue('Reopened');
  await expect.poll(() => screenText(page)).toContain('Saved title');
});

test('the design survives a reload', async ({ page }) => {
  await clickText(page, 'Hello from parfait');
  await page.locator('#prop-text').fill('Kept');
  await page.waitForTimeout(400);
  await page.reload();
  await expect.poll(() => screenText(page)).toContain('Kept');
});

test('screens: add, rename and switch', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  const input = page.getByLabel('Screen name');
  await input.fill('Settings');
  await input.press('Enter');
  await expect(page.getByRole('button', { name: 'Settings' })).toHaveClass(/current/);
  expect((await screenText(page)).trim()).toBe('');
  await page.getByRole('button', { name: 'Main' }).click();
  await expect.poll(() => screenText(page)).toContain('Hello from parfait');
});
