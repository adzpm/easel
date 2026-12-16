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
// Stage 3 adds Huh to the core (its fields, themes and key maps, with
// catppuccin and hashstructure): 0.91 MiB raw on its own, measured with
// every field, theme and layout in use. The forms and Markdown kinds, their
// code generation and the run-time key claims add 0.77 MiB more: 13.80 MiB
// raw, 3.29 MiB gzip. The budget goes to 14 MiB raw, 3.4 MiB gzip. Glamour
// is not in the core (see glamourBudget).
// Stage 4 adds motion (core/motion with Harmonica, which progress already
// brought in), the app's clock that holds commands waiting for time, the
// springs' code generation and the frame loop of the screens: 14.39 MiB
// raw, 3.42 MiB gzip. The budget goes to 14.6 MiB raw, 3.5 MiB gzip.
export const budget = { raw: 14.6 * MiB, gzip: 3.5 * MiB };
// The Markdown renderer (Glamour, with its syntax highlighter's lexers and
// its image support) is its own binary, which the editor loads, after the
// core, only for a design that has a Markdown block. The six-module sample
// a first visit opens has two: since stage 4 a first visit loads it too,
// the core first (the canvas draws, Markdown blocks show their source),
// then the renderer (the README's known limits give the times). Stage 3
// measures 29.35 MiB raw, 6.71 MiB gzip.
export const glamourBudget = { raw: 29.6 * MiB, gzip: 6.8 * MiB };

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const size = JSON.parse(readFileSync(join(web, 'node_modules', '.easel', 'size.json'), 'utf8'));
const mib = (n) => (n / MiB).toFixed(2) + ' MiB';
let ok = true;
for (const [name, got, limit] of [
  ['easel.wasm', size, budget],
  ['glamour.wasm', size.glamour ?? {}, glamourBudget],
]) {
  for (const k of ['raw', 'gzip']) {
    const line = `${name} ${k}: ${mib(got[k])} of ${mib(limit[k])} budget`;
    if (!(got[k] <= limit[k])) {
      console.error('over budget: ' + line);
      ok = false;
    } else {
      console.log(line);
    }
  }
}
process.exit(ok ? 0 : 1);
