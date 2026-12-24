import { expect, type Locator, type Page, test } from '@playwright/test';
import { starterDocument } from '../src/lib/doc';
import { cell, layer, openEditor, screenText } from './helpers';

// A double-click on a block on the canvas puts the keyboard in the first
// field of its Content group, with the whole value selected. The first
// click of the double-click has already selected the block, so the field
// is on the page before the double-click asks for the focus.

/** Where a text is on the canvas, in client coordinates, once it is drawn. */
async function at(page: Page, text: string): Promise<{ x: number; y: number }> {
  await expect.poll(() => screenText(page)).toContain(text);
  const lines = (await screenText(page)).split('\n');
  const row = lines.findIndex((l) => l.includes(text));
  const col = lines[row].indexOf(text);
  return cell(page, col + Math.floor(text.length / 2), row);
}

async function dblclickText(page: Page, text: string) {
  const p = await at(page, text);
  await page.mouse.dblclick(p.x, p.y);
}

async function clickText(page: Page, text: string) {
  const p = await at(page, text);
  await page.mouse.click(p.x, p.y);
}

/** The selection of a text field, as [start, end]. */
function selection(field: Locator): Promise<[number, number]> {
  return field.evaluate((el: HTMLInputElement | HTMLTextAreaElement) => [el.selectionStart ?? -1, el.selectionEnd ?? -1]);
}

function pageErrors(page: Page): string[] {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  return errors;
}

test('a double-click on a block on the canvas focuses its first Content field, selected: typing replaces the text', async ({ page }) => {
  const errors = pageErrors(page);
  await openEditor(page);
  await dblclickText(page, 'Hello from parfait');
  await expect(layer(page, 'Title')).toHaveAttribute('aria-selected', 'true');
  const field = page.locator('#prop-text');
  await expect(field).toBeFocused();
  await expect(field).toHaveValue('Hello from parfait');
  expect(await selection(field)).toEqual([0, 'Hello from parfait'.length]);
  await page.keyboard.type('Welcome');
  await expect(field).toHaveValue('Welcome');
  await expect.poll(() => screenText(page)).toContain('Welcome');
  // The canvas and the panel follow each key; the caret stays where it was.
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.type('X');
  await expect(field).toHaveValue('WelcoXme');
  await expect.poll(() => screenText(page)).toContain('WelcoXme');
  await page.keyboard.type('Y');
  await expect(field).toHaveValue('WelcoXYme');
  await expect(field).toBeFocused();
  expect(errors).toEqual([]);
});

test('a double-click on another block while a field is focused moves the keyboard to that block', async ({ page }) => {
  await openEditor(page);
  await dblclickText(page, 'Hello from parfait');
  const field = page.locator('#prop-text');
  await expect(field).toBeFocused();
  await page.keyboard.type('First');
  await expect.poll(() => screenText(page)).toContain('First');
  await dblclickText(page, 'Drag blocks in');
  await expect(layer(page, 'Intro')).toHaveAttribute('aria-selected', 'true');
  await expect(field).toBeFocused();
  await expect(field).toHaveValue(/^Drag blocks in/);
  await page.keyboard.type('Second');
  await expect(field).toHaveValue('Second');
  await expect.poll(() => screenText(page)).toContain('Second');
  expect(await screenText(page)).toContain('First');
});

test('a click, a layer and the arrow keys select a block without taking the keyboard into a field', async ({ page }) => {
  await openEditor(page);
  const field = page.locator('#prop-text');
  await clickText(page, 'Hello from parfait');
  await expect(layer(page, 'Title')).toHaveAttribute('aria-selected', 'true');
  await expect(field).toHaveValue('Hello from parfait');
  await expect(field).not.toBeFocused();
  // The arrow keys go to the editor, not to a field: they move the selection.
  await page.keyboard.press('ArrowDown');
  await expect(layer(page, 'Intro')).toHaveAttribute('aria-selected', 'true');
  await expect(field).toHaveValue(/^Drag blocks in/);
  await expect(field).not.toBeFocused();
  await layer(page, 'Help').click();
  await expect(field).toHaveValue('q quit');
  await expect(field).not.toBeFocused();
  // After a double-click has focused a field, a later click focuses none.
  await dblclickText(page, 'Hello from parfait');
  await expect(field).toBeFocused();
  await clickText(page, 'Drag blocks in');
  await expect(layer(page, 'Intro')).toHaveAttribute('aria-selected', 'true');
  await expect(field).toHaveValue(/^Drag blocks in/);
  await expect(field).not.toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(layer(page, 'Title')).toHaveAttribute('aria-selected', 'true');
  await expect(field).not.toBeFocused();
});

test('a double-click on a block whose first Content field is a number focuses it; one with no Content field focuses none', async ({ page }) => {
  const errors = pageErrors(page);
  await openEditor(page, {
    ...starterDocument(),
    screens: [
      {
        id: 's_main',
        name: 'Main',
        root: {
          id: 'n_root',
          kind: 'container',
          name: 'App',
          props: { width: { mode: 'fill' }, height: { mode: 'fill' }, padding: [1, 2, 1, 2] },
          children: [
            { id: 'n_bar', kind: 'progress', name: 'Bar', props: { percent: 40, width: { mode: 'fixed', value: 30 } } },
            { id: 'n_rule', kind: 'divider', name: 'Rule', props: { width: { mode: 'fixed', value: 30 } } },
            { id: 'n_note', kind: 'text', name: 'Note', props: { text: 'A note' } },
          ],
        },
      },
    ],
  });
  await dblclickText(page, '40%');
  await expect(layer(page, 'Bar')).toHaveAttribute('aria-selected', 'true');
  const percent = page.locator('#prop-percent');
  await expect(percent).toBeFocused();
  await expect(percent).toHaveValue('40');
  expect(await selection(percent)).toEqual([0, 2]);
  await page.keyboard.type('75');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).toContain('75%');
  // The container has no Content group: the double-click selects it and
  // focuses nothing.
  const corner = await cell(page, 0, 0);
  await page.mouse.dblclick(corner.x, corner.y);
  await expect(layer(page, 'App')).toHaveAttribute('aria-selected', 'true');
  await expect(page.locator('.inspector :focus')).toHaveCount(0);
  // The divider's first Content field is a choice, not a text: nothing to
  // type into, nothing focused.
  await dblclickText(page, '──────────');
  await expect(layer(page, 'Rule')).toHaveAttribute('aria-selected', 'true');
  await expect(page.locator('.inspector :focus')).toHaveCount(0);
  await dblclickText(page, 'A note');
  await expect(page.locator('#prop-text')).toBeFocused();
  expect(errors).toEqual([]);
});
