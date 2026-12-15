import { createHash } from 'node:crypto';
import { dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

// The browser tests run against a preview server of this checkout's build,
// on a port of its own (EASEL_PREVIEW_PORT, or one taken from the checkout's
// path), and never reuse a server already running: on a shared port it
// could be another worktree's, with another build.
const web = dirname(fileURLToPath(import.meta.url));
export const port = Number(process.env.EASEL_PREVIEW_PORT) || 4200 + (parseInt(createHash('sha256').update(web).digest('hex').slice(0, 8), 16) % 700);
export const baseURL = `http://localhost:${port}`;
export const webServer = {
  command: `npx vite preview --port ${port} --strictPort`,
  url: baseURL,
  reuseExistingServer: false,
  timeout: 60_000,
};
