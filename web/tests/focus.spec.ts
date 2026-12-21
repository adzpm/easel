import { expect, test } from '@playwright/test';
import { layer, openEditor } from './helpers';

// The fields that take the keyboard as they appear, with real mouse and key
// events in headless Chromium: each must hold the focus with its whole
// value selected, so that what is typed next replaces the value.

test.beforeEach(async ({ page }) => {
  await openEditor(page);
});

test('a double-click on a layer renames it: the name is focused and selected, typing replaces it', async ({ page }) => {
  await layer(page, 'Title').dblclick();
  const rename = page.locator('[role=treeitem] input.rename');
  await expect(rename).toBeFocused();
  await page.keyboard.type('Heading');
  await page.keyboard.press('Enter');
  await expect(layer(page, 'Heading')).toBeVisible();
  await layer(page, 'Heading').dblclick();
  await expect(rename).toBeFocused();
  await expect(rename).toHaveValue('Heading');
  await page.keyboard.type('Top');
  await page.keyboard.press('Enter');
  await expect(layer(page, 'Top')).toBeVisible();
});

test('a double-click on a screen tab renames it: the name is focused and selected, typing replaces it', async ({ page }) => {
  await page.getByRole('button', { name: 'Main', exact: true }).dblclick();
  const input = page.getByLabel('Screen name');
  await expect(input).toBeFocused();
  await expect(input).toHaveValue('Main');
  await page.keyboard.type('Home');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('button', { name: 'Home', exact: true })).toBeVisible();
});
