import { expect, test, type Page } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { largeDoc } from './large';

// Play's frames while a spring moves: how many steps of the clock a second
// the editor runs, and what one costs (the core moving the clock, laying
// the screen out and drawing it, the frame decoded), on a screen of 5000
// blocks and on the forms sample with its Markdown viewer, whose width a
// spring moves (Glamour renders the text again at each width); and that
// an idle screen costs nothing.

async function open(page: Page, doc: unknown, screen: string) {
  await page.addInitScript(
    ([state]) => {
      if (sessionStorage.getItem('parfait-test-init')) return;
      sessionStorage.setItem('parfait-test-init', '1');
      localStorage.clear();
      localStorage.setItem('parfait.document.v1', state);
    },
    [JSON.stringify({ doc, target: { type: 'screen', id: screen } })],
  );
  await page.goto('/');
  await expect(page.getByTestId('stage')).toBeVisible({ timeout: 120_000 });
}

/** Times every step Play sends to the core from now on. */
async function timeSteps(page: Page) {
  await page.evaluate(() => {
    const w = window as unknown as { parfaitCore: { playSend: (s: string) => string }; parfaitSteps: { at: number; ms: number }[] };
    w.parfaitSteps = [];
    const send = w.parfaitCore.playSend.bind(w.parfaitCore);
    w.parfaitCore.playSend = (s: string) => {
      const t = performance.now();
      const out = send(s);
      w.parfaitSteps.push({ at: t, ms: performance.now() - t });
      return out;
    };
  });
}

async function steps(page: Page): Promise<{ at: number; ms: number }[]> {
  return page.evaluate(() => (window as unknown as { parfaitSteps: { at: number; ms: number }[] }).parfaitSteps.splice(0));
}

function report(name: string, s: { at: number; ms: number }[], seconds: number) {
  const ms = s.map((x) => x.ms).sort((a, b) => a - b);
  const q = (p: number) => ms[Math.min(ms.length - 1, Math.floor(ms.length * p))] ?? 0;
  const rate = s.length / seconds;
  console.log(`${name}: ${rate.toFixed(1)} steps a second, a step takes ${q(0.5).toFixed(1)} ms (median), ${q(0.95).toFixed(1)} ms (95th percentile)`);
  return { rate, median: q(0.5), p95: q(0.95) };
}

/** A sidebar whose width a spring moves, f2 folding it away and back. */
function withSidebar(doc: { screens: { id: string; root: { children: unknown[] }; keys?: unknown[] }[] }, screen: string, inside: unknown[]) {
  const s = doc.screens.find((x) => x.id === screen)!;
  s.root = {
    id: 'perf_row',
    kind: 'container',
    props: { direction: 'row', width: { mode: 'fill' }, height: { mode: 'fill' } },
    children: [
      { id: 'perf_side', kind: 'container', props: { width: { mode: 'fixed', value: 30 }, height: { mode: 'fill' }, border: 'normal' }, motion: { prop: 'width', frequency: 2, damping: 2 }, children: inside },
      s.root,
    ],
  } as never;
  s.keys = [...(s.keys ?? []), { id: 'perf_fold', name: 'Fold', keys: ['f12'], action: 'animate', target: 'perf_side', verb: 'toggle', value: 0 }];
  (doc as unknown as { version: number }).version = 5;
  return doc;
}

// The limits are a fraction of what a laptop measures (5000 blocks: 5.5
// steps a second, 194 ms each, the whole screen laid out and drawn at each
// step; the forms sample: 64 steps a second, 9 ms each), so that a slower CI
// machine passes and a Play that stops stepping, or steps at rest, fails.
for (const c of [
  { name: '5000 blocks', screen: 's_main', least: 1.5, doc: () => withSidebar(largeDoc(50, 99) as never, 's_main', [{ id: 'perf_t', kind: 'text', props: { text: 'side' } }]) },
  {
    name: 'the forms sample, its Markdown viewer moving',
    screen: 's_signup',
    least: 15,
    doc: () => {
      const d = JSON.parse(readFileSync('../core/testdata/samples/forms.json', 'utf8'));
      // The Markdown viewer itself moves: its width, a spring's.
      const find = (n: { id: string; kind: string; props?: Record<string, unknown>; children?: unknown[]; motion?: unknown }): typeof n | undefined =>
        n.kind === 'viewport' ? n : (n.children as (typeof n)[] | undefined)?.map(find).find(Boolean);
      const s = d.screens.find((x: { id: string }) => x.id === 's_signup');
      const v = find(s.root)!;
      v.motion = { prop: 'width', frequency: 2, damping: 2 };
      s.keys.push({ id: 'perf_fold', name: 'Fold', keys: ['f12'], action: 'animate', target: v.id, verb: 'toggle', value: 12 });
      d.version = 5;
      return d;
    },
  },
]) {
  test(`Play at 60 frames a second: ${c.name}`, async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await open(page, c.doc(), c.screen);
    await page.getByRole('button', { name: '▶ Play' }).click();
    await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
    await page.waitForTimeout(500);
    await timeSteps(page);
    // The spring moves for seconds (a slow, damped one): Play steps with
    // the browser's frames.
    await page.keyboard.press('F12');
    await page.waitForTimeout(2000);
    const moving = report(c.name + ', moving', await steps(page), 2);
    // At rest: no step at all.
    await page.keyboard.press('F12');
    await page.waitForTimeout(12000);
    await steps(page);
    await page.waitForTimeout(1000);
    const idle = await steps(page);
    console.log(`${c.name}, at rest: ${idle.length} steps in a second`);
    expect(idle.length).toBe(0);
    expect(moving.rate).toBeGreaterThan(c.least);
  });
}
