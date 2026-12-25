// Builds the Go core to WebAssembly for the site: public/core/parfait.<hash>.wasm.gz
// (the site decompresses it in the browser, so any static host serves it
// compressed), the Markdown renderer public/core/glamour.<hash>.wasm.gz, and
// public/core/wasm_exec.<hash>.js from the Go toolchain. The names hold a
// hash of the content, which the editor's build reads: an editor and a core
// of different builds cannot mix, and a stale editor asks for files that are
// no longer there, which it says (see web/src/lib/core.ts).
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';
import { writeWasmModfile } from './wasm-modfile.mjs';

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const root = resolve(web, '..');
const out = join(web, 'public', 'core');
const tmp = join(web, 'node_modules', '.parfait');
mkdirSync(out, { recursive: true });
mkdirSync(tmp, { recursive: true });

// The version is PARFAIT_VERSION when it is set (the image build has no .git
// and passes the commit in it), else the commit's short hash, with -dirty for
// uncommitted changes. The smoke test (web/smoke/live.spec.ts) checks it
// against the commit it expects.
let version = 'dev';
if (process.env.PARFAIT_VERSION) {
  version = process.env.PARFAIT_VERSION;
  if (!/^[0-9A-Za-z][0-9A-Za-z._+-]*$/.test(version)) throw new Error(`PARFAIT_VERSION ${JSON.stringify(version)}: letters, digits and . _ + - only`);
} else {
  try {
    version = execFileSync('git', ['rev-parse', '--short', 'HEAD'], { cwd: root }).toString().trim();
    if (execFileSync('git', ['status', '--porcelain'], { cwd: root }).toString().trim() !== '') version += '-dirty';
  } catch {
    // not a git checkout
  }
}

// Two binaries: the core, and Glamour's (Markdown), which the editor loads
// only for a design that has a Markdown block.
const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
const exec = readFileSync(join(goroot, 'lib', 'wasm', 'wasm_exec.js'));
const hash = (b) => createHash('sha256').update(b).digest('hex').slice(0, 16);
const build = (name, pkg) => {
  const raw = join(tmp, name + '.wasm');
  execFileSync(
    'go',
    ['build', '-modfile=' + writeWasmModfile(), '-trimpath', `-ldflags=${process.env.PARFAIT_WASM_NAMES ? '' : '-s -w '}-X main.version=${version}`, '-o', raw, pkg],
    { cwd: root, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' } },
  );
  const gz = gzipSync(readFileSync(raw), { level: 9 });
  return { raw: statSync(raw).size, gzip: gz.length, gz };
};
const core = build('parfait', './cmd/wasm');
const glamour = build('glamour', './cmd/wasm-glamour');
for (const f of readdirSync(out)) rmSync(join(out, f), { force: true });
writeFileSync(join(out, `parfait.${hash(core.gz)}.wasm.gz`), core.gz);
writeFileSync(join(out, `glamour.${hash(glamour.gz)}.wasm.gz`), glamour.gz);
writeFileSync(join(out, `wasm_exec.${hash(exec)}.js`), exec);

const size = { version, raw: core.raw, gzip: core.gzip, glamour: { raw: glamour.raw, gzip: glamour.gzip } };
writeFileSync(join(tmp, 'size.json'), JSON.stringify(size, null, 2) + '\n');
const mib = (n) => (n / 1024 / 1024).toFixed(2) + ' MiB';
console.log(`parfait.wasm ${version}: ${mib(core.raw)} raw, ${mib(core.gzip)} gzip`);
console.log(`glamour.wasm ${version}: ${mib(glamour.raw)} raw, ${mib(glamour.gzip)} gzip`);
