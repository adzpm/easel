import { defineConfig, devices } from '@playwright/test';

// The smoke test: headless Chromium against a running site (SMOKE_URL, the
// published site by default).
const url = process.env.SMOKE_URL ?? 'https://parfait.adz.pm/';

export default defineConfig({
  testDir: 'smoke',
  timeout: 600_000,
  expect: { timeout: 30_000 },
  retries: 2,
  reporter: 'list',
  use: {
    baseURL: url.endsWith('/') ? url : url + '/',
    headless: true,
    viewport: { width: 1440, height: 900 },
  },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
});
