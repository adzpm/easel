// Writes the go.mod used for the WebAssembly build: the repository's go.mod
// with github.com/atotto/clipboard replaced by the stub in wasm/clipboard
// (the real module has no js/wasm build). The native build, the tests and
// exported projects keep the real module. Prints the path of the modfile.
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export function writeWasmModfile() {
  const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
  const root = resolve(web, '..');
  const dir = join(web, 'node_modules', '.parfait');
  mkdirSync(dir, { recursive: true });
  const mod = readFileSync(join(root, 'go.mod'), 'utf8');
  const file = join(dir, 'wasm.go.mod');
  writeFileSync(file, mod.trimEnd() + '\n\nreplace github.com/atotto/clipboard => ' + join(root, 'wasm', 'clipboard') + '\n');
  copyFileSync(join(root, 'go.sum'), join(dir, 'wasm.go.sum'));
  return file;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  console.log(writeWasmModfile());
}
