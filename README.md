# easel

**easel is Figma for terminal UIs.** You draw screens in the browser with the real charm libraries ([Bubble Tea](https://github.com/charmbracelet/bubbletea), [Lip Gloss](https://github.com/charmbracelet/lipgloss), [Bubbles](https://github.com/charmbracelet/bubbles), [Huh](https://github.com/charmbracelet/huh), [Glamour](https://github.com/charmbracelet/glamour) and [Harmonica](https://github.com/charmbracelet/harmonica)), run them on the canvas, and export Go code you can own: a Bubble Tea program per design, one file per screen, no easel dependency.

![easel with its six-module sample: a sidebar whose width a spring moves, its motion group open on the right; a Markdown viewer, a rollout bar and a deploy form that slides in](docs/screenshot.png)

**From the site to a running program:**

1. Open **https://adzpm.github.io/easel/**. A first visit opens *Launch*, a design that uses all six modules.
2. Press **▶ Play** (⌘.) and try it: f2 folds the sidebar away and back with its spring, ctrl+d slides the deploy panel in (fill its form in and it slides out, then closes), + and - move the rollout bar.
3. Press **Export Go** (⌘E), then **Download .zip**.
4. In a terminal, with Go 1.26 or newer: `unzip launch.zip && cd launch && go run .`

There is no server: projects stay in your browser and save to a `.easel.json` file. The [known limits](#known-limits) are listed at the end.

You build a screen as a tree of blocks (rows and columns that stack their children, text, static lists, tables and trees, dividers, spacers, Markdown rendered by Glamour), Bubbles widgets (text inputs, text areas, file pickers; lists, tables, paginators, viewports; spinners, progress bars, timers, stopwatches, help) and forms made with Huh (groups of inputs, texts, selects, multi-selects, confirms, notes and file pickers, with their checks), size each block to hug its content, a fixed number of cells, or fill the space left, and see it on a canvas drawn by the real charm libraries. Any block can move: give it a Harmonica spring on its offset, its width or its height, and bindings animate it. Give the app and each screen key bindings and event bindings (an item chosen in a list, a row in a table, a timer running out, a file selected, a form completed or aborted, a spring come to rest) that go to a screen, go back, quit, move the focus, show an overlay, tell a widget something, animate a block, or run your own code; order the focus, and press **Play** to run it on the canvas: type into the inputs, fill a form in, filter a list, press the keys, watch the timers and the springs. **Export Go** gives you a Bubble Tea project that `go run .` starts as is.

## How it works

- **The core is Go compiled to WebAssembly** (`core/`, `cmd/wasm/`). It lays the screen out with Lip Gloss, renders it to an ANSI string, decodes that with Ultraviolet (the cell library Bubble Tea draws with) and hands the browser the grid of styled cells plus the box of every block. The canvas only paints those cells and draws selection and drop targets on the boxes, so what you see is what a terminal prints.
- **Widgets are the real Bubbles models.** The core runs a design the way the exported program does (`core/state.go`): the same constructors, the same message routing, the same focus changes, on the same `textinput.Model`, `list.Model`, `timer.Model`… The canvas shows the state the program starts in; **Play** sends your keys, pastes, mouse wheel and the widgets' ticks to it.
- **Commands run the way Bubble Tea runs them, deterministically** (`core/executor.go`). What a model returns from `Init` and `Update` is run by a small executor: batches and sequences are flattened, commands that answer at once (a stopwatch starting, a timer's timeout, a list's filter, `tea.Quit`) deliver their messages after the one being handled, in order, and commands that wait for time with `tea.Tick` (a spinner's, a timer's or a stopwatch's next tick, a progress bar's next frame, a spring's) are **held**: the running app keeps each with the time it is due on its own clock, and runs it when the clock gets there (`core/clock.go`). How long one waits is known from the widget whose command it is (a spinner's frame rate, a timer's interval, a sixtieth of a second for a frame): `tea.Tick` does not say, and a `tea.Tick` that reaches the executor unwrapped is reported as unknown. Play moves that clock with real time; the tests move it on a fake clock; the canvas never moves it, and shows the design at rest. A cursor blink is left out: cursors do not blink on the canvas or in Play. Commands are told apart by their function's name; the generated tests use the same table and fail on a command it does not know. A reply that carries no address of its own (a list's filter matches) goes back to the widget whose command it answers, however late it arrives: the export wraps such a widget's commands with `replyTo("screen.field", cmd)`, the screen hands the reply to that widget alone, and the core does the same; the invariant holds replies back past later inputs at random to check it.
- **Springs are Harmonica's, in one small type** (`core/motion`). A block that moves holds a `motion`: a `harmonica.Spring` built once with the block's frequency and damping, its position and velocity, its target and its designed value. Each frame moves it with `Spring.Update`; it is drawn at its position rounded to the nearest cell, and comes to rest at its target exactly. The core moves and draws blocks with this file, and an export that has a spring gets it as `motion.go`, so both move a block the same way, frame by frame.
- **The code generator lives in the same core.** The renderer and the generator share the layout plan, the Lip Gloss style chains and the widget setup (each setting is one value that the runtime applies and the generator prints), and a test holds them together (see below).
- **Huh forms are real `huh.Form`s.** The core builds each form from its groups and fields with the same builder chain the export writes (each call is one value with its Go and its run-time twin), and runs it like any widget: it takes part in Play, the focus order, the key rules and the behavioural invariant.
- **Markdown is rendered by Glamour in a second WebAssembly binary** (`cmd/wasm-glamour`), which the editor loads only once a design has a Markdown block: Glamour and its syntax highlighter are twice the size of the core, so the first load of the editor does not grow with them. The core lays a block out from content it asks the host for (a frame lists what it misses), and the editor fills it from the second binary; the content is kept under a key made of what it is rendered from (the text, the style, the options, the width), so it is never stale. The native tools and the tests render with the same code (`core/markdown`).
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
| Form | `huh.Form` with its groups (`huh.NewGroup`) and fields (`huh.NewInput`, `NewText`, `NewSelect[string]`, `NewMultiSelect[string]`, `NewConfirm`, `NewNote`, `NewFilePicker`), a field of the screen model with its key map and its values |
| Markdown | `glamour.NewTermRenderer`, built for the block's width, its text rendered again only when that width changes |
| Motion | a `motion` field of the model (`motion.go`): a `harmonica.Spring` built once, position and velocity; a width or height as `Width(m.sidebarWidth.cells())`, an offset as `shiftBlock(...)`, an overlay's as `cutToScreen(...)` |
| Your components | a Go function each (`renderCard`), or a model type (`cardModel`) when it holds widgets or springs |

Fill blocks share the space their container leaves after the other blocks, so a screen adapts to the terminal: switch the preview between 80×24, 100×30, 120×40 or any size to see it.

The palette keeps Lip Gloss's blocks apart from the widgets: a *Static list* or *Static table* only draws (`lipgloss/list`, `lipgloss/table`); a *List* or *Table* under Widgets is one the user moves through.

### Interactions

Interactions live in the properties panel, with nothing selected:

- **Keys.** The app has keys that work on every screen (a new project quits on q and ctrl+c), and each screen has its own. A binding is one line (name, keys, action); a click opens it to change its name, keys (click *+ key* and press it), action and help text. The actions: show a screen, back, quit, focus next, focus previous, show or hide an overlay of the screen, *tell a widget* (start, stop, toggle or reset a stopwatch; start, stop, toggle or restart a timer; set a progress bar to a percent, or move it up or down by one: one select names the widget and what it does, and a field takes the percent), *animate* (move a block's spring: see Motion below), or *your code*, which gives you a method to fill in.
  - A key can only do one thing on a screen, and only keys every terminal can send are taken: ctrl+i is tab and ctrl+m is enter in most terminals, so easel refuses them and says why. New bindings start on a key no terminal or desktop takes and no Bubbles widget uses (f2…f9, f12, then ctrl with a letter).
  - ctrl+c always quits the exported program unless a binding takes it, so a program can always be left.
- **Focus.** Text inputs, text areas and viewports take the keyboard in the screen's focus order, which you reorder there; a widget's *Takes focus* switch takes it out. The first one shown has the keyboard at start; widgets in a hidden overlay never take it. Showing an overlay gives the keyboard to its first widget, and hiding it gives the keyboard back to the widget that had it before (or the next one on screen). The key that toggles an overlay closes it even while one of its widgets has the keyboard. Inputs can have a different border color while they have the keyboard.
  - **Who gets a key.** While a widget has the keyboard, it keeps the keys it handles itself: typed text in an input, and the keys of its own key map (Enter makes a new line in a text area, the arrows scroll a viewport). The bindings get the rest. The rule comes from the widget's real `KeyMap`, so the export and Play cannot disagree, and the panel says when a binding's key goes to a widget of the screen instead ("enter goes to Bio while it has the keyboard").
- **Events.** A screen's *+ Event* adds an event binding, on the same one-line list as the keys: an item chosen in a list (enter), a row chosen in a table (enter), a timer running out, a file selected in a picker, a block's spring come to rest. It has the actions of a key binding; *your code* gives you a handler method that receives the event's value (the item, the row, the path). An event may have several bindings (*+ Event* adds another when every event has one): they run in the order the panel lists them, each action in turn, and their commands go out together, after all of the actions ran. Bubble Tea delivers those commands' messages in any order, so an event leaves its screen (shows another, goes back or quits) by one binding at most, and starts, stops or toggles a given timer or stopwatch by one at most: the editor refuses a second and says why (a block's "came to rest" anywhere counts as one event with its "at home" and its "away", which fire on the same frame). Two different events that fire at the same instant (two timers timing out on one tick, two blocks coming to rest on one frame) run in a fixed order in Play and in either order in the program, so when both leave the screen, or both start or stop one widget, the program can end differently from Play (see Known limits). A block's "came to rest" bindings run grouped by event: the events in the order of each one's first binding in the panel, each event's bindings in the panel's order. The exported code checks the event once and runs the bindings' actions one after the other. Enter is the list's and the table's own key while they have the keyboard (and while a list is not filtering), so it does not reach the screen's bindings then; the panel says so.
  - **A list's own keys.** While it has the keyboard, a list keeps its key map (arrows, j/k, pages, / to filter, ? for its help) and, while its filter is being typed, the typed text. Its quit keys (q, esc, ctrl+c) are turned off in the generated code (`DisableQuitKeybindings`): the app's bindings decide when to quit.
- **Forms.** *Form* in the palette adds a form with a group and an input. A form's groups and fields are its parts: they are added from its own properties (*+ Group* on the form, *+ Field…* on a group), listed in the layer tree, moved there between groups, and selecting one shows its group on the canvas. Fields have their Huh properties (title, description, placeholder, initial value, prompt, character limit, echo mode, inline, suggestions; options with a label, a value and whether they start selected; limit, height, filter; yes and no labels; a note's button; a picker's directory, sample files and file types), and checks: *Required*, *Min length*, *Max length* (Huh's `ValidateNotEmpty`, `ValidateMinLength`, `ValidateMaxLength`), *At least* for a multi-select, *Must be yes* for a confirm, and *Own check*, which gives the field's validator a place for your code (a file picker has none: see the known limits below). A check no value can pass (at least 5 characters and at most 3, at least 5 options of 3) is warned of. Pasting a copied field while a group is selected puts it in the group; a drop where a block cannot go says why. The form has Huh's themes (Charm, Dracula, Catppuccin, Base 16, Base, in a fixed dark or light variant: canvas, Play and export agree whatever the terminal), its layouts (one group at a time, stack, columns, grid), help and errors on or off, and its width and height through the usual sizing (hug is Huh's own: 80 cells, each group its own height).
  - **The keyboard.** A form is one stop of the screen's focus order; inside it, Huh moves between the fields. While it has the keyboard it keeps what its focused field acts on: typed text in an input, a text or a select being filtered, the keys of the field's help (which Huh turns on and off as the field changes), its other keys in Huh's key map, and those of the text input or area inside it. The screen's bindings get the rest. Tab at the form's last field and shift+tab at its first are off in Huh, so they reach the bindings: with focus next and previous on tab and shift+tab, the keyboard leaves the form for the screen's other widgets and comes back.
  - **Events.** *Completed* (enter at the last field, its checks passing) and *aborted* (the form's *Abort key*) run any action; *your code* gives a handler that receives the form's values. They compare the form's state before and after each message, so each fires once. A form that is complete or aborted draws nothing, as Huh's does, and keeps no key: *tell a widget* → *Start again* puts a new form, as designed, in its place.
  - **The abort key.** Huh's own (ctrl+c) aborts a form and interrupts the program. In an export it is off unless the form's *Abort key* says otherwise (Esc, or ctrl+c, which the form then keeps while it has the keyboard instead of the app quitting); the app's bindings decide when to quit.
  - **Not designable:** dynamic forms (`TitleFunc`, `OptionsFunc` and the like, which recompute a field from other values), hidden groups, accessible mode, and a text field's external editor (see the known limits).
- **Markdown.** *Markdown* in the palette adds a block of Markdown text, rendered by Glamour in one of its built-in styles (never the auto style, which depends on the terminal), with emoji and kept line breaks as options, wrapped at the block's width (Glamour's 80 cells when it hugs). A long text goes in a viewport, which scrolls it in Play and in the program. The first block of a design loads the Markdown renderer: the canvas says so quietly, and says what failed if it cannot load.
- **Play** (▶ above the canvas, or ⌘.) runs the screen in the core: keys go to the focused widget, bindings and events fire, spinners and timers turn, springs move, screens switch and overlays open. Text composed with an input method (Chinese, Japanese, Korean) arrives as the characters typed, and the mouse wheel scrolls the list, table or viewport that has the keyboard. The Focus order stays in the panel and marks the widget that has the keyboard. Stop returns to the design, which Play never changes.
- **Telling a widget.** A binding whose action is *tell a widget* runs one of the widget kind's verbs: the export writes what a developer would (`return m, m.lap.Toggle()`); a timer has no `Reset`, so *restart* puts a new timer, as designed, in its place and starts it, with a comment saying so. The core runs the same verbs, through the same executor, and the editor checks the verb against the kind.
- **Play keeps real time, and costs nothing at rest.** The running app has a clock, and Play moves it with real time only while something waits for it (a frame says when the next held command is due): at 60 frames a second while a spring or a progress bar moves, at a spinner's or a timer's pace otherwise, not at all on an idle screen. Frames never queue up: a browser that was slow catches up by time in one step, running every command that came due on the way, in order, and drawing once. A tab the browser throttled or put to sleep would owe too much: past two seconds the clock skips ahead instead, as if Play had paused. While Play runs, the core's WebAssembly runtime reads its time from that clock (`web/src/lib/core.ts`), so that a `tea.Tick` a widget makes at a time of the app's clock waits from that time however late the browser got round to it: a 10 ms timer counts down as fast as the program's. A command the core does not know, or a chain of commands answering each other without end, stops Play with a message rather than showing a canvas that may no longer match the program.
- **Motion.** A block's properties end with a quiet *+ Motion*. Turned on, its *Motion* group says what its spring moves (its offset across or down, or its width or height, which then is fixed), its designed value (where it is drawn on the canvas and comes back to), where it *appears from* each time its screen or its overlay shows (optional), and its spring: *Gentle*, *Snappy* or *Bouncy*, or a frequency (how fast, 2 to 50) and a damping (1 settles without passing its target, below 1 it overshoots; 0.2 to 2) of your own. *▶ Replay* plays the spring on the canvas, from where it appears from (or where a binding sends it) to its designed value, without Play. There is no timeline and no keyframe: a design is drawn at rest, and bindings move it.
  - **Animate** is a binding action: *toggle to* a value (pressed again in flight, it turns round), *move to* a value, or *move back* to the designed value, in cells. A screen that is not shown does not move: a spring in flight when its screen is left stays where it was, and goes on when the screen shows again; a block that appears from somewhere starts there again. A spring in a hidden overlay stays where it was too.
  - **Came to rest** is an event of every block with motion, anywhere, at its designed value or away from it: an exit animation can close an overlay (the six-module sample's deploy panel) or change screens. It fires once each time the spring comes to rest there.
  - **How a moved block is drawn.** An offset moves the block inside the place it takes in its container: the layout around it does not change, what leaves the place is cut (borders and backgrounds with it, a wide character cut in half leaves a blank cell), and what it uncovers takes its container's background. An overlay's place is the screen: its offset adds to its anchor and offset, and the screen cuts it. A width or a height goes through the layout on every frame (its children resize, text wraps again, a form or a viewport inside lays out again); no wider (or taller) than its border and padding, the block draws nothing (in a column it still takes one empty line: Lip Gloss joins an empty block as one), and it is cut to its size while what it holds is larger. Offsets can be negative; a bouncy spring overshoots, below zero too.
- **The progress bar animates** as Bubbles means it to: it draws with `View()`, moving to its percent with its own spring, and the binding verbs *set to*, *increase by* and *decrease by* take a percent (`m.rollout.IncrPercent(0.1)`). The canvas shows it at its percent; a running program fills it from 0 as its screen first shows.
- **The mouse wheel.** While the screen shown has a list, a table or a viewport that takes the keyboard, the exported program turns the mouse on (`tea.MouseModeCellMotion`, set per screen in the app's `View`) and the wheel scrolls the widget that has the keyboard. On the other screens the terminal keeps the mouse, so text can be selected as usual; while a program has it, most terminals select text with shift held down.
- **File pickers and the file system.** A file picker's (or a form's file field's) *Directory* is where the exported program starts (relative to the directory it runs in). The directory and the sample files are drafts: typing is never refused; a line that is not a valid entry (or a directory that leaves the program's) is kept as typed, left out of the canvas and the export, and said under the field and on the block, until it is fixed. The browser has no file system: the picker's *Sample files* (one per line, indented under their directory, a size in bytes after a file's name) are what the canvas and Play show there, through the real `filepicker.Model`, which the core gives the sample files where its `readDir` would read the disk. The export holds no sample file. The tests create the same files on disk and run the generated program in that directory (see the invariant). Directories measure 4096 bytes on the canvas, as on most Linux file systems; the program shows what its file system says.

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

`widgets.go` holds the types the widgets share (`listItem`, the item of every list, with `Title`, `Description` and `FilterValue`; `markdownBlock` and `renderMarkdown`; `formKeeps`, what a form keeps of the keyboard), and `layout.go` the two joins that fill a container's background (`joinRow`, `joinColumn`), when the design needs them.

The export is minimal and lint-clean: `go.mod` and `go.sum` list only the modules the code imports (`go mod tidy` is a no-op), an internal helper (`focusNext`, `focusPrev`, `takesKey`, an overlay's toggle, `listItem`) is written only when something calls it, a component placed on no screen is not exported (place it, or keep it in the design for later), `showScreen` and `goBack` are part of the program's API for your handlers whenever there is a second screen (marked `//nolint:unused // for your handlers` when no binding calls them), a binding nothing can fire (an event of a widget outside the focus order) gets no code, and Lip Gloss's static list and table are imported as `lglist` and `lgtable` only in a file that also imports Bubbles' list or table. The invariant runs `go mod tidy -diff` on every export and golangci-lint with its default linters on the samples and on one seed in eight of the sweep; both must report nothing.

**Forms in the export.** Each form is a small type of its own beside its screen (or component), the way Huh's documentation embeds a form in a model: the `*huh.Form`, the key map it reads, and a pointer to a struct of its values, which the fields write. The constructor makes all three, so a component placed twice has two forms with two sets of values, and nothing is package-level state. You read a value by its name:

```go
// signUpValues holds what the fields of the form "Signup" hold: Huh writes
// each one as it changes. Read them from your code, as in
// m.signup.values.Email.
type signUpValues struct {
	Email    string   // the input "Email": the text typed
	Plan     string   // the select "Plan": the value of the option chosen
	Topics   []string // the multi-select "Topics": the values of the options chosen
	Terms    bool     // the confirm "Terms": the answer, true for yes
}

func newSignUpForm() signUpForm {
	values := &signUpValues{Plan: "pro", Topics: []string{"go"}}
	keys := huh.NewDefaultKeyMap()
	// esc aborts the form while it has the keyboard, in place of Huh's ctrl+c.
	keys.Quit = key.NewBinding(key.WithKeys("esc"))
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Email").
				Validate(validateSignUpEmail).
				Value(&values.Email),
			...
```

A field's checks are a validator function of its own, the place for your own checks too: each check returns its error, and a line of your own goes before the final `return nil`:

```go
// validateSignUpEmail checks the input "Email" of the form "Signup": the
// checks chosen in the design. Add your own after them, before the return.
func validateSignUpEmail(s string) error {
	if err := huh.ValidateNotEmpty()(s); err != nil {
		return err
	}
	if err := huh.ValidateMinLength(5)(s); err != nil {
		return err
	}
	return nil
}
```

A field's value is named after its layer name when it has one, else after its title; the properties panel shows the name (`In Go: values.Email`). A title that gives no Go name (empty, or not in Latin letters) falls back on the field's kind (`Input`, `Input2`): give the field a layer name to name it.

The screen compares the form's state before and after each message for its events, and hands your handler the values:

```go
// Completed in the form "Signup": the event binding "Create account".
if signupWas != huh.StateCompleted && m.signup.form.State == huh.StateCompleted {
	var next tea.Cmd
	m, next = m.createAccount(*m.signup.values)
	return m, tea.Batch(cmd, next)
}
```

Most messages a widget's command gives carry no address of its own: Huh's moves to the next field or group, a list's filter matches, a text input's clipboard paste. Every widget's commands are wrapped (`replyTo`; `replyFrom` for a form, `replyThrough` for a component), and every message they give but Bubble Tea's own comes back to that widget alone: a paste lands in the field that asked for it, not in every form and text input of every screen. Only kinds whose messages all carry the widget's ID (a spinner's ticks, a timer's) are not wrapped. A reply carries the form it is for, so a form *Start again* replaced drops the moves its predecessor asked for, and starts on its first field.

The form with the screen's keyboard is the only one that shows a focused field and its help line: a form loses the keyboard by `Blur` and gets it back by `Focus`, and a form that never takes the keyboard is blurred as its screen is made. Moving the keyboard changes what a form draws and nothing else: Huh checks a field it blurs, so a form with checks keeps them as they were while it blurs one (`formHold`, `heldCheck`), and a field shows only what the user's own moves and submits made its checks say; the design's help and errors stay as designed, and *Start again* on a form without the keyboard gives a new form blurred like a fresh one in its place. A form's abort key is off for a key its focused field takes itself, as the field's help says: with *Esc* as the abort key, esc ends a select's filter, clears it, or closes an open file picker, and aborts the form only once the field has no use for it. The screen's `resize` sizes the form through `setSize`, which passes it an empty message when its size changes, since Huh lays a group's fields out when it takes a message, not when its size changes.

**Motion in the export.** A block that moves is a `motion` field of its screen's model (or its component's: a component placed twice has two), made once in the constructor with the spring as designed; `motion.go` holds the type, with the code that draws a moved block. A binding gives a spring a target and starts the screen's frames:

```go
// sidebarWidth moves the width of the column "Sidebar" with a spring.
sidebarWidth motion

m.sidebarWidth = newMotion(24, 12, 1) // designed 24 cells, frequency 12, damping 1

case key.Matches(msg, homeKeys.Sidebar):
	m.sidebarWidth.toggle(0)
	next := m.animate()
	return m, next
```

One frame message drives every spring of a screen, and the loop of frames runs only while one moves:

```go
// animate starts the loop of frames that moves the springs of the screen,
// unless it runs: call it once you give a spring a target, as in
// m.titleX.to(10).
func (m *homeModel) animate() tea.Cmd {
	if m.framing {
		return nil
	}
	m.framing = true
	m.loop++
	return nextFrame(homeScreen, m.loop)
}

// frame moves each spring of the screen by a frame and asks for the next
// while one still moves; the event bindings of those that came to rest
// follow. A frame of a loop the screen left is dropped.
func (m homeModel) frame(msg frameMsg) (homeModel, tea.Cmd) {
	if msg.screen != homeScreen || msg.loop != m.loop || !m.framing {
		return m, nil
	}
	m.titleX.step()
	m.sidebarWidth.step()
	deployXRested := m.showDeploy && m.deployX.step()
	var cmds []tea.Cmd
	if m.moving() {
		cmds = append(cmds, nextFrame(homeScreen, m.loop))
	} else {
		m.framing = false
	}
	// The block "Deploy" came to rest away from its designed value: the event binding "Deploy gone".
	if deployXRested && !m.deployX.atHome() {
		cmds = append(cmds, m.toggleDeploy())
	}
	return m, tea.Batch(cmds...)
}
```

`nextFrame` is a `tea.Tick` of a sixtieth of a second (`main.go`). The app passes frames (the springs', and the progress bars' `progress.FrameMsg`) only to the screen shown, and tells a screen when it shows (`shown`, the program starting included): what appears from somewhere starts there, and what was moving when the screen was left goes on. The view reads the springs: `Width(m.sidebarWidth.cells())`, `shiftBlock(title, m.titleX.cells(), 0, ...)`. To move a block from your own code, give its spring a target and return `m.animate()`, as a binding does. To add a spring of your own on a screen that has springs: a `motion` field (`badgeX motion`), one line in the constructor (`m.badgeX = newMotion(0, 12, 1)`), and the field listed in the screen's `ownSprings` (`return []*motion{&m.badgeX}`), whose comment says the same; the frames then move it with the designed ones, `m.badgeX.to(30)` and `m.animate()` start it, and the view reads `m.badgeX.cells()` (`TestOwnSpringRecipe` applies exactly this to the six-module sample's export).

**Markdown in the export.** A block is a `markdownBlock` field (`widgets.go`) set up with its text and Glamour's options; `resize` gives it its size, and it renders when the width changes, never per frame. Inside a viewport, the viewport's content method renders it with `renderMarkdown`, when the viewport lays its content out again. A rendering error shows in place of the text. Code blocks are coloured in true colour (`glamour.WithChromaFormatter("terminal16m")`, which Bubble Tea brings down to what the terminal has): Glamour's default formatter picks between equally near 256 colours in a map's random order, so a block could come out in other colours from one run, or one renderer, to the next (alecthomas/chroma#1527, fixed in chroma v3 only).

**Backgrounds inside widgets.** A widget on a background (its own, or its containers') gets that background in every style of its own that has none, field by field, as a developer would write it (`d.Styles.NormalTitle = d.Styles.NormalTitle.Background(...)`), from the real style structs: the list, its items, status bar, pagination, help and filter input; the table; help; text input; text area; file picker; the paginator's dots (both, once either is colored). A component's blocks inherit nothing from where it is placed, as for text. Where Bubbles writes cells no style reaches is a [known limit](#known-limits).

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

`core/invariant_test.go` is the test that matters most. For every sample document in `core/testdata/samples` (`widgets.json` uses every Bubbles widget and event, `forms.json` a two-group form beside a Markdown viewer, two forms on a screen and a form in a component placed twice, `launch.json` all six modules on one design, `motion.json` springs at their edges: a component with a spring placed twice, a bouncy height below zero, a moving viewport, wide runes cut at an edge, a sheet sliding off the screen, springs a thousand cells away), the adversarial documents and two random documents of 60 and 40 screens that use every kind, property, binding action, event and focus order at random, it generates the Go project, checks `gofmt`, runs `go vet` with `-mod=readonly`, and runs a test inside the project (which builds it) that replays sessions: each screen through seven terminal sizes (from 1×1 to 203×61), then scripted and random sequences of window sizes, key presses (typed text, editing keys, every binding, a list's filter and enter), pastes, mouse wheel turns and time passing. The program starts with its `Init`; every message its commands give is run by the same executor as the core's (in the generated test: the same table of commands), and must be, in type and order, a message the core handled. Since Bubble Tea delivers the messages of the bindings of one event in any order, the sessions in which an event ran several bindings play again with those messages delivered last binding first, on both sides, and must end every event on the same frame as in order (`TestEventBindingsInAnyOrder` does so for every pair of actions whose commands answer at once). After every message, the program's `View()` must equal, byte for byte, what the core rendered for the same state; and the program must quit exactly when the core does (and panic where the core's widgets panic: a Bubbles bug stays visible instead of breaking the test). Time is a fake clock (`testing/synctest`) on both sides, moved only when the core's clock moves, so a stopwatch shows the same time on both sides and every frame, every frame of a spring included, is deterministic. In the program every command that waits for time runs in a goroutine of its own from the moment it is given, as Bubble Tea runs it; the core holds the same commands, in the same order, with the time each is due. At every step the test checks that exactly the program's commands the core says are due have come due (none a nanosecond before the core's time, all of them at it), so a wrong idea of how long a widget's tick waits fails at once; then it hands the program the message of the one the core ran. File pickers (and forms' file fields) read the design's sample files, created in a temporary directory the program runs in. Markdown is rendered with the real Glamour on both sides; `TestAskingTheHostDrawsLikeRenderingInPlace` checks that the core's path for the browser (the core asking for what it misses, the host rendering it from JSON, the core drawing again) draws the same frames for every sample screen and Play session, `TestMarkdownRendersAlike` that a block renders to one result however many renderers render it, and CI runs the real `glamour.wasm` under Node on a corpus of code in several languages in every style, against native Glamour (`web/scripts/glamour-native.mjs`). Some frames are not drawn at random, as Bubble Tea skips frames between messages, so that what a widget's `View` changes cannot show later. CI also sweeps 240 new seeds of the random generator on every run (sixteen jobs of 15 side by side; a last job checks that together they ran each seed once and reached the minimums below over all 240), with hostile pastes, extra keys and tiny terminals, every screen holding a form and a component with a form placed twice (`TestInvariantSeeds`; a failing subtest is named after its seed; `EASEL_KEEP=<dir>` keeps the generated projects). Every sweep screen also gets springs (a sidebar folded away and back, a title that slides in, a panel that appears from off the screen and closes once sent away and at rest, a bouncy component placed twice), with keys that move them and time passing in the sessions. The sweep fails when its sessions stop reaching what they test, per part of 15 seeds and over all 240, at about half of the lowest rate a part reached: replies held; forms completed, aborted, failing a check and moving between fields; springs started, given another target in flight, come to rest, and their "came to rest" events fired; and what its rare long waits (one step in sixty lets 1 to 3 s pass) are for: springs at the slowest frequency coming to rest, timers timing out, and came-to-rest events at home and away after a flight of more than a second (one CI run, 240 seeds: 750,087 held commands delivered, 49,726 springs started, 10,414 retargeted, 14,382 came to rest, 8,272 events, 138 slowest springs at rest, 20,144 timeouts, 2,399 and 164 events after a long flight). Each session of a document plays in a parallel subtest, on its own fake clock, in the core and in the generated test. Because both sides can agree on a wrong layout, `core/intent_test.go` (and `TestFormDrawsAsHuh`, a form against the same form written by hand with Huh) checks the design itself: a viewport tall enough for its blocks draws them as a plain column of the same width does, before and after resizes, widgets with a fixed size keep it, and a container with a background shows it in every cell its children leave. `core/motion_test.go` does the same for springs: a sidebar opening from 0 to 24 cells is drawn at widths in between, never narrower than the frame before, and 24 wide at rest with its text wrapped at that width; a spring's positions are Harmonica's own, bit for bit, for every frequency and damping at the edges of their ranges; a screen left in flight neither moves nor asks for frames, and goes on from where it was; a toggle pressed in flight turns round without a jump; a came-to-rest event fires once per rest where it says.

**Springs in the browser and in the program.** The canvas and Play move springs in WebAssembly; an exported program moves them natively, where Go may fuse a multiply and an add into one instruction (arm64 does) and computes `math.Exp` with other instructions: the same spring's positions differ in their last bits. A block is drawn at its position rounded to the nearest cell (halves away from zero), and a spring comes to rest, standing at its target exactly, within a quarter of a cell of it and slower than a quarter of its frequency in cells a second. What holds: at rest, both draw the target exactly; in flight, they draw the same cell unless a position comes within the difference between the two of a half cell, or of the rest's bounds. That difference is a measurement, not a bound: about 10⁻¹¹ of a cell (`web/scripts/springs-native.mjs` reports 1.05×10⁻¹¹ on darwin/arm64). With the values the editor steps through and the presets no position comes that near; a frequency typed with many decimals can (the review found 5.0043633443367534 with damping 1, from 0 to 1000 cells: one frame draws cell 203 natively and 204 in the browser), so a single frame in flight can differ by one cell, and the frame a spring comes to rest on by one frame; never a cell at rest. Nothing in an export depends on it: the program runs its springs natively only and compares them with nothing the browser computed. The invariant runs both sides natively and cannot see this, so CI checks it apart (`web/scripts/springs-native.mjs`): the real `easel.wasm`, under Node, plays a session of 110 springs over every frequency and damping a design can have (moving up to a thousand cells, bouncy ones overshooting below zero) and progress bars, and draws all 914 frames as the native core does; and `core/motion` moves a finer grid (2,308,800 positions) natively and as WebAssembly: 287,702 positions differ in their bits, no drawn cell and no rest does, and the closest a moving position came to a half cell is 2×10⁻⁶ of a cell, far above the difference on that grid.

Upstream bugs the sweep finds get a workaround in the export, mirrored by the runtime through the same `op` and explained in a comment: a text input refreshes its suggestions after an update (a paste left them stale), a file picker gets an empty window size after `SetHeight` (it widened the rows it shows only when it read a directory) and is cut to its height (a listing that fills it ended with one line more), a list is cut to its height (Bubbles v2.2.2 draws its title, help and "No items." whatever its height, which a spring sizing a list passes through), a form's Huh theme is made once (`formTheme`: Huh v2.0.3 makes `huh.ThemeCharm`'s styles again each time a field draws or takes a message, charmbracelet/huh#878), and a form drops a toggle key while a multi-select's cursor is on no option (Huh v2.0.3 moves it below zero while a filter matches nothing, and its toggle then panics: charmbracelet/huh#849, fix proposed in charmbracelet/huh#852).

## Run it locally

You need Go 1.27 and Node 24 or newer.

```sh
cd web
npm ci
npm run wasm     # build the Go core and the Markdown renderer to web/public/core/*.<hash>.wasm.gz
npm run dev      # http://localhost:5173
```

Tests and checks:

```sh
go test ./...                    # core, codegen, the invariant
EASEL_SHARD=2/4 go test ./core   # the second of four parts of the core's tests, as CI runs them
golangci-lint run ./...
cd web
npm run check && npm run lint && npm test
npm run build && npm run test:e2e   # browser tests, headless Chromium
npm run perf                        # the editor on designs of 5000 to 19500 blocks
npm run size                        # the size budgets of both wasm binaries
```

CI runs the core's tests with the race detector in four parts side by side: each test belongs to one part by a hash of its name, and the heavy tests (`splitTests` in `core/shard_test.go`) give each of their cases to one part and skip the others' as "runs in another shard"; a large document's sessions are split between a few cases. A last job (`cmd/shardcheck`) reads every part's `go test -json` output and fails unless every test `go test -list` lists ran in exactly one part and every case in exactly one, so a test the split does not see fails CI. Everything else in Go (vet, lint, the other packages with the race detector, the fuzzing) is one job; a change of documentation alone (Markdown at the top of the repository, `docs/`) runs none of them.

The command-line tool renders and exports without the browser:

```sh
go run ./cmd/easel render -size 100x30 core/testdata/samples/mail.json
go run ./cmd/easel export -o /tmp/mail core/testdata/samples/mail.json
```

## The document

A design is JSON with a `format` and `version` (now 5), its screens with their key and event bindings and focus order, the app's key bindings and your components; [`schema/document.schema.json`](schema/document.schema.json) describes it. An event binding has an `event` (`{"path": "<widget>", "name": "chosen"}`) where a key binding has `keys`. A block with motion has a `motion` (`{"prop": "width", "from": 0, "frequency": 12, "damping": 1}`; `value` is the designed offset of `x` and `y`); a binding that animates it has the action `animate`, its path as `target`, a `verb` (`to`, `back`, `toggle`) and a `value` in cells; a binding that tells a progress bar something has a `value` in percent; the came-to-rest event is `{"path": "<block>", "name": "rest", "at": "away"}` (`at` is `home`, `away` or left out). A table's `rows` follow its `columns`: each row holds a text for each column, by the column's `id`, so renaming or moving a column keeps the cells.

Older documents open as they are, migrated by the core; the editor keeps the stored text in this browser before it saves the migrated project, and says what changed.
- Version 1 (stage 1) gets the q / ctrl+c quit binding its exports had.
- Version 2 (stage 2a) changes nothing in the file, but its look changes on purpose: a container with a background now fills it across its gaps and around shorter children, where version 2 drew holes (cells in the terminal's own background). Containers without a background draw exactly as before.

- Version 3 (stage 2b) changes nothing: version 4 adds forms and Markdown blocks. A form is a node whose children are its groups, a group's children its fields (the schema says which kinds each takes).
- Version 4 (stage 3) changes nothing in the file: version 5 adds motion and the values of verbs. Its progress bars change on purpose: they draw where their spring is (`View`), so a running program fills them from 0 to their percent as their screen first shows; the canvas shows them at their percent, as before. A version 4 file that holds a field of version 5 is refused: it is not what version 4 wrote.

From version 4 on, a document with a field easel does not know is refused, with a message to update easel, instead of being read without it: an easel that adds a field to the format writes a newer version, so an older one that opens the file (a tab left open across a deploy) says it is newer rather than dropping what it cannot see, and saving over it.

Every block kind, with its properties, defaults, rendering, code generation and, for widgets, its state, commands, events, key map and the package-level declarations its code needs, is one entry of the registry in `core/` (`kinds.go`, `kinds_data.go`, `kinds_bubbles.go`, `kinds_bubbles2.go`, `kinds_huh.go`, `kinds_glamour.go`); the editor builds its palette and properties panel from it. A kind that *owns* its children (a form, a group) builds its widget from them: every walk of the layout (the fields of a model, the focus order, sizes, events, backgrounds) stops at it.

### When easel is updated

The site's files are named after their content. A page that stays open across a deploy asks for files the deploy removed (the Markdown renderer, loaded later, makes this likely): the editor then says that easel was updated and offers a reload, with the project saved in this browser. A stale `index.html` whose scripts are gone says the same instead of a blank page.

### Large designs

The editor stays quick on designs of thousands of blocks: the document is a plain object (an edit replaces it, instead of the framework tracking each of its values), the core keeps the document it last checked and renders it without decoding it again, the canvas draws once the browser has shown the edit, the layer tree draws only the rows in view, and boxes travel as arrays. Measured in headless Chromium on a MacBook (one screen of blocks, `npm run perf`):

| Blocks | A key typed in a field shows | The canvas follows | Duplicate a group |
| --- | --- | --- | --- |
| 5000 | 22 ms (was 267 ms) | 177 ms | 187 ms (was 9.4 s) |
| 10000 | 40 ms (was 504 ms) | 360 ms | 344 ms (was 75 s) |
| 19500 | 64 ms (did not load in 2 minutes) | 709 ms | 1.3 s |

The limit stays at 20000 blocks. CI runs the same check with limits several times these.

**Play's frames.** While a spring moves, a step of Play moves the app's clock, runs what came due (a frame of each spring), lays the screen out and draws it, and hands the editor the frame (`perf/play.spec.ts`, the same machine):

| Screen | Steps a second | A step (median, 95th percentile) |
| --- | --- | --- |
| The forms sample, its Markdown viewer's width moved by a spring (Glamour renders its text again at each width) | 64 | 9.4 ms, 15.3 ms |
| 5000 blocks, a sidebar's width moved by a spring | 5.5 | 194 ms, 218 ms |

A frame costs what drawing the screen costs: on 5000 blocks the layout and the grid of the whole screen, every step (the core alone takes 48 ms natively, 3 to 4 times that in WebAssembly, and encoding the frame 8 ms). The spring keeps its time there too: Play catches up by time, so the block arrives when it would in the program, in fewer, larger steps. At rest, Play makes no step at all.

## Known limits

Of motion and time:

- **Springs only.** Harmonica's projectiles (`harmonica.NewProjectile`, a point with velocity and gravity) are not designable: a block moves on a spring, on one of its offset, width or height.
- **Cursors do not blink** on the canvas or in Play (the exported program's do): a blink waits for time with a context, not `tea.Tick`, and the executor leaves it out.
- **The blocks of a viewport's content cannot move**: a viewport lays the blocks it starts with out once for its width. The viewport itself can.
- **A block whose height a spring brings to 0** draws nothing but still takes one empty line in a column: Lip Gloss joins an empty block as one line. A width brought to 0 takes no cell.
- **A progress bar's spring** is Bubbles' own (frequency 18, damping 1), not designable; a running program fills a bar from 0 to its percent as its screen first shows (Bubbles cannot show a percent without animating to it).
- **A list shorter than its title, help and "No items."** draws only its height: Bubbles v2.2.2 draws those whatever the list's height (charmbracelet/bubbles#1146), and the export and the canvas cut it to its height (`listView`). A list of an earlier design that relied on growing taller loses its last lines; a project from before version 5 says so as it opens.
- **Only springs and progress bars stop on a screen not shown.** Spinners, timers and stopwatches go on there, as in earlier versions: the app passes every message but frames to every screen.
- **Numbers.** A spring's positions differ in their last bits between the browser and a native program, by about 10⁻¹¹ of a cell (measured, not bounded). With a frequency or damping typed with many decimals, a single frame in flight can draw one cell differently in the editor and in the program, never at rest; nothing in the export depends on it (see [Springs in the browser and in the program](#the-invariant)).
- **Came to rest fires late on the slowest springs**: a spring comes to rest within a quarter of a cell of its target and slow enough not to draw another cell, so its event fires after its last visible change: 0.07 s for *Snappy*, 0.17 s for *Gentle*, up to about 2.2 s at frequency 2 and damping 0.2 over 1000 cells (1.3 s at damping 2).
- **"Move to" where a block already is** fires no came-to-rest event: nothing moved. A design that sends a block away and closes it once it rests does nothing on a second press while it is still there.
- **A block taller than its designed height** (Lip Gloss's fixed height is a least height) is drawn whole at rest and cut to its height, inside its border, while a spring moves its height; the block says so in the editor.
- **"Start again" from an event does nothing on a form that ended with no key or paste since it started**: a form with nothing to fill in completes as soon as it shows, and starting it again on its own completion (or another such form's) would start it again for ever. The program and Play both leave it ended, and the editor says so on the binding; a key binding still starts it again.
- **Two events at the same instant**, such as two timers timing out on one tick or two blocks coming to rest on one frame, run in a fixed order in Play and in either order in the exported program: when both leave the screen, or both start or stop one widget, the program can end differently from Play; easel does not refuse such designs.
- **Large screens** draw fewer frames a second in Play (5000 blocks: about five); the springs keep their time.
- **The first visit downloads about 10 MiB**: the core (3.4 MiB) and, for the six-module sample's Markdown, the Markdown renderer (6.7 MiB). The canvas draws once the core arrives, with the Markdown shown as its source until the renderer does: measured, 0.4 s and 0.8 s on a fast connection, 9 s and 23 s at 4 Mbit/s, 23 s and 60 s at 1.5 Mbit/s. The editor works meanwhile.

Where Bubbles writes cells no style reaches, on a widget on a background (`core/behind_test.go` checks every other cell, and fails when one of these stops or another kind starts):

- **list**: `list.Model.View` pads each line of its items to the widest with an unstyled `lipgloss.NewStyle().Height(...)`;
- **text area**: it pads its lines with plain spaces;
- **file picker**: it joins its columns (permissions, size, name) with a plain space;
- **progress**: each cell of the bar is a segment of its own with a foreground only.
- **table**: it draws its rows in its own viewport (an unexported field), which pads every row of a table wider than its columns with plain spaces;
- **help**: its full view joins the key and description columns with a plain space.
- **form**: Huh draws a form with its theme's styles, pads a group's fields in its viewport with plain spaces and joins its parts with plain line breaks;
- **markdown**: Glamour writes a document's margins, its padding and what a line leaves to the wrap width as plain spaces after its own resets.

Of forms and Markdown, in Huh, Bubbles and Glamour, which easel does not work around:

- A clipboard paste (ctrl+v) into a form's input or text goes in twice: Huh's group passes every message but a key or a terminal paste to its focused field twice (charmbracelet/huh#726). Working around it would mean reading the clipboard in easel's code in place of the text input's own paste key. A terminal paste (the terminal's own paste, which Bubble Tea gives as one message) goes in once.
- A file picker field offers no checks: Huh clears a picker's error on every message, so no check of it holds the form (charmbracelet/huh#859, fix proposed in charmbracelet/huh#863). They come back once a Huh release has the fix.
- A text field's external editor (ctrl+e, `$EDITOR`) is off in every export (`ExternalEditor(false)`, with a comment): its text comes back through Bubble Tea's `ExecProcess`, whose message no command's return value carries, so it reaches every text field of every form on every screen, and Huh's text field takes it whether it is focused or not (charmbracelet/huh#686, fix proposed in charmbracelet/huh#687). No generated code may hand the terminal to another program: the runtime reports such a command, and the generated tests fail on it.
- Huh's file picker field draws the Bubbles picker inside it, with the same line too many when its files fill its height (the standalone picker is cut to its height; Huh's field draws its picker itself, where easel cannot reach).
- Timing that Play cannot show: a burst of enters can move the focus past a field whose check failed (Huh moves between fields with commands; the form still refuses to complete), enter-enter in a file picker can open a directory that does not exist, and a bracketed paste holding escape sequences is decoded by Bubble Tea in a way the editor's paste is not. Play and the exported program agree for the same order of messages.

## Roadmap

1. **Foundation** (done): the Go core in WebAssembly, the canvas, Lip Gloss layout (containers, text, spacer, divider, list, tree, table, overlays), your own components, Go export.
2. **Bubbles and Bubble Tea**
   - **2a** (done): stateful widgets (text input, text area, spinner, progress, viewport, help), key bindings, focus, navigation between screens, Play mode, and the behavioural invariant.
   - **2b** (done): the rest of Bubbles (list, table, paginator, timer, stopwatch, file picker), event bindings, a deterministic command executor, backgrounds without holes in joins and gaps, and editor speed on large documents.
3. **Huh and Glamour** (done): forms with groups, every Huh field and their checks, completion and abort events; Markdown blocks rendered by a second, lazily loaded wasm binary.
4. **Harmonica** (this release): springs on a block's offset, width or height, the animate action and the came-to-rest event, the progress bar's own spring and its verbs, Play on the app's own clock, and the six-module sample. With it, all six charm modules are designable.

## License

MIT. The bundled JetBrains Mono font is under the SIL Open Font License 1.1.
