package core

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"charm.land/bubbles/v2/filepicker"

	"charm.land/bubbles/v2/key"
	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/easel/core/doc"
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

// TestFormKeepsEveryKeyItActsOn: a form keeps, while a field of each kind
// has the keyboard in the middle of a group (tab and shift+tab on), every
// key of that field's part of Huh's key map and of the Bubbles key map
// inside it, read from Huh's own types: a key Huh adds is kept without a
// change here. At the form's last field tab is let go, and at its first
// shift+tab, so that the keyboard can leave the form.
func TestFormKeepsEveryKeyItActsOn(t *testing.T) {
	inner := map[string]any{"forminput": textinputKeyMap, "formtext": textareaKeyMap}
	for _, ff := range formFields {
		var a, b string
		first := huh.NewInput().Value(&a)
		last := huh.NewInput().Value(&b)
		field := ff.fresh()
		km := huh.NewDefaultKeyMap()
		form := huh.NewForm(huh.NewGroup(first, field, last)).WithKeyMap(km)
		form.Init()
		form.NextField()
		if form.GetFocusedField() != field {
			if ff.kind == "formnote" {
				continue // a note without its next button is skipped
			}
			t.Fatalf("%s: the field did not take the focus", ff.kind)
		}
		// The keys of its help, as Huh has them on or off now; the other
		// keys of its part of the key map, on or off; those of the
		// Bubbles widget inside it.
		want := map[string]bool{}
		for _, bd := range field.KeyBinds() {
			for _, k := range bd.Keys() {
				want[k] = want[k] || bd.Enabled()
			}
		}
		for _, bd := range keyFields(km, formExtras[ff.kind]) {
			for _, k := range bd.Keys() {
				want[k] = true
			}
		}
		if m, ok := inner[ff.kind]; ok {
			for _, bd := range innerBindings(m) {
				for _, k := range bd.Keys() {
					want[k] = true
				}
			}
		}
		checked := 0
		for k, keep := range want {
			msg, err := ParseKey(k)
			if err != nil {
				continue // a key no terminal sends apart (ctrl+backspace)
			}
			if got := formKeeps(form, km, msg); got != keep && keep {
				t.Errorf("%s: the form does not keep %s, a key its focused field acts on", ff.kind, k)
			}
			checked++
		}
		// Every key of its part of Huh's key map is either in its help or
		// kept whatever its state.
		part := reflect.ValueOf(km).Elem().FieldByName(ff.part).Interface()
		for _, name := range bindingFields(part) {
			listed := slices.Contains(formExtras[ff.kind], ff.part+"."+name)
			for _, bd := range field.KeyBinds() {
				listed = listed || (slices.Equal(bd.Keys(), reflect.ValueOf(part).FieldByName(name).Interface().(key.Binding).Keys()))
			}
			if !listed {
				t.Errorf("%s: %s is neither in its help nor kept", ff.kind, name)
			}
		}
		if checked < 3 {
			t.Errorf("%s: only %d keys checked", ff.kind, checked)
		}
	}
	// The ends of a form let tab and shift+tab go.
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
	d := mustDoc(t, `{"format":"easel","version":3,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"f","kind":"form",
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
