// Plays a session of many springs on the real core of the editor (the
// parfait.wasm `npm run wasm` builds) under Node, and compares every frame
// with what the native core drew for it: the canvas and Play must draw a
// moving block in the cells the exported program draws it in, though the
// spring's numbers can differ in their last bits between WebAssembly and a
// native build (see core/springs_test.go). The session comes from the
// core's tests:
//
//   PARFAIT_SPRING_CORPUS=/tmp/springs.json go test ./core -run TestWriteSpringCorpus
//   node web/scripts/springs-native.mjs /tmp/springs.json
//
// Time passes for real between the events that let it pass, as in Play: a
// progress bar's frames wait for their timers.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { setTimeout as sleep } from 'node:timers/promises';

const corpusPath = process.argv[2];
if (!corpusPath) {
  console.error('usage: node springs-native.mjs corpus.json');
  process.exit(2);
}
const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const wasm = join(web, 'node_modules', '.parfait', 'parfait.wasm');

const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
globalThis.require = createRequire(import.meta.url);
await import(pathToFileURL(join(goroot, 'lib', 'wasm', 'wasm_exec.js')).href);
const go = new globalThis.Go();
const ready = new Promise((resolve) => (globalThis.parfaitCoreReady = resolve));
const { instance } = await WebAssembly.instantiate(readFileSync(wasm), go.importObject);
const ended = go.run(instance).then(() => {
  throw new Error('parfait.wasm exited before it was ready');
});
await Promise.race([ready, ended]);
const core = globalThis.parfaitCore;
const call = (fn, arg) => {
  const out = JSON.parse(core[fn](JSON.stringify(arg)));
  if (out.error) throw new Error(`${fn}: ${out.error}`);
  return out;
};

const corpus = JSON.parse(readFileSync(corpusPath, 'utf8'));
const [first, ...rest] = corpus.events;
let frame = call('playStart', { doc: corpus.doc, screen: corpus.doc.screens[0].id, width: first.width, height: first.height });
const session = frame.session;
let differ = 0;
let shown = 0;
const compare = (i) => {
  if (frame.result.view === corpus.frames[i]) return;
  differ++;
  if (shown++ < 3) {
    const want = corpus.frames[i];
    const got = frame.result.view;
    let at = 0;
    while (at < got.length && got[at] === want[at]) at++;
    console.log(`frame ${i} (${JSON.stringify(corpus.events[i])}) differs:`);
    console.log(`  native: ${JSON.stringify(want.slice(Math.max(0, at - 40), at + 60))}`);
    console.log(`  wasm:   ${JSON.stringify(got.slice(Math.max(0, at - 40), at + 60))}`);
  }
};
compare(0);
let moved = 0;
for (const [j, ev] of rest.entries()) {
  if (ev.type === 'time') await sleep(ev.ms + 2);
  frame = call('playSend', { session, events: [ev] });
  if (frame.result.view !== corpus.frames[j]) moved++;
  compare(j + 1);
}
const springs = corpus.doc.screens[0].root.children.flatMap((r) => r.children ?? []).filter((n) => n.motion).length;
console.log(`parfait.wasm against the native core: ${corpus.frames.length - differ} of ${corpus.frames.length} frames of ${springs} springs drawn the same (${moved} frames moved something)`);

// The numbers themselves: core/motion moves a finer grid of springs
// natively and as WebAssembly (core/motion/springcheck), frame by frame.
const root = resolve(web, '..');
const tmp = join(web, 'node_modules', '.parfait');
const goBuild = (out, env) =>
  execFileSync('go', ['build', '-trimpath', '-o', out, './core/motion/springcheck'], { cwd: root, env: { ...process.env, ...env }, stdio: ['ignore', 'ignore', 'inherit'] });
goBuild(join(tmp, 'springcheck'), {});
goBuild(join(tmp, 'springcheck.wasm'), { GOOS: 'js', GOARCH: 'wasm' });
const maxBuffer = 1 << 27;
const native = execFileSync(join(tmp, 'springcheck'), { maxBuffer });
const wasmOut = execFileSync(process.execPath, [join(goroot, 'lib', 'wasm', 'wasm_exec_node.js'), join(tmp, 'springcheck.wasm')], { maxBuffer });
if (native.length !== wasmOut.length || native.length % 13 !== 0) {
  console.error(`springcheck wrote ${native.length} bytes natively, ${wasmOut.length} as WebAssembly`);
  process.exit(1);
}
let bits = 0;
let cells = 0;
let rests = 0;
let maxDiff = 0;
let nearHalf = Infinity;
const n = native.length / 13;
for (let i = 0; i < n; i++) {
  const o = i * 13;
  const a = native.readDoubleLE(o);
  const b = wasmOut.readDoubleLE(o);
  if (native.readBigUInt64LE(o) !== wasmOut.readBigUInt64LE(o)) bits++;
  if (native.readInt32LE(o + 8) !== wasmOut.readInt32LE(o + 8)) cells++;
  if (native[o + 12] !== wasmOut[o + 12]) rests++;
  maxDiff = Math.max(maxDiff, Math.abs(a - b));
  if (a !== Math.round(a)) nearHalf = Math.min(nearHalf, Math.abs(Math.abs(a - Math.trunc(a)) - 0.5));
}
console.log(
  `core/motion natively (${process.platform}/${process.arch}) and as WebAssembly: ${n} positions, ${bits} differ in their bits ` +
    `(by ${maxDiff.toExponential(2)} cells at most); ${cells} drawn cells and ${rests} rests differ; ` +
    `the closest a moving position came to a half cell is ${nearHalf.toExponential(2)}`,
);
process.exit(differ === 0 && moved > 100 && cells === 0 && rests === 0 ? 0 : 1);
