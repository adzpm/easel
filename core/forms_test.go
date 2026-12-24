package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"charm.land/bubbles/v2/filepicker"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/parfait/core/doc"
)

// keys makes key events; typedKeys makes one per character.
func typedKeys(s string) []Event {
	var out []Event
	for _, r := range s {
		k := string(r)
		if r == ' ' {
			k = "space"
		}
		out = append(out, Event{Type: "key", Key: k})
	}
	return out
}

// playCore runs a session on the core and returns the app, for the tests
// to check that a session reaches the state it is about.
func playCore(t *testing.T, d *doc.Document, start string, events []Event) *App {
	t.Helper()
	app, err := NewApp(Builtin, d, start)
	if err != nil {
		t.Fatal(err)
	}
	app.Start()
	for _, e := range events {
		msgs, err := app.Msgs(e)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range msgs {
			app.Run(m)
		}
	}
	if app.Crash != "" || len(app.Unknown) > 0 || app.Truncated {
		t.Fatalf("crash %q, unknown %v, truncated %t", app.Crash, app.Unknown, app.Truncated)
	}
	return app
}

// formOf returns the running form of a widget path on a screen.
func formOf(t *testing.T, app *App, screen, path string) *formState {
	t.Helper()
	n, w := app.byID[screen].model.widgetAt(path)
	if n == nil || n.Kind != "form" {
		t.Fatalf("no form at %s", path)
	}
	return valueOf[formState](w)
}

func viewOf(t *testing.T, app *App) string {
	t.Helper()
	r, err := app.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	return ansi.Strip(r.View)
}

// The sessions of the forms sample: filled in and completed (a check fails
// on the way), aborted, left with tab at the last field and shift+tab at the
// first, started again, a select filtered; two forms on a screen, and a form
// in a component placed twice.
var (
	formsComplete = seq(resize(100, 30), keys("enter"), typedKeys("a@b.co"), keys("enter"), typedKeys("gop"), keys("ctrl+e", "enter"),
		typedKeys("secret123"), keys("enter", "down", "enter"), keys("enter"), typedKeys("hi"), keys("tab", "enter", "down", "enter", "y"))
	formsAbort     = seq(resize(80, 24), typedKeys("ab"), keys("esc", "x", "tab"))
	formsTabOut    = seq(resize(80, 24), keys("shift+tab", "down", "shift+tab"), typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "enter", "enter", "tab"), keys("tab", "tab", "shift+tab", "n"))
	formsReset     = seq(resize(80, 24), typedKeys("abcdef"), keys("enter", "ctrl+r"), typedKeys("z"))
	formsFilter    = seq(resize(80, 24), typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "/"), typedKeys("te"), keys("enter", "enter"))
	formsTwoCopies = seq(resize(100, 30), keys("right", "enter"), typedKeys("ok"), keys("enter", "tab", "enter"), typedKeys("no"), keys("enter", "tab", "down", "enter", "ctrl+c"))
	// A name longer than the input's character limit (20): Huh narrows the
	// input to its limit as it draws it, so the input scrolls at the width
	// the screen shows whether or not a frame was drawn (see the form's
	// resize).
	formsLong = seq(resize(100, 30), typedKeys("a@b.co"), keys("enter"), typedKeys(strings.Repeat("abcdefg", 4)), keys("left", "left", "home", "end"), resize(60, 20), typedKeys("xy"))
	// The first copy completes; the second starts again (f4); tab at its
	// last field (an input) moves on to the poll, shift+tab at the poll's
	// first field comes back to it, and ctrl+c, which the card does not
	// keep, quits.
	formsFeedbackF4 = seq(resize(100, 30), keys("tab", "enter"), typedKeys("x"), keys("enter", "f4", "tab", "tab", "tab", "shift+tab", "ctrl+c"))
	// Esc is the sign-up form's abort key, and the keys of fields too: it
	// ends the plan's filter (te stays set), then clears it, and only then
	// aborts the form.
	formsEscFilter = seq(resize(80, 24), typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "/"), typedKeys("te"), keys("esc", "esc", "esc"))
	// Esc closes the open file picker, which moves on to the next field
	// (Huh's Close: past the note, to the terms), and then aborts the form.
	formsEscPicker = seq(formsComplete[:len(formsComplete)-3], keys("esc", "esc"))
	// The topics filtered for zz, which matches nothing, the cursor moved,
	// the filter ended with esc, and x: Huh's toggle would panic on the
	// cursor below zero (see formDrops); then down to Go, and a toggle that
	// works.
	formsDrops = seq(resize(80, 24), typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "enter", "/"), typedKeys("zz"), keys("down", "esc", "x", "down", "x"))
)

func formsSample(t *testing.T) *doc.Document {
	t.Helper()
	return loadSamples(t)["forms"]
}

// TestFormSessionsReachTheirState checks, on the core alone, that each
// session of TestBehaviourForms gets where it says: so that comparing the
// program with the core is not comparing two forms that never moved.
func TestFormSessionsReachTheirState(t *testing.T) {
	d := formsSample(t)

	app := playCore(t, d, "s_signup", formsComplete[:2])
	if v := viewOf(t, app); !strings.Contains(v, "input cannot be empty") {
		t.Errorf("enter on the empty email shows no error:\n%s", v)
	}
	app = playCore(t, d, "s_signup", formsComplete)
	if app.Screen() != "s_welcome" {
		t.Errorf("completing the form shows %s, not the welcome screen", app.Screen())
	}
	f := formOf(t, app, "s_signup", "n_form")
	if f.form.State != huh.StateCompleted {
		t.Errorf("the form is %v, not completed", f.form.State)
	}
	want := []any{"a@b.co", "gopher", "secret123", "team", []string{"go"}, "hi", "assets/me.png", true}
	for i, w := range want {
		var got any
		switch c := f.values[i].(type) {
		case *string:
			got = *c
		case *bool:
			got = *c
		case *[]string:
			got = *c
		}
		if s, ok := w.([]string); ok {
			if !slices.Equal(s, got.([]string)) {
				t.Errorf("value %d is %v, not %v", i, got, w)
			}
			continue
		}
		if got != w {
			t.Errorf("value %d is %v, not %v", i, got, w)
		}
	}

	app = playCore(t, d, "s_signup", formsAbort)
	if f := formOf(t, app, "s_signup", "n_form"); f.form.State != huh.StateAborted {
		t.Errorf("esc leaves the form %v, not aborted", f.form.State)
	}

	app = playCore(t, d, "s_signup", formsEscFilter[:len(formsEscFilter)-2])
	f = formOf(t, app, "s_signup", "n_form")
	if sel, ok := f.form.GetFocusedField().(*huh.Select[string]); !ok || sel.GetFiltering() || f.form.State != huh.StateNormal || !strings.Contains(viewOf(t, app), "te") {
		t.Errorf("esc while the plans are filtered for te: the form is %v, the field %T (filtering: %t)", f.form.State, f.form.GetFocusedField(), ok && sel.GetFiltering())
	}
	app = playCore(t, d, "s_signup", formsEscFilter[:len(formsEscFilter)-1])
	if f := formOf(t, app, "s_signup", "n_form"); f.form.State != huh.StateNormal {
		t.Errorf("esc on the plans' filter that is set leaves the form %v, not going on", f.form.State)
	}
	app = playCore(t, d, "s_signup", formsEscFilter)
	if f := formOf(t, app, "s_signup", "n_form"); f.form.State != huh.StateAborted {
		t.Errorf("esc once the filter is cleared leaves the form %v, not aborted", f.form.State)
	}
	app = playCore(t, d, "s_signup", formsEscPicker[:len(formsEscPicker)-2])
	if v := viewOf(t, app); !strings.Contains(v, "me.png") {
		t.Errorf("enter on the avatar does not open the picker:\n%s", v)
	}
	app = playCore(t, d, "s_signup", formsEscPicker[:len(formsEscPicker)-1])
	f = formOf(t, app, "s_signup", "n_form")
	if _, ok := f.form.GetFocusedField().(*huh.Confirm); !ok || f.form.State != huh.StateNormal {
		t.Errorf("esc in the open picker: the form is %v on a %T, not going on past the note to the terms", f.form.State, f.form.GetFocusedField())
	}
	app = playCore(t, d, "s_signup", formsEscPicker)
	if f := formOf(t, app, "s_signup", "n_form"); f.form.State != huh.StateAborted {
		t.Errorf("esc on the note leaves the form %v, not aborted", f.form.State)
	}
	app = playCore(t, d, "s_signup", formsDrops[:len(formsDrops)-2])
	f = formOf(t, app, "s_signup", "n_form")
	if got := *f.values[4].(*[]string); f.form.State != huh.StateNormal || !slices.Equal(got, []string{"go"}) {
		t.Errorf("x with the cursor on no option: the form is %v, the topics %v", f.form.State, got)
	}
	app = playCore(t, d, "s_signup", formsDrops)
	if got := *formOf(t, app, "s_signup", "n_form").values[4].(*[]string); len(got) != 0 {
		t.Errorf("down to Go and x after the dropped one leaves the topics %v, not none", got)
	}

	app = playCore(t, d, "s_signup", formsTabOut[:3])
	if app.Focus() != "n_why" {
		t.Errorf("shift+tab on the first field gives the keyboard to %q, not the viewport", app.Focus())
	}
	app = playCore(t, d, "s_signup", formsTabOut[:len(formsTabOut)-2])
	if app.Focus() != "n_why" {
		t.Errorf("tab at the form's last field gives the keyboard to %q, not the viewport", app.Focus())
	}
	app = playCore(t, d, "s_signup", formsTabOut)
	if f := formOf(t, app, "s_signup", "n_form"); app.Focus() != "n_form" || f.form.State != huh.StateNormal {
		t.Errorf("shift+tab back and n on the terms: the keyboard is on %q, the form %v", app.Focus(), f.form.State)
	}

	app = playCore(t, d, "s_signup", formsReset)
	f = formOf(t, app, "s_signup", "n_form")
	if got := *f.values[0].(*string); got != "z" {
		t.Errorf("after ctrl+r the email holds %q, not the z typed into a new form", got)
	}

	app = playCore(t, d, "s_signup", formsFilter[:len(formsFilter)-1])
	f = formOf(t, app, "s_signup", "n_form")
	if got := *f.values[3].(*string); got != "team" {
		t.Errorf("filtering the plans for te and choosing gives %q", got)
	}

	app = playCore(t, d, "s_two", formsTwoCopies[:len(formsTwoCopies)-1])
	two := app.byID["s_two"]
	c1 := valueOf[formState](two.model.parts["n_copy1"].widgets["n_card_form"])
	c2 := valueOf[formState](two.model.parts["n_copy2"].widgets["n_card_form"])
	if c1.form.State != huh.StateCompleted || c2.form.State != huh.StateCompleted {
		t.Errorf("the two copies are %v and %v, not both completed", c1.form.State, c2.form.State)
	}
	if *c1.values[0].(*string) != "bad" || *c1.values[1].(*string) != "ok" || *c2.values[0].(*string) != "good" || *c2.values[1].(*string) != "no" {
		// The same keys in both copies would hide values shared between them.
		t.Errorf("the copies hold %q %q and %q %q: each copy must have values of its own",
			*c1.values[0].(*string), *c1.values[1].(*string), *c2.values[0].(*string), *c2.values[1].(*string))
	}
	if two.hidden["n_thanks"] {
		t.Error("completing the second copy did not show the overlay")
	}
	app = playCore(t, d, "s_two", formsTwoCopies)
	if app.Quit {
		t.Error("ctrl+c quit the app while the poll, whose abort key it is, had the keyboard")
	}
	if f := formOf(t, app, "s_two", "n_poll"); f.form.State != huh.StateAborted {
		t.Errorf("ctrl+c leaves the poll %v", f.form.State)
	}
	app = playCore(t, d, "s_two", formsFeedbackF4[:len(formsFeedbackF4)-2])
	if app.Focus() != "n_poll" {
		t.Errorf("tab at the card's last field (an input) gives the keyboard to %q, not the poll", app.Focus())
	}
	app = playCore(t, d, "s_two", formsFeedbackF4)
	if !app.Quit {
		t.Error("ctrl+c did not quit once no form takes it")
	}
}

// TestBehaviourForms compares the forms sample's program with the core
// through the sessions above, with Huh's replies on time, held past later
// keys, and frames the terminal skipped.
func TestBehaviourForms(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := formsSample(t)
	var runs []run
	for name, r := range map[string]struct {
		start  string
		events []Event
	}{
		"complete": {"s_signup", formsComplete}, "abort": {"s_signup", formsAbort}, "tab out": {"s_signup", formsTabOut},
		"reset": {"s_signup", formsReset}, "filter": {"s_signup", formsFilter}, "two copies": {"s_two", formsTwoCopies},
		"copy reset": {"s_two", formsFeedbackF4}, "long": {"s_signup", formsLong},
		"esc filter": {"s_signup", formsEscFilter}, "esc picker": {"s_signup", formsEscPicker}, "drops": {"s_signup", formsDrops},
	} {
		runs = append(runs,
			run{name: name, start: r.start, events: r.events},
			run{name: name + " held", start: r.start, events: r.events, hold: holdAll(2)},
			run{name: name + " held some", start: r.start, events: r.events, hold: holdSome(uint64(len(name))), nodraw: drawSome(uint64(len(name)))},
			run{name: name + " frames skipped", start: r.start, events: r.events, nodraw: func() bool { return true }},
		)
	}
	checkRuns(t, d, runs)
}

// TestFormDrawsAsHuh checks the design intent of the forms sample's sign-up
// form without the generator: at 100x30 the layout gives it 60 cells (the
// screen less its padding, the gap and the viewport), and it draws what the
// same form written by hand with Huh draws at that width, on its first
// group and, once the group is done, on its second.
func TestFormDrawsAsHuh(t *testing.T) {
	d := formsSample(t)
	app := playCore(t, d, "s_signup", resize(100, 30))
	r, err := app.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range r.Boxes {
		if b.ID == "n_form" && b.W != 60 {
			t.Fatalf("the form is %d cells wide, not 60", b.W)
		}
	}
	var email, user, pass, plan, bio, avatar string
	topics := []string{"go"}
	plan = "pro"
	var terms bool
	km := huh.NewDefaultKeyMap()
	km.Quit = keyBinding("esc")
	want := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Email").Placeholder("you@example.com").Validate(huh.ValidateNotEmpty()).Value(&email),
			huh.NewInput().Title("Username").Prompt("@ ").CharLimit(20).Suggestions([]string{"gopher", "gophette"}).Value(&user),
			huh.NewInput().Title("Password").EchoMode(huh.EchoModePassword).Value(&pass),
			huh.NewSelect[string]().Title("Plan").Options(huh.NewOption("Free", "free"), huh.NewOption("Pro, $5 a month", "pro"), huh.NewOption("Team", "team")).Value(&plan),
		).Title("Account").Description("How you sign in."),
		huh.NewGroup(
			huh.NewMultiSelect[string]().Title("Topics").Description("Pick up to three.").Options(huh.NewOption("Go", "go"), huh.NewOption("Rust", "rust"), huh.NewOption("Zig", "zig"), huh.NewOption("TypeScript", "ts")).Limit(3).Value(&topics),
			huh.NewText().Title("Bio").Placeholder("A few words").Lines(3).CharLimit(280).ExternalEditor(false).Value(&bio),
			huh.NewFilePicker().Title("Avatar").AllowedTypes([]string{".png", ".jpg"}).Value(&avatar),
			huh.NewNote().Title("Almost done").Description("Read the terms before you agree."),
			huh.NewConfirm().Title("Do you accept the terms?").Affirmative("I agree").Negative("No").Value(&terms),
		).Title("About you"),
	).WithKeyMap(km).WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return huh.ThemeCharm(true) }))
	// As a program runs it: Init, and what its commands give.
	for i, msgs := 0, expand(want.Init(), nil, nil); i < len(msgs); i++ {
		_, c := want.Update(msgs[i])
		msgs = expand(c, msgs, nil)
	}
	want.WithWidth(60)
	want.Update(nil) // the resize of the screen lays the form out (see the form's sizing)
	got := formOf(t, app, "s_signup", "n_form").form
	if g, w := got.View(), want.View(); g != w {
		gl, wl := strings.Split(g, "\n"), strings.Split(w, "\n")
		for i := range min(len(gl), len(wl)) {
			if gl[i] != wl[i] {
				t.Logf("line %d:\n%q\n%q", i, gl[i], wl[i])
			}
		}
		t.Fatalf("the form draws\n%s\nnot as Huh draws it\n%s", ansi.Strip(g), ansi.Strip(w))
	}
	// The second group, once the first is done (both forms move by the
	// same keys).
	app = playCore(t, d, "s_signup", seq(resize(100, 30), typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "enter")))
	got = formOf(t, app, "s_signup", "n_form").form
	for _, k := range seq(typedKeys("a@b.co"), keys("enter", "enter"), typedKeys("secret123"), keys("enter", "enter")) {
		msg, err := ParseKey(k.Key)
		if err != nil {
			t.Fatal(err)
		}
		_, cmd := want.Update(msg)
		for i, msgs := 0, expand(cmd, nil, nil); i < len(msgs); i++ {
			_, c := want.Update(msgs[i])
			msgs = expand(c, msgs, nil)
		}
		want.WithWidth(60)
		want.Update(nil)
	}
	if !strings.Contains(ansi.Strip(got.View()), "About you") {
		t.Fatalf("the form did not reach its second group:\n%s", ansi.Strip(got.View()))
	}
	if g, w := got.View(), want.View(); g != w {
		t.Fatalf("the second group draws\n%s\nnot as Huh draws it\n%s", ansi.Strip(g), ansi.Strip(w))
	}
}

func keyBinding(k string) key.Binding { return key.NewBinding(key.WithKeys(k)) }

// TestFormKeepsTheKeysHuhActsOn is a differential test of formKeeps
// against Huh itself: for each field kind in its states (filtering, a
// filter set, inline, an open and a closed picker, ...), between two other
// fields, every key of a wide set is pressed on a fresh form, and Huh acts
// on it when the form's view, its values or its focused field change. The
// form must keep every key Huh acts on, so that no screen binding takes it;
// and where the field edits no text, keep none Huh does nothing with, so
// that the screen's bindings on them work (a closed file picker's moves, an
// inline select's half pages). It is the reviewer's test of PR #5, made to
// fail.
func TestFormKeepsTheKeysHuhActsOn(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.png", "b.txt", "sub/c.png"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var universe []string
	for c := 'a'; c <= 'z'; c++ {
		universe = append(universe, string(c), strings.ToUpper(string(c)), "ctrl+"+string(c), "alt+"+string(c))
	}
	universe = append(universe, "0", "1", "9", "/", "?", ".", "-", "_", "space", "enter", "tab", "shift+tab", "esc", "backspace", "delete",
		"up", "down", "left", "right", "home", "end", "pgup", "pgdown", "alt+enter", "ctrl+space", "shift+up", "shift+down", "shift+left", "shift+right",
		"ctrl+left", "ctrl+right", "alt+left", "alt+right", "alt+backspace", "alt+delete", "ctrl+home", "ctrl+end", "alt+<", "alt+>", "f1", "f2", "f10", "insert")
	settle := func(f *huh.Form, cmd tea.Cmd) {
		msgs := expand(cmd, nil, nil)
		for i := 0; i < len(msgs) && i < 200; i++ {
			_, c := f.Update(msgs[i])
			msgs = expand(c, msgs, nil)
		}
	}
	var s1, s2 string
	var ms []string
	var ok bool
	build := func(field func() huh.Field) func() (*huh.Form, *huh.KeyMap, func() string) {
		return func() (*huh.Form, *huh.KeyMap, func() string) {
			var a, b string
			km := huh.NewDefaultKeyMap()
			km.Quit.SetEnabled(false)
			f := huh.NewForm(huh.NewGroup(huh.NewInput().Title("first").Value(&a), field(), huh.NewInput().Title("last").Value(&b))).
				WithKeyMap(km).WithWidth(60).WithHeight(30)
			settle(f, f.Init())
			_, _ = f.Update(nil)
			return f, km, func() string { return fmt.Sprintf("%v|%v|%v|%v|%v|%v|%v", a, b, s1, s2, ms, ok, f.State) }
		}
	}
	opts := huh.NewOptions("apple", "banana", "cherry", "date", "elder", "fig", "grape", "kiwi", "lemon", "mango", "nut", "olive")
	sel := func() huh.Field { return huh.NewSelect[string]().Options(opts...).Height(5).Value(&s1) }
	multi := func() huh.Field { return huh.NewMultiSelect[string]().Options(opts...).Height(5).Value(&ms) }
	picker := func() huh.Field { return huh.NewFilePicker().CurrentDirectory(dir).Value(&s1) }
	states := []struct {
		name  string
		build func() (*huh.Form, *huh.KeyMap, func() string)
		setup []string
	}{
		{"input empty", build(func() huh.Field { return huh.NewInput().Value(&s1) }), []string{"tab"}},
		{"input text", build(func() huh.Field { return huh.NewInput().Value(&s1) }), []string{"tab", "a", "b", "c", "left"}},
		{"input suggestions", build(func() huh.Field { return huh.NewInput().Suggestions([]string{"gopher", "gophette"}).Value(&s1) }), []string{"tab", "g", "o"}},
		{"text", build(func() huh.Field { return huh.NewText().Value(&s2) }), []string{"tab", "a", "alt+enter", "b"}},
		{"select", build(sel), []string{"tab", "down"}},
		{"select filtering", build(sel), []string{"tab", "/", "a"}},
		{"select filter set", build(sel), []string{"tab", "/", "a", "esc"}},
		{"select inline", build(func() huh.Field { return huh.NewSelect[string]().Options(opts...).Inline(true).Value(&s1) }), []string{"tab", "right"}},
		{"select inline first", build(func() huh.Field { return huh.NewSelect[string]().Options(opts...).Inline(true).Value(&s1) }), []string{"tab"}},
		{"multi", build(multi), []string{"tab", "down"}},
		{"multi filtering", build(multi), []string{"tab", "/", "a"}},
		{"multi limit", build(func() huh.Field { return huh.NewMultiSelect[string]().Options(opts...).Limit(1).Height(5).Value(&ms) }), []string{"tab", "x", "down"}},
		{"confirm", build(func() huh.Field { return huh.NewConfirm().Value(&ok) }), []string{"tab"}},
		{"confirm inline", build(func() huh.Field { return huh.NewConfirm().Inline(true).Value(&ok) }), []string{"tab"}},
		{"picker closed", build(picker), []string{"tab"}},
		{"picker open", build(picker), []string{"tab", "enter", "down"}},
	}
	// States whose field edits no text: every key kept there must act (a
	// field with a text input keeps its editing keys whatever the text, and
	// a list keeps its moves at its ends: an inline select on its first
	// option does nothing with g and home, which take it back there from any
	// other, "select inline").
	strict := map[string]bool{"select": true, "select inline": true, "multi": true, "confirm": true, "confirm inline": true, "picker closed": true}
	var leaks, dead []string
	tried := 0
	for _, st := range states {
		for _, k := range universe {
			s1, s2, ms, ok = "", "", nil, false
			f, km, val := st.build()
			for _, s := range st.setup {
				m, _ := ParseKey(s)
				_, c := f.Update(m)
				settle(f, c)
			}
			m, err := ParseKey(k)
			if err != nil {
				continue
			}
			field := fmt.Sprintf("%p", f.GetFocusedField())
			view, before := f.View(), val()
			kept := formKeeps(f, km, m)
			_, c := f.Update(m)
			settle(f, c)
			acts := f.View() != view || val() != before || fmt.Sprintf("%p", f.GetFocusedField()) != field
			tried++
			switch {
			case acts && !kept:
				leaks = append(leaks, st.name+": "+k)
			case kept && !acts && strict[st.name]:
				dead = append(dead, st.name+": "+k)
			}
		}
	}
	if len(leaks) > 0 {
		t.Errorf("Huh acts on keys the form does not keep (a screen binding would take them):\n  %s", strings.Join(leaks, "\n  "))
	}
	if len(dead) > 0 {
		t.Errorf("the form keeps keys Huh does nothing with (a screen binding on them is dead):\n  %s", strings.Join(dead, "\n  "))
	}
	if tried < len(states)*100 {
		t.Errorf("only %d key presses tried", tried)
	}
}

// TestFormLetsTabGoAtItsEnds: at its last field a form lets tab go, and at
// its first shift+tab, so that the keyboard can leave the form.
func TestFormLetsTabGoAtItsEnds(t *testing.T) {
	var a, b string
	km := huh.NewDefaultKeyMap()
	form := huh.NewForm(huh.NewGroup(huh.NewInput().Value(&a), huh.NewInput().Value(&b))).WithKeyMap(km)
	form.Init()
	tab, _ := ParseKey("tab")
	back, _ := ParseKey("shift+tab")
	if formKeeps(form, km, back) || !formKeeps(form, km, tab) {
		t.Error("at the first field the form keeps shift+tab, or lets tab go")
	}
	_, cmd := form.Update(tab)
	for i, msgs := 0, expand(cmd, nil, nil); i < len(msgs); i++ {
		_, c := form.Update(msgs[i])
		msgs = expand(c, msgs, nil)
	}
	if formKeeps(form, km, tab) || !formKeeps(form, km, back) {
		t.Error("at the last field the form keeps tab, or lets shift+tab go")
	}
}

// TestPickerFieldReadsLikeHuh: Huh passes a message to the fields of the
// group shown only, so a directory read that arrives once the form shows
// another group is lost for a picker of the group before (the sweep met it:
// a held move to the next group came before the read). The core gives a
// picker its sample files the same way. Both forms here move to their
// second group, then get the read of a directory for the picker of the
// first: Huh's picker keeps its files, and so must the core's.
func TestPickerFieldReadsLikeHuh(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":3,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"f","kind":"form",
		"props":{"layout":"stack"},"children":[
		{"id":"g1","kind":"formgroup","children":[{"id":"p","kind":"formfilepicker","props":{"files":"a/\n  x.txt 1\n  y.txt 2\nb.txt 3"}}]},
		{"id":"g2","kind":"formgroup","children":[{"id":"i","kind":"forminput"}]}]}}]}`)
	dir := t.TempDir()
	if err := WriteSamples(Builtin, d, dir); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	names := func(fp *filepicker.Model) []string {
		v := reflect.ValueOf(fp).Elem().FieldByName("files")
		var out []string
		for i := range v.Len() {
			e := reflect.NewAt(v.Index(i).Type(), unsafe.Pointer(v.Index(i).UnsafeAddr())).Elem().Interface().(os.DirEntry)
			out = append(out, e.Name())
		}
		return out
	}

	// Huh's own form, reading the disk.
	var path, text string
	field := huh.NewFilePicker().Value(&path)
	plain := huh.NewForm(huh.NewGroup(field), huh.NewGroup(huh.NewInput().Value(&text))).WithLayout(huh.LayoutStack)
	plain.Init()
	pfp := huhPicker(field)
	before := names(pfp)
	pfp.CurrentDirectory = "a"
	read := pfp.Init()() // the read of a, for this picker
	plain.NextGroup()
	plain.Update(read)
	if got := names(pfp); !slices.Equal(got, before) {
		t.Fatalf("Huh's picker took a read once its group was not shown: %v, was %v (Huh changed: update the core)", got, before)
	}

	// The core's form, reading the same files.
	app, err := NewApp(Builtin, d, "s", WithFiles(dir))
	if err != nil {
		t.Fatal(err)
	}
	app.Start()
	f := formOf(t, app, "s", "f")
	var fp *filepicker.Model
	for _, x := range f.pickers {
		fp = x
	}
	before = names(fp)
	f.form.NextGroup()
	app.Run(app.files.answer(readRequest{model: fp, dir: "a"}))
	if got := names(fp); !slices.Equal(got, before) {
		t.Errorf("the core's picker took a read once its group was not shown: %v, was %v", got, before)
	}
	// Shown again, it reads its directory as Huh's does.
	if len(before) == 0 || before[0] != "a" {
		t.Errorf("the picker lists %v, not the sample files", before)
	}
}

// TestStartAgainDropsTheOldFormsReplies: enter queues Huh's move to the
// next field as a reply of the form; "Start again" (ctrl+r) is handled
// before it arrives, as Bubble Tea may do. The reply was for the form that
// was replaced, so the new form stays on its first field, as the verb says,
// and z goes into the email.
func TestStartAgainDropsTheOldFormsReplies(t *testing.T) {
	d := formsSample(t)
	app := playCore(t, d, "s_signup", seq(resize(80, 24), typedKeys("a@b.co")))
	send := func(k string) []tea.Msg {
		msgs, err := app.Msgs(Event{Type: "key", Key: k})
		if err != nil {
			t.Fatal(err)
		}
		var out []tea.Msg
		for _, m := range msgs {
			out = app.expand(app.Send(m), out)
		}
		return out
	}
	held := send("enter")
	replies := 0
	for _, m := range held {
		if _, ok := m.(replyMsg); ok {
			replies++
		}
	}
	if replies == 0 {
		t.Fatalf("enter gave no reply to hold: %#v", held)
	}
	app.Run(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	if f := formOf(t, app, "s_signup", "n_form"); *f.values[0].(*string) != "" {
		t.Fatalf("ctrl+r did not start the form again: the email holds %q", *f.values[0].(*string))
	}
	for _, m := range held {
		app.Run(m)
	}
	f := formOf(t, app, "s_signup", "n_form")
	if v := viewOf(t, app); !strings.Contains(v, "┃ Email") {
		t.Errorf("after the old form's reply the new form is not on its email:\n%s", v)
	}
	app.Run(tea.KeyPressMsg{Code: 'z', Text: "z"})
	if got := *f.values[0].(*string); got != "z" {
		t.Errorf("z after the old form's reply went elsewhere: the email holds %q", got)
	}
}

// TestEveryCheckHoldsTheForm: every check that a field kind of a form offers
// (each prop of its Checks group, read from the registry, so that a check
// added later is held to it too) keeps the form from completing when the
// field does not pass it, in the core and in the exported program: tab and
// enter try to move past it to an input after it, and complete the form
// there. Own
// checks are a place for the owner's code, which passes anything until it
// is written.
func TestEveryCheckHoldsTheForm(t *testing.T) {
	// failing sets up a field that fails a check: the check's value, and
	// the field's other props.
	failing := map[string]struct {
		on    any
		props map[string]any
	}{
		"required":    {true, nil},
		"minLength":   {5.0, map[string]any{"value": "abc"}},
		"maxLength":   {3.0, map[string]any{"value": "abcdef"}},
		"minSelected": {1.0, map[string]any{"options": []any{map[string]any{"label": "A", "value": "a"}, map[string]any{"label": "B", "value": "b"}}}},
		"mustAccept":  {true, nil},
	}
	var screens []string
	var runs []run
	checked := 0
	for _, k := range Builtin.Kinds() {
		if !slices.Contains(k.Parents, "formgroup") {
			continue
		}
		for _, p := range k.Props {
			if p.Group != "Checks" || p.Name == "ownCheck" {
				continue
			}
			f, ok := failing[p.Name]
			if !ok {
				t.Errorf("%s: no failing field for its check %q", k.Name, p.Name)
				continue
			}
			props := map[string]any{p.Name: f.on}
			for name, v := range f.props {
				props[name] = v
			}
			field, err := json.Marshal(map[string]any{"id": "f", "kind": k.Name, "props": props})
			if err != nil {
				t.Fatal(err)
			}
			id := "s_" + k.Name + "_" + p.Name
			screens = append(screens, fmt.Sprintf(`{"id": %q, "name": %q, "root": {"id": "r_%[1]s", "kind": "form", "props": {"width": {"mode": "fill"}}, "children": [
				{"id": "g_%[1]s", "kind": "formgroup", "children": [%[3]s, {"id": "after_%[1]s", "kind": "forminput", "props": {"title": "After"}}]}]}}`, id, k.Name+" "+p.Name, strings.Replace(string(field), `"id":"f"`, `"id":"f_`+id+`"`, 1)))
			runs = append(runs, run{name: k.Name + " " + p.Name, start: id, events: seq(resize(60, 16), keys("tab", "enter", "tab", "enter"))})
			checked++
		}
	}
	d := mustDoc(t, `{"format": "parfait", "version": 3, "name": "Checks", "screens": [`+strings.Join(screens, ",\n")+`]}`)
	for _, r := range runs {
		app := playCore(t, d, r.start, r.events)
		f := formOf(t, app, r.start, "r_"+r.start)
		if f.form.State != huh.StateNormal {
			t.Errorf("%s: the form is %v with the check failing, not held", r.name, f.form.State)
		}
	}
	if checked < 5 {
		t.Errorf("only %d checks found", checked)
	}
	checkRuns(t, d, runs)
}

// TestWarningsSayWhenNoValuePasses goes through combinations of the checks
// of text fields and multi-selects, and of a select's options, and compares
// the warnings with what Huh's own validators, tried on every value the
// field can hold, say: a check no value passes is warned of, and one some
// value passes is not. A duplicate value never hides another warning.
func TestWarningsSayWhenNoValuePasses(t *testing.T) {
	warns := func(kind string, props map[string]any, prop string) bool {
		k := Builtin.Kind(kind)
		n := &doc.Node{ID: "f", Kind: kind, Props: props}
		for _, w := range k.Warn(props2(n, k)) {
			if w.Prop == prop {
				return true
			}
		}
		return false
	}
	for _, kind := range []string{"forminput", "formtext"} {
		for _, least := range []int{0, 1, 3, 5} {
			for _, most := range []int{0, 2, 3, 5} {
				for _, limit := range []int{0, 2, 4, 6} {
					// Huh's validators, on every length the field can hold.
					top := 12
					if limit > 0 {
						top = limit
					}
					passes := false
					for n := 0; n <= top; n++ {
						s := strings.Repeat("a", n)
						if (least == 0 || huh.ValidateMinLength(least)(s) == nil) && (most == 0 || huh.ValidateMaxLength(most)(s) == nil) {
							passes = true
						}
					}
					props := map[string]any{"minLength": float64(least), "maxLength": float64(most), "charLimit": float64(limit)}
					if got := warns(kind, props, "minLength"); got == passes {
						t.Errorf("%s at least %d, at most %d, char limit %d: warned %t, but a text passes: %t", kind, least, most, limit, got, passes)
					}
				}
			}
		}
	}
	for options := 0; options <= 3; options++ {
		for least := 0; least <= 4; least++ {
			for _, limit := range []int{0, 1, 2, 5} {
				var opts []any
				for i := range options {
					opts = append(opts, map[string]any{"label": fmt.Sprint(i), "value": fmt.Sprint(i)})
				}
				most := options
				if limit > 0 {
					most = min(most, limit)
				}
				passes := least <= most
				props := map[string]any{"options": opts, "minSelected": float64(least), "limit": float64(limit)}
				if got := warns("formmultiselect", props, "minSelected"); got == passes {
					t.Errorf("multi-select of %d options, at least %d, limit %d: warned %t, but a choice passes: %t", options, least, limit, got, passes)
				}
			}
		}
	}
	// A duplicate value first, then two selected options: both warnings.
	opts := []any{
		map[string]any{"label": "A", "value": "x"}, map[string]any{"label": "B", "value": "x"},
		map[string]any{"label": "C", "value": "c", "selected": true}, map[string]any{"label": "D", "value": "d", "selected": true},
	}
	var msgs []string
	for _, w := range Builtin.Kind("formselect").Warn(props2(&doc.Node{ID: "s", Kind: "formselect", Props: map[string]any{"options": opts}}, Builtin.Kind("formselect"))) {
		msgs = append(msgs, w.Message)
	}
	if joined := strings.Join(msgs, " | "); !strings.Contains(joined, "Two options") || !strings.Contains(joined, "More than one option is selected") {
		t.Errorf("a duplicate value hides the other warning: %s", joined)
	}
}

func props2(n *doc.Node, k *Kind) Props { return props{node: n, kind: k} }

// TestValidationEdges: the sweep leaves out the checks a random value would
// fail (see withForms), so their edges are scripted here, on a design whose
// name can never pass (at least 5 characters, at most 3) and whose bio must
// be 1 to 10 characters: each check's message shows, the form stays where it
// is, and the program does the same.
func TestValidationEdges(t *testing.T) {
	d := loadDocs(t, "testdata/adversarial/forms_checks.json")["forms_checks"]
	sessions := map[string][]Event{
		"empty":     seq(resize(90, 30), keys("enter")),
		"too short": seq(resize(90, 30), typedKeys("abcd"), keys("enter")),
		"too long":  seq(resize(90, 30), typedKeys("abcdef"), keys("enter", "tab")),
	}
	want := map[string]string{"empty": "input cannot be empty", "too short": "at least 5", "too long": "at most 3"}
	var runs []run
	for name, evs := range sessions {
		app := playCore(t, d, "s_sign", evs)
		f := formOf(t, app, "s_sign", "f_signup")
		v := viewOf(t, app)
		if f.form.State != huh.StateNormal || !strings.Contains(strings.ToLower(v), want[name]) {
			t.Errorf("%s: the form is %v and shows no %q:\n%s", name, f.form.State, want[name], v)
		}
		runs = append(runs, run{name: name, start: "s_sign", events: evs}, run{name: name + " held", start: "s_sign", events: evs, hold: holdAll(1)})
	}
	checkRuns(t, d, runs)
}

// TestOneFormShowsTheKeyboard: on the feedback screen, two copies of a card
// with a form and a poll, only the form that has the screen's keyboard
// shows a focused field (Huh's bar), at start and as tab moves the keyboard
// on; a form that gets it back shows its field focused again. The program
// draws the same frames (TestBehaviourForms).
func TestOneFormShowsTheKeyboard(t *testing.T) {
	d := formsSample(t)
	forms := []string{"n_copy1", "n_copy2", "n_poll"}
	barsAt := func(events []Event) []string {
		app := playCore(t, d, "s_two", events)
		r, err := app.Render(nil)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(ansi.Strip(r.View), "\n")
		var out []string
		for _, b := range r.Boxes {
			if !slices.Contains(forms, b.ID) {
				continue
			}
			for y := b.Y; y < b.Y+b.H && y < len(lines); y++ {
				if strings.Contains(ansi.Cut(lines[y], b.X, b.X+b.W), "┃") {
					out = append(out, b.ID)
					break
				}
			}
		}
		return out
	}
	for _, c := range []struct {
		events []Event
		want   string
	}{
		{seq(resize(100, 30)), "n_copy1"},
		{seq(resize(100, 30), keys("tab", "tab")), "n_copy2"},
		{seq(resize(100, 30), keys("tab", "tab", "tab", "tab")), "n_poll"},
		{seq(resize(100, 30), keys("tab", "tab", "tab", "tab", "shift+tab")), "n_copy2"},
	} {
		if got := barsAt(c.events); !slices.Equal(got, []string{c.want}) {
			t.Errorf("after %d keys the forms showing a focused field are %v, not %s", len(c.events)-1, got, c.want)
		}
	}
}

// TestFieldGoNames: a field's value is named after its layer name when it
// has one, else after its title; a title that gives no Go name (empty, or
// not in Latin letters) falls back on the kind. The frame tells the editor
// each name (RenderResult.GoNames), and it is the name the export gives
// the field in the form's values.
func TestFieldGoNames(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":4,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"f","kind":"form","children":[{"id":"g","kind":"formgroup","children":[
		{"id":"a","kind":"forminput","name":"Login","props":{"title":"Имя пользователя"}},
		{"id":"b","kind":"forminput","props":{"title":"Имя пользователя"}},
		{"id":"c","kind":"forminput","props":{"title":""}},
		{"id":"e","kind":"forminput","props":{"title":"Email"}}]}]}}]}`)
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 80, Height: 24})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "Login", "b": "Input", "c": "Input2", "e": "Email"}
	if !maps.Equal(r.GoNames, want) {
		t.Errorf("the frame names the fields %v, not %v", r.GoNames, want)
	}
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	var code strings.Builder
	for _, f := range ex.Files {
		code.WriteString(f.Content)
	}
	for id, name := range r.GoNames {
		if !regexp.MustCompile(`(?m)^\t` + name + ` +string // `).MatchString(code.String()) {
			t.Errorf("the export's values have no field %s (node %s)", name, id)
		}
	}
}

// TestBlurChangesOnlyWhatIsDrawn: giving the keyboard to another widget and
// taking it back changes what a form draws (its focus bar, its help line)
// and nothing else: a field shows no check the user did not cause (Huh
// checks a field it blurs), a form whose design turns errors or help off
// never shows them, Start again gives the form a fresh one would have in
// its place, and a form that takes no focus never looks as if it had the
// keyboard. Each case on the core, and the program frame by frame.
func TestBlurChangesOnlyWhatIsDrawn(t *testing.T) {
	const phantom = "cannot be empty"
	line := func(v, text string) string {
		for _, l := range strings.Split(v, "\n") {
			if strings.Contains(l, text) {
				return l
			}
		}
		t.Fatalf("no line holds %q:\n%s", text, v)
		return ""
	}
	nested := loadDocs(t, "testdata/focus/nested.json")["nested"]
	twice := mustDoc(t, `{"format":"parfait","version":4,"name":"Twice","keys":[{"id":"kn","keys":["tab"],"action":"focusNext"},{"id":"kp","keys":["shift+tab"],"action":"focusPrev"}],
		"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
			{"id":"ti","kind":"textinput","props":{"placeholder":"first"}},
			{"id":"c1","kind":"instance","props":{"component":"c"}},{"id":"c2","kind":"instance","props":{"component":"c"}}]}}],
		"components":[{"id":"c","name":"Card","root":{"id":"f","kind":"form","props":{"width":{"mode":"fill"}},"children":[{"id":"g","kind":"formgroup","children":[
			{"id":"i","kind":"forminput","props":{"title":"Needed","required":true}}]}]}}]}`)
	helpOff := mustDoc(t, `{"format":"parfait","version":4,"name":"Help off","keys":[{"id":"kn","keys":["tab"],"action":"focusNext"}],
		"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
			{"id":"ti","kind":"textinput"},
			{"id":"f","kind":"form","props":{"showHelp":false,"width":{"mode":"fill"}},"children":[{"id":"g","kind":"formgroup","children":[
				{"id":"sel","kind":"formselect","props":{"title":"Pick","options":[{"label":"Apple","value":"a"},{"label":"Pear","value":"p"}]}}]}]}]}}]}`)
	cases := []struct {
		name   string
		d      *doc.Document
		start  string
		events []Event
		check  func(v string) string // what is wrong, or ""
	}{
		{"first focus", nested, "s1", seq(resize(80, 30), keys("tab", "tab")), func(v string) string {
			if strings.Contains(v, phantom) {
				return "the form shows a check its user did not cause"
			}
			if !strings.Contains(line(v, "Card in"), "┃") {
				return "the form that has the keyboard shows no focused field"
			}
			return ""
		}},
		{"start again while blurred", nested, "s1", seq(resize(80, 30), keys("tab", "tab", "f6", "shift+tab", "f6")), func(v string) string {
			if strings.Contains(v, phantom) {
				return "the new form shows a check"
			}
			if strings.Contains(line(v, "Card in"), "┃") || strings.Contains(v, "enter next") {
				return "the new form looks as if it had the keyboard, or shows its help"
			}
			return ""
		}},
		{"overlay on a form", nested, "s1", seq(resize(80, 30), keys("f5")), func(v string) string {
			if strings.Contains(v, phantom) {
				return "the form in the overlay shows a check"
			}
			return ""
		}},
		{"errors off", loadDocs(t, "testdata/focus/errors_off.json")["errors_off"], "s", seq(resize(60, 14), keys("tab", "enter", "shift+tab", "tab")), func(v string) string {
			if strings.Contains(v, phantom) {
				return "a form whose errors are off shows one"
			}
			return ""
		}},
		{"component twice", twice, "s", seq(resize(60, 20), keys("tab", "tab", "shift+tab")), func(v string) string {
			if strings.Contains(v, phantom) {
				return "a copy shows a check"
			}
			if strings.Count(v, "┃ Needed") != 1 {
				return "not one copy shows the keyboard"
			}
			return ""
		}},
		{"takes no focus", loadDocs(t, "testdata/focus/no_focus.json")["no_focus"], "s", seq(resize(60, 14)), func(v string) string {
			if strings.Contains(line(v, "Name"), "┃") {
				return "a form that never takes the keyboard looks as if it had it"
			}
			return ""
		}},
		{"help while blurred", loadSamples(t)["forms"], "s_two", seq(resize(100, 30)), func(v string) string {
			if strings.Contains(v, "filter") {
				return "the poll, without the keyboard, shows its help"
			}
			return ""
		}},
		{"help back on focus", loadSamples(t)["forms"], "s_two", seq(resize(100, 30), keys("tab", "tab", "tab", "tab")), func(v string) string {
			if !strings.Contains(v, "filter") {
				return "the poll, with the keyboard, shows no help"
			}
			return ""
		}},
		{"help off", helpOff, "s", seq(resize(60, 14), keys("tab")), func(v string) string {
			if strings.Contains(v, "select") || !strings.Contains(line(v, "Pick"), "┃") {
				return "a form whose help is off shows it, or the keyboard did not reach it"
			}
			return ""
		}},
	}
	runsOf := map[*doc.Document][]run{}
	for _, c := range cases {
		// No check shows at any step of the session; the last step is
		// checked in full.
		for n := 1; n <= len(c.events); n++ {
			v := viewOf(t, playCore(t, c.d, c.start, c.events[:n]))
			if strings.Contains(v, phantom) {
				t.Errorf("%s, after %d events: a form shows a check its user did not cause:\n%s", c.name, n, v)
				break
			}
			if n == len(c.events) {
				if why := c.check(v); why != "" {
					t.Errorf("%s: %s:\n%s", c.name, why, v)
				}
			}
		}
		runsOf[c.d] = append(runsOf[c.d], run{name: c.name, start: c.start, events: c.events}, run{name: c.name + " held", start: c.start, events: c.events, hold: holdAll(1)})
	}
	for d, runs := range runsOf {
		checkRuns(t, d, runs)
	}
}

// TestNoFieldHandsTheTerminalOver: ctrl+e in every field that takes text
// (Huh's text field opens $EDITOR on it, through Bubble Tea's ExecProcess,
// whose answer would reach every text field of every form) gives no command
// that hands the terminal to another program: the core reports one like an
// unknown command (playCore fails on it), and the generated tests fail on
// it (cmdExec).
func TestNoFieldHandsTheTerminalOver(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":4,"name":"Editors","keys":[{"id":"kn","keys":["tab"],"action":"focusNext"}],
		"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
			{"id":"ti","kind":"textinput","props":{"suggestions":[{"text":"gopher"}]}},
			{"id":"ta","kind":"textarea","props":{"height":{"mode":"fixed","value":3}}},
			{"id":"li","kind":"itemlist","props":{"height":{"mode":"fixed","value":8}}},
			{"id":"f","kind":"form","props":{"width":{"mode":"fill"}},"children":[{"id":"g","kind":"formgroup","children":[
				{"id":"in","kind":"forminput","props":{"title":"In","suggestions":[{"text":"gopher"}]}},
				{"id":"tx","kind":"formtext","props":{"title":"Text"}},
				{"id":"se","kind":"formselect","props":{"title":"Sel","options":[{"label":"A","value":"a"},{"label":"B","value":"b"}]}},
				{"id":"ms","kind":"formmultiselect","props":{"title":"Multi","options":[{"label":"A","value":"a"},{"label":"B","value":"b"}]}}]}]}]}}]}`)
	ctrlE := keys("ctrl+e")
	session := seq(resize(80, 40),
		typedKeys("go"), ctrlE, keys("tab"), // the text input, with a suggestion
		typedKeys("x"), ctrlE, keys("tab"), // the text area
		keys("/"), ctrlE, keys("esc", "tab"), // the list, filtering
		typedKeys("go"), ctrlE, keys("enter"), // the form's input
		typedKeys("y"), ctrlE, keys("tab"), // its text field
		keys("/"), ctrlE, keys("esc", "enter"), // its select, filtering
		keys("/"), ctrlE, keys("esc")) // its multi-select, filtering
	// Each ctrl+e reaches the field it is for.
	app := playCore(t, d, "s", session)
	if f := formOf(t, app, "s", "f"); *f.values[1].(*string) != "y" {
		t.Fatalf("the session did not reach the form's text field: it holds %q", *f.values[1].(*string))
	}
	checkRuns(t, d, []run{{name: "ctrl+e everywhere", start: "s", events: session}})
}

// TestWrapCommentKeepsQuotedNames: a comment never breaks a quoted name
// across lines (the sweep met `"Home Style dennis"` broken after "Style",
// which reads as two names and as a Go name that does not exist).
func TestWrapCommentKeepsQuotedNames(t *testing.T) {
	name := `"` + strings.Repeat("word ", 6) + `dennis"`
	for pad := range 70 {
		text := strings.Repeat("x", pad) + " checks the input " + name + ` of the form "Home Style": the checks chosen in the design.`
		for _, l := range strings.Split(wrapComment(text), "\n") {
			if strings.Count(l, `"`)%2 == 1 {
				t.Fatalf("a quoted name breaks across lines at %d:\n%s", pad, wrapComment(text))
			}
		}
	}
}
