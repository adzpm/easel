# easel

Visual editor for terminal UIs: design screens in the browser, export Go code for [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), Bubbles, Huh, Glamour and Harmonica.

![The easel editor: palette, components and layers on the left, the terminal canvas in the middle, the screen's keys and focus order on the right](docs/screenshot.png)

You build a screen as a tree of blocks (rows and columns that stack their children, text, lists, tables, trees, dividers, spacers) and Bubbles widgets (text inputs, text areas, spinners, progress bars, viewports, help), size each block to hug its content, a fixed number of cells, or fill the space left, and see it on a canvas drawn by the real charm libraries. Give the app and each screen key bindings (go to a screen, back, quit, move the focus, show an overlay, or your own code), order the focus, and press **Play** to run it on the canvas: type into the inputs, press the keys, watch the spinners. **Export Go** gives you a Bubble Tea project that `go run .` starts as is.

Open it at **https://adzpm.github.io/easel/**. There is no server: projects stay in your browser and save to a `.easel.json` file.

## How it works

- **The core is Go compiled to WebAssembly** (`core/`, `cmd/wasm/`). It lays the screen out with Lip Gloss, renders it to an ANSI string, decodes that with Ultraviolet (the cell library Bubble Tea draws with) and hands the browser the grid of styled cells plus the box of every block. The canvas only paints those cells and draws selection and drop targets on the boxes, so what you see is what a terminal prints.
- **Widgets are the real Bubbles models.** The core runs a design the way the exported program does (`core/state.go`): the same constructors, the same message routing, the same focus changes, on the same `textinput.Model`, `spinner.Model`… The canvas shows the initial state; **Play** sends your keys, pastes and spinner ticks to it.
- **The code generator lives in the same core.** The renderer and the generator share the layout plan, the Lip Gloss style chains and the widget setup (each setting is one value that the runtime applies and the generator prints), and a test holds them together (see below).
- **The WebAssembly build** replaces `github.com/atotto/clipboard`, which Bubbles' text input and text area import and which has no js build, by the stub in `wasm/clipboard` (`web/scripts/wasm-modfile.mjs` writes a copy of `go.mod` with the `replace`). Tests and exported projects use the real module.
- **The editor** (`web/`) is TypeScript and Svelte 5, built with Vite. Its only runtime dependency is Svelte. The canvas uses the bundled JetBrains Mono font (SIL Open Font License, `web/src/fonts/OFL.txt`) and draws box-drawing and block characters as shapes, so borders join at every zoom level.

### The layout model

A screen is what Lip Gloss can express:

| Block | Lip Gloss |
| --- | --- |
| Container (row or column, gap, alignment) | `lipgloss.JoinHorizontal` / `JoinVertical` inside a `Style` |
| Padding, margin, border, colors, bold, italic… | `lipgloss.Style` |
| Width / height: hug, fixed, fill | `Style.Width` / `Height`, computed from `tea.WindowSizeMsg` for fill |
| Overlay | `lipgloss.NewLayer` / `NewCompositor`, placed by anchor and offset; shown or hidden by a key |
| Text input, text area, spinner, progress, viewport, help | `bubbles/textinput`, `textarea`, `spinner`, `progress`, `viewport`, `help`: a field of the screen model |
| Key binding | a `key.Binding` field of a key map (`bubbles/key`) |
| Your components | a Go function each (`renderCard`), or a model type (`cardModel`) when it holds widgets |

Fill blocks share the space their container leaves after the other blocks, so a screen adapts to the terminal: switch the preview between 80×24, 100×30, 120×40 or any size to see it.

### Interactions

Interactions live in the properties panel, with nothing selected:

- **Keys.** The app has keys that work on every screen (a new project quits on q and ctrl+c), and each screen has its own. A binding is one line (name, keys, action); a click opens it to change its name, keys (click *+ key* and press it), action and help text. The actions: show a screen, back, quit, focus next, focus previous, show or hide an overlay of the screen, or *your code*, which gives you a method to fill in.
  - A key can only do one thing on a screen, and only keys every terminal can send are taken: ctrl+i is tab and ctrl+m is enter in most terminals, so easel refuses them and says why. New bindings start on a key no terminal or desktop takes and no Bubbles widget uses (f2…f9, f12, then ctrl with a letter).
  - ctrl+c always quits the exported program unless a binding takes it, so a program can always be left.
- **Focus.** Text inputs, text areas and viewports take the keyboard in the screen's focus order, which you reorder there; a widget's *Takes focus* switch takes it out. The first one shown has the keyboard at start; widgets in a hidden overlay never take it. Showing an overlay gives the keyboard to its first widget, and hiding it gives the keyboard back to the widget that had it before (or the next one on screen). The key that toggles an overlay closes it even while one of its widgets has the keyboard. Inputs can have a different border color while they have the keyboard.
  - **Who gets a key.** While a widget has the keyboard, it keeps the keys it handles itself: typed text in an input, and the keys of its own key map (Enter makes a new line in a text area, the arrows scroll a viewport). The bindings get the rest. The rule comes from the widget's real `KeyMap`, so the export and Play cannot disagree, and the panel says when a binding's key goes to a widget of the screen instead ("enter goes to Bio while it has the keyboard").
- **Play** (▶ above the canvas, or ⌘.) runs the screen in the core: keys go to the focused widget, bindings fire, spinners turn, screens switch and overlays open. Stop returns to the design, which Play never changes.

### The export

For a design with screens *Login* and *Home* you get:

```
my-app/
  README.md
  go.mod, go.sum     charm.land/bubbletea/v2, bubbles/v2 and lipgloss/v2, pinned
  main.go            the app: app-wide keys, the screen shown, the moves between screens
  login_screen.go    loginKeys, type loginModel: widgets as fields, Update, View
  home_screen.go
  components.go      your components (renderCard, or cardModel when it holds widgets), if any
```

`main.go` holds the `app` model. It passes key presses and pastes to the screen shown after the app-wide bindings (`appKeys`), and every other message to every screen, so hidden screens keep their size and their spinners keep turning. Moving between screens goes through two commands any code can return: `showScreen(homeScreen)` and `goBack` (with `tea.Quit` to quit); the app handles the messages they send. Each screen is a model with its widgets as named fields, so your code can read and set them (`m.username.Value()`):

```go
// loginModel is the screen "Login". Its widgets are fields: read and set them
// from your own code.
type loginModel struct {
	width  int
	height int
	// focus is the place in the focus order of the widget that has the
	// keyboard: 0 username, 1 password.
	focus int

	username textinput.Model
	password textinput.Model
	busy     spinner.Model
	help     help.Model
}
```

**Your own code** goes in the handler methods easel writes for bindings whose action is *your code*, one per binding, named after it. Each comment says what the method can do from there:

```go
// submit runs when the key binding "Submit" (enter) is pressed on this screen.
// It does nothing yet: this is the place for your code.
// Return showScreen(homeScreen), goBack or tea.Quit as the command to move on.
// m.toggleTerms() shows or hides the overlay "Terms".
// m.focusNext(), m.focusPrev() and m.setFocus(i, 1) move the keyboard.
func (m loginModel) submit() (loginModel, tea.Cmd) {
	return m, nil
}
```

So "on Submit, check the fields, then show Home" is `if m.username.Value() != "" { return m, showScreen(homeScreen) }` in that method, in the screen's file. A screen's bindings that show a screen are written the same way in its `keyPress`, so the pattern is in front of you.

Each screen file declares its styles as package variables and has one view method per container, written the way you would by hand. Block names become Go names (a block called "Body" gives `bodyView`); easel keeps them from clashing with each other, with Go keywords, with the generated package-level names and with the fields and methods of the models:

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

Screens whose layout gives widgets their size (a text input that fills its row, a viewport) get a `resize` method with one sizing method per container: it computes sizes only (rendering a block only when a size depends on it), and the app calls it for the screen shown after each message. `View` just draws. A viewport's blocks are its content, laid out at its width by a generated `<name>Content(width)` method, and laid out again when the width changes, as long as the viewport still shows them: once your code calls `SetContent`, the viewport keeps your content. The code has no easel dependency; it is gofmt-clean and passes `go vet`. A file's imports are read from its finished code, so none is missing or unused.

### The invariant

`core/invariant_test.go` is the test that matters most. For every sample document in `core/testdata/samples`, the adversarial documents and two random documents of 60 and 40 screens that use every kind, property, binding action and focus order at random, it generates the Go project, checks `gofmt`, runs `go vet` and `go build` with `-mod=readonly`, and runs a test inside the project that replays sessions: each screen through seven terminal sizes (from 1×1 to 203×61), then scripted and random sequences of window sizes, key presses (typed text, editing keys, every binding), pastes and spinner ticks. After every message, the program's `View()` must equal, byte for byte, what the core rendered for the same state; a step that moves to another screen must return the `showScreen` or `goBack` command, whose message the test then sends; and the program must quit exactly when the core does (and panic where the core's widgets panic: a Bubbles bug stays visible instead of breaking the test). Time never enters: spinners move only on tick messages the test sends, so every frame is deterministic. CI also sweeps 300 new seeds of the random generator on every run, with hostile pastes, extra keys and tiny terminals (`TestInvariantSeeds`; a failing subtest is named after its seed). Because both sides can agree on a wrong layout, `core/intent_test.go` checks the design itself: a viewport tall enough for its blocks draws them as a plain column of the same width does, before and after resizes, and widgets with a fixed size keep it.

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

A design is JSON with a `format` and `version` (now 2), its screens with their key bindings and focus order, the app's key bindings and your components; [`schema/document.schema.json`](schema/document.schema.json) describes it. Version 1 documents (stage 1) open as they are: the core migrates them and adds the q / ctrl+c quit binding their exports had. The editor keeps the stored version 1 text in this browser before it saves the migrated project.

Every block kind, with its properties, defaults, rendering, code generation and, for widgets, its state, is one entry of the registry in `core/` (`kinds.go`, `kinds_data.go`, `kinds_bubbles.go`); the editor builds its palette and properties panel from it.

## Roadmap

1. **Foundation** (done): the Go core in WebAssembly, the canvas, Lip Gloss layout (containers, text, spacer, divider, list, tree, table, overlays), your own components, Go export.
2. **Bubbles and Bubble Tea**
   - **2a** (this release): stateful widgets (text input, text area, spinner, progress, viewport, help), key bindings, focus, navigation between screens, Play mode, and the behavioural invariant.
   - **2b**: the rest of Bubbles (list, table, paginator, timer, stopwatch, file picker), backgrounds without holes in joins and gaps, and editor speed on large documents.
3. **Huh and Glamour**: forms, and Markdown blocks rendered by a second, lazily loaded wasm binary.
4. **Harmonica**: spring animations with a live preview (the progress bar's animation among them).

## License

MIT. The bundled JetBrains Mono font is under the SIL Open Font License 1.1.
