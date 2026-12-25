import { expect, test } from '@playwright/test';

// Smoke test of a published site: a first visit loads the core and the
// Markdown renderer and shows the six-module sample, which exports Go, and
// Play starts, moves a spring and quits. CI runs it against the local
// preview in the web job and against the container image in the image job;
// the Smoke workflow runs it against the published site after a deploy (or
// by hand: SMOKE_URL=https://parfait.adz.pm/ npx playwright test -c
// playwright.smoke.config.ts). With SMOKE_SHA set, it waits until the site
// serves the core built from that commit (a full or a short hash, either
// way round).
test('the published editor loads, renders, exports and plays', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.addInitScript(() => {
    if (sessionStorage.getItem('parfait-smoke')) return;
    sessionStorage.setItem('parfait-smoke', '1');
    localStorage.clear();
  });
  const sha = process.env.SMOKE_SHA ?? '';
  await expect
    .poll(
      async () => {
        await page.goto('./?smoke=' + (sha || Date.now()));
        await expect(page.getByTestId('stage')).toBeVisible({ timeout: 60_000 });
        const version = await page.evaluate(() => (window as unknown as { parfaitCore: { version: string } }).parfaitCore.version);
        const v = version.replace(/-dirty$/, '');
        return !sha || sha.startsWith(v) || v.startsWith(sha);
      },
      { timeout: 300_000, intervals: [5_000, 10_000, 20_000] },
    )
    .toBe(true);
  const text = async () => (await page.getByTestId('screen-text').textContent()) ?? '';
  await expect.poll(text).toContain('▲ Launch');
  // Its Markdown loads the second binary, which the deploy must serve.
  await expect.poll(text, { timeout: 60_000 }).toContain('Rollout of web v2.4');
  await page.getByRole('button', { name: 'Export Go' }).click();
  const code = page.getByTestId('code');
  await expect(code).toContainText('package main');
  await page.getByRole('button', { name: 'main.go' }).click();
  await expect(code).toContainText('tea.NewProgram');
  await expect(page.getByRole('button', { name: 'motion.go' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'go.mod' })).toBeVisible();
  await page.getByRole('button', { name: 'Close' }).click();
  // Play runs the sample: f2 folds the sidebar away with its spring, and
  // ctrl+c quits the program.
  const play = page.getByRole('button', { name: '▶ Play' });
  await expect(play).toBeVisible();
  await play.click();
  await expect(page.getByTestId('play-caption')).toBeVisible();
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await expect.poll(text).toContain('Services');
  await page.keyboard.press('F2');
  await expect.poll(text).not.toContain('Services');
  await page.keyboard.press('Control+c');
  await expect(play).toBeVisible();
  await expect(page.getByRole('status')).toContainText('quit');
  expect(errors).toEqual([]);
});
