package core

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/adzpm/parfait/core/doc"
)

// The code of forms: a type per form node, its values, its constructor and
// its validators, all in the file of the screen or component that holds it,
// and one shared helper, formKeeps, in widgets.go.

// formName names a form in comments: `the form "Signup"`, or `the form`.
func formName(n *doc.Node) string {
	if n.Name != "" {
		return "the form " + strconv.Quote(n.Name)
	}
	return "the form"
}

// formDecls are the declarations of a form node (see decl.full): the names
// are made from the block's base name (%[1]s, %[2]s in upper camel case).
func formDecls(reg *Registry, p Props) []decl {
	plan := planForm(reg, p)
	n := p.node
	typeKey, valuesKey, ctorKey := formKey(n, "type"), formKey(n, "values"), formKey(n, "ctor")
	what := formName(n)
	out := []decl{
		{key: "formKeeps", name: "formKeeps", shared: true},
		{key: "formTheme", name: "formTheme", shared: true, code: func(name string) string {
			return fmt.Sprintf(`// %[1]s is a form's Huh theme, made once. Huh v2.0.3 asks the form's
// theme for its styles each time a field draws or takes a message, and a
// theme function such as huh.ThemeCharm makes all of them again each time:
// every message to a form would pay for it (charmbracelet/huh#878). Drop
// this once Huh keeps them.
func %[1]s(styles *huh.Styles) huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles { return styles })
}
`, name)
		}},
		{key: "formDrops", name: "formDrops", shared: true, code: func(name string) string {
			return fmt.Sprintf(`// %[1]s reports whether a form drops a message instead of passing it to
// Huh: a key that would toggle the option under a multi-select's cursor
// while the cursor is on no option. Huh v2.0.3 moves that cursor below zero
// when an arrow key moves it while a filter matches nothing, and keeps it
// there once the filter ends; its toggle then panics (charmbracelet/huh#849,
// fix proposed in charmbracelet/huh#852). Drop this once a Huh release has
// the fix.
func %[1]s(form *huh.Form, keys *huh.KeyMap, msg tea.Msg) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || form.State != huh.StateNormal {
		return false
	}
	field, ok := form.GetFocusedField().(*huh.MultiSelect[string])
	if !ok || field.GetFiltering() || !key.Matches(k, keys.MultiSelect.Toggle) {
		return false
	}
	return !%[1]sHovers(field)
}

// %[1]sHovers reports whether a multi-select's cursor is on an option: its
// Hovered panics too when it is not.
func %[1]sHovers(field *huh.MultiSelect[string]) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, ok = field.Hovered()
	return ok
}
`, name)
		}},
		{key: typeKey, name: "%[1]sForm", full: true, code: func(name string) string {
			drops := ""
			if plan.multi {
				drops = "\n\t// Huh v2.0.3's multi-select panics when it toggles with its cursor on no\n\t// option: see " + declTok("formDrops") + ".\n\tif " + declTok("formDrops") + "(f.form, f.keys, msg) {\n\t\treturn f, nil\n\t}"
			}
			holdField, blurField := "", "\t\tf.form.GetFocusedField().Blur()\n"
			if plan.checks {
				holdField = "\thold    *" + declTok("formHold") + " // keeps the checks as they are while it blurs a field\n"
				blurField = "\t\t// Huh checks a field it blurs; the keyboard going elsewhere is not the\n\t\t// user leaving the field, so the field keeps what its check said.\n\t\tfield := f.form.GetFocusedField()\n\t\tf.hold.on, f.hold.err = true, field.Error()\n\t\tfield.Blur()\n\t\tf.hold.on = false\n"
			}
			helpOn, helpOff := "", ""
			if plan.help {
				helpOn = "\n\tf.form.WithShowHelp(true)"
				helpOff = "\n\tf.form.WithShowHelp(false)"
			}
			return wrapComment(fmt.Sprintf("%s is %s, made with Huh: the form, the key map it reads, and the values its fields write. Its constructor sets up all three, so that each copy of the form has values of its own.", name, what)) + fmt.Sprintf(`
type %[1]s struct {
	form    *huh.Form
	keys    *huh.KeyMap
	values  *%[3]s
	blurred bool // the screen's keyboard is elsewhere
	touched bool // a key or a paste reached it since it started
%[5]s	// The size the layout gave it (see setSize).
	sized         bool
	width, height int
}

// Init starts the form: it shows its first group and focuses its first
// field, unless the screen's keyboard is elsewhere.
func (f %[1]s) Init() tea.Cmd {
	cmd := f.form.Init()
	f.keepBlurred()
	return cmd
}

// Focus gives the form the screen's keyboard: its focused field and its
// help show it again.
func (f *%[1]s) Focus() tea.Cmd {
	f.blurred = false%[7]s
	if f.form.State != huh.StateNormal {
		return nil
	}
	cmd := f.form.GetFocusedField().Focus()
	// Huh draws a group again only when the form takes a message.
	_, _ = f.form.Update(nil)
	return cmd
}

// Blur takes the screen's keyboard from the form, or tells a form that has
// never had it: its focused field and its help no longer show the keys go
// there. Nothing else changes: its values, and what its checks said.
func (f *%[1]s) Blur() {
	f.blurred = true%[8]s
	f.keepBlurred()
}

// keepBlurred blurs the focused field of a form without the keyboard: Huh
// focuses a field as the form starts and as it moves on (a move of its own
// arriving late).
func (f %[1]s) keepBlurred() {
	if f.blurred && f.form.State == huh.StateNormal {
%[6]s		// Huh draws a group again only when the form takes a message.
		_, _ = f.form.Update(nil)
	}
}

// setSize gives the form the size the layout gives it (-1: none on that
// axis). Huh lays a group's fields out when the form takes a message, not
// when its size changes: an empty message lays them out at the new size,
// before the next frame shows them. A size the form has changes nothing:
// the screen calls it after every message.
func (f *%[1]s) setSize(width, height int) {
	if f.sized && width == f.width && height == f.height {
		return
	}
	f.sized, f.width, f.height = true, width, height
	if width >= 0 {
		f.form.WithWidth(width)
	}
	if height >= 0 {
		f.form.WithHeight(height)
	}
	_, _ = f.form.Update(nil)
}


// Update passes a message to the form, the way Huh's documentation shows for
// a form inside a Bubble Tea model.
func (f %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		f.touched = true
	}%[4]s
	// A key the focused field takes itself, as its help says (esc ends a
	// select's filter and closes an open file picker), goes to the field:
	// the abort key is off while Huh reads it, or Huh would abort the form.
	quit := f.keys.Quit.Enabled()
	if k, ok := msg.(tea.KeyPressMsg); ok && quit && key.Matches(k, f.keys.Quit) && key.Matches(k, f.form.KeyBinds()...) {
		f.keys.Quit.SetEnabled(false)
	}
	field := f.form.GetFocusedField()
	form, cmd := f.form.Update(msg)
	f.keys.Quit.SetEnabled(quit)
	if form, ok := form.(*huh.Form); ok {
		f.form = form
	}
	// Huh focused another field (a move of its own arriving late).
	if f.form.GetFocusedField() != field {
		f.keepBlurred()
	}
	return f, cmd
}`, name, what, declTok(valuesKey), drops, holdField, blurField, helpOn, helpOff)
		}},
		{key: valuesKey, name: "%[1]sValues", full: true, code: func(name string) string {
			var b strings.Builder
			b.WriteString(wrapComment(fmt.Sprintf("%s holds what the fields of %s hold: Huh writes each one as it changes. Read them from your code, as in m.<form>.values.<Field>.", name, what)))
			fmt.Fprintf(&b, "\ntype %s struct {\n", name)
			for _, f := range plan.fields {
				if f.value == nil {
					continue
				}
				fmt.Fprintf(&b, "\t%s %s // %s: %s\n", f.value.name, f.value.typ, f.label, f.value.what)
			}
			b.WriteString("}")
			return strings.Replace(b.String(), "m.<form>.values.<Field>", "m."+fieldTok+".values."+firstValue(plan), 1)
		}},
		{key: ctorKey, name: "new%[2]sForm", full: true, code: func(name string) string {
			return formCtor(name, what, plan, typeKey, valuesKey)
		}},
	}
	for _, f := range plan.fields {
		if f.check == nil {
			continue
		}
		out = append(out, decl{key: formKey(f.node, "check"), name: "validate%[2]s" + f.value.name, full: true, code: func(name string) string {
			return formCheck(name, what, f)
		}})
	}
	if plan.checks {
		out = append(out, decl{key: "formHold", name: "formHold", shared: true, code: func(name string) string {
			return fmt.Sprintf(`// %[1]s keeps the checks of a form's fields as they are while the form
// blurs one: Huh checks a field it blurs, and the keyboard going to another
// widget is not the user leaving the field, so blurring must change what
// is drawn only (see the forms' Blur).
type %[1]s struct {
	on  bool
	err error // what the field's check said before
}
`, name)
		}}, decl{key: "formHold.held", name: "heldCheck", shared: true, code: func(name string) string {
			return fmt.Sprintf(`// %[1]s is a field's check under its form's hold: while the form blurs the
// field, it says what it said before.
func %[1]s[T any](h *%[2]s, check func(T) error) func(T) error {
	return func(v T) error {
		if h.on {
			return h.err
		}
		return check(v)
	}
}
`, name, declTok("formHold"))
		}})
	}
	return out
}

// firstValue names the first value of a form, for the comment that shows
// how to read one.
func firstValue(plan *formPlan) string {
	for _, f := range plan.fields {
		if f.value != nil {
			return f.value.name
		}
	}
	return "Field"
}

// formCtor writes a form's constructor.
func formCtor(name, what string, plan *formPlan, typeKey, valuesKey string) string {
	var lit []string
	for _, f := range plan.fields {
		if f.value != nil && f.value.init != "" {
			lit = append(lit, f.value.name+": "+f.value.init)
		}
	}
	var groups []string
	for _, g := range plan.groups {
		var fields []string
		for _, f := range g.fields {
			code := f.ctor
			if len(f.calls) > 0 {
				code += ".\n" + strings.Join(f.calls, ".\n")
			}
			fields = append(fields, code+",")
		}
		code := "huh.NewGroup(\n" + strings.Join(fields, "\n") + "\n)"
		if len(g.calls) > 0 {
			code += ".\n" + strings.Join(g.calls, ".\n")
		}
		groups = append(groups, code+",")
	}
	form := "huh.NewForm(\n" + strings.Join(groups, "\n") + "\n).\nWithKeyMap(keys)"
	if len(plan.calls) > 0 {
		form += ".\n" + strings.Join(plan.calls, ".\n")
	}
	var b strings.Builder
	b.WriteString(wrapComment(fmt.Sprintf("%s returns %s as designed: its fields, the key map it reads and its values, at their initial ones.", name, what)))
	fmt.Fprintf(&b, "\nfunc %s() %s {\n", name, declTok(typeKey))
	fmt.Fprintf(&b, "\tvalues := &%s{%s}\n", declTok(valuesKey), strings.Join(lit, ", "))
	b.WriteString("\tkeys := huh.NewDefaultKeyMap()\n")
	for _, l := range plan.keys {
		b.WriteString("\t" + l + "\n")
	}
	hold, holdField := "", ""
	if plan.checks {
		hold, holdField = "\thold := &"+declTok("formHold")+"{}\n", ", hold: hold"
	}
	fmt.Fprintf(&b, "%s\tform := %s\n", hold, form)
	fmt.Fprintf(&b, "\treturn %s{form: form, keys: keys, values: values%s}\n}", declTok(typeKey), holdField)
	return b.String()
}

// formCheck writes a field's validator.
func formCheck(name, what string, f *fieldPlan) string {
	c := f.check
	var b strings.Builder
	switch {
	case len(c.stmts) > 0 && c.own:
		b.WriteString(wrapComment(fmt.Sprintf("%s checks %s of %s: the checks chosen in the design, then your own.", name, f.label, what)) + "\n")
	case len(c.stmts) > 0:
		b.WriteString(wrapComment(fmt.Sprintf("%s checks %s of %s: the checks chosen in the design. Add your own after them, before the return.", name, f.label, what)) + "\n")
	default:
		b.WriteString(wrapComment(fmt.Sprintf("%s checks %s of %s. It accepts every value yet: this is the place for your own checks.", name, f.label, what)) + "\n")
	}
	fmt.Fprintf(&b, "func %s(%s %s) error {\n", name, c.param, c.typ)
	// Each check returns its error, and the function ends in return nil:
	// a check of your own goes in before it, without rewriting one.
	for _, s := range c.stmts {
		b.WriteString("\t" + strings.ReplaceAll(s, "\n", "\n\t") + "\n")
	}
	switch {
	case c.own:
		b.WriteString("\t// Your own checks go here: return an error to keep the form on this field.\n\treturn nil\n")
	default:
		b.WriteString("\treturn nil\n")
	}
	b.WriteString("}")
	return b.String()
}

// useFormKeeps declares, once, formKeeps: what a form that has the keyboard
// keeps (see formKeeps in kinds_huh.go, which the core runs). It has a case
// for every kind of field parfait makes, whichever the document uses, so that
// a field added by hand keeps its keys.
func (g *generator) useFormKeeps() {
	if _, done := g.declNames["formKeeps"]; done {
		return
	}
	name := g.globalName("formKeeps")
	g.declNames["formKeeps"] = name
	inner := func(pkg string, km any) string {
		key := "keyList." + pkg
		if _, ok := g.declNames[key]; ok {
			return declTok(key)
		}
		fn := g.globalName(pkg + "Bindings")
		g.declNames[key] = fn
		var items []string
		for _, f := range bindingFields(km, innerSkip(km)...) {
			items = append(items, "k."+f)
		}
		skipped := ""
		if s := innerSkip(km); len(s) > 0 {
			skipped = fmt.Sprintf(" but %s, which Huh sets to a key of its own key map", strings.Join(s, " and "))
		}
		g.shared = append(g.shared, sharedDecl{keys: []string{key}, code: wrapComment(fmt.Sprintf("%s lists the keys of the %s.KeyMap inside a field of a form%s.", fn, pkg, skipped)) + fmt.Sprintf("\nfunc %[1]s(k %[2]s.KeyMap) []key.Binding {\n\treturn []key.Binding{\n\t\t%[3]s,\n\t}\n}\n", fn, pkg, strings.Join(items, ",\n\t\t"))})
		return declTok(key)
	}
	// extras are a kind's other keys in the form's key map (see formExtras);
	// halves are a select's half pages, which an inline one does nothing
	// with.
	extras := func(kind string) (all, halves []string) {
		for _, e := range formExtras[kind] {
			if kind == "formselect" && strings.Contains(e, "HalfPage") {
				halves = append(halves, "keys."+e)
			} else {
				all = append(all, "keys."+e)
			}
		}
		return all, halves
	}
	// add appends bindings to other, or sets it.
	add := func(to string, items []string) string {
		if len(items) == 0 {
			return ""
		}
		if to == "" {
			return "\n\tother = []key.Binding{" + strings.Join(items, ", ") + "}"
		}
		return "\n\tother = append(" + to + ", " + strings.Join(items, ", ") + ")"
	}
	text := "\n\tif msg.Text != \"\" {\n\t\treturn true\n\t}"
	var cases []string
	for _, ff := range formFields {
		all, halves := extras(ff.kind)
		var c string
		switch ff.kind {
		case "forminput":
			list := inner("textinput", textinputKeyMap) + "(textinput.DefaultKeyMap())"
			c = "case *huh.Input:" + text + "\n\tother = " + list
			if len(all) > 0 {
				c = "case *huh.Input:" + text + add(list, all)
			}
		case "formtext":
			list := inner("textarea", textareaKeyMap) + "(textarea.DefaultKeyMap())"
			c = "case *huh.Text:" + text + "\n\tother = " + list
			if len(all) > 0 {
				c = "case *huh.Text:" + text + add(list, all)
			}
		case "formselect", "formmultiselect":
			typ := "*huh.Select[string]"
			if ff.kind == "formmultiselect" {
				typ = "*huh.MultiSelect[string]"
			}
			c = "case " + typ + ":\n\tif field.GetFiltering() {" + strings.ReplaceAll(text, "\n", "\n\t") + "\n\t\tother = " + inner("textinput", textinputKeyMap) + "(textinput.DefaultKeyMap())\n\t}"
			c += add("other", all)
			if len(halves) > 0 {
				c += "\n\t// Huh turns an inline select's left and right on: it moves one option\n\t// at a time, so its half pages do nothing.\n\tif !on(keys.Select.Left) {" + strings.ReplaceAll(add("other", halves), "\n", "\n\t") + "\n\t}"
			}
		case "formfilepicker":
			c = "case *huh.FilePicker:"
			if len(all) > 0 {
				c += "\n\t// Huh turns Close on while the picker is open: its other keys move\n\t// through the files it shows.\n\tif on(keys.FilePicker.Close) {" + strings.ReplaceAll(add("", all), "\n", "\n\t") + "\n\t}"
			}
		default:
			c = "case *huh." + ff.part + ":"
			if len(all) == 0 {
				c += "\n\t// Every key it acts on is in its help."
			}
			c += add("", all)
		}
		cases = append(cases, c)
	}
	cases = append(cases, "default:\n\t// A field type of your own: add a case that keeps the keys it acts on,\n\t// or they go to the screen's key bindings.")
	sw := "\n\t// on reports whether the focused field has a key of its help on: Huh\n\t// keeps a copy of the key map in each field and turns the keys on and\n\t// off there, so the field's help is where its state shows.\n\ton := func(b key.Binding) bool {\n\t\tfor _, l := range form.KeyBinds() {\n\t\t\tif slices.Equal(l.Keys(), b.Keys()) && l.Help() == b.Help() {\n\t\t\t\treturn l.Enabled()\n\t\t\t}\n\t\t}\n\t\treturn false\n\t}\n\tvar other []key.Binding\n\tswitch field := form.GetFocusedField().(type) {\n\t" + strings.ReplaceAll(strings.Join(cases, "\n"), "\n", "\n\t") + "\n\t}\n\tfor _, b := range other {\n\t\tif slices.Contains(b.Keys(), msg.String()) {\n\t\t\treturn true\n\t\t}\n\t}"
	g.shared = append(g.shared, sharedDecl{keys: []string{"formKeeps"}, code: fmt.Sprintf(`// %[1]s reports whether a form that has the keyboard keeps a key, so that
// the screen's key bindings get only the keys the form does something with:
//   - typed text, while its focused field takes text (an input, a text, a
//     select while its options are filtered);
//   - the keys of the focused field's help, which Huh turns on and off as the
//     field changes: tab at the form's last field and shift+tab at its first
//     are off, so they reach the screen's bindings and can move the keyboard
//     on to the screen's other widgets;
//   - the field's other keys in the form's key map, and the keys of the text
//     input or text area inside it, while the field acts on them;
//   - the form's abort key.
//
// A form that is complete or aborted keeps no key. There is a case for each
// of Huh's field types; a field type of your own needs one too.
func %[1]s(form *huh.Form, keys *huh.KeyMap, msg tea.KeyPressMsg) bool {
	if form.State != huh.StateNormal {
		return false
	}
	if key.Matches(msg, keys.Quit) || key.Matches(msg, form.KeyBinds()...) {
		return true
	}%[2]s
	return false
}
`, name, sw)})
}

// wrapComment writes a paragraph as Go comment lines of at most 78 cells
// (a word, or a quoted name, longer than that keeps its own line).
func wrapComment(text string) string {
	// A quoted name (`the input "Home Style dennis"`) stays on one line: a
	// reader, and the check of the names comments refer to, read it whole.
	var words []string
	open := false
	for _, w := range strings.Fields(text) {
		if open {
			words[len(words)-1] += " " + w
		} else {
			words = append(words, w)
		}
		if strings.Count(w, `"`)%2 == 1 {
			open = !open
		}
	}
	var lines []string
	line := "//"
	for _, w := range words {
		if line != "//" && len(line)+1+len(w) > 78 {
			lines = append(lines, line)
			line = "//"
		}
		line += " " + w
	}
	return strings.Join(append(lines, line), "\n")
}
