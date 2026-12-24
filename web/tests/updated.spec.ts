import { expect, test } from '@playwright/test';
import { openEditor, screenText } from './helpers';

// A page that stays open across a deploy asks for files the deploy removed:
// their names hold a hash of their content. Each case must say that parfait
// was updated and offer a reload, with the project kept in this browser:
// never a blank page or a half-working editor.

const gone = { status: 404, body: 'Not Found' };

const project = {
  format: 'parfait',
  version: 5,
  name: 'Kept',
  screens: [{ id: 's', name: 'S', root: { id: 'r', kind: 'container', children: [{ id: 't', kind: 'text', props: { text: 'my work' } }] } }],
};

test('the Markdown renderer is gone: the editor says parfait was updated, the project is saved, a reload brings it back', async ({ page }) => {
  await openEditor(page);
  await page.route('**/core/glamour.*', (route) => route.fulfill(gone));
  await page.locator('[role=treeitem]', { hasText: 'App' }).first().click();
  await page.locator('[data-kind=markdown]').click();
  await expect(page.getByRole('alert').filter({ hasText: 'reload to get the new version' })).toBeVisible();
  await expect(page.getByTestId('markdown-failed')).toContainText('parfait was updated');
  // The block waits with its placeholder; the rest of the editor works.
  await expect.poll(() => screenText(page)).toContain('…');
  await page.locator('#prop-source').fill('# Kept');
  // The project, Markdown block included, is in this browser.
  await expect.poll(() => page.evaluate(() => localStorage.getItem('parfait.document.v1') ?? '')).toContain('# Kept');
  await page.unroute('**/core/glamour.*');
  await page.getByRole('button', { name: 'Reload' }).click();
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Kept');
});

test('the core is gone: the page says parfait was updated instead of failing, and keeps the project', async ({ page }) => {
  await openEditor(page, project);
  await expect.poll(() => screenText(page)).toContain('my work');
  const stored = await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc);
  await page.route('**/core/parfait.*.wasm.gz', (route) => route.fulfill(gone));
  await page.reload();
  await expect(page.getByRole('alert')).toContainText('parfait was updated while this page was open');
  await expect(page.getByRole('button', { name: 'Reload' })).toBeVisible();
  expect(await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc)).toEqual(stored);
  await page.unroute('**/core/parfait.*.wasm.gz');
  await page.getByRole('button', { name: 'Reload' }).click();
  await expect.poll(() => screenText(page)).toContain('my work');
});

test("the editor's script is gone (a stale index.html): the page says parfait was updated, not a blank page", async ({ page }) => {
  await openEditor(page, project);
  await expect.poll(() => screenText(page)).toContain('my work');
  const stored = await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc);
  await page.route('**/assets/*.js', (route) => route.fulfill(gone));
  await page.reload();
  await expect(page.getByRole('alert')).toContainText('parfait was updated while this page was open');
  expect(await page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc)).toEqual(stored);
  await page.unroute('**/assets/*.js');
  await page.getByRole('button', { name: 'Reload' }).click();
  await expect.poll(() => screenText(page)).toContain('my work');
});

test('a network failure is not an update: the Markdown renderer says what failed and can be tried again', async ({ page }) => {
  await openEditor(page);
  await page.route('**/core/glamour.*', (route) => route.abort('connectionreset'));
  await page.locator('[role=treeitem]', { hasText: 'App' }).first().click();
  await page.locator('[data-kind=markdown]').click();
  await expect(page.getByTestId('markdown-failed')).toBeVisible();
  await expect(page.getByRole('alert').filter({ hasText: 'parfait was updated' })).toHaveCount(0);
  await page.unroute('**/core/glamour.*');
  await page.getByTestId('markdown-failed').getByRole('button', { name: 'Retry' }).click();
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Title');
});
