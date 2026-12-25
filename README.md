# parfait

<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg">
    <img src=".github/assets/banner-light.svg" width="830" alt="parfait: Design terminal UIs in the browser, export Go">
  </picture>
  <br>
  <a href="https://github.com/topics/go"><img src="https://img.shields.io/badge/Go-BE123C?style=flat" alt="Go"></a>
  <a href="https://github.com/topics/webassembly"><img src="https://img.shields.io/badge/Wasm-BE123C?style=flat" alt="Wasm"></a>
  <a href="https://github.com/topics/web"><img src="https://img.shields.io/badge/Web-BE123C?style=flat" alt="Web"></a>
  <a href="docs"><img src="https://img.shields.io/badge/docs-1A1AC8?style=flat" alt="Documentation"></a>
  <a href="https://github.com/adzpm/parfait/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/adzpm/parfait/ci.yml?label=ci&amp;labelColor=1A1AC8&amp;style=flat&amp;branch=main" alt="Build status"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/adzpm/parfait?color=EEEEFB&amp;label=license&amp;labelColor=1A1AC8&amp;style=flat" alt="License"></a>
  <a href="https://parfait.adz.pm/"><img src="https://img.shields.io/badge/site-parfait.adz.pm-EEEEFB?labelColor=1A1AC8&amp;style=flat" alt="site: parfait.adz.pm"></a>
</p>

parfait lays out terminal screens in the browser with all six charm modules:
[Bubble Tea](https://github.com/charmbracelet/bubbletea),
[Huh](https://github.com/charmbracelet/huh),
[Lip Gloss](https://github.com/charmbracelet/lipgloss),
[Glamour](https://github.com/charmbracelet/glamour),
[Bubbles](https://github.com/charmbracelet/bubbles) and
[Harmonica](https://github.com/charmbracelet/harmonica). You draw a screen,
run it on the canvas, and take away ready Go code for each screen: a Bubble
Tea program per design, one file per screen, no parfait dependency. The code is
yours to keep.

<p>
  <img src="docs/screenshot.png" width="830" alt="parfait with its six-module sample: a sidebar whose width a spring moves, its motion group open on the right; a Markdown viewer, a rollout bar and a deploy form that slides in">
</p>

Try it at **https://parfait.adz.pm/**: it runs in your browser, with
no server and no sign-in.

```sh
# Open https://parfait.adz.pm/, press Export Go (⌘E), then Download .zip
unzip launch.zip && cd launch && go run .
```

## What it does

- **[Layout](docs/LAYOUT.md)**: rows and columns, text, lists, tables, trees,
  dividers, overlays and your own components, drawn by the real Lip Gloss and
  sized to hug, a fixed number of cells, or fill.
- **[Widgets and forms](docs/INTERACTIONS.md)**: the Bubbles widgets, Huh forms with their checks,
  and Markdown rendered by Glamour.
- **[Interactions](docs/INTERACTIONS.md)**: key and event bindings, the
  focus order, and Harmonica springs that move a block.
- **[Play](docs/INTERACTIONS.md)**: run a screen on the canvas, type into it, and watch its timers
  and springs.
- **[Export Go](docs/EXPORT.md)**: a Bubble Tea project, one file per
  screen, gofmt-clean and lint-clean, that `go run .` starts as is.
- **[The invariant](docs/INVARIANT.md)**: a test that holds the exported
  program and the canvas to the same frames, byte for byte.

How the parts fit together: [docs/HOW-IT-WORKS.md](docs/HOW-IT-WORKS.md).

## Usage

**From the site to a running program:**

1. Open **https://parfait.adz.pm/**. A first visit opens *Launch*, a design that uses all six modules.
2. Press **▶ Play** (⌘.) and try it: f2 folds the sidebar away and back with its spring, ctrl+d slides the deploy panel in (fill its form in and it slides out, then closes), + and - move the rollout bar.
3. Press **Export Go** (⌘E), then **Download .zip**.
4. In a terminal, with Go 1.26 or newer: `unzip launch.zip && cd launch && go run .`

There is no server: projects stay in your browser and save to a `.parfait.json` file. The [known limits](docs/KNOWN-LIMITS.md) are listed in their own file.

A design is a JSON document: [docs/DOCUMENT.md](docs/DOCUMENT.md) describes
it, and what happens to a design made with an older parfait.

## Run it locally

You need Go 1.27 and Node 26 or newer.

```sh
cd web
npm ci
npm run wasm     # build the Go core and the Markdown renderer to web/public/core/*.<hash>.wasm.gz
npm run dev      # http://localhost:5173
```

The command-line tool renders and exports without the browser:

```sh
go run ./cmd/parfait render -size 100x30 core/testdata/samples/mail.json
go run ./cmd/parfait export -o /tmp/mail core/testdata/samples/mail.json
```

## How the site is published

The site is a container image: `docker/Dockerfile` builds the editor and the
core, and serves them with a small Go file server (`cmd/parfait-web`). A tag
`vX.Y.Z` on a commit of `main` starts the release workflow: every CI job runs
on that commit, the image is built once, scanned, started and checked, and
that same image is pushed as `registry.adz.pm/adzpm/parfait:X.Y.Z`, the only
tag it gets. It is deployed from there to the maintainer's own cluster, pinned
by its digest. Every change to the code also builds an image from the same
Dockerfile in CI, runs and checks it, without publishing it.

The site used to be at `https://adzpm.github.io/parfait/`. A design saved in the
browser there stays in that browser's storage for the old address. While the
old address still serves its last version, open it, press **Save** to get a
`.parfait.json` file, and open that file at https://parfait.adz.pm/. Once the
old address is turned off, designs left only there can no longer be reached.

## Roadmap

1. **Foundation** (done): the Go core in WebAssembly, the canvas, Lip Gloss layout (containers, text, spacer, divider, list, tree, table, overlays), your own components, Go export.
2. **Bubbles and Bubble Tea**
   - **2a** (done): stateful widgets (text input, text area, spinner, progress, viewport, help), key bindings, focus, navigation between screens, Play mode, and the behavioural invariant.
   - **2b** (done): the rest of Bubbles (list, table, paginator, timer, stopwatch, file picker), event bindings, a deterministic command executor, backgrounds without holes in joins and gaps, and editor speed on large documents.
3. **Huh and Glamour** (done): forms with groups, every Huh field and their checks, completion and abort events; Markdown blocks rendered by a second, lazily loaded wasm binary.
4. **Harmonica** (this release): springs on a block's offset, width or height, the animate action and the came-to-rest event, the progress bar's own spring and its verbs, Play on the app's own clock, and the six-module sample. With it, all six charm modules are designable.

## Documentation

| Page | What it covers |
|---|---|
| [How it works](docs/HOW-IT-WORKS.md) | what you build, and the core, the canvas and the generator behind it |
| [The layout model](docs/LAYOUT.md) | each kind of block and the Lip Gloss it becomes |
| [Interactions](docs/INTERACTIONS.md) | keys, focus, events, forms, Markdown, Play and motion |
| [The export](docs/EXPORT.md) | the files of an exported project and the code in them |
| [The invariant](docs/INVARIANT.md) | the test that holds the export and the canvas together |
| [The document](docs/DOCUMENT.md) | the JSON format, its versions, and updates of parfait |
| [Large designs](docs/PERFORMANCE.md) | the editor and Play on thousands of blocks |
| [Known limits](docs/KNOWN-LIMITS.md) | what parfait does not do, and why |
| [Development](docs/DEVELOPMENT.md) | building, the tests and how CI splits them |

## Contributing

Issues and pull requests are welcome. `go test ./...` runs the core, the code
generator and the invariant; in `web/`, `npm run check && npm run lint && npm test`
checks the editor. Every check CI runs, and how it splits them:
[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md).

## Feedback

A screen parfait cannot lay out, or an export that does not draw what the canvas
does? [Open an issue](https://github.com/adzpm/parfait/issues): the design file
and a word on what you saw are enough.

## License

[MIT](LICENSE). The bundled JetBrains Mono font is under the SIL Open Font License 1.1.

---

[adz.pm](https://adz.pm)
