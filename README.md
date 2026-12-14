# easel

Visual editor for terminal UIs: design screens in the browser, export Go code for [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), Bubbles, Huh, Glamour and Harmonica.

![The easel editor: layers and palette on the left, the terminal canvas in the middle, properties on the right](docs/screenshot.png)

You build a screen as a tree of blocks (rows and columns that stack their children, text, lists, tables, trees, dividers, spacers), size each block to hug its content, a fixed number of cells, or fill the space left, and see it on a canvas drawn by the real charm libraries. **Export Go** gives you a project with one file per screen that `go run .` starts as is.

Open it at **https://adzpm.github.io/easel/**. There is no server: projects stay in your browser and save to a `.easel.json` file.

## How it works

- **The core is Go compiled to WebAssembly** (`core/`, `cmd/wasm/`). It lays the screen out with Lip Gloss, renders it to an ANSI string, decodes that with Ultraviolet (the cell library Bubble Tea draws with) and hands the browser the grid of styled cells plus the box of every block. The canvas only paints those cells and draws selection and drop targets on the boxes, so what you see is what a terminal prints.
- **The code generator lives in the same core.** The renderer and the generator share the layout plan and the Lip Gloss style chains, and a test holds them together (see below).
- **The editor** (`web/`) is TypeScript and Svelte 5, built with Vite. Its only runtime dependency is Svelte. The canvas uses the bundled JetBrains Mono font (SIL Open Font License, `web/src/fonts/OFL.txt`) and draws box-drawing and block characters as shapes, so borders join at every zoom level.

### The layout model

A screen is what Lip Gloss can express:

| Block | Lip Gloss |
| --- | --- |
| Container (row or column, gap, alignment) | `lipgloss.JoinHorizontal` / `JoinVertical` inside a `Style` |
| Padding, margin, border, colors, bold, italic… | `lipgloss.Style` |
| Width / height: hug, fixed, fill | `Style.Width` / `Height`, computed from `tea.WindowSizeMsg` for fill |
| Overlay | `lipgloss.NewLayer` / `NewCompositor`, placed by anchor and offset |
| Your components | a Go function each (`renderCard`), in `components.go` |

Fill blocks share the space their container leaves after the other blocks, so a screen adapts to the terminal: switch the preview between 80×24, 100×30, 120×40 or any size to see it.

### The export

For a design with screens *Inbox* and *Settings* you get:

```
my-app/
  README.md
  go.mod, go.sum   charm.land/bubbletea/v2 and charm.land/lipgloss/v2, pinned
  main.go            picks a screen with -screen, quits on q or ctrl+c
  inbox_screen.go    type inboxModel: Init, Update (keeps the window size), View
  settings_screen.go
  components.go      your reusable components (renderCard, …), if any
```

Each screen file declares its styles as package variables and has one view method per container, written the way you would by hand. Block names become Go names (a block called "Body" gives `bodyView`); easel keeps them from clashing with each other, with Go keywords and with the generated package-level names:

```go
func (m inboxModel) bodyView(width, height int) string {
	sidebar := m.sidebarView(height)
	rest := max(0, width-lipgloss.Width(sidebar)-1)
	mainColumn := m.mainColumnView(rest, height)
	return inboxBodyStyle.
		Width(width).
		Height(height).
		Render(lipgloss.JoinHorizontal(lipgloss.Top, sidebar, " ", mainColumn))
}
```

The code has no easel dependency; it is gofmt-clean and passes `go vet`.

### The invariant

`core/invariant_test.go` is the test that matters most. For every sample document in `core/testdata/samples` and a random document of 60 screens that uses every component and property, it generates the Go project, checks `gofmt`, runs `go vet` and `go build`, and runs a test inside the project that sends `tea.WindowSizeMsg` to each screen at seven terminal sizes (from 1×1 to 203×61) and compares `View()` byte for byte with what the core rendered for the canvas.

## Run it locally

You need Go 1.27 and Node 24 or newer.

```sh
cd web
npm ci
npm run wasm     # build the Go core to web/public/core/easel.wasm.gz
npm run dev      # http://localhost:5173
```

Tests and checks:

```sh
go test ./...                    # core, codegen, the invariant
golangci-lint run ./...
cd web
npm run check && npm run lint && npm test
npm run build && npm run test:e2e   # browser tests, headless Chromium
npm run size                        # the wasm size budget
```

The command-line tool renders and exports without the browser:

```sh
go run ./cmd/easel render -size 100x30 core/testdata/samples/mail.json
go run ./cmd/easel export -o /tmp/mail core/testdata/samples/mail.json
```

## The document

A design is JSON with a `format` and `version`, its screens and your components; [`schema/document.schema.json`](schema/document.schema.json) describes it. Every block kind, with its properties, defaults, rendering and code generation, is one entry of the registry in `core/` (`kinds.go`, `kinds_data.go`); the editor builds its palette and properties panel from it.

## Roadmap

1. **Foundation** (this release): the Go core in WebAssembly, the canvas, Lip Gloss layout (containers, text, spacer, divider, list, tree, table, overlays), your own components, Go export.
2. **Bubbles and Bubble Tea**: every Bubbles component (list, table, text input, viewport, spinner, progress…), screen states, keys and navigation between screens.
3. **Huh and Glamour**: forms, and Markdown blocks rendered by a second, lazily loaded wasm binary.
4. **Harmonica**: spring animations with a live preview.

## License

MIT. The bundled JetBrains Mono font is under the SIL Open Font License 1.1.
