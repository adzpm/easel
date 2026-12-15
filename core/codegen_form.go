package core

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/adzpm/easel/core/doc"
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
		{key: "formDrops", name: "formDrops", shared: true, code: func(name string) string {
			return fmt.Sprintf(`// %[1]s reports whether a form drops a message instead of passing it to
// Huh: a key that would toggle the option under a multi-select's cursor
// while the cursor is on no option. Huh v2.0.3 moves that cursor below zero
// when an arrow key moves it while a filter matches nothing, and keeps it
// there once the filter ends; its toggle then panics. Drop this once Huh is
// fixed.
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
				drops = "\n\t// Huh v2.0.3's multi-select panics when it toggles with its cursor on no\n\t// option: see " + declTok("formDrops") + ". Drop this once Huh is fixed.\n\tif " + declTok("formDrops") + "(f.form, f.keys, msg) {\n\t\treturn f, nil\n\t}"
			}
			return wrapComment(fmt.Sprintf("%s is %s, made with Huh: the form, the key map it reads, and the values its fields write. Its constructor sets up all three, so that each copy of the form has values of its own.", name, what)) + fmt.Sprintf(`
type %[1]s struct {
	form   *huh.Form
	keys   *huh.KeyMap
	values *%[3]s
}

// Init starts the form: it shows its first group and focuses its first
// field.
func (f %[1]s) Init() tea.Cmd {
	return f.form.Init()
}

// Update passes a message to the form, the way Huh's documentation shows for
// a form inside a Bubble Tea model.
func (f %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {%[4]s
	form, cmd := f.form.Update(msg)
	if form, ok := form.(*huh.Form); ok {
		f.form = form
	}
	return f, cmd
}`, name, what, declTok(valuesKey), drops)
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
	fmt.Fprintf(&b, "\tform := %s\n", form)
	fmt.Fprintf(&b, "\treturn %s{form: form, keys: keys, values: values}\n}", declTok(typeKey))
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
		b.WriteString(wrapComment(fmt.Sprintf("%s checks %s of %s: the checks chosen in the design. Add your own after them.", name, f.label, what)) + "\n")
	default:
		b.WriteString(wrapComment(fmt.Sprintf("%s checks %s of %s. It accepts every value yet: this is the place for your own checks.", name, f.label, what)) + "\n")
	}
	fmt.Fprintf(&b, "func %s(%s %s) error {\n", name, c.param, c.typ)
	stmts := c.stmts
	last := ""
	if !c.own && len(stmts) > 0 {
		// The last of Huh's checks returns its own result.
		if call, ok := strings.CutPrefix(stmts[len(stmts)-1], "if err := "); ok {
			if call, _, ok = strings.Cut(call, "; err != nil"); ok {
				last = "return " + call
				stmts = stmts[:len(stmts)-1]
			}
		}
	}
	for _, s := range stmts {
		b.WriteString("\t" + strings.ReplaceAll(s, "\n", "\n\t") + "\n")
	}
	switch {
	case last != "":
		b.WriteString("\t" + last + "\n")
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
// for each kind of field the document's forms use.
func (g *generator) useFormKeeps() {
	if _, done := g.declNames["formKeeps"]; done {
		return
	}
	name := g.globalName("formKeeps")
	g.declNames["formKeeps"] = name
	used := map[string]bool{}
	visit := func(n *doc.Node) bool {
		used[n.Kind] = true
		return true
	}
	for _, s := range g.doc.Screens {
		doc.Walk(s.Root, visit)
		for _, o := range s.Overlays {
			doc.Walk(o, visit)
		}
	}
	for _, c := range g.doc.Components {
		if g.placed[c.ID] {
			doc.Walk(c.Root, visit)
		}
	}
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
	extras := func(kind string) []string {
		var out []string
		for _, e := range formExtras[kind] {
			out = append(out, "keys."+e)
		}
		return out
	}
	var cases []string
	filters := false
	for _, ff := range formFields {
		if !used[ff.kind] {
			continue
		}
		var c string
		ex := extras(ff.kind)
		switch ff.kind {
		case "forminput":
			c = "case *huh.Input:\n\tif msg.Text != \"\" {\n\t\treturn true\n\t}\n\tother = append(" + inner("textinput", textinputKeyMap) + "(textinput.DefaultKeyMap()), " + strings.Join(ex, ", ") + ")"
			if len(ex) == 0 {
				c = "case *huh.Input:\n\tif msg.Text != \"\" {\n\t\treturn true\n\t}\n\tother = " + inner("textinput", textinputKeyMap) + "(textinput.DefaultKeyMap())"
			}
		case "formtext":
			c = "case *huh.Text:\n\tif msg.Text != \"\" {\n\t\treturn true\n\t}\n\tother = " + inner("textarea", textareaKeyMap) + "(textarea.DefaultKeyMap())"
			if len(ex) > 0 {
				c = "case *huh.Text:\n\tif msg.Text != \"\" {\n\t\treturn true\n\t}\n\tother = append(" + inner("textarea", textareaKeyMap) + "(textarea.DefaultKeyMap()), " + strings.Join(ex, ", ") + ")"
			}
		case "formselect", "formmultiselect":
			filters = true
			typ := "*huh.Select[string]"
			if ff.kind == "formmultiselect" {
				typ = "*huh.MultiSelect[string]"
			}
			c = "case " + typ + ":\n\tif field.GetFiltering() {\n\t\tif msg.Text != \"\" {\n\t\t\treturn true\n\t\t}\n\t\tother = " + inner("textinput", textinputKeyMap) + "(textinput.DefaultKeyMap())\n\t}"
			if len(ex) > 0 {
				c += "\n\tother = append(other, " + strings.Join(ex, ", ") + ")"
			}
		default:
			if len(ex) == 0 {
				continue
			}
			c = "case *huh." + ff.part + ":\n\tother = []key.Binding{" + strings.Join(ex, ", ") + "}"
		}
		cases = append(cases, c)
	}
	sw := ""
	if len(cases) > 0 {
		head := "switch form.GetFocusedField().(type) {"
		if filters {
			head = "switch field := form.GetFocusedField().(type) {"
		}
		sw = "\n\tvar other []key.Binding\n\t" + head + "\n\t" + strings.ReplaceAll(strings.Join(cases, "\n"), "\n", "\n\t") + "\n\t}\n\tfor _, b := range other {\n\t\tif slices.Contains(b.Keys(), msg.String()) {\n\t\t\treturn true\n\t\t}\n\t}"
	}
	g.shared = append(g.shared, sharedDecl{keys: []string{"formKeeps"}, code: fmt.Sprintf(`// %[1]s reports whether a form that has the keyboard keeps a key, so that
// the screen's key bindings get only the keys the form does nothing with:
//   - typed text, while its focused field takes text (an input, a text, a
//     select while its options are filtered);
//   - the keys of the focused field's help, which Huh turns on and off as the
//     field changes: tab at the form's last field and shift+tab at its first
//     are off, so they reach the screen's bindings and can move the keyboard
//     on to the screen's other widgets;
//   - the field's other keys in the form's key map, and the keys of the text
//     input or text area inside it, on or off;
//   - the form's abort key.
//
// A form that is complete or aborted keeps no key.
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
// (a word longer than that keeps its own line).
func wrapComment(text string) string {
	var lines []string
	line := "//"
	for _, w := range strings.Fields(text) {
		if line != "//" && len(line)+1+len(w) > 78 {
			lines = append(lines, line)
			line = "//"
		}
		line += " " + w
	}
	return strings.Join(append(lines, line), "\n")
}
