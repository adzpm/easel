package core

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
)

// keys turns keystrokes into key events.
func keys(ks ...string) []Event {
	out := make([]Event, len(ks))
	for i, k := range ks {
		out[i] = Event{Type: "key", Key: k}
	}
	return out
}

// typed types text one character at a time.
func typed(s string) []Event {
	var out []Event
	for _, r := range s {
		k := string(r)
		if k == " " {
			k = "space"
		}
		out = append(out, Event{Type: "key", Key: k})
	}
	return out
}

func seq(parts ...[]Event) []Event {
	var out []Event
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func resize(w, h int) []Event { return []Event{{Type: "resize", Width: w, Height: h}} }

// typeAndMove types into the e-mail, the name and the bio of the sign-up
// sample, with a new line in the bio: the text area keeps Enter, which the
// screen binds to Submit, while it has the keyboard.
var typeAndMove = seq(
	resize(80, 30), typed("lovelace.dev"), keys("tab"), typed("Ada"), keys("tab"),
	typed("hello world"), keys("enter"), typed("second line q"), keys("shift+tab", "shift+tab", "backspace", "backspace", "left"),
	[]Event{{Type: "paste", Text: "Byron"}}, keys("tab", "tab", "tab"), typed("note"), keys("tab"),
)

// play runs events on the core's runtime.
//
// Time passes on a fake clock (testing/synctest): the app's held commands
// wait for their timers, which fire as the app's clock reaches them. The
// app is handed back for inspection; the commands it still holds belong to
// the clock that ended.
func play(t *testing.T, d *doc.Document, start string, events []Event) *App {
	t.Helper()
	var app *App
	synctest.Test(t, func(t *testing.T) {
		var err error
		app, err = NewApp(Builtin, d, start)
		if err != nil {
			t.Fatal(err)
		}
		app.Start()
		for _, ev := range events {
			if err := app.Apply(ev); err != nil {
				t.Fatal(err)
			}
		}
	})
	return app
}

// TestKeysGoToTheFocusedWidgetFirst checks what the sessions below mean:
// Enter makes a new line in the bio instead of submitting, and q types a q.
func TestKeysGoToTheFocusedWidgetFirst(t *testing.T) {
	d := loadSamples(t)["signup"]
	app := play(t, d, "s_form", typeAndMove[:1+len("lovelace.dev")+1+3+1+len("hello world")+1+len("second line q")])
	if app.Screen() != "s_form" || app.Focus() != "n_bio" {
		t.Fatalf("screen %s focus %s", app.Screen(), app.Focus())
	}
	bio := valueOf[textarea.Model](app.byID["s_form"].model.widgets["n_bio"]).Value()
	if !strings.Contains(bio, "hello world\nsecond line") {
		t.Fatalf("bio %q", bio)
	}
	// Away from the bio, enter submits.
	app = play(t, d, "s_form", seq(resize(80, 30), keys("enter")))
	if app.Screen() != "s_done" {
		t.Fatalf("enter in the e-mail field: screen %s", app.Screen())
	}
}

// TestBehaviourSignup drives the sign-up sample through typing, focus,
// bindings, overlays, screen changes, pastes and ticks.
func TestBehaviourSignup(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["signup"]
	runs := []run{
		{name: "type and move focus", start: "s_form", events: typeAndMove},
		{name: "suggestions and limits", start: "s_form", events: seq(
			resize(100, 40), keys("tab"), typed("A"), keys("down", "tab", "ctrl+a", "ctrl+k"), typed("x"),
			keys("end", "ctrl+w", "ctrl+e"),
		)},
		{name: "overlay and scrolling", start: "s_form", events: seq(
			resize(70, 26), keys("f1"), keys("shift+tab"), keys("down", "down", "pgdown", "up"),
			keys("f1", "f1", "f2", "ctrl+r", "ctrl+t", "ctrl+k"),
		)},
		{name: "navigate and back", start: "s_form", events: seq(
			resize(60, 20), keys("q"), keys("enter"), keys("r", "esc", "esc"), keys("enter"), resize(30, 12), keys("r"),
		)},
		{name: "ticks", start: "s_form", events: seq(
			resize(80, 24),
			[]Event{{Type: "tick"}, {Type: "tick"}, {Type: "tick"},
				{Type: "tick"}, {Type: "tick"}},
			keys("enter"), []Event{{Type: "tick"}},
		)},
		{name: "quit from the done screen", start: "s_done", events: seq(resize(40, 10), keys("z", "backspace", "x"))},
		{name: "keys between screens", start: "s_form", events: seq(resize(50, 30), keys("f3", "f3", "f4", "enter", "backspace", "f5", "f5", "enter", "esc", "esc", "q"))},
		{name: "tiny terminal", start: "s_form", events: seq(resize(1, 1), typed("ab"), keys("tab"), resize(5, 3), typed("z"))},
	}
	checkInvariant(t, d, runs...)
}

// TestBehaviourMembers drives the document whose names take the names of
// the generated fields, methods and types.
func TestBehaviourMembers(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadDocs(t, "testdata/adversarial/members.json")["members"]
	checkInvariant(t, d,
		run{name: "keys", start: "s_view", events: seq(resize(70, 30), typed("lbt yFG"), keys("ctrl+h", "ctrl+h"), typed("xy"),
			keys("ctrl+h", "f2", "t", "ctrl+u", "ctrl+k", "down", "f4", "v", "f3", "f3", "日"))},
		run{name: "app", start: "s_app", events: seq(resize(20, 5), []Event{{Type: "tick"}, {Type: "tick"}}, keys("v", "f4"))},
	)
}

// TestQuitFallback: a program can always be left with ctrl+c, unless a
// binding takes ctrl+c on the screen shown.
func TestQuitFallback(t *testing.T) {
	none := mustDoc(t, `{"format":"parfait","version":2,"name":"t","screens":[
		{"id":"a","name":"A","root":{"id":"r","kind":"container","children":[{"id":"i","kind":"textinput"}]}},
		{"id":"b","name":"B","root":{"id":"r2","kind":"text"},
		 "keys":[{"id":"k1","name":"Copy","keys":["ctrl+c"],"action":"none"},{"id":"k2","name":"A","keys":["a"],"action":"screen","target":"a"}]}]}`)
	if app := play(t, none, "a", seq(resize(20, 4), typed("q"), keys("ctrl+c"))); !app.Quit {
		t.Fatal("ctrl+c did not quit a program without bindings")
	}
	if app := play(t, none, "b", seq(resize(20, 4), keys("ctrl+c"))); app.Quit {
		t.Fatal("ctrl+c quit on a screen that binds it")
	}
	if app := play(t, none, "b", seq(resize(20, 4), keys("a", "ctrl+c"))); !app.Quit {
		t.Fatal("ctrl+c did not quit after leaving the screen that binds it")
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, none,
		run{name: "ctrl+c on a", start: "a", events: seq(resize(20, 4), typed("q"), keys("ctrl+c"))},
		run{name: "ctrl+c on b", start: "b", events: seq(resize(20, 4), keys("ctrl+c", "a", "ctrl+c"))},
	)
}

// TestFocusFollowsOverlays: focus never lands in a hidden overlay; showing
// one gives it the keyboard; hiding it passes the keyboard on.
func TestFocusFollowsOverlays(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":2,"name":"t","keys":[{"id":"kq","name":"Quit","keys":["q"],"action":"quit"},
		{"id":"kt","name":"Next","keys":["tab"],"action":"focusNext"}],"screens":[
		{"id":"s","name":"S","keys":[{"id":"ko","name":"Ask","keys":["ctrl+o"],"action":"overlay","target":"o"}],
		 "focus":["o/x","i"],
		 "root":{"id":"r","kind":"container","children":[{"id":"t","kind":"text","props":{"text":"q quit"}},{"id":"i","kind":"textinput","name":"Main"}]},
		 "overlays":[{"id":"o","kind":"container","props":{"hidden":true,"border":"rounded"},"children":[{"id":"x","kind":"textinput","name":"Hidden"}]}]}]}`)
	app := play(t, d, "s", resize(40, 10))
	if app.Focus() != "i" {
		t.Fatalf("focus at start: %q", app.Focus())
	}
	if app = play(t, d, "s", seq(resize(40, 10), keys("tab", "tab"))); app.Focus() != "i" {
		t.Fatalf("tab reached the hidden overlay: %q", app.Focus())
	}
	if app = play(t, d, "s", seq(resize(40, 10), keys("ctrl+o"))); app.Focus() != "x" {
		t.Fatalf("showing the overlay: focus %q", app.Focus())
	}
	if app = play(t, d, "s", seq(resize(40, 10), keys("ctrl+o", "ctrl+o"))); app.Focus() != "i" {
		t.Fatalf("hiding the overlay: focus %q", app.Focus())
	}
	// With the main input out of the order, nothing takes the keyboard at
	// start, so q quits.
	d.Screens[0].Root.Children[1].Props = map[string]any{"focusable": false}
	if app = play(t, d, "s", seq(resize(40, 10), keys("q"))); !app.Quit {
		t.Fatalf("q did not quit: focus %q", app.Focus())
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, run{name: "overlay focus", start: "s", events: seq(resize(40, 10), typed("ab"), keys("ctrl+o"), typed("cd"), keys("tab", "ctrl+o", "tab", "q"))})
}

func TestNormalizeDropsDeadFocusPaths(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":2,"name":"t","screens":[
		{"id":"s","name":"S","focus":["i","gone","c1/x","c1/zz","i","t"],
		 "root":{"id":"r","kind":"container","children":[{"id":"i","kind":"textinput"},{"id":"t","kind":"text"},{"id":"c1","kind":"instance","props":{"component":"c"}}]}}],
		"components":[{"id":"c","name":"C","root":{"id":"x","kind":"textinput"}}]}`)
	if !Normalize(Builtin, d) {
		t.Fatal("nothing changed")
	}
	if got := strings.Join(d.Screens[0].Focus, " "); got != "i c1/x" {
		t.Fatalf("focus %q", got)
	}
	if Normalize(Builtin, d) {
		t.Fatal("changed twice")
	}
}

// TestShowingTheCurrentScreenKeepsTheHistory: a binding that shows the
// screen already shown does nothing, so Back still leaves it.
func TestShowingTheCurrentScreenKeepsTheHistory(t *testing.T) {
	d := loadSamples(t)["signup"]
	app := play(t, d, "s_form", seq(resize(60, 20), keys("f5", "f5", "f5")))
	if len(app.history) != 0 || app.Screen() != "s_form" {
		t.Fatalf("history %v on %s", app.history, app.Screen())
	}
	// Form, Done, Form (twice: once in the history), back to Done.
	app = play(t, d, "s_form", seq(resize(60, 20), keys("enter", "f5", "f5", "esc")))
	if app.Screen() != "s_done" || len(app.history) != 1 {
		t.Fatalf("back after showing the form twice: %s %v", app.Screen(), app.history)
	}
}

// TestOverlayGivesTheKeyboardBack: an overlay that took the keyboard gives
// it back, when it hides, to the widget that had it; its toggle key closes
// it even when the widget inside also uses that key (ctrl+t transposes in
// a text area).
func TestOverlayGivesTheKeyboardBack(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":2,"name":"t","keys":[{"id":"kn","name":"Next","keys":["tab"],"action":"focusNext"}],"screens":[
		{"id":"s","name":"S","keys":[{"id":"ko","name":"Note","keys":["ctrl+t"],"action":"overlay","target":"o"}],
		 "root":{"id":"r","kind":"container","children":[{"id":"a","kind":"textinput","name":"A"},{"id":"b","kind":"textinput","name":"B"},{"id":"c","kind":"textinput","name":"C"}]},
		 "overlays":[{"id":"o","kind":"container","props":{"hidden":true,"border":"rounded"},"children":[{"id":"x","kind":"textarea","name":"X","props":{"width":{"mode":"fixed","value":20}}}]}]}]}`)
	open := seq(resize(60, 16), keys("tab"), typed("b"), keys("ctrl+t"))
	app := play(t, d, "s", open)
	if app.Focus() != "x" {
		t.Fatalf("showing the overlay: focus %q", app.Focus())
	}
	app = play(t, d, "s", seq(open, typed("note"), keys("ctrl+t")))
	if app.Focus() != "b" || !app.byID["s"].hidden["o"] {
		t.Fatalf("closing with ctrl+t inside the text area: focus %q, hidden %v", app.Focus(), app.byID["s"].hidden["o"])
	}
	// Once the keyboard left the overlay, hiding it leaves the keyboard
	// where it is.
	app = play(t, d, "s", seq(open, keys("tab", "ctrl+t")))
	if app.Focus() != "a" || !app.byID["s"].hidden["o"] {
		t.Fatalf("tab out of the overlay then ctrl+t: focus %q", app.Focus())
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, run{name: "overlay focus returns", start: "s", events: seq(open, typed("note"), keys("ctrl+t"), typed("z"), keys("ctrl+t", "tab", "ctrl+t", "ctrl+t"))})
}

// TestStaleSuggestionsAfterPaste: Bubbles v2.2.2 does not refresh a text
// input's matched suggestions after a paste. The export refreshes them
// after each update, and so does the core: Tab neither panics nor
// completes with a stale suggestion.
func TestStaleSuggestionsAfterPaste(t *testing.T) {
	input := func(sugg string) *doc.Document {
		return mustDoc(t, `{"format":"parfait","version":2,"name":"t","screens":[
			{"id":"s","name":"S","root":{"id":"i","kind":"textinput","props":{"suggestions":[{"text":"`+sugg+`"}]}}}]}`)
	}
	value := func(app *App) string {
		return valueOf[textinput.Model](app.byID["s"].model.widgets["i"]).Value()
	}
	panics := seq(resize(30, 3), typed("a"), []Event{{Type: "paste", Text: "aaaaaaaa"}}, keys("tab"))
	app := play(t, input("ab"), "s", panics)
	if app.Crash != "" || value(app) != "aaaaaaaaa" {
		t.Fatalf("paste then tab: crash %q, value %q", app.Crash, value(app))
	}
	stale := seq(resize(30, 3), typed("a"), []Event{{Type: "paste", Text: "zz"}}, keys("tab"))
	app = play(t, input("abcd"), "s", stale)
	if app.Crash != "" || value(app) != "azz" {
		t.Fatalf("paste then tab: crash %q, value %q (a stale suggestion completes to azzd)", app.Crash, value(app))
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, input("ab"), run{name: "paste then tab", start: "s", events: panics})
	checkInvariant(t, input("abcd"), run{name: "stale completion", start: "s", events: seq(stale, typed("b"), keys("tab"))})
}

// TestCrashesAreFaithful: a widget that panics stops the core at the same
// step as the program, which panics too. A test kind panics on its first
// tick, in the core and in its generated code alike.
func TestCrashesAreFaithful(t *testing.T) {
	reg := NewRegistry()
	registerLipgloss(reg)
	type T = spinner.Model
	bomb := &widgetOf[T]{
		setupOps: func(Props) []op[T] { return []op[T]{{code: "spinner.New()", apply: func(t *T) { *t = spinner.New() }}} },
		update:   func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		after: func(Props) []op[T] {
			return []op[T]{{
				code:  "if \x00.ID() >= 0 {\npanic(\"parfait test: this widget panics\")\n}",
				apply: func(*T) { panic("parfait test: this widget panics") },
			}}
		},
		view: func(*Leaf) (string, func(*T) string) { return "\x00.View()", func(t *T) string { return t.View() } },
		wait: func(t *T) time.Duration { return t.Spinner.FPS },
		// Its first tick, at once, makes it panic.
		init: func(Props) *cmdOp[T] {
			return &cmdOp[T]{code: "\x00.Tick", run: func(t *T) tea.Cmd { return t.Tick }}
		},
	}
	reg.Register(&Kind{Name: "bomb", Label: "Bomb", Category: "Test", Word: "bomb", Props: sizeProps(Hug, Hug),
		Widget: &Widget{Package: "charm.land/bubbles/v2/spinner", Type: "spinner.Model", impl: bomb}})
	registerInstance(reg)
	d := mustDoc(t, `{"format":"parfait","version":2,"name":"t","screens":[
		{"id":"s","name":"S","root":{"id":"r","kind":"container","children":[{"id":"b","kind":"text"}]}}]}`)
	d.Screens[0].Root.Children = append(d.Screens[0].Root.Children, &doc.Node{ID: "x", Kind: "bomb"})
	events := seq(resize(20, 3), keys("a"), []Event{{Type: "paste", Text: "p"}}, []Event{{Type: "tick"}}, resize(30, 4))
	app, err := NewApp(reg, d, "s")
	if err != nil {
		t.Fatal(err)
	}
	app.Start()
	for _, ev := range events {
		if err := app.Apply(ev); err != nil {
			t.Fatal(err)
		}
	}
	if app.Crash != "parfait test: this widget panics" {
		t.Fatalf("crash %q", app.Crash)
	}
	if testing.Short() {
		return
	}
	checkRunsWith(t, reg, d, []run{{name: "a widget panics", start: "s", events: events}})
}
