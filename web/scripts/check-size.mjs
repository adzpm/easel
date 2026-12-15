// Fails when the core WebAssembly binary grows past its budget. Raise the
// budget on purpose, in the same change that explains the growth.
import { readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const MiB = 1024 * 1024;
// Stage 1 (Lip Gloss and Ultraviolet) was 8.66 MiB raw, 2.30 MiB gzip.
// Stage 2a adds Bubble Tea, Bubbles (text input, text area, spinner,
// progress, viewport, help, key) with Harmonica, which progress imports,
// and the runtime that runs designs in Play mode: 10.07 MiB raw, 2.61 MiB
// gzip. The budget leaves room for the rest of Bubbles in stage 2b.
// Stage 2b adds list (with sahilm/fuzzy), table, paginator, timer,
// stopwatch and file picker (with dustin/go-humanize), the command executor
// and the background joins: 11.84 MiB raw, 2.91 MiB gzip, within the same
// budget. Huh in stage 3 will need it raised; Glamour goes to its own
// binary.
// The review fixes of stage 2b add about 1000 lines of core code (widget
// verbs, backgrounds inside widgets, sample files as drafts, the tables
// that make exported go.mod and go.sum tidy, unused helpers left out) and
// reach 12.11 MiB raw, 2.97 MiB gzip: the raw budget goes to 12.25 MiB.
// Nothing large is dead (the packages table is compacted, the verb and
// background walks are not generic); gzip stays within its budget.
export const budget = { raw: 12.25 * MiB, gzip: 3.1 * MiB };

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
