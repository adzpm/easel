import { defineConfig, devices } from '@playwright/test';

// The performance check: the editor on large documents, in headless
// Chromium. It runs alone (one worker), so timings are not shared with
// other tests.
export default defineConfig({
  testDir: 'perf',
  timeout: 300_000,
  workers: 1,
  reporter: 'list',
  use: { baseURL: 'http://localhost:4173', headless: true, viewport: { width: 1440, height: 900 } },
  projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } }],
  webServer: { command: 'npm run preview', url: 'http://localhost:4173', reuseExistingServer: !process.env.CI, timeout: 60_000 },
});
