# easel

Visual editor for terminal UIs: design screens in the browser, export Go code for [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), Bubbles, Huh, Glamour and Harmonica.

![The easel editor: palette, components and layers on the left, the terminal canvas in the middle, the screen's keys and focus order on the right](docs/screenshot.png)

You build a screen as a tree of blocks (rows and columns that stack their children, text, static lists, tables and trees, dividers, spacers) and Bubbles widgets (text inputs, text areas, file pickers; lists, tables, paginators, viewports; spinners, progress bars, timers, stopwatches, help), size each block to hug its content, a fixed number of cells, or fill the space left, and see it on a canvas drawn by the real charm libraries. Give the app and each screen key bindings and event bindings (an item chosen in a list, a row in a table, a timer running out, a file selected) that go to a screen, go back, quit, move the focus, show an overlay, or run your own code; order the focus, and press **Play** to run it on the canvas: type into the inputs, filter a list, press the keys, watch the timers. **Export Go** gives you a Bubble Tea project that `go run .` starts as is.

Open it at **https://adzpm.github.io/easel/**. There is no server: projects stay in your browser and save to a `.easel.json` file.

## How it works

- **The core is Go compiled to WebAssembly** (`core/`, `cmd/wasm/`). It lays the screen out with Lip Gloss, renders it to an ANSI string, decodes that with Ultraviolet (the cell library Bubble Tea draws with) and hands the browser the grid of styled cells plus the box of every block. The canvas only paints those cells and draws selection and drop targets on the boxes, so what you see is what a terminal prints.
- **Widgets are the real Bubbles models.** The core runs a design the way the exported program does (`core/state.go`): the same constructors, the same message routing, the same focus changes, on the same `textinput.Model`, `list.Model`, `timer.Model`… The canvas shows the state the program starts in; **Play** sends your keys, pastes, mouse wheel and the widgets' ticks to it.
- **Commands run the way Bubble Tea runs them, deterministically** (`core/executor.go`). What a model returns from `Init` and `Update` is run by a small executor: batches and sequences are flattened, commands that answer at once (a stopwatch starting, a timer's timeout, a list's filter, `tea.Quit`) deliver their messages after the one being handled, in order, and commands that wait for time (a spinner's or a timer's next tick, a cursor blink) are left to Play, which sends those ticks on time, and to the tests, which send them at chosen steps. Commands are told apart by their function's name; the generated tests use the same table and fail on a command it does not know. A reply that carries no address of its own (a list's filter matches) goes back to the widget whose command it answers, however late it arrives: the export wraps such a widget's commands with `replyTo("screen.field", cmd)`, the screen hands the reply to that widget alone, and the core does the same; the invariant holds replies back past later inputs at random to check it.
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
| Text input, text area, file picker | `bubbles/textinput`, `textarea`, `filepicker`: a field of the screen model |
| List, table, paginator, viewport | `bubbles/list` (items with a title and a description, filtering, pages, status bar, its own help), `table`, `paginator`, `viewport` |
| Spinner, progress, timer, stopwatch, help | `bubbles/spinner`, `progress`, `timer`, `stopwatch`, `help` |
| Background | a container with a background fills it across its gaps and around shorter children (`joinRow`, `joinColumn` in `layout.go`) |
| Key binding | a `key.Binding` field of a key map (`bubbles/key`) |
| Event binding | a check where the event happens (enter on a list, a timer's `TimeoutMsg`, a picker's `DidSelectFile`), and a handler method for your code |
| Your components | a Go function each (`renderCard`), or a model type (`cardModel`) when it holds widgets |

Fill blocks share the space their container leaves after the other blocks, so a screen adapts to the terminal: switch the preview between 80×24, 100×30, 120×40 or any size to see it.

The palette keeps Lip Gloss's blocks apart from the widgets: a *Static list* or *Static table* only draws (`lipgloss/list`, `lipgloss/table`); a *List* or *Table* under Widgets is one the user moves through.

### Interactions

Interactions live in the properties panel, with nothing selected:

- **Keys.** The app has keys that work on every screen (a new project quits on q and ctrl+c), and each screen has its own. A binding is one line (name, keys, action); a click opens it to change its name, keys (click *+ key* and press it), action and help text. The actions: show a screen, back, quit, focus next, focus previous, show or hide an overlay of the screen, *tell a widget* (start, stop, toggle or reset a stopwatch; start, stop, toggle or restart a timer: one select names the widget and what it does), or *your code*, which gives you a method to fill in.
  - A key can only do one thing on a screen, and only keys every terminal can send are taken: ctrl+i is tab and ctrl+m is enter in most terminals, so easel refuses them and says why. New bindings start on a key no terminal or desktop takes and no Bubbles widget uses (f2…f9, f12, then ctrl with a letter).
  - ctrl+c always quits the exported program unless a binding takes it, so a program can always be left.
- **Focus.** Text inputs, text areas and viewports take the keyboard in the screen's focus order, which you reorder there; a widget's *Takes focus* switch takes it out. The first one shown has the keyboard at start; widgets in a hidden overlay never take it. Showing an overlay gives the keyboard to its first widget, and hiding it gives the keyboard back to the widget that had it before (or the next one on screen). The key that toggles an overlay closes it even while one of its widgets has the keyboard. Inputs can have a different border color while they have the keyboard.
  - **Who gets a key.** While a widget has the keyboard, it keeps the keys it handles itself: typed text in an input, and the keys of its own key map (Enter makes a new line in a text area, the arrows scroll a viewport). The bindings get the rest. The rule comes from the widget's real `KeyMap`, so the export and Play cannot disagree, and the panel says when a binding's key goes to a widget of the screen instead ("enter goes to Bio while it has the keyboard").
- **Events.** A screen's *+ Event* adds an event binding, on the same one-line list as the keys: an item chosen in a list (enter), a row chosen in a table (enter), a timer running out, a file selected in a picker. It has the actions of a key binding; *your code* gives you a handler method that receives the event's value (the item, the row, the path). Enter is the list's and the table's own key while they have the keyboard (and while a list is not filtering), so it does not reach the screen's bindings then; the panel says so.
  - **A list's own keys.** While it has the keyboard, a list keeps its key map (arrows, j/k, pages, / to filter, ? for its help) and, while its filter is being typed, the typed text. Its quit keys (q, esc, ctrl+c) are turned off in the generated code (`DisableQuitKeybindings`): the app's bindings decide when to quit.
- **Play** (▶ above the canvas, or ⌘.) runs the screen in the core: keys go to the focused widget, bindings and events fire, spinners and timers turn, screens switch and overlays open. Text composed with an input method (Chinese, Japanese, Korean) arrives as the characters typed, and the mouse wheel scrolls the list, table or viewport that has the keyboard. The Focus order stays in the panel and marks the widget that has the keyboard. Stop returns to the design, which Play never changes.
- **Telling a widget.** A binding whose action is *tell a widget* runs one of the widget kind's verbs: the export writes what a developer would (`return m, m.lap.Toggle()`); a timer has no `Reset`, so *restart* puts a new timer, as designed, in its place and starts it, with a comment saying so. The core runs the same verbs, through the same executor, and the editor checks the verb against the kind.
- **Play keeps real time.** Every tick that is due is sent, in time order across widgets, so a 10 ms timer counts down as fast as the program's. A tab the browser throttled or put to sleep owes many at once: past two seconds of backlog the clock skips ahead instead, as if Play had paused. A command the core does not know, or a chain of commands answering each other without end, stops Play with a message rather than showing a canvas that may no longer match the program.
- **The mouse wheel.** While the screen shown has a list, a table or a viewport that takes the keyboard, the exported program turns the mouse on (`tea.MouseModeCellMotion`, set per screen in the app's `View`) and the wheel scrolls the widget that has the keyboard. On the other screens the terminal keeps the mouse, so text can be selected as usual; while a program has it, most terminals select text with shift held down.
- **File pickers and the file system.** A file picker's *Directory* is where the exported program starts (relative to the directory it runs in). The directory and the sample files are drafts: typing is never refused; a line that is not a valid entry (or a directory that leaves the program's) is kept as typed, left out of the canvas and the export, and said under the field and on the block, until it is fixed. The browser has no file system: the picker's *Sample files* (one per line, indented under their directory, a size in bytes after a file's name) are what the canvas and Play show there, through the real `filepicker.Model`, which the core gives the sample files where its `readDir` would read the disk. The export holds no sample file. The tests create the same files on disk and run the generated program in that directory (see the invariant). Directories measure 4096 bytes on the canvas, as on most Linux file systems; the program shows what its file system says.

### The export

For a design with screens *Login* and *Home* you get:

```
my-app/
  README.md
  go.mod, go.sum     what the code imports, pinned: `go mod tidy` changes nothing
  main.go            the app: app-wide keys, the screen shown, the moves between screens
  login_screen.go    loginKeys, type loginModel: widgets as fields, Update, View
  widgets.go         listItem, when a list needs it
  layout.go          joinRow and joinColumn, when a container fills its background
  home_screen.go
  components.go      your components (renderCard, or cardModel when it holds widgets), if any
```

`widgets.go` holds the types the widgets share (`listItem`, the item of every list, with `Title`, `Description` and `FilterValue`), and `layout.go` the two joins that fill a container's background (`joinRow`, `joinColumn`), when the design needs them.

The export is minimal and lint-clean: `go.mod` and `go.sum` list only the modules the code imports (`go mod tidy` is a no-op), an internal helper (`focusNext`, `focusPrev`, `takesKey`, an overlay's toggle, `listItem`) is written only when something calls it, a component placed on no screen is not exported (place it, or keep it in the design for later), `showScreen` and `goBack` are part of the program's API for your handlers whenever there is a second screen (marked `//nolint:unused // for your handlers` when no binding calls them), a binding nothing can fire (an event of a widget outside the focus order) gets no code, and Lip Gloss's static list and table are imported as `lglist` and `lgtable` only in a file that also imports Bubbles' list or table. The invariant runs `go mod tidy -diff` on every export and golangci-lint with its default linters on the samples and on one seed in eight of the sweep; both must report nothing.

**Backgrounds inside widgets.** A widget on a background (its own, or its containers') gets that background in every style of its own that has none, field by field, as a developer would write it (`d.Styles.NormalTitle = d.Styles.NormalTitle.Background(...)`), from the real style structs: the list, its items, status bar, pagination, help and filter input; the table; help; text input; text area; file picker; the paginator's dots (both, once either is colored). A component's blocks inherit nothing from where it is placed, as for text. Known limits, where Bubbles writes cells no style reaches (`core/behind_test.go` checks every other cell, and fails when one of these stops or another kind starts):
- **list**: `list.Model.View` pads each line of its items to the widest with an unstyled `lipgloss.NewStyle().Height(...)`;
- **text area**: it pads its lines with plain spaces;
- **file picker**: it joins its columns (permissions, size, name) with a plain space;
- **progress**: each cell of the bar is a segment of its own with a foreground only.
- **table**: it draws its rows in its own viewport (an unexported field), which pads every row of a table wider than its columns with plain spaces;
- **help**: its full view joins the key and description columns with a plain space.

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

An event binding with *your code* gets a handler that receives the event's value:

```go
// openRecipe runs on the event binding "Open recipe": item chosen in the list "Recipes" (enter).
// It does nothing yet: this is the place for your code.
// item is the chosen item.
func (m browseModel) openRecipe(item listItem) (browseModel, tea.Cmd) {
	return m, nil
}
```

and the screen calls it where the event happens:

```go
// Item chosen in the list "Recipes" (enter): the event binding "Open recipe".
if m.focus == 1 && key.Matches(msg, browseKeys.OpenRecipe) {
	if item, ok := m.recipes.SelectedItem().(listItem); ok && !m.recipes.SettingFilter() {
		return m.openRecipe(item)
	}
}
```

A timer's timeout is a case of the screen's `Update` (`case timer.TimeoutMsg: if msg.ID == m.countdown.ID() {…}`), a picker's selection follows its update (`if ok, path := m.picker.DidSelectFile(msg); ok {…}`). A table's columns are a package variable (`browseScoresColumns`) your code can read.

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

`core/invariant_test.go` is the test that matters most. For every sample document in `core/testdata/samples` (`widgets.json` uses every new widget and event), the adversarial documents and two random documents of 60 and 40 screens that use every kind, property, binding action, event and focus order at random, it generates the Go project, checks `gofmt`, runs `go vet` and `go build` with `-mod=readonly`, and runs a test inside the project that replays sessions: each screen through seven terminal sizes (from 1×1 to 203×61), then scripted and random sequences of window sizes, key presses (typed text, editing keys, every binding, a list's filter and enter), pastes, mouse wheel turns and the widgets' ticks. The program starts with its `Init`; every message its commands give is run by the same executor as the core's (in the generated test: the same table of commands), and must be, in type and order, a message the core handled. After every message, the program's `View()` must equal, byte for byte, what the core rendered for the same state; and the program must quit exactly when the core does (and panic where the core's widgets panic: a Bubbles bug stays visible instead of breaking the test). Time is a fake clock (`testing/synctest`) on both sides: it moves only when a tick is due, by the widget's interval, so a stopwatch shows the same time on both sides and every frame is deterministic. File pickers read the design's sample files, created in a temporary directory the program runs in. CI also sweeps 300 new seeds of the random generator on every run, with hostile pastes, extra keys and tiny terminals (`TestInvariantSeeds`; a failing subtest is named after its seed; `EASEL_KEEP=<dir>` keeps the generated projects). Because both sides can agree on a wrong layout, `core/intent_test.go` checks the design itself: a viewport tall enough for its blocks draws them as a plain column of the same width does, before and after resizes, widgets with a fixed size keep it, and a container with a background shows it in every cell its children leave.

Upstream bugs the sweep finds get a workaround in the export, mirrored by the runtime through the same `op` and explained in a comment: a text input refreshes its suggestions after an update (a paste left them stale), and a file picker gets an empty window size after `SetHeight` (it widened the rows it shows only when it read a directory).

## Run it locally

You need Go 1.27 and Node 24 or newer.

```sh
cd web
npm ci
npm run wasm     # build the Go core to web/public/core/easel.<hash>.wasm.gz
npm run dev      # http://localhost:5173
```

Tests and checks:

```sh
go test ./...                    # core, codegen, the invariant
golangci-lint run ./...
cd web
npm run check && npm run lint && npm test
npm run build && npm run test:e2e   # browser tests, headless Chromium
npm run perf                        # the editor on designs of 5000 to 19500 blocks
npm run size                        # the wasm size budget
```

The command-line tool renders and exports without the browser:

```sh
go run ./cmd/easel render -size 100x30 core/testdata/samples/mail.json
go run ./cmd/easel export -o /tmp/mail core/testdata/samples/mail.json
```

## The document

A design is JSON with a `format` and `version` (now 3), its screens with their key and event bindings and focus order, the app's key bindings and your components; [`schema/document.schema.json`](schema/document.schema.json) describes it. An event binding has an `event` (`{"path": "<widget>", "name": "chosen"}`) where a key binding has `keys`. A table's `rows` follow its `columns`: each row holds a text for each column, by the column's `id`, so renaming or moving a column keeps the cells.

Older documents open as they are, migrated by the core; the editor keeps the stored text in this browser before it saves the migrated project, and says what changed.
- Version 1 (stage 1) gets the q / ctrl+c quit binding its exports had.
- Version 2 (stage 2a) changes nothing in the file, but its look changes on purpose: a container with a background now fills it across its gaps and around shorter children, where version 2 drew holes (cells in the terminal's own background). Containers without a background draw exactly as before.

Every block kind, with its properties, defaults, rendering, code generation and, for widgets, its state, commands, events, key map and the package-level declarations its code needs, is one entry of the registry in `core/` (`kinds.go`, `kinds_data.go`, `kinds_bubbles.go`, `kinds_bubbles2.go`); the editor builds its palette and properties panel from it.

### Large designs

The editor stays quick on designs of thousands of blocks: the document is a plain object (an edit replaces it, instead of the framework tracking each of its values), the core keeps the document it last checked and renders it without decoding it again, the canvas draws once the browser has shown the edit, the layer tree draws only the rows in view, and boxes travel as arrays. Measured in headless Chromium on a MacBook (one screen of blocks, `npm run perf`):

| Blocks | A key typed in a field shows | The canvas follows | Duplicate a group |
| --- | --- | --- | --- |
| 5000 | 22 ms (was 267 ms) | 177 ms | 187 ms (was 9.4 s) |
| 10000 | 40 ms (was 504 ms) | 360 ms | 344 ms (was 75 s) |
| 19500 | 64 ms (did not load in 2 minutes) | 709 ms | 1.3 s |

The limit stays at 20000 blocks. CI runs the same check with limits several times these.

## Roadmap

1. **Foundation** (done): the Go core in WebAssembly, the canvas, Lip Gloss layout (containers, text, spacer, divider, list, tree, table, overlays), your own components, Go export.
2. **Bubbles and Bubble Tea**
   - **2a** (done): stateful widgets (text input, text area, spinner, progress, viewport, help), key bindings, focus, navigation between screens, Play mode, and the behavioural invariant.
   - **2b** (this release): the rest of Bubbles (list, table, paginator, timer, stopwatch, file picker), event bindings, a deterministic command executor, backgrounds without holes in joins and gaps, and editor speed on large documents.
3. **Huh and Glamour**: forms, and Markdown blocks rendered by a second, lazily loaded wasm binary.
4. **Harmonica**: spring animations with a live preview (the progress bar's animation among them).

## License

MIT. The bundled JetBrains Mono font is under the SIL Open Font License 1.1.
