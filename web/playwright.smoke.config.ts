import { defineConfig, devices } from '@playwright/test';

// The post-deploy smoke test: headless Chromium against the published site
// (SMOKE_URL, the GitHub Pages URL by default).
const url = process.env.SMOKE_URL ?? 'https://adzpm.github.io/parfait/';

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
