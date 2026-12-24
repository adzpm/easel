import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, screenText } from './helpers';

/** Adds a block of a kind to the root of the screen with a click on its tile. */
async function addKind(page: Page, kind: string) {
  await layer(page, 'App').click();
  await page.locator(`[data-kind=${kind}]`).click();
  await expect(page.locator('[role=treeitem][aria-selected=true]')).toHaveAttribute('aria-level', '2');
}

/** Opens the App keys section of the panel. */
async function appKeys(page: Page) {
  const toggle = page.getByRole('region', { name: 'App keys' }).getByRole('button', { name: /App keys/ });
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  return page.getByRole('list', { name: 'App keys' });
}

/** Clears the selection so that the panel shows the screen and the project. */
async function selectNothing(page: Page) {
  // A click on the empty workspace around the terminal clears the selection.
  await page.locator('.viewport').click({ position: { x: 12, y: 12 } });
  await expect(page.locator('#screen-name')).toBeVisible();
}

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('add each Bubbles widget and edit a property', async ({ page }) => {
  await addKind(page, 'textinput');
  await page.locator('#prop-placeholder').fill('Your name');
  await expect.poll(() => screenText(page)).toContain('> Your name');
  await page.locator('#prop-prompt').fill('Name: ');
  await expect.poll(() => screenText(page)).toContain('Name: Your name');

  await addKind(page, 'textarea');
  await page.locator('#prop-placeholder').fill('Tell us more');
  await expect.poll(() => screenText(page)).toContain('Tell us more');
  await page.getByRole('switch', { name: 'Line numbers' }).click();

  await addKind(page, 'spinner');
  await page.locator('#prop-spinner').selectOption('line');
  await expect(page.locator('#prop-spinner')).toHaveValue('line');

  await addKind(page, 'progress');
  await page.locator('#prop-percent').fill('75');
  await page.locator('#prop-percent').press('Enter');
  await expect.poll(() => screenText(page)).toContain('75%');

  await addKind(page, 'help');
  await expect.poll(() => screenText(page)).toContain('q quit');
  await page.getByRole('switch', { name: 'Full help' }).click();

  await addKind(page, 'viewport');
  await page.locator('[data-kind=text]').click();
  await page.locator('#prop-text').fill('inside the viewport');
  await expect.poll(() => screenText(page)).toContain('inside the viewport');
  const labels = await page.locator('[role=treeitem] .label').allTextContents();
  expect(labels).toEqual(expect.arrayContaining(['Text input', 'Text area', 'Spinner', 'Progress', 'Help', 'Viewport']));
});

test('a list property: suggestions of a text input', async ({ page }) => {
  await addKind(page, 'textinput');
  await page.getByRole('button', { name: '+ Suggestion' }).click();
  await page.getByLabel('Suggestion 1', { exact: true }).fill('Ada Lovelace');
  await page.getByRole('button', { name: '+ Suggestion' }).click();
  await page.getByLabel('Suggestion 2', { exact: true }).fill('Alan Turing');
  await page.getByRole('button', { name: 'Move suggestion 2 up' }).click();
  await expect(page.getByLabel('Suggestion 1', { exact: true })).toHaveValue('Alan Turing');
  await page.getByRole('button', { name: 'Remove suggestion 2' }).click();
  await expect(page.getByLabel('Suggestion 2', { exact: true })).toHaveCount(0);
  // Play: typing the start of the suggestion shows the rest.
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.type('Al');
  await expect.poll(() => screenText(page)).toContain('Alan Turing');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('define key bindings: record keys, pick the action and the screen', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  await page.getByLabel('Screen name').fill('Settings');
  await page.getByLabel('Screen name').press('Enter');
  await page.getByRole('navigation', { name: 'Screens' }).getByRole('button', { name: 'Main' }).click();
  await selectNothing(page);

  const screenKeys = page.getByRole('list', { name: 'Screen keys' });
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Key binding' }).click();
  const binding = screenKeys.locator('.binding').first();
  await binding.getByLabel('Binding name').fill('Open settings');
  // Record a key with a real key press, then remove the default one.
  await binding.getByRole('button', { name: 'Add a key to Open settings' }).click();
  await page.keyboard.press('s');
  await expect(binding.locator('[data-key=s]')).toBeVisible();
  const first = await binding.locator('[data-key]').first().getAttribute('data-key');
  // A new binding starts on a key no terminal remaps and no widget uses.
  expect(first).toBe('f2');
  await binding.getByRole('button', { name: `Remove the key ${first} from Open settings` }).click();
  await expect(binding.locator('[data-key]')).toHaveCount(1);
  await binding.getByLabel('Action of Open settings').selectOption('screen');
  await expect(binding.getByLabel('Screen Open settings shows')).toHaveValue(/.+/);
  await binding.getByLabel('Screen Open settings shows').selectOption({ label: 'Settings' });
  await binding.getByLabel('Help text of Open settings').fill('settings');

  // A key the app already uses is refused, and the binding keeps its keys.
  await binding.getByRole('button', { name: 'Add a key to Open settings' }).click();
  await page.keyboard.press('q');
  await expect(page.getByRole('status')).toContainText('already uses');
  await expect(binding.locator('[data-key]')).toHaveCount(1);
  // Closed, the binding is one line.
  await binding.getByRole('button', { name: 'Edit the binding Open settings' }).click();
  await expect(binding.getByLabel('Binding name')).toHaveCount(0);
  await expect(binding.getByRole('button', { name: 'Edit the binding Open settings' })).toContainText('→ Settings');

  // App keys: a binding that goes back, recorded with Escape.
  const keysList = await appKeys(page);
  await page.getByRole('region', { name: 'App keys' }).getByRole('button', { name: '+ Key binding' }).click();
  const back = keysList.locator('.binding').nth(1);
  await back.getByLabel('Binding name').fill('Back');
  await back.getByLabel('Action of Back').selectOption('back');
  await back.getByRole('button', { name: 'Add a key to Back' }).click();
  await page.keyboard.press('Escape');
  await expect(back.locator('[data-key=esc]')).toBeVisible();

  // Play: s shows Settings, esc goes back to Main.
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByTestId('play-caption')).toContainText('Main');
  await page.keyboard.press('s');
  await expect(page.getByTestId('play-caption')).toContainText('Settings');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('play-caption')).toContainText('Main');
  // q quits the program, which ends Play.
  await page.keyboard.press('q');
  await expect(page.getByRole('button', { name: '▶ Play' })).toBeVisible();
  await expect(page.getByRole('status')).toContainText('quit');

  // The export handles the binding in the screen's file, with the command
  // the developer's code can return too.
  await page.getByRole('button', { name: 'Export Go' }).click();
  await page.getByRole('button', { name: 'main_screen.go' }).click();
  await expect(page.getByTestId('code')).toContainText('case key.Matches(msg, mainKeys.OpenSettings):');
  await expect(page.getByTestId('code')).toContainText('return m, showScreen(settingsScreen)');
});

test('focus order: reorder, take a widget out, and Tab through it in Play', async ({ page }) => {
  await addKind(page, 'textinput');
  await page.getByLabel('Name', { exact: true }).fill('First');
  await addKind(page, 'textinput');
  await page.getByLabel('Name', { exact: true }).fill('Second');
  await addKind(page, 'textinput');
  await page.getByLabel('Name', { exact: true }).fill('Third');
  await page.getByRole('switch', { name: 'Takes focus' }).click();
  await selectNothing(page);
  const order = page.getByRole('region', { name: 'Focus order' }).locator('li');
  await expect(order).toHaveText([/First/, /Second/]);
  await page.getByRole('button', { name: 'Move Second up the focus order' }).click();
  await expect(order).toHaveText([/Second/, /First/]);

  // Tab moves the keyboard along the order.
  const keysList = await appKeys(page);
  await page.getByRole('region', { name: 'App keys' }).getByRole('button', { name: '+ Key binding' }).click();
  const next = keysList.locator('.binding').nth(1);
  await next.getByLabel('Binding name').fill('Next');
  await next.getByLabel('Action of Next').selectOption('focusNext');
  await next.getByRole('button', { name: 'Add a key to Next' }).click();
  await page.keyboard.press('Tab');
  await expect(next.locator('[data-key=tab]')).toBeVisible();

  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Second');
  await page.keyboard.type('two');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to First');
  await page.keyboard.type('one');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Second');
  const text = await screenText(page);
  expect(text).toContain('> one');
  expect(text).toContain('> two');
});

test('Play: type into a text input, spinners turn, and Stop leaves the design unchanged', async ({ page }) => {
  await addKind(page, 'spinner');
  await addKind(page, 'textinput');
  const design = await screenText(page);
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.locator('.stage .ime')).toBeFocused();
  // q types into the input instead of quitting while the input has the keyboard.
  await page.keyboard.type('quiet q');
  await expect.poll(() => screenText(page)).toContain('> quiet q');
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Backspace');
  await expect.poll(() => screenText(page)).toMatch(/> quiet\s/);
  // The spinner turns on its own.
  const before = await screenText(page);
  await expect.poll(() => screenText(page), { timeout: 3000 }).not.toBe(before);
  // Pasting goes to the input too.
  await page.evaluate(() => navigator.clipboard.writeText(' pasted'));
  await page.keyboard.press('ControlOrMeta+V');
  await expect.poll(() => screenText(page)).toContain('quiet pasted');
  await page.getByRole('button', { name: '■ Stop' }).click();
  await expect.poll(() => screenText(page)).toBe(design);
  expect(await page.locator('[role=treeitem] .label').allTextContents()).toEqual(expect.arrayContaining(['Spinner', 'Text input']));
});

test('an overlay hidden at start: edit it, then show it with a key in Play', async ({ page }) => {
  await page.getByRole('button', { name: '+ Overlay' }).click();
  await page.getByRole('switch', { name: 'Hidden at start' }).click();
  await page.locator('[data-kind=text]').click();
  await page.locator('#prop-text').fill('Are you sure?');
  // While it is selected, the canvas shows it.
  await expect.poll(() => screenText(page)).toContain('Are you sure?');
  await selectNothing(page);
  await expect.poll(() => screenText(page)).not.toContain('Are you sure?');
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Key binding' }).click();
  const b = page.getByRole('list', { name: 'Screen keys' }).locator('.binding').first();
  await b.getByLabel('Action of Key').selectOption('overlay');
  await b.getByRole('button', { name: 'Add a key to Key' }).click();
  await page.keyboard.press('?');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('?');
  await expect.poll(() => screenText(page)).toContain('Are you sure?');
  await page.keyboard.press('?');
  await expect.poll(() => screenText(page)).not.toContain('Are you sure?');
  await page.keyboard.press('ControlOrMeta+Period');
  await expect(page.getByRole('button', { name: '▶ Play' })).toBeVisible();
});

test('Play: a viewport scrolls with the keys when it has the keyboard', async ({ page }) => {
  await addKind(page, 'viewport');
  await page.getByRole('radio', { name: 'Fixed' }).nth(1).click();
  await page.locator('input[aria-label="Height in cells"]').fill('2');
  await page.locator('input[aria-label="Height in cells"]').press('Enter');
  for (const t of ['line one', 'line two', 'line three', 'line four']) {
    await layer(page, 'Viewport').click();
    await page.locator('[data-kind=text]').click();
    await page.locator('#prop-text').fill(t);
  }
  await expect.poll(() => screenText(page)).toContain('line two');
  expect(await screenText(page)).not.toContain('line three');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await expect.poll(() => screenText(page)).toContain('line four');
  expect(await screenText(page)).not.toContain('line one');
});

test('export a design with widgets and bindings: it vets and builds', async ({ page }, testInfo) => {
  await addKind(page, 'textinput');
  await addKind(page, 'spinner');
  await addKind(page, 'help');
  await page.getByRole('button', { name: 'Export Go' }).click();
  const code = page.getByTestId('code');
  await expect(code).toContainText('input textinput.Model');
  await expect(code).toContainText('m.help.View(appKeys)');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-export-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'my-app');
  expect(readFileSync(join(project, 'go.mod'), 'utf8')).toContain('charm.land/bubbles/v2');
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
