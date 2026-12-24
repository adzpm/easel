import { expect, type Locator, type Page } from '@playwright/test';
import { starterDocument } from '../src/lib/doc';

/**
 * Opens parfait on a new project (the one New gives), or the given document.
 * A first visit, with nothing stored, shows the six-module sample instead
 * (see openFirstVisit).
 */
export async function openEditor(page: Page, doc: unknown = starterDocument()) {
  await page.addInitScript((state) => {
    if (sessionStorage.getItem('parfait-test-init')) return;
    sessionStorage.setItem('parfait-test-init', '1');
    localStorage.clear();
    if (state) localStorage.setItem('parfait.document.v1', state);
  }, doc ? JSON.stringify({ doc, target: { type: 'screen', id: (doc as { screens: { id: string }[] }).screens[0].id } }) : '');
  await page.goto('/');
  await expect(page.getByTestId('stage')).toBeVisible();
}

export function stage(page: Page): Locator {
  return page.getByTestId('stage');
}

/** The terminal screen as text, one line per row, once the canvas follows the last edit. */
export async function screenText(page: Page): Promise<string> {
  await expect(page.getByTestId('stage')).not.toHaveAttribute('data-pending');
  return (await page.getByTestId('screen-text').textContent()) ?? '';
}

/** Client coordinates of the middle of a cell. */
export async function cell(page: Page, col: number, row: number): Promise<{ x: number; y: number }> {
  const s = stage(page);
  const box = (await s.boundingBox())!;
  const cw = Number(await s.getAttribute('data-cell-w'));
  const ch = Number(await s.getAttribute('data-cell-h'));
  return { x: box.x + (col + 0.5) * cw, y: box.y + (row + 0.5) * ch };
}

export async function cellSize(page: Page): Promise<{ w: number; h: number }> {
  const s = stage(page);
  return { w: Number(await s.getAttribute('data-cell-w')), h: Number(await s.getAttribute('data-cell-h')) };
}

/**
 * Where a text first appears on the canvas, in cells. The canvas follows an
 * edit at the next frame: it waits for the text a little.
 */
export async function find(page: Page, text: string): Promise<{ col: number; row: number }> {
  let lines: string[] = [];
  for (let i = 0; i < 50; i++) {
    lines = (await screenText(page)).split('\n');
    for (let row = 0; row < lines.length; row++) {
      const col = [...lines[row]].join('').indexOf(text);
      if (col >= 0) return { col, row };
    }
    await page.waitForTimeout(100);
  }
  throw new Error(`"${text}" is not on the canvas:\n${lines.join('\n')}`);
}

/** Clicks the middle of a text on the canvas. */
export async function clickText(page: Page, text: string) {
  const { col, row } = await find(page, text);
  const p = await cell(page, col + Math.floor(text.length / 2), row);
  await page.mouse.click(p.x, p.y);
}

export function layer(page: Page, label: string): Locator {
  return page.locator('[role=treeitem]', { has: page.locator('.label', { hasText: new RegExp(`^${escape(label)}$`) }) });
}

export async function layerLabels(page: Page): Promise<string[]> {
  return page.locator('[role=treeitem] .label').allTextContents();
}

function escape(s: string) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** Drags with real mouse events, in small steps. */
export async function drag(page: Page, from: { x: number; y: number }, to: { x: number; y: number }) {
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  const steps = 8;
  for (let i = 1; i <= steps; i++) {
    await page.mouse.move(from.x + ((to.x - from.x) * i) / steps, from.y + ((to.y - from.y) * i) / steps);
  }
  await page.mouse.up();
}

export async function center(l: Locator): Promise<{ x: number; y: number }> {
  const b = (await l.boundingBox())!;
  return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
}

/** Opens parfait as a first visitor does: nothing stored in the browser. */
export async function openFirstVisit(page: Page) {
  await page.addInitScript(() => {
    if (sessionStorage.getItem('parfait-test-init')) return;
    sessionStorage.setItem('parfait-test-init', '1');
    localStorage.clear();
  });
  await page.goto('/');
  await expect(page.getByTestId('stage')).toBeVisible();
}

/** Opens parfait with raw text stored as the project. */
export async function openWithStored(page: Page, raw: string) {
  await page.addInitScript((text) => {
    if (sessionStorage.getItem('parfait-test-init')) return;
    sessionStorage.setItem('parfait-test-init', '1');
    localStorage.clear();
    localStorage.setItem('parfait.document.v1', text);
  }, raw);
  await page.goto('/');
}

/** A starter-like document with an Outer component that nests Inner. */
export function nestedComponentsDoc() {
  return {
    format: 'parfait',
    version: 1,
    name: 'Nested',
    screens: [
      {
        id: 's_main',
        name: 'Main',
        root: {
          id: 'n_root',
          kind: 'container',
          props: { width: { mode: 'fill' }, height: { mode: 'fill' } },
          children: [{ id: 'n_use', kind: 'instance', props: { component: 'c_outer' } }],
        },
      },
    ],
    components: [
      { id: 'c_inner', name: 'Inner', root: { id: 'n_in', kind: 'text', props: { text: 'inner part' } } },
      {
        id: 'c_outer',
        name: 'Outer',
        root: {
          id: 'n_out',
          kind: 'container',
          props: { border: 'rounded' },
          children: [
            { id: 'n_ot', kind: 'text', props: { text: 'outer part' } },
            { id: 'n_oi', kind: 'instance', props: { component: 'c_inner' } },
          ],
        },
      },
    ],
  };
}
