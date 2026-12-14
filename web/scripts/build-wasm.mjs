// Builds the Go core to WebAssembly for the site: public/core/easel.wasm.gz
// (the site decompresses it in the browser, so any static host serves it
// compressed) and public/core/wasm_exec.js from the Go toolchain.
import { execFileSync } from 'node:child_process';
import { copyFileSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';
import { writeWasmModfile } from './wasm-modfile.mjs';

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const root = resolve(web, '..');
const out = join(web, 'public', 'core');
const tmp = join(web, 'node_modules', '.easel');
mkdirSync(out, { recursive: true });
mkdirSync(tmp, { recursive: true });

let version = 'dev';
try {
  version = execFileSync('git', ['describe', '--always', '--dirty'], { cwd: root }).toString().trim();
} catch {
  // not a git checkout
}

const raw = join(tmp, 'easel.wasm');
execFileSync(
  'go',
  ['build', '-modfile=' + writeWasmModfile(), '-trimpath', `-ldflags=-s -w -X main.version=${version}`, '-o', raw, './cmd/wasm'],
  { cwd: root, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' } },
);
const bytes = readFileSync(raw);
const gz = gzipSync(bytes, { level: 9 });
writeFileSync(join(out, 'easel.wasm.gz'), gz);
rmSync(join(out, 'easel.wasm'), { force: true });

const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
copyFileSync(join(goroot, 'lib', 'wasm', 'wasm_exec.js'), join(out, 'wasm_exec.js'));

const size = { version, raw: statSync(raw).size, gzip: gz.length };
writeFileSync(join(tmp, 'size.json'), JSON.stringify(size, null, 2) + '\n');
const mib = (n) => (n / 1024 / 1024).toFixed(2) + ' MiB';
console.log(`easel.wasm ${version}: ${mib(size.raw)} raw, ${mib(size.gzip)} gzip`);
