import { expect, test } from '@playwright/test';

// Post-deploy smoke test: the published site loads the core, renders the
// starter screen, exports Go and plays. It runs against SMOKE_URL after
// every deploy, so a broken deploy fails CI. With SMOKE_SHA set, it waits
// until the site serves the core built from that commit.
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
  const play = page.getByRole('button', { name: '▶ Play' });
  if (await play.count()) {
    await play.click();
    await page.keyboard.press('q');
    await expect(play).toBeVisible();
  }
  expect(errors).toEqual([]);
});
