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

// Production builds use a relative base, so the same build works at
// https://parfait.adz.pm/ and under any other path.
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
    // dist/.vite/manifest.json: the files Vite named after a hash of their
    // content, which the image's server (cmd/parfait-web) caches for good.
    manifest: true,
  },
  test: {
    include: ['src/**/*.test.ts'],
  },
});
