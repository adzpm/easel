import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, screenText } from './helpers';

// Flows across interactions, components, undo, export and files, with real
// mouse and key events.

async function addKind(page: Page, kind: string, into = 'App') {
  await layer(page, into).click();
  await page.locator(`[data-kind=${kind}]`).click();
}

async function name(page: Page, n: string) {
  await page.getByLabel('Name', { exact: true }).fill(n);
  // Leave the field, so that the editor's shortcuts work again.
  await page.getByLabel('Name', { exact: true }).press('Escape');
}

async function selectNothing(page: Page) {
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await expect(page.locator('#screen-name')).toBeVisible();
}

async function appKeys(page: Page) {
  const toggle = page.getByRole('region', { name: 'App keys' }).getByRole('button', { name: /App keys/ });
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  return page.getByRole('list', { name: 'App keys' });
}

/** Adds a binding to the screen (or the app) and gives it a name, a key and an action. */
async function bind(page: Page, scope: 'Screen keys' | 'App keys', bindingName: string, key: string, action: string, target?: string) {
  if (scope === 'App keys') await appKeys(page);
  await page.getByRole('region', { name: scope }).getByRole('button', { name: '+ Key binding' }).click();
  const b = page.getByRole('list', { name: scope }).locator('.binding').last();
  await b.getByLabel('Binding name').fill(bindingName);
  const first = await b.locator('[data-key]').first().getAttribute('data-key');
  await b.getByRole('button', { name: `Add a key to ${bindingName}` }).click();
  await page.keyboard.press(key);
  if (first !== key.toLowerCase()) await b.getByRole('button', { name: `Remove the key ${first} from ${bindingName}` }).click();
  await expect(b.locator('[data-key]')).toHaveCount(1);
  await b.getByLabel(`Action of ${bindingName}`).selectOption(action);
  if (target) await b.locator('select').nth(1).selectOption({ label: target });
  await b.getByRole('button', { name: `Edit the binding ${bindingName}` }).click();
  return b;
}

/** Downloads the export, then vets and builds it. */
async function exportBuilds(page: Page, testInfo: { skip: (c: boolean, m: string) => void }) {
  await page.getByRole('button', { name: 'Export Go' }).click();
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-flow-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, download.suggestedFilename().replace(/\.zip$/, ''));
  try {
    execFileSync('go', ['version']);
  } catch {
    testInfo.skip(true, 'no Go toolchain to build the export');
    return project;
  }
  const env = { ...process.env, GOFLAGS: '-mod=readonly', GOWORK: 'off' };
  execFileSync('go', ['vet', './...'], { cwd: project, env });
  execFileSync('go', ['build', '-o', join(dir, 'app'), '.'], { cwd: project, env });
  return project;
}

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('components made from blocks that hold widgets export and build', async ({ page }, testInfo) => {
  // A help on its own, made a component: no Init or Update in its model.
  await addKind(page, 'help');
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  await expect(page.locator('.comp', { hasText: 'Help' })).toBeVisible();
  // A row with a text input and a progress bar, made a component and placed twice.
  await addKind(page, 'container');
  await page.getByRole('radio', { name: 'Row' }).click();
  await name(page, 'Field row');
  await addKind(page, 'textinput', 'Field row');
  await addKind(page, 'progress', 'Field row');
  await layer(page, 'Field row').click();
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  await page.locator('.comp', { hasText: 'Field row' }).click();
  await expect(page.locator('#comp-name')).toHaveValue('Field row');
  await page.getByRole('button', { name: 'Back to screens' }).click();
  const tile = page.locator('.comp', { hasText: 'Field row' });
  await layer(page, 'App').click();
  await tile.hover();
  await page.mouse.down();
  await page.mouse.move(700, 300, { steps: 6 });
  await page.mouse.up();
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'components.go' }).click();
  await expect(page.getByTestId('code')).toContainText('type fieldRowModel struct');
  await expect(page.getByTestId('code')).toContainText('type helpModel struct');
  await page.getByRole('button', { name: 'Close' }).click();
  await exportBuilds(page, testInfo);
});

test('undo and redo go through binding edits, key recording, focus order and Play', async ({ page }) => {
  await addKind(page, 'textinput');
  await name(page, 'One');
  await addKind(page, 'textinput');
  await name(page, 'Two');
  await selectNothing(page);
  const start = await screenText(page);
  await bind(page, 'Screen keys', 'Hop', 'F8', 'focusNext');
  await page.getByRole('button', { name: 'Move Two up the focus order' }).click();
  await expect(page.getByRole('region', { name: 'Focus order' }).locator('li')).toHaveText([/Two/, /One/]);
  // Play does not enter the history.
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.type('x');
  await page.getByRole('button', { name: '■ Stop' }).click();
  await selectNothing(page);
  const hop = page.getByRole('list', { name: 'Screen keys' }).locator('.binding');
  await expect(hop).toHaveCount(1);
  // Undo the reorder, then the binding's edits, one step at a time, back to no binding.
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(page.getByRole('region', { name: 'Focus order' }).locator('li')).toHaveText([/One/, /Two/]);
  for (let i = 0; i < 10 && (await hop.count()) > 0; i++) await page.keyboard.press('ControlOrMeta+Z');
  await expect(hop).toHaveCount(0);
  // Redo brings it all back.
  for (let i = 0; i < 12; i++) await page.keyboard.press('ControlOrMeta+Shift+Z');
  await expect(hop).toHaveCount(1);
  await expect(hop.getByRole('button', { name: 'Edit the binding Hop' })).toContainText('Focus next');
  await expect(page.getByRole('region', { name: 'Focus order' }).locator('li')).toHaveText([/Two/, /One/]);
  expect(await screenText(page)).toBe(start);
});

test('deleting a screen or an overlay takes its bindings, and undo brings them back', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  await page.getByLabel('Screen name').fill('Settings');
  await page.getByLabel('Screen name').press('Enter');
  await page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Main' }).click();
  await selectNothing(page);
  await bind(page, 'App keys', 'Settings', 'F7', 'screen', 'Settings');
  await page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Settings' }).click();
  await selectNothing(page);
  await page.getByRole('button', { name: 'Delete screen' }).click();
  await expect(page.getByRole('status')).toContainText('Removed 1 key binding');
  const list = await appKeys(page);
  await expect(list.getByRole('button', { name: 'Edit the binding Settings' })).toHaveCount(0);
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(list.getByRole('button', { name: 'Edit the binding Settings' })).toHaveCount(1);

  // An overlay and the binding that toggles it.
  await page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Main' }).click();
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await selectNothing(page);
  await bind(page, 'Screen keys', 'Ask', 'F6', 'overlay');
  await layer(page, 'Overlay').click();
  await page.keyboard.press('Backspace');
  await expect(page.getByRole('status')).toContainText('Removed 1 key binding');
  await selectNothing(page);
  await expect(page.getByRole('list', { name: 'Screen keys' }).locator('.binding')).toHaveCount(0);
  await page.keyboard.press('ControlOrMeta+Z');
  await selectNothing(page);
  await expect(page.getByRole('list', { name: 'Screen keys' }).getByRole('button', { name: 'Edit the binding Ask' })).toContainText('Overlay');
});

test('focus order through components: make component and detach keep it', async ({ page }) => {
  await addKind(page, 'container');
  await name(page, 'Card');
  await addKind(page, 'textinput', 'Card');
  await name(page, 'Inner');
  await addKind(page, 'textinput');
  await name(page, 'Outer');
  await selectNothing(page);
  const order = page.getByRole('region', { name: 'Focus order' }).locator('li');
  await page.getByRole('button', { name: 'Move Outer up the focus order' }).click();
  await expect(order).toHaveText([/Outer/, /Inner/]);
  await layer(page, 'Card').click();
  await page.keyboard.press('ControlOrMeta+Alt+KeyK');
  await selectNothing(page);
  await expect(order).toHaveText([/Outer/, /Card › Inner/]);
  // Detach: the copy's widget keeps its place.
  await layer(page, 'Card').click();
  await page.keyboard.press('ControlOrMeta+Alt+KeyB');
  await selectNothing(page);
  await expect(order).toHaveText([/Outer/, /^\d+ ?Inner/]);
  // The stored order holds no dead path.
  await page.waitForTimeout(400);
  const saved = JSON.parse((await page.evaluate(() => localStorage.getItem('parfait.document.v1')))!);
  const ids = new Set<string>();
  const walk = (n: { id: string; children?: unknown[] }) => {
    ids.add(n.id);
    (n.children as (typeof n)[] | undefined)?.forEach(walk);
  };
  walk(saved.doc.screens[0].root);
  for (const p of saved.doc.screens[0].focus ?? []) expect(ids.has(p)).toBe(true);
});

test('a hidden overlay with a field: Tab skips it until a key shows it', async ({ page }) => {
  await addKind(page, 'textinput');
  await name(page, 'Main field');
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await page.getByRole('switch', { name: 'Hidden at start' }).click();
  await page.locator('[data-kind=textinput]').click();
  await name(page, 'Secret');
  await selectNothing(page);
  await expect(page.getByRole('region', { name: 'Focus order' }).locator('li').nth(1)).toContainText('(hidden)');
  await bind(page, 'App keys', 'Next', 'Tab', 'focusNext');
  await bind(page, 'Screen keys', 'Reveal', 'F9', 'overlay');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Main field');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Main field');
  await page.keyboard.press('F9');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Secret');
  await page.keyboard.type('psst');
  await expect.poll(() => screenText(page)).toContain('psst');
  await page.keyboard.press('F9');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Main field');
  await expect.poll(() => screenText(page)).not.toContain('psst');
});

test('a text area keeps Enter while it has the keyboard, and the panel says so', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  await page.getByLabel('Screen name').fill('Done');
  await page.getByLabel('Screen name').press('Enter');
  await page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Main' }).click();
  await addKind(page, 'textarea');
  await name(page, 'Notes');
  await selectNothing(page);
  const submit = await bind(page, 'Screen keys', 'Submit', 'Enter', 'screen', 'Done');
  await expect(submit.locator('.hint')).toContainText('enter goes to Notes while it has the keyboard');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.type('first');
  await page.keyboard.press('Enter');
  await page.keyboard.type('second');
  await expect(page.getByTestId('play-caption')).toContainText('Main');
  await expect.poll(() => screenText(page)).toContain('second');
  expect(await screenText(page)).toContain('first');
});

test('handlers for "your code" export, with comments, and build', async ({ page }, testInfo) => {
  await addKind(page, 'textinput');
  await selectNothing(page);
  await bind(page, 'Screen keys', 'Check name', 'F2', 'none');
  await bind(page, 'App keys', 'Refresh', 'F5', 'none');
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'main_screen.go' }).click();
  await expect(page.getByTestId('code')).toContainText('func (m mainModel) checkName() (mainModel, tea.Cmd)');
  await expect(page.getByTestId('code')).toContainText('this is the place for your code');
  await page.getByRole('button', { name: 'main.go' }).click();
  await expect(page.getByTestId('code')).toContainText('func (a app) refresh() (app, tea.Cmd)');
  await page.getByRole('button', { name: 'Close' }).click();
  await exportBuilds(page, testInfo);
});

test('a version 1 file opens through Open, migrated', async ({ page }) => {
  const path = join(mkdtempSync(join(tmpdir(), 'parfait-v1-')), 'old.parfait.json');
  writeFileSync(
    path,
    JSON.stringify({
      format: 'parfait',
      version: 1,
      name: 'Old file',
      screens: [{ id: 's_old', name: 'Old', root: { id: 'n_old', kind: 'text', props: { text: 'stage one file' } } }],
    }),
  );
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByRole('button', { name: 'Open', exact: true }).click()]);
  await chooser.setFiles(path);
  await expect.poll(() => screenText(page)).toContain('stage one file');
  await expect(page.getByLabel('Project name')).toHaveValue('Old file');
  await selectNothing(page);
  const list = await appKeys(page);
  await expect(list.getByRole('button', { name: 'Edit the binding Quit' })).toContainText('q');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('q');
  await expect(page.getByRole('status')).toContainText('quit');
});

test('a toggle key the widget inside uses still closes its overlay, and the keyboard goes back', async ({ page }) => {
  await addKind(page, 'textinput');
  await name(page, 'First');
  await addKind(page, 'textinput');
  await name(page, 'Second');
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await page.getByRole('switch', { name: 'Hidden at start' }).click();
  await page.locator('[data-kind=textarea]').click();
  await name(page, 'Note');
  await selectNothing(page);
  await bind(page, 'App keys', 'Next', 'Tab', 'focusNext');
  const toggle = await bind(page, 'Screen keys', 'Note', 'Control+t', 'overlay');
  // ctrl+t transposes in a text area, but the toggle of its own overlay wins: no hint.
  await expect(toggle.locator('.hint')).toHaveCount(0);
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Second');
  await page.keyboard.press('Control+t');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Note');
  await page.keyboard.type('remember');
  await page.keyboard.press('Control+t');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Second');
  await expect.poll(() => screenText(page)).not.toContain('remember');
});

test('the Terms dialog of the sign-up sample wraps its text at its width in Play', async ({ page }) => {
  const [chooser] = await Promise.all([page.waitForEvent('filechooser'), page.getByRole('button', { name: 'Open', exact: true }).click()]);
  await chooser.setFiles('../core/testdata/samples/signup.json');
  await expect.poll(() => screenText(page)).toContain('Create an account');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('F1');
  await expect.poll(() => screenText(page)).toContain('2. Keep your password to');
  const text = await screenText(page);
  expect(text).toContain('1. Be kind.');
  expect(text).toContain('yourself, and change it when');
  await page.screenshot({ path: test.info().outputPath('signup-terms-play.png') });
});
