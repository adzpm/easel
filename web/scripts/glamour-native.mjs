// Runs the real Markdown renderer of the editor (glamour.wasm, as `npm run
// wasm` builds it) under Node on a corpus of requests, and compares each
// result with what native Glamour rendered for it. The corpus comes from the
// core's tests:
//
//   PARFAIT_MARKDOWN_CORPUS=/tmp/md.json go test ./core -run TestWriteMarkdownCorpus
//   node web/scripts/glamour-native.mjs /tmp/md.json
//
// Any difference fails: the canvas and Play would draw a block otherwise than
// the exported program.
import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const corpusPath = process.argv[2];
if (!corpusPath) {
  console.error('usage: node glamour-native.mjs corpus.json');
  process.exit(2);
}
const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const wasm = join(web, 'node_modules', '.parfait', 'glamour.wasm');

// wasm_exec.js of the toolchain that built the binary.
const goroot = execFileSync('go', ['env', 'GOROOT']).toString().trim();
globalThis.require = createRequire(import.meta.url);
await import(pathToFileURL(join(goroot, 'lib', 'wasm', 'wasm_exec.js')).href);
const go = new globalThis.Go();
const ready = new Promise((resolve) => (globalThis.parfaitGlamourReady = resolve));
const { instance } = await WebAssembly.instantiate(readFileSync(wasm), go.importObject);
const ended = go.run(instance).then(() => {
  throw new Error('glamour.wasm exited before it was ready');
});
await Promise.race([ready, ended]);

const corpus = JSON.parse(readFileSync(corpusPath, 'utf8'));
const result = JSON.parse(globalThis.parfaitGlamour.render(JSON.stringify(corpus.map(({ key, module, args }) => ({ key, module, args })))));
if (result.error) {
  console.error(`glamour.wasm: ${result.error}`);
  process.exit(1);
}
const differ = corpus.filter((r) => result.content[r.key] !== r.want);
console.log(`glamour.wasm against native Glamour: ${corpus.length - differ.length} of ${corpus.length} renders the same`);
for (const d of differ.slice(0, 5)) {
  const got = result.content[d.key] ?? '(missing)';
  let i = 0;
  while (i < got.length && got[i] === d.want[i]) i++;
  console.log(`  ${JSON.stringify(d.args).slice(0, 120)}`);
  console.log(`    native: ${JSON.stringify(d.want.slice(Math.max(0, i - 30), i + 60))}`);
  console.log(`    wasm:   ${JSON.stringify(got.slice(Math.max(0, i - 30), i + 60))}`);
}
process.exit(differ.length === 0 ? 0 : 1);
