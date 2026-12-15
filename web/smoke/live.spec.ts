import { expect, test } from '@playwright/test';

// Smoke test of a published site: it loads the core, renders the starter
// screen, exports Go, Play starts and quits, and a Markdown block loads the
// Markdown renderer. CI runs it against the
// local preview in the web job, and against SMOKE_URL after every deploy,
// so a broken deploy fails CI (the site is live by then: it flags the
// deploy, it does not roll it back). With SMOKE_SHA set, it waits until the
// site serves the core built from that commit.
test('the published editor loads, renders, exports and plays', async ({ page }) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(e.message));
  await page.addInitScript(() => {
    if (sessionStorage.getItem('easel-smoke')) return;
    sessionStorage.setItem('easel-smoke', '1');
    localStorage.clear();
  });
  const sha = process.env.SMOKE_SHA ?? '';
  await expect
    .poll(
      async () => {
        await page.goto('./?smoke=' + (sha || Date.now()));
        await expect(page.getByTestId('stage')).toBeVisible({ timeout: 60_000 });
        const version = await page.evaluate(() => (window as unknown as { easelCore: { version: string } }).easelCore.version);
        return !sha || sha.startsWith(version.replace(/-dirty$/, ''));
      },
      { timeout: 300_000, intervals: [5_000, 10_000, 20_000] },
    )
    .toBe(true);
  await expect.poll(async () => (await page.getByTestId('screen-text').textContent()) ?? '').toContain('Hello from easel');
  await page.getByRole('button', { name: 'Export Go' }).click();
  const code = page.getByTestId('code');
  await expect(code).toContainText('package main');
  await page.getByRole('button', { name: 'main.go' }).click();
  await expect(code).toContainText('tea.NewProgram');
  await expect(page.getByRole('button', { name: 'go.mod' })).toBeVisible();
  await page.getByRole('button', { name: 'Close' }).click();
  // Play runs the starter screen; its q binding quits the program.
  const play = page.getByRole('button', { name: '▶ Play' });
  await expect(play).toBeVisible();
  await play.click();
  await expect(page.getByTestId('play-caption')).toBeVisible();
  await expect(page.getByRole('button', { name: '■ Stop' })).toBeVisible();
  await page.keyboard.press('q');
  await expect(play).toBeVisible();
  await expect(page.getByRole('status')).toContainText('quit');
  // A Markdown block loads the second binary, which the deploy must serve.
  await page.locator('[role=treeitem]', { hasText: 'App' }).first().click();
  await page.locator('[data-kind=markdown]').click();
  await expect.poll(async () => (await page.getByTestId('screen-text').textContent()) ?? '', { timeout: 60_000 }).toContain('Title');
  expect(errors).toEqual([]);
});
