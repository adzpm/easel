import { createHash } from 'node:crypto';

// The browser tests run against a preview server of this checkout's build,
// on a port of its own (PARFAIT_PREVIEW_PORT, or one taken from the path of
// the directory they run in, web/), and never reuse a server already
// running: on a shared port it could be another worktree's, with another
// build.
const web = process.cwd();
export const port = Number(process.env.PARFAIT_PREVIEW_PORT) || 4200 + (parseInt(createHash('sha256').update(web).digest('hex').slice(0, 8), 16) % 700);
export const baseURL = `http://localhost:${port}`;
export const webServer = {
  command: `npx vite preview --port ${port} --strictPort`,
  cwd: web,
  url: baseURL,
  reuseExistingServer: false,
  timeout: 60_000,
};
