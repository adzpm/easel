// Fails when the core WebAssembly binary grows past its budget. Raise the
// budget on purpose, in the same change that explains the growth.
import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const MiB = 1024 * 1024;
export const budget = { raw: 10 * MiB, gzip: 2.6 * MiB };

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const size = JSON.parse(readFileSync(join(web, 'node_modules', '.easel', 'size.json'), 'utf8'));
const mib = (n) => (n / MiB).toFixed(2) + ' MiB';
let ok = true;
for (const k of ['raw', 'gzip']) {
  const line = `${k}: ${mib(size[k])} of ${mib(budget[k])} budget`;
  if (size[k] > budget[k]) {
    console.error('over budget: ' + line);
    ok = false;
  } else {
    console.log(line);
  }
}
process.exit(ok ? 0 : 1);
