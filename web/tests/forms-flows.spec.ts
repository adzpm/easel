import { expect, test, type Page } from '@playwright/test';
import { center, drag, layer, layerLabels, openEditor, screenText } from './helpers';

// The flows of forms that a person can click, which the review of stage 3
// found untested: moving and pasting fields, duplicating groups and forms,
// what the editor refuses and says, the Markdown renderer loading late or
// broken, and Play with esc in a filter, a file picker field, Start again,
// and two forms on one screen.

const twoForms = () => ({
  format: 'parfait',
  version: 5,
  name: 'Two forms',
  keys: [{ id: 'k_next', keys: ['tab'], action: 'focusNext' }],
  screens: [
    {
      id: 's',
      name: 'S',
      root: {
        id: 'r',
        kind: 'container',
        props: { width: { mode: 'fill' }, height: { mode: 'fill' } },
        children: [
          {
            id: 'fa',
            kind: 'form',
            name: 'Left',
            props: { width: { mode: 'fill' } },
            children: [
              {
                id: 'ga',
                kind: 'formgroup',
                props: { title: 'Left group' },
                children: [
                  { id: 'ia', kind: 'forminput', props: { title: 'Alpha' } },
                  { id: 'ib', kind: 'forminput', props: { title: 'Beta' } },
                ],
              },
            ],
          },
          {
            id: 'fb',
            kind: 'form',
            name: 'Right',
            props: { width: { mode: 'fill' } },
            children: [{ id: 'gb', kind: 'formgroup', props: { title: 'Right group' }, children: [{ id: 'ic', kind: 'forminput', props: { title: 'Gamma' } }] }],
          },
          { id: 't', kind: 'text', props: { text: 'plain text' } },
        ],
      },
      keys: [{ id: 'e1', name: 'Left done', event: { path: 'fa', name: 'completed' }, action: 'none' }],
    },
  ],
});

/** The document as this browser keeps it. */
async function stored(page: Page) {
  await page.waitForTimeout(300);
  return page.evaluate(() => JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc);
}

/** The IDs of the fields of a group, as stored. */
async function fieldsOf(page: Page, groupTitle: string): Promise<string[]> {
  const doc = await stored(page);
  const found: string[][] = [];
  const walk = (n: { kind: string; props?: { title?: string }; children?: unknown[] }) => {
    if (n.kind === 'formgroup' && n.props?.title === groupTitle) found.push((n.children as { props?: { title?: string } }[]).map((c) => c.props?.title ?? ''));
    for (const c of (n.children ?? []) as (typeof n)[]) walk(c);
  };
  walk(doc.screens[0].root);
  return found[0] ?? [];
}

/** A point in a layer row: its middle, or near its top or bottom edge. */
async function rowPoint(page: Page, label: string, where: 'middle' | 'top' | 'bottom' = 'middle') {
  const b = (await layer(page, label).boundingBox())!;
  const y = where === 'top' ? b.y + 2 : where === 'bottom' ? b.y + b.height - 2 : b.y + b.height / 2;
  return { x: b.x + b.width / 2, y };
}

test('a field dragged to another form\'s group moves there', async ({ page }) => {
  await openEditor(page, twoForms());
  await drag(page, await center(layer(page, 'Beta')), await rowPoint(page, 'Right group'));
  await expect.poll(() => fieldsOf(page, 'Right group')).toEqual(['Gamma', 'Beta']);
  expect(await fieldsOf(page, 'Left group')).toEqual(['Alpha']);
});

test('a drop where a block cannot go says why, and changes nothing', async ({ page }) => {
  await openEditor(page, twoForms());
  const before = JSON.stringify(await stored(page));
  // A text block into a group.
  await drag(page, await center(layer(page, 'plain text')), await rowPoint(page, 'Left group'));
  await expect(page.getByRole('status')).toContainText('A group holds only fields');
  // A field out of its form, next to the text.
  await drag(page, await center(layer(page, 'Alpha')), await rowPoint(page, 'plain text', 'top'));
  await expect(page.getByRole('status')).toContainText('goes only in a group');
  expect(JSON.stringify(await stored(page))).toBe(before);
});

test('a copied field pastes into the selected group', async ({ page }) => {
  await openEditor(page, twoForms());
  await layer(page, 'Alpha').click();
  await page.keyboard.press('ControlOrMeta+C');
  await layer(page, 'Right group').click();
  await page.keyboard.press('ControlOrMeta+V');
  await expect(page.getByRole('status')).toContainText('Pasted');
  await expect.poll(() => fieldsOf(page, 'Right group')).toEqual(['Gamma', 'Alpha']);
});

test('duplicate a group and a form', async ({ page }) => {
  await openEditor(page, twoForms());
  await layer(page, 'Left group').click();
  await page.keyboard.press('ControlOrMeta+D');
  await expect.poll(async () => (await layerLabels(page)).filter((l) => l === 'Left group').length).toBe(2);
  await layer(page, 'Right').click();
  await page.keyboard.press('ControlOrMeta+D');
  await expect.poll(async () => (await layerLabels(page)).filter((l) => l === 'Gamma').length).toBe(2);
});

test('a group cannot become a component, and the editor says so, not that it made one', async ({ page }) => {
  await openEditor(page, twoForms());
  await layer(page, 'Left group').click();
  await page.keyboard.press('Alt+ControlOrMeta+K');
  await expect(page.getByRole('status')).toContainText('A part of a form cannot be a component');
  expect((await stored(page)).components ?? []).toHaveLength(0);
});

test('a refused edit never says it was made', async ({ page }) => {
  await openEditor(page, twoForms());
  await expect.poll(() => screenText(page)).toContain('plain text');
  // From here the core refuses every document but the one it has (which
  // the editor loads again to undo the refused edit).
  await page.evaluate(() => {
    const core = (window as unknown as { parfaitCore: { load: (s: string) => string } }).parfaitCore;
    const load = core.load.bind(core);
    // The same document, whatever the order of its keys.
    const canon = (v: unknown): string =>
      Array.isArray(v)
        ? `[${v.map(canon).join(',')}]`
        : v && typeof v === 'object'
          ? `{${Object.keys(v)
              .sort()
              .map((k) => `${JSON.stringify(k)}:${canon((v as Record<string, unknown>)[k])}`)
              .join(',')}}`
          : JSON.stringify(v);
    const kept = canon(JSON.parse(localStorage.getItem('parfait.document.v1') ?? '{}').doc);
    core.load = (s: string) => (canon(JSON.parse(s)) === kept ? load(s) : JSON.stringify({ error: 'refused by the test' }));
  });
  const success = /Made the component|Detached|Pasted|Cut:|New project|Opened/;
  const steps: [string, string, string][] = [
    ['make a component', 'plain text', 'Alt+ControlOrMeta+K'],
    ['wrap', 'plain text', 'ControlOrMeta+G'],
    ['duplicate', 'plain text', 'ControlOrMeta+D'],
    ['cut', 'plain text', 'ControlOrMeta+X'],
    ['paste', 'Right group', 'ControlOrMeta+V'],
    ['delete', 'Gamma', 'Backspace'],
  ];
  for (const [what, row, keys] of steps) {
    await layer(page, row).click();
    await page.keyboard.press(keys);
    const status = page.getByRole('status');
    await expect(status, what).toContainText('was not made');
    await expect(status, what).not.toContainText(success);
  }
  expect(await layerLabels(page)).toEqual(expect.arrayContaining(['plain text', 'Gamma']));
});

test('a form with event bindings deleted takes them along, and undo brings both back', async ({ page }) => {
  await openEditor(page, twoForms());
  await layer(page, 'Left').click();
  await page.keyboard.press('Backspace');
  await expect(page.getByRole('status')).toContainText('1 event binding whose widget is gone');
  expect((await stored(page)).screens[0].keys ?? []).toHaveLength(0);
  await page.keyboard.press('ControlOrMeta+Z');
  await expect(layer(page, 'Left')).toBeVisible();
  await expect.poll(async () => (await stored(page)).screens[0].keys?.length).toBe(1);
});

test('Play: only the form with the keyboard shows a focused field', async ({ page }) => {
  await openEditor(page, twoForms());
  const bar = async (title: string) => {
    const line = (await screenText(page)).split('\n').find((l) => l.includes(title)) ?? '';
    return line.includes('┃');
  };
  await page.getByRole('button', { name: '▶ Play' }).click();
  await expect.poll(() => bar('Alpha')).toBe(true);
  expect(await bar('Gamma')).toBe(false);
  // Past the left form's last field: the right form has the keyboard.
  await page.keyboard.press('Tab');
  await page.keyboard.press('Tab');
  await expect(page.getByTestId('play-caption')).toContainText('keys go to Right');
  await expect.poll(() => bar('Gamma')).toBe(true);
  expect(await bar('Alpha')).toBe(false);
  expect(await bar('Beta')).toBe(false);
  await page.getByRole('button', { name: '■ Stop' }).click();
});

const filterDoc = () => ({
  format: 'parfait',
  version: 5,
  name: 'Filter',
  screens: [
    {
      id: 's',
      name: 'S',
      root: {
        id: 'f',
        kind: 'form',
        props: { abortKey: 'esc', width: { mode: 'fill' } },
        children: [
          {
            id: 'g',
            kind: 'formgroup',
            children: [
              {
                id: 'sel',
                kind: 'formselect',
                props: { title: 'Fruit', options: [{ label: 'Apple', value: 'a' }, { label: 'Banana', value: 'b' }] },
              },
              { id: 'pk', kind: 'formfilepicker', props: { title: 'Picture', files: 'me.png 20480\nnotes.txt 300' } },
              { id: 'ok', kind: 'formconfirm', props: { title: 'Sure?' } },
            ],
          },
        ],
      },
      keys: [
        { id: 'e', name: 'Gave up', event: { path: 'f', name: 'aborted' }, action: 'quit' },
        { id: 'k', name: 'Again', keys: ['ctrl+r'], action: 'widget', target: 'f', verb: 'reset' },
      ],
    },
  ],
});

test('Play: esc ends a filter, closes the file picker, and only then aborts the form', async ({ page }) => {
  await openEditor(page, filterDoc());
  await page.getByRole('button', { name: '▶ Play' }).click();
  const quit = page.getByRole('status').filter({ hasText: 'The program quit' });
  await page.keyboard.press('/');
  await page.keyboard.type('zz');
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page)).toContain('Apple');
  await expect(quit).toHaveCount(0);
  // On to the picker: enter opens it on the sample files, esc closes it.
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).toContain('notes.txt');
  await page.keyboard.press('Escape');
  await expect.poll(() => screenText(page)).not.toContain('notes.txt');
  await expect(quit).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(quit).toHaveCount(1);
});

test('Play: a file picker field chooses a sample file; Start again right after enter starts on the first field', async ({ page }) => {
  await openEditor(page, filterDoc());
  await page.getByRole('button', { name: '▶ Play' }).click();
  const line = async (text: string) => (await screenText(page)).split('\n').find((l) => l.includes(text)) ?? '';
  // The picker: open it on the sample files, choose the one under the
  // cursor; the form moves on to the confirm.
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).toContain('notes.txt');
  await page.keyboard.press('Enter');
  await expect.poll(() => screenText(page)).not.toContain('notes.txt');
  await expect.poll(() => line('Sure?')).toContain('┃');
  expect(await line('Picture')).not.toContain('┃');
  // Start again: a new form; then enter (on to the picker) and ctrl+r at
  // once: the new form is on its first field.
  await page.keyboard.press('Control+R');
  await expect.poll(() => line('Fruit')).toContain('┃');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Control+R');
  await expect.poll(() => line('Fruit')).toContain('┃');
  expect(await line('Picture')).not.toContain('┃');
  await page.getByRole('button', { name: '■ Stop' }).click();
});

test('Markdown edited while the renderer loads shows the edit', async ({ page }) => {
  await openEditor(page);
  await page.route('**/core/glamour.*', async (route) => {
    await new Promise((r) => setTimeout(r, 2500));
    await route.continue();
  });
  await layer(page, 'App').click();
  await page.locator('[data-kind=markdown]').click();
  await expect(page.getByTestId('markdown-loading')).toBeVisible();
  await page.locator('#prop-source').fill('# Edited while loading');
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Edited while loading');
  expect(await screenText(page)).not.toContain('Title');
});

test('a renderer that never says it is ready, or arrives cut short, fails with Retry', async ({ page }) => {
  await page.addInitScript(() => ((window as unknown as { parfaitReadyTimeout: number }).parfaitReadyTimeout = 3000));
  await openEditor(page);
  // Another build under the renderer's name (the core, which never says
  // the renderer is ready), then the renderer cut short.
  let mode: 'wrong' | 'cut' = 'wrong';
  await page.route('**/core/glamour.*', async (route) => {
    const real = await route.fetch();
    const body = await real.body();
    if (mode === 'cut') return route.fulfill({ response: real, body: body.subarray(0, body.length / 2) });
    const core = await page.request.get(await page.evaluate(() => (performance.getEntriesByType('resource') as PerformanceResourceTiming[]).find((e) => e.name.includes('/core/parfait.'))!.name));
    return route.fulfill({ response: real, body: await core.body() });
  });
  await layer(page, 'App').click();
  await page.locator('[data-kind=markdown]').click();
  await expect(page.getByTestId('markdown-failed')).toContainText('did not start within', { timeout: 20000 });
  await expect(page.getByRole('alert').filter({ hasText: 'parfait was updated' })).toHaveCount(0);
  mode = 'cut';
  await page.getByTestId('markdown-failed').getByRole('button', { name: 'Retry' }).click();
  await expect(page.getByTestId('markdown-failed')).toContainText('did not arrive whole', { timeout: 20000 });
  // The editor still works, and a frame does not load the renderer again:
  // Retry does.
  await page.locator('#prop-source').fill('# Still editing');
  await expect(page.getByTestId('markdown-failed')).toBeVisible();
  await page.unroute('**/core/glamour.*');
  await page.getByTestId('markdown-failed').getByRole('button', { name: 'Retry' }).click();
  await expect.poll(() => screenText(page), { timeout: 20000 }).toContain('Still editing');
});

test('a core that arrives cut short says so plainly, with Retry and Reload', async ({ page }) => {
  await openEditor(page);
  let cut = true;
  await page.route('**/core/parfait.*.wasm.gz', async (route) => {
    const real = await route.fetch();
    const body = await real.body();
    return route.fulfill({ response: real, body: cut ? body.subarray(0, body.length / 2) : body });
  });
  await page.reload();
  const alert = page.getByRole('alert');
  await expect(alert).toContainText('parfait could not start: the parfait core did not arrive whole');
  await expect(alert).not.toContainText('WebAssembly');
  await expect(alert.getByRole('button', { name: 'Reload' })).toBeVisible();
  cut = false;
  await alert.getByRole('button', { name: 'Retry' }).click();
  await expect(page.getByTestId('stage')).toBeVisible({ timeout: 20000 });
});

test('every refused drop says why: a field onto the root row, a group onto a viewport, a field onto a text', async ({ page }) => {
  await openEditor(page, {
    format: 'parfait',
    version: 5,
    name: 'Drops',
    screens: [
      {
        id: 's',
        name: 'S',
        root: {
          id: 'r',
          kind: 'container',
          children: [
            { id: 'f', kind: 'form', children: [{ id: 'g', kind: 'formgroup', props: { title: 'Group' }, children: [{ id: 'i', kind: 'forminput', props: { title: 'Field' } }] }] },
            { id: 'v', kind: 'viewport', name: 'View', children: [{ id: 'vt', kind: 'text', props: { text: 'inside' } }] },
            { id: 't', kind: 'text', props: { text: 'plain' } },
          ],
        },
      },
    ],
  });
  await expect.poll(() => screenText(page)).toContain('plain');
  const before = JSON.stringify(await stored(page));
  for (const [from, onto, says] of [
    ['Field', 'Column', 'goes only in a group'],
    ['Group', 'View', 'goes only in a form'],
    ['Field', 'plain', 'goes only in a group'],
    ['View', 'Group', 'holds only fields'],
  ]) {
    await drag(page, await center(layer(page, from)), await rowPoint(page, onto));
    await expect(page.getByRole('status'), `${from} onto ${onto}`).toContainText(says);
  }
  expect(JSON.stringify(await stored(page))).toBe(before);
});
