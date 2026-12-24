import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';
import { existsSync, readdirSync } from 'node:fs';

// The core's files are named after their content (scripts/build-wasm.mjs):
// the editor asks for those of its own build, so a browser or a CDN never
// pairs new editor code with an older core, and a stale editor fails to
// load instead of mixing.
const coreDir = new URL('./public/core/', import.meta.url);
const coreFiles = existsSync(coreDir) ? readdirSync(coreDir) : [];
const coreWasm = coreFiles.find((f) => /^parfait\.[0-9a-f]{16}\.wasm\.gz$/.test(f)) ?? 'parfait.missing.wasm.gz';
const coreExec = coreFiles.find((f) => /^wasm_exec\.[0-9a-f]{16}\.js$/.test(f)) ?? 'wasm_exec.missing.js';
const glamourWasm = coreFiles.find((f) => /^glamour\.[0-9a-f]{16}\.wasm\.gz$/.test(f)) ?? 'glamour.missing.wasm.gz';

// The site is served from https://adzpm.github.io/parfait/ on GitHub Pages,
// so production builds use a relative base that works under any path.
export default defineConfig({
  base: './',
  plugins: [svelte()],
  define: {
    __CORE_WASM__: JSON.stringify(coreWasm),
    __CORE_EXEC__: JSON.stringify(coreExec),
    __GLAMOUR_WASM__: JSON.stringify(glamourWasm),
  },
  build: {
    target: 'es2022',
    assetsInlineLimit: 0,
  },
  test: {
    include: ['src/**/*.test.ts'],
  },
});
