import { expect, test, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { layer, openEditor, screenText } from './helpers';

// Huh forms and Glamour's Markdown, with real mouse and key events in
// headless Chromium: building a form field by field, Play (checks, moving
// on, completing, aborting), the lazily loaded Markdown renderer, and the
// forms sample exported and built.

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

/** Adds a field of a kind to the selected group, from its own properties. */
async function addField(page: Page, label: string) {
  await page.getByRole('combobox', { name: 'Add a field' }).selectOption({ label });
}

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('the palette offers a form and a Markdown block, and no field', async ({ page }) => {
  const insert = page.getByRole('region', { name: 'Insert' });
  await expect(insert.locator('[data-kind=form]')).toContainText('Form');
  await expect(insert.locator('[data-kind=markdown]')).toContainText('Markdown');
  for (const field of ['forminput', 'formtext', 'formselect', 'formmultiselect', 'formconfirm', 'formnote', 'formfilepicker', 'formgroup']) {
    await expect(insert.locator(`[data-kind=${field}]`)).toHaveCount(0);
  }
});

test('build a form: a group, each kind of field, options, a second group shown when selected', async ({ page }) => {
  await page.getByRole('button', { name: '120×40' }).click();
  await addKind(page, 'form');
  // A form starts with a group holding an input.
  await expect.poll(() => screenText(page)).toContain('Name');
  await expect(page.locator('[role=treeitem] .label')).toContainText(['Form', 'Group', 'Name']);
  // Fields are added from the group's own properties.
  await layer(page, 'Group').click();
  await page.locator('#prop-title').fill('Account');
  await expect.poll(() => screenText(page)).toContain('Account');
  const fields: [string, string][] = [
    ['Text', 'Bio'],
    ['Select', 'Plan'],
    ['Multi-select', 'Topics'],
    ['Confirm', 'Sure?'],
    ['Note', 'Read me'],
    ['File picker', 'Avatar'],
  ];
  for (const [label, title] of fields) {
    await layer(page, 'Account').click();
    await addField(page, label);
    // The new field is selected: give it a title.
    await page.locator('#prop-title').fill(title);
    await expect.poll(() => screenText(page)).toContain(title);
  }
  // A select's options are a list of rows: label, value, selected.
  await layer(page, 'Plan').click();
  const options = page.getByRole('group', { name: 'Options' });
  for (const [label, value] of [
    ['Free', 'free'],
    ['Pro', 'pro'],
  ]) {
    await options.getByRole('button', { name: '+ Option' }).click();
    const n = await options.locator('.item:not(.head)').count();
    await options.getByLabel(`Label ${n}`).fill(label);
    await options.getByLabel(`Value ${n}`).fill(value);
  }
  await options.getByLabel('Selected 2').check();
  await expect.poll(() => screenText(page)).toContain('> Pro');
  // A second group, added from the form: the canvas shows the group of the
  // selected field.
  await layer(page, 'Form').click();
  await page.getByRole('button', { name: '+ Group' }).click();
  await page.locator('#prop-title').fill('Later');
  await expect.poll(() => screenText(page)).toContain('Later');
  expect(await screenText(page)).not.toContain('Account');
  await layer(page, 'Bio').click();
  await expect.poll(() => screenText(page)).toContain('Account');
  // A form holds only its groups: a block cannot go in.
  await layer(page, 'Later').click();
  await page.locator('[data-kind=text]').click();
  await expect(layer(page, 'Text')).toHaveAttribute('aria-level', '2');
  // The last field of a group cannot go: the core refuses an empty group.
  await layer(page, 'Later').click();
  await page.locator('.part-list button').first().click();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByRole('status')).toContainText('needs');
});

test('Play a form: a check fails, the fields move on, the form completes and its binding shows a screen', async ({ page }) => {
  await page.getByRole('button', { name: 'New screen' }).click();
  const input = page.getByLabel('Screen name');
  await input.fill('Done');
  await input.press('Enter');
  await page.getByRole('button', { name: 'Main' }).click();
  await addKind(page, 'form');
  await layer(page, 'Name').click();
  await page.getByRole('switch', { name: 'Required' }).click();
  await layer(page, 'Group').click();
  await addField(page, 'Confirm');
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await expect(b).toContainText('Form: completed');
  await b.getByLabel(/^Action of/).selectOption('screen');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Form');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).toContain('input cannot be empty');
  await page.keyboard.type('Ada');
  await expect.poll(() => screenText(page)).not.toContain('input cannot be empty');
  await page.keyboard.press('Enter');
  await page.keyboard.press('y');
  await expect(page.getByTestId('play-caption')).toContainText('Done');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Play a form: its abort key aborts it, and its binding runs', async ({ page }) => {
  await addKind(page, 'form');
  await page.getByRole('radio', { name: 'Esc' }).click();
  await selectNothing(page);
  await page.getByRole('region', { name: 'Screen keys' }).getByRole('button', { name: '+ Event' }).click();
  const b = screenKeys(page).locator('.binding').last();
  await b.getByLabel(/^Event of/).selectOption({ label: 'Form: aborted' });
  await b.getByLabel(/^Action of/).selectOption('quit');
  await page.getByRole('button', { name: '▶ Play' }).click();
  await page.keyboard.type('x');
  await page.keyboard.press('Escape');
  await expect(page.getByRole('status')).toContainText('The program quit');
});

test('a Markdown block shows once the second binary has loaded it, and the first load does not fetch it', async ({ page }) => {
  const asked: string[] = [];
  page.on('request', (r) => asked.push(r.url()));
  // A design without Markdown never fetches Glamour.
  await expect.poll(() => screenText(page)).toContain('Hello');
  expect(asked.filter((u) => u.includes('/core/glamour.'))).toHaveLength(0);
  // Slow it down, to see the canvas wait quietly.
  await page.route('**/core/glamour.*', async (route) => {
    await new Promise((r) => setTimeout(r, 700));
    await route.continue();
  });
  await addKind(page, 'markdown');
  await expect(page.getByTestId('markdown-loading')).toBeVisible();
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Title');
  await expect(page.getByTestId('markdown-loading')).toHaveCount(0);
  expect(asked.filter((u) => u.includes('/core/glamour.'))).toHaveLength(1);
  // An edit renders again: the content is never stale.
  await page.locator('#prop-source').fill('# Changed\n\nNew *text*.');
  await expect.poll(() => screenText(page)).toContain('Changed');
  expect(await screenText(page)).not.toContain('Title');
});

test('Markdown in a viewport scrolls in Play', async ({ page }) => {
  await openSample(page, 'forms', 'Create your account');
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Why sign up');
  await page.getByRole('button', { name: '▶ Play' }).click();
  // shift+tab at the form's first field moves the keyboard on to the
  // viewport.
  await page.keyboard.press('Shift+Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Why');
  await expect.poll(() => screenText(page)).toContain('Why sign up');
  for (let i = 0; i < 4; i++) await page.keyboard.press('ArrowDown');
  await expect.poll(() => screenText(page)).not.toContain('Why sign up');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('the forms sample: every panel at 1440x900, two forms and copies in Play, and an export that builds', async ({ page }, testInfo) => {
  await openSample(page, 'forms', 'Create your account');
  await selectNothing(page);
  await expect(screenKeys(page)).toContainText('Signup: completed');
  await expect(screenKeys(page)).toContainText('Signup: start again');
  await page.screenshot({ path: testInfo.outputPath('forms-screen.png') });
  await layer(page, 'Plan').click();
  await expect(page.getByRole('group', { name: 'Options' }).locator('.item:not(.head)')).toHaveCount(3);
  await page.screenshot({ path: testInfo.outputPath('forms-select.png') });
  await page.getByRole('button', { name: 'Feedback', exact: true }).click();
  await page.getByRole('button', { name: '▶ Play' }).click();
  // The first copy of the card: its own rating and comment.
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('Enter');
  await page.keyboard.type('ok');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await page.keyboard.type('no');
  await page.keyboard.press('Enter');
  // The second copy's completion shows its overlay.
  await expect.poll(() => screenText(page)).toContain('Thanks for the feedback');
  await page.screenshot({ path: testInfo.outputPath('forms-play.png') });
  await page.getByRole('button', { name: '■ Stop' }).click();

  await page.getByRole('button', { name: 'Export Go' }).click();
  await expect(page.getByTestId('code')).toContainText('huh');
  const [download] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: 'Download .zip' }).click()]);
  const dir = mkdtempSync(join(tmpdir(), 'parfait-forms-'));
  const zipPath = join(dir, 'export.zip');
  await download.saveAs(zipPath);
  execFileSync('unzip', ['-q', zipPath, '-d', dir]);
  const project = join(dir, 'forms');
  const signup = readFileSync(join(project, 'sign_up_screen.go'), 'utf8');
  expect(signup).toContain('huh.NewForm(');
  expect(signup).toContain('Value(&values.Email)');
  expect(readFileSync(join(project, 'widgets.go'), 'utf8')).toContain('glamour.NewTermRenderer(');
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

test('the layer tree tells its size and place, and scrolls while a row is dragged to its edge', async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const children = Array.from({ length: 40 }, (_, i) => ({ id: `t${i}`, kind: 'text', props: { text: `Line ${i}` } }));
  await openEditor(page, {
    format: 'parfait',
    version: 3,
    name: 'Long',
    screens: [{ id: 's', name: 'S', root: { id: 'r', kind: 'container', children } }],
  });
  const first = layer(page, 'Line 0');
  await expect(first).toHaveAttribute('aria-posinset', '1');
  await expect(first).toHaveAttribute('aria-setsize', '40');
  await expect(layer(page, 'Line 1')).toHaveAttribute('aria-posinset', '2');
  await expect(layer(page, 'Column')).toHaveAttribute('aria-setsize', '1');
  const tree = page.getByRole('tree', { name: 'Layer tree' });
  await tree.evaluate((el) => (el.scrollTop = 0));
  const box = (await tree.boundingBox())!;
  const from = (await first.boundingBox())!;
  await page.mouse.move(from.x + 30, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + 30, from.y + 30, { steps: 4 });
  await page.mouse.move(box.x + 40, box.y + box.height - 4, { steps: 6 });
  await expect.poll(() => tree.evaluate((el) => el.scrollTop)).toBeGreaterThan(40);
  await page.mouse.up();
});
