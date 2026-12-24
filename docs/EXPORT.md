# The export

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

**Backgrounds inside widgets.** A widget on a background (its own, or its containers') gets that background in every style of its own that has none, field by field, as a developer would write it (`d.Styles.NormalTitle = d.Styles.NormalTitle.Background(...)`), from the real style structs: the list, its items, status bar, pagination, help and filter input; the table; help; text input; text area; file picker; the paginator's dots (both, once either is colored). A component's blocks inherit nothing from where it is placed, as for text. Where Bubbles writes cells no style reaches is a [known limit](KNOWN-LIMITS.md).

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

**Your own code** goes in the handler methods parfait writes for bindings whose action is *your code*, one per binding, named after it. Each comment says what the method can do from there:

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

Each screen file declares its styles as package variables and has one view method per container, written the way you would by hand. Block names become Go names (a block called "Body" gives `bodyView`); parfait keeps them from clashing with each other, with Go keywords, with the generated package-level names and with the fields and methods of the models:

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

Screens whose layout gives widgets their size (a text input that fills its row, a viewport) get a `resize` method with one sizing method per container: it computes sizes only (rendering a block only when a size depends on it), and the app calls it for the screen shown after each message. `View` just draws. A viewport's blocks are its content, laid out at its width by a generated `<name>Content(width)` method, and laid out again when the width changes, as long as the viewport still shows them: once your code calls `SetContent`, the viewport keeps your content. The code has no parfait dependency; it is gofmt-clean and passes `go vet`. A file's imports are read from its finished code, so none is missing or unused.
