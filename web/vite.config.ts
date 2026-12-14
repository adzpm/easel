import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { createHash } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';

// The core is fetched with its content hash in the URL, so a browser or a
// CDN never pairs new editor code with a cached older core.
const wasm = new URL('./public/core/easel.wasm.gz', import.meta.url);
const coreHash = existsSync(wasm) ? createHash('sha256').update(readFileSync(wasm)).digest('hex').slice(0, 16) : 'dev';

// The site is served from https://adzpm.github.io/easel/ on GitHub Pages,
// so production builds use a relative base that works under any path.
export default defineConfig({
  base: './',
  plugins: [svelte()],
  define: {
    __CORE_HASH__: JSON.stringify(coreHash),
  },
  build: {
    target: 'es2022',
    assetsInlineLimit: 0,
  },
  test: {
    include: ['src/**/*.test.ts'],
  },
});
