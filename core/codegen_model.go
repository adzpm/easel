package core

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/adzpm/parfait/core/doc"
)

// This file writes the models: the screen models, the models of stateful
// components, the key maps and the app in main.go. Their behaviour mirrors
// the runtime in state.go.

// modelInfo names the members of a generated model type: a screen model or
// the model of a component that holds widgets.
type modelInfo struct {
	typ, ctor string
	comp      bool // a component's model: the root's view method is View
	members   map[string]bool
	field     map[*doc.Node]string // widgets and stateful instances
	helper    map[*doc.Node]string // view methods of containers
	sizer     map[*doc.Node]string // sizing methods of containers
	content   map[*doc.Node]string // content methods of container widgets
	shown     map[*doc.Node]string // container widget -> field with the design content it shows
	laidWidth map[*doc.Node]string // container widget -> field with the width it was laid out at
	nodes     []*doc.Node          // the fields, in document order
	inits     []string             // the commands Init returns
	updates   []*doc.Node          // the fields that take messages other than keys
	show      map[*doc.Node]string // overlay root -> the field that shows it
	motion    map[*doc.Node]string // block with motion -> its spring's field
	moved     []*doc.Node          // the blocks with motion, in document order
}

// screenMembers and compMembers are the methods and fixed fields of the
// models, which the names made from blocks must not take.
var (
	screenMembers = []string{"width", "height", "focus", "Init", "Update", "View", "keyPress", "updateFocused", "updateAll",
		"setFocus", "focusNext", "focusPrev", "takesKey", "onScreen", "resize", "wheel", "takeReply",
		"loop", "framing", "animate", "frame", "moving", "shown", "appear", "ownSprings"}
	compMembers = []string{"Init", "Update", "View", "Resize"}
)

// prepareModel names the members of a model before its code is written.
func (e *Emitter) prepareModel(mi *modelInfo, fixed []string, handlers []*doc.Binding, handlerName map[*doc.Binding]string, roots ...*doc.Node) {
	mi.members = map[string]bool{}
	for _, m := range fixed {
		mi.members[m] = true
	}
	mi.field = map[*doc.Node]string{}
	mi.helper = map[*doc.Node]string{}
	mi.sizer = map[*doc.Node]string{}
	mi.content = map[*doc.Node]string{}
	mi.shown = map[*doc.Node]string{}
	mi.laidWidth = map[*doc.Node]string{}
	mi.show = map[*doc.Node]string{}
	for _, b := range handlers {
		handlerName[b] = unique(localName(lowerCamel(b.Name, "key"), "key"), mi.members)
	}
	for i, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if n.Kind == "instance" {
				return false
			}
			k := e.gen.reg.Kind(n.Kind)
			root := mi.comp && i == 0 && n == r
			switch {
			case k.Layout != nil:
				mi.content[n] = unique(e.ident(n)+"Content", mi.members)
			case k.Container && !root:
				mi.helper[n] = unique(e.ident(n)+"View", mi.members)
				if e.gen.a.sizes(n) {
					mi.sizer[n] = unique(e.ident(n)+"Size", mi.members)
				}
			}
			return !k.Owns
		})
	}
	for _, n := range e.gen.a.widgetNodes(roots...) {
		mi.field[n] = uniqueField(e.fieldIdent(n), mi.members)
		mi.nodes = append(mi.nodes, n)
	}
	mi.motion = map[*doc.Node]string{}
	for _, n := range e.gen.a.motionNodes(roots...) {
		mi.motion[n] = uniqueField(e.fieldIdent(n)+motionField(n.Motion.Prop), mi.members)
		mi.moved = append(mi.moved, n)
	}
	for _, n := range mi.nodes {
		if n.Kind != "instance" && e.gen.reg.Kind(n.Kind).Layout != nil {
			mi.shown[n] = uniqueField(mi.field[n]+"Shown", mi.members)
			mi.laidWidth[n] = uniqueField(mi.field[n]+"Width", mi.members)
		}
	}
}

// contentFields declares the fields that follow the design content of the
// container widgets of a model.
func (e *Emitter) contentFields(b *strings.Builder, mi *modelInfo) {
	for _, n := range mi.nodes {
		shown := mi.shown[n]
		if shown == "" {
			continue
		}
		f := mi.field[n]
		fmt.Fprintf(b, "\n\t// %[1]s is the content of %[2]s as designed, laid out at %[3]s\n\t// cells (-1: not yet). While %[2]s still shows it, a change of width\n\t// lays it out again; once your code calls m.%[2]s.SetContent, the\n\t// %[4]s keeps your content.\n\t%[1]s string\n\t%[3]s int\n",
			shown, f, mi.laidWidth[n], strings.ToLower(e.gen.reg.Kind(n.Kind).Label))
	}
}

// uniqueField numbers a field name until no member of the model has it.
func uniqueField(name string, members map[string]bool) string {
	n := name
	for i := 2; members[n]; i++ {
		n = name + strconv.Itoa(i)
	}
	members[n] = true
	return n
}

// setupFields works out the commands Init returns and the fields Update
// passes messages to, and writes the constructor's statements.
func (e *Emitter) setupFields(mi *modelInfo) []string {
	var lines []string
	seen := map[string]bool{}
	addInit := func(cmd string) {
		if cmd != "" && !seen[cmd] {
			seen[cmd] = true
			mi.inits = append(mi.inits, cmd)
		}
	}
	for _, n := range mi.nodes {
		f := mi.field[n]
		if n.Kind == "instance" {
			cm := e.gen.compModel[instanceRef(n)]
			lines = append(lines, "m."+f+" = "+cm.ctor+"()")
			if len(cm.inits) > 0 {
				addInit("m." + f + ".Init()")
			}
			if len(cm.updates) > 0 {
				mi.updates = append(mi.updates, n)
			}
			continue
		}
		k := e.gen.reg.Kind(n.Kind)
		p := e.gen.a.widgetProps(n)
		e.declare(n, k.Widget.impl.decls(p))
		addInit(fill(k.Widget.impl.initCmd(p), "m."+f, ""))
		if k.Widget.impl.updates() {
			mi.updates = append(mi.updates, n)
		}
		var pre, ops []string
		for _, o := range k.Widget.impl.setup(p) {
			if code, ok := strings.CutPrefix(o, preTok); ok {
				pre = append(pre, code)
			} else {
				ops = append(ops, o)
			}
		}
		content := ""
		if k.Layout != nil {
			// Laid out at the first sizing.
			content = "m." + mi.laidWidth[n] + " = -1"
		}
		if len(ops) == 1 && len(pre) == 0 {
			lines = append(lines, "m."+f+" = "+ops[0])
			if content != "" {
				lines = append(lines, content)
			}
			continue
		}
		// A widget with settings gets a constructor of its own.
		word := e.kindWord(n)
		name := "new" + upperCamel(e.base) + upperCamel(f)
		if !strings.HasSuffix(strings.ToLower(f), strings.ToLower(word)) {
			name += upperCamel(word)
		}
		fn := e.gen.globalName(name)
		body := append([]string(nil), pre...)
		body = append(body, "t := "+ops[0])
		for _, o := range ops[1:] {
			body = append(body, fill(o, "t", ""))
		}
		body = append(body, "return t")
		comment := fmt.Sprintf("// %s returns the %s %s as designed.", fn, strings.ToLower(k.Label), e.nameOf(n))
		e.funcs = append(e.funcs, ordered{e.key(n, 2), comment + "\nfunc " + fn + "() " + k.Widget.Type + " {\n\t" + strings.Join(body, "\n\t") + "\n}"})
		lines = append(lines, "m."+f+" = "+fn+"()")
		if content != "" {
			lines = append(lines, content)
		}
	}
	for _, n := range mi.moved {
		lines = append(lines, "m."+mi.motion[n]+" = "+e.gen.motionCtor(n))
	}
	return lines
}

// nameOf quotes a node's name for comments, or says which it is.
func (e *Emitter) nameOf(n *doc.Node) string {
	if n.Name != "" {
		return strconv.Quote(n.Name)
	}
	if e.currentComp != "" {
		return "of the component " + strconv.Quote(e.gen.doc.Component(e.currentComp).Name)
	}
	return "of the screen"
}

// initFunc writes Init, or "" when the model has nothing to start.
func initFunc(mi *modelInfo, what string) string {
	switch len(mi.inits) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("// Init starts what the widgets of %s need: their ticks, cursor blinks.\nfunc (m %s) Init() tea.Cmd {\n\treturn %s\n}\n", what, mi.typ, mi.inits[0])
	}
	return fmt.Sprintf("// Init starts what the widgets of %s need: their ticks, cursor blinks.\nfunc (m %s) Init() tea.Cmd {\n\treturn tea.Batch(%s)\n}\n", what, mi.typ, strings.Join(mi.inits, ", "))
}

// afterUpdate returns the statements that follow an Update of a widget,
// whose Go expression is expr (none for an instance of a component).
func (e *Emitter) afterUpdate(n *doc.Node, expr string) []string {
	if n.Kind == "instance" {
		return nil
	}
	k := e.gen.reg.Kind(n.Kind)
	var out []string
	for _, st := range k.Widget.impl.afterUpdate(props{node: n, kind: k}) {
		out = append(out, fill(st, expr, ""))
	}
	return out
}

// updateAllBody writes the statements that pass msg to every field that
// takes messages other than keys, ending with the return.
func (e *Emitter) updateAllBody(mi *modelInfo, prefix string) string {
	if len(mi.updates) == 1 {
		n := mi.updates[0]
		f := mi.field[n]
		lines := append([]string{"var cmd tea.Cmd", fmt.Sprintf("m.%[1]s, cmd = m.%[1]s.Update(msg)", f)}, e.afterUpdate(n, "m."+f)...)
		if e.gen.hasReplies(n) {
			lines = append(lines, "cmd = "+e.gen.replyCall(n, e.gen.replyAddr(prefix+f, ""), "m."+f, "cmd"))
		}
		return strings.Join(append(lines, "return m, cmd"), "\n\t")
	}
	lines := []string{fmt.Sprintf("cmds := make([]tea.Cmd, %d)", len(mi.updates))}
	for i, n := range mi.updates {
		lines = append(lines, fmt.Sprintf("m.%[1]s, cmds[%[2]d] = m.%[1]s.Update(msg)", mi.field[n], i))
		lines = append(lines, e.afterUpdate(n, "m."+mi.field[n])...)
		if e.gen.hasReplies(n) {
			lines = append(lines, fmt.Sprintf("cmds[%d] = %s", i, e.gen.replyCall(n, e.gen.replyAddr(prefix+mi.field[n], ""), "m."+mi.field[n], fmt.Sprintf("cmds[%d]", i))))
		}
	}
	lines = append(lines, "return m, tea.Batch(cmds...)")
	return strings.Join(lines, "\n\t")
}

// replyCall wraps cmd, the command of a node with replies at addr, whose
// field is expr: replyTo for a widget, replyFrom for one a verb can
// replace (its instance goes with its replies), replyThrough for a
// component placed by an instance.
func (g *generator) replyCall(n *doc.Node, addr, expr, cmd string) string {
	if n.Kind == "instance" {
		return g.useReplyThrough() + "(" + addr + ", " + cmd + ")"
	}
	if code := g.reg.Kind(n.Kind).Widget.impl.instanceCode(); code != "" {
		return g.useReplyFrom() + "(" + addr + ", " + fill(code, expr, "") + ", " + cmd + ")"
	}
	return g.useReplies() + "(" + addr + ", " + cmd + ")"
}

// hasReplies reports whether a widget, or a component placed by an
// instance, has replies (see replyTo).
func (g *generator) hasReplies(n *doc.Node) bool {
	if n.Kind == "instance" {
		c := g.doc.Component(instanceRef(n))
		for _, w := range g.a.widgetNodes(c.Root) {
			if g.hasReplies(w) {
				return true
			}
		}
		return false
	}
	return g.reg.Kind(n.Kind).Widget.impl.replies()
}

// replyCases are the cases of a screen's takeReply: the widgets with
// replies of a model, by address, through its stateful components.
//
// The address of a widget is the constant of its full path; that of a
// widget in a component is made of the constants each model wraps its
// replies with (the screen's for the instance, the component's for its
// field), so that the two sides cannot drift apart. ce is the constant
// expression of the instance that leads here ("" on the screen).
func (e *Emitter) replyCases(mi *modelInfo, prefix string, path []string, ce string) []string {
	var out []string
	for _, n := range mi.nodes {
		f := mi.field[n]
		expr := "m." + strings.Join(append(append([]string(nil), path...), f), ".")
		addr := prefix + "." + f
		if n.Kind != "instance" && !e.gen.hasReplies(n) {
			continue
		}
		// The constant of this step: the screen's segment, or the
		// component's field after the instance's.
		step := e.gen.replyAddr(addr, "")
		if ce != "" {
			step = ce + ` + "." + ` + e.gen.replyAddr(f, "")
		}
		if n.Kind == "instance" {
			out = append(out, e.replyCases(e.gen.compModel[instanceRef(n)], addr, append(append([]string(nil), path...), f), step)...)
			continue
		}
		full := e.gen.replyAddr(addr, step)
		c := fmt.Sprintf("case %s:", full)
		if code := e.gen.reg.Kind(n.Kind).Widget.impl.instanceCode(); code != "" {
			c += "\nif msg.from != " + fill(code, expr, "") + " {\n// A reply for the one a verb replaced (Start again): the new one did\n// not ask for it.\nbreak\n}"
		}
		c += fmt.Sprintf("\n%s, cmd = %[1]s.Update(msg.msg)", expr)
		for _, a := range e.afterUpdate(n, expr) {
			c += "\n" + a
		}
		c += "\ncmd = " + e.gen.replyCall(n, full, expr, "cmd")
		out = append(out, c)
	}
	return out
}

// replyAddr returns the constant of a reply address, declared once in
// widgets.go: its value is def, a constant expression of other addresses,
// or the address itself when def is "" or names itself.
func (g *generator) replyAddr(addr, def string) string {
	if c, ok := g.replyConst[addr]; ok {
		// Made of other addresses, once known.
		if def != "" && def != c {
			for i, d := range g.replyConsts {
				if strings.HasPrefix(d, c+" = ") {
					g.replyConsts[i] = c + " = " + def
				}
			}
		}
		return c
	}
	var parts []string
	for _, p := range strings.Split(addr, ".") {
		parts = append(parts, upperCamel(p))
	}
	name := g.globalName("reply" + strings.Join(parts, ""))
	if def == "" || def == name {
		def = strconv.Quote(addr)
	}
	g.replyConst[addr] = name
	g.replyConsts = append(g.replyConsts, name+" = "+def)
	return name
}

// component writes a user component: a function when it holds no widgets,
// a model type otherwise.
func (e *Emitter) component(c *doc.Component) {
	e.currentComp = c.ID
	mi := e.gen.compModel[c.ID]
	w, h := nodeSizes(e.gen.reg, e.gen.doc, c.Root)
	aw, ah := "", ""
	var params []string
	if w.Mode == Fill {
		aw = "width"
		params = append(params, "width")
	}
	if h.Mode == Fill {
		ah = "height"
		params = append(params, "height")
	}
	k := e.gen.reg.Kind(c.Root.Kind)
	if mi == nil {
		e.model = nil
		e.resetScope(e.gen.compBase[c.ID], "", c.Root)
		e.keys = "appKeys"
		if k.Container {
			e.node(c.Root, aw, ah, inherit{}, true)
			return
		}
		expr := e.node(c.Root, aw, ah, inherit{}, true)
		fn := e.gen.compFunc[c.ID]
		comment := fmt.Sprintf("// %s renders the component %q.", fn, c.Name)
		e.funcs = append(e.funcs, ordered{e.key(c.Root, 0), comment + "\n" + e.funcHeader(fn, params) + " {\n\treturn " + expr + "\n}"})
		return
	}

	mi.comp = true
	e.resetScope(e.gen.compBase[c.ID], "m "+mi.typ, c.Root)
	e.model = mi
	e.keys = "appKeys"
	e.prepareModel(mi, compMembers, nil, nil, c.Root)
	ctor := e.setupFields(mi)

	var view, resize string
	if k.Container && k.Widget == nil {
		e.node(c.Root, aw, ah, inherit{}, true)
	} else {
		var sizes []string
		stmts, expr := e.capture(func() string {
			saved := e.sizes
			e.sizes = nil
			defer func() { sizes, e.sizes = e.sizes, saved }()
			return e.node(c.Root, aw, ah, inherit{}, true)
		})
		if guard := e.outerGuard(c.Root); guard != "" {
			// A spring moves the size of the widget at its root: at 0 or
			// less it draws nothing, and its widgets keep their size, as
			// for a screen's root.
			stmts = append([]string{"if " + guard + " {\n\t\treturn \"\"\n\t}"}, stmts...)
			if len(sizes) > 0 {
				sizes = []string{"if " + drawnIf(guard) + " {\n" + strings.Join(sizes, "\n") + "\n}"}
			}
		}
		in := ""
		if len(params) > 0 {
			in = " in the given " + strings.Join(params, " and ")
		}
		view = fmt.Sprintf("// View renders the component %q%s.\n", c.Name, in) + e.funcHeader("View", params) + " {\n\t" + strings.Join(append(stmts, "return "+expr), "\n\t") + "\n}"
		if len(sizes) > 0 {
			resize = fmt.Sprintf("// Resize gives the widgets of the component %q their size%s.\n", c.Name, in) + e.sizeHeader("Resize", params) + " {\n\t" + strings.Join(sizes, "\n\t") + "\n}"
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// %s is the component %q. Each copy of it on a screen is a field of that\n// screen's model, with widgets of its own.\ntype %s struct {\n", mi.typ, c.Name, mi.typ)
	for _, n := range mi.nodes {
		fmt.Fprintf(&b, "\t%s %s\n", mi.field[n], e.fieldType(n))
	}
	e.contentFields(&b, mi)
	e.motionFields(&b, mi)
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s returns the component as designed.\nfunc %s() %s {\n\tvar m %s\n\t%s\n\treturn m\n}\n\n", mi.ctor, mi.ctor, mi.typ, mi.typ, strings.Join(ctor, "\n\t"))
	if f := initFunc(mi, "the component"); f != "" {
		b.WriteString(f + "\n")
	}
	if len(mi.updates) > 0 {
		fmt.Fprintf(&b, "// Update passes a message to the component's widgets: each one keeps only\n// the messages meant for it. Keys reach the widget that has the keyboard\n// from the screen, which holds the focus.\nfunc (m %s) Update(msg tea.Msg) (%s, tea.Cmd) {\n\t%s\n}\n\n", mi.typ, mi.typ, e.updateAllBody(mi, ""))
	}
	if view != "" {
		b.WriteString(view + "\n\n")
	}
	if resize != "" {
		b.WriteString(resize + "\n")
	}
	e.funcs = append(e.funcs, ordered{e.key(c.Root, -1), strings.TrimRight(b.String(), "\n")})
}

// fieldType is the Go type of a model field.
func (e *Emitter) fieldType(n *doc.Node) string {
	if n.Kind == "instance" {
		return e.gen.compModel[instanceRef(n)].typ
	}
	k := e.gen.reg.Kind(n.Kind)
	return k.Widget.impl.typeOf(props{node: n, kind: k})
}

// keyMap is a generated key map type and its variable.
type keyMap struct {
	typ, name string
	field     map[*doc.Binding]string
	bindings  []*doc.Binding // the bindings with keys: key bindings, and events fired by keys
	keys      map[*doc.Binding][]string
	help      bool // it implements help.KeyMap
}

// keyedBindings returns the bindings of a screen (or the app, s nil) that
// have keys: its key bindings and the event bindings its widgets fire on a
// key (enter chooses a list's item), with those keys.
func (g *generator) keyedBindings(s *doc.Screen, bs []*doc.Binding) ([]*doc.Binding, map[*doc.Binding][]string) {
	var out []*doc.Binding
	keys := map[*doc.Binding][]string{}
	for _, b := range bs {
		if b.Event == nil {
			out = append(out, b)
			keys[b] = b.Keys
			continue
		}
		if b.Event.Name == doc.EventRest {
			continue // fired by a spring, not a key
		}
		n, _ := resolveWidget(g.reg, g.doc, s, b.Event.Path)
		if ev := g.reg.Kind(n.Kind).Widget.event(b.Event.Name); ev.trigger == onKey && g.wiredBindings(s)[b] {
			out = append(out, b)
			keys[b] = ev.spec.Keys
		}
	}
	return out, keys
}

// keyMaps holds the app's key map and the screens'.
type keyMaps struct {
	app    *keyMap
	screen map[string]*keyMap // screen ID -> its key map, if it has bindings
}

// keyMaps names the key maps. Every key map is a struct type with a
// key.Binding field per binding and a package variable that holds the
// bindings: appKeys for the app-wide ones, <screen>Keys for each screen's.
func (g *generator) keyMaps(screens []screenBase) *keyMaps {
	km := &keyMaps{screen: map[string]*keyMap{}}
	newMap := func(typ, name string, s *doc.Screen, all []*doc.Binding) *keyMap {
		bs, keys := g.keyedBindings(s, all)
		m := &keyMap{typ: typ, name: name, field: map[*doc.Binding]string{}, bindings: bs, keys: keys}
		used := map[string]bool{"ShortHelp": true, "FullHelp": true}
		for _, b := range bs {
			m.field[b] = unique(upperCamel(lowerCamel(b.Name, "key")), used)
		}
		return m
	}
	helpIn := func(roots ...*doc.Node) bool {
		found := false
		for _, r := range roots {
			doc.Walk(r, func(n *doc.Node) bool {
				found = found || n.Kind == "help"
				return n.Kind != "instance"
			})
		}
		return found
	}
	appHelp := false
	for _, c := range g.doc.Components {
		appHelp = appHelp || (g.placed[c.ID] && helpIn(c.Root))
	}
	for _, s := range screens {
		sc := g.doc.Screen(s.info.ID)
		roots := append([]*doc.Node{sc.Root}, sc.Overlays...)
		if bs, _ := g.keyedBindings(sc, sc.Keys); len(bs) > 0 {
			m := newMap(g.globalName(s.base+"KeyMap"), g.globalName(s.base+"Keys"), sc, sc.Keys)
			m.help = helpIn(roots...)
			km.screen[sc.ID] = m
		} else if helpIn(roots...) {
			appHelp = true
		}
	}
	if len(g.doc.Keys) > 0 || appHelp {
		km.app = newMap("appKeyMap", "appKeys", nil, g.doc.Keys)
		km.app.help = appHelp
	}
	return km
}

// bindingCode is the key.Binding of a binding with its keys.
func bindingCode(b *doc.Binding, ks []string) string {
	keys := make([]string, len(ks))
	for i, k := range ks {
		keys[i] = strconv.Quote(k)
	}
	code := "key.NewBinding(key.WithKeys(" + strings.Join(keys, ", ") + ")"
	if b.Help != "" {
		code += ", key.WithHelp(" + keys[0] + ", " + strconv.Quote(b.Help) + ")"
	}
	return code + ")"
}

// decl writes the key map type, its help methods and its variable.
func (m *keyMap) decl(what string, app *keyMap) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s holds the key bindings %s.\ntype %s struct {\n", m.typ, what, m.typ)
	for _, k := range m.bindings {
		fmt.Fprintf(&b, "\t%s key.Binding\n", m.field[k])
	}
	b.WriteString("}\n\n")
	if m.help {
		var items []string
		for _, k := range m.bindings {
			if k.Help != "" {
				items = append(items, "k."+m.field[k])
			}
		}
		also := ""
		if app != nil && app != m {
			also = ", then the app's"
			for _, k := range app.bindings {
				if k.Help != "" {
					items = append(items, app.name+"."+app.field[k])
				}
			}
		}
		ret := "nil"
		if len(items) > 0 {
			ret = "[]key.Binding{" + strings.Join(items, ", ") + "}"
		}
		fmt.Fprintf(&b, "// ShortHelp lists the bindings the help shows: these%s.\nfunc (k %s) ShortHelp() []key.Binding {\n\treturn %s\n}\n\n", also, m.typ, ret)
		fmt.Fprintf(&b, "// FullHelp lists the same bindings in one column.\nfunc (k %s) FullHelp() [][]key.Binding {\n\treturn [][]key.Binding{k.ShortHelp()}\n}\n\n", m.typ)
	}
	fmt.Fprintf(&b, "// %s are the key bindings %s.\nvar %s = %s{", m.name, what, m.name, m.typ)
	if len(m.bindings) > 0 {
		b.WriteString("\n")
		for _, k := range m.bindings {
			fmt.Fprintf(&b, "\t%s: %s,\n", m.field[k], bindingCode(k, m.keys[k]))
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// screenGen is what main.go needs to know of a generated screen.
type screenGen struct {
	base  string
	s     *doc.Screen
	info  ExportScreen
	model *modelInfo
	body  string
	field string // its field in the app
	init  bool
	takes bool // it has takesKey: a widget takes the keyboard
	focus bool // widgets of it take the keyboard
	// focusNext and focusPrev are set when it has those methods: a binding
	// uses them.
	focusNext, focusPrev bool
	keys                 bool // keys reach it: it has bindings or widgets that take the keyboard
	sized                bool // it has resize
	ctrlC                bool // one of its bindings uses ctrl+c
	stopsN               int
	// takeReply is the screen's takeReply method, if a widget of it has
	// replies (see replyTo).
	takeReply string
	// wheel is set when a widget of its focus order takes the mouse wheel.
	wheel bool
	// quitClaim is set when a widget of its focus order can keep ctrl+c (a
	// form whose abort key it is).
	quitClaim bool
	// animates is set when it has springs or widgets that animate
	// themselves: it has shown, and frames reach it while it is shown.
	animates bool
}

// keyHelper returns the name of the function that lists the keys a kind of
// widget keeps while it has the keyboard; main.go declares it.
func (g *generator) keyHelper(k *Kind) string {
	if name, ok := g.keyHelpers[k.Name]; ok {
		return name
	}
	// Named after the widget's package: listKeys, textinputKeys.
	name := g.globalName(lowerCamel(strings.SplitN(k.Widget.Type, ".", 2)[0], "widget") + "Keys")
	g.keyHelpers[k.Name] = name
	g.keyKinds = append(g.keyKinds, k)
	return name
}

// handlerComment explains a handler method: the place for the developer's
// own code, and what it can do from there.
func handlerComment(fn string, b *doc.Binding, where string, can []string) string {
	c := fmt.Sprintf("// %s runs when the key binding %q (%s) is pressed %s.\n// It does nothing yet: this is the place for your code.", fn, b.Name, strings.Join(b.Keys, ", "), where)
	for _, line := range can {
		c += "\n// " + line
	}
	return c
}

// screen writes a screen's model and returns it for main.go.
func (e *Emitter) screen(s *doc.Screen, info ExportScreen, km *keyMaps, screens []screenBase) *screenGen {
	roots := append([]*doc.Node{s.Root}, s.Overlays...)
	mi := &modelInfo{typ: info.Type, ctor: info.New}
	t := info.Type
	e.resetScope(e.base, "m "+t, roots...)
	e.model = mi
	e.currentComp = ""
	sg := &screenGen{base: e.base, s: s, info: info, model: mi, sized: e.gen.a.screenSized(s), ctrlC: bindsKey(s.Keys, quitKey)}
	e.screenConst = info.Const
	e.overlayRoots = map[*doc.Node]bool{}
	for _, o := range s.Overlays {
		e.overlayRoots[o] = true
	}

	keys := km.screen[s.ID]
	e.keys = "appKeys"
	if keys != nil {
		e.keys = keys.name
	}
	var handlers []*doc.Binding
	for _, b := range s.Keys {
		if b.Action == doc.ActionNone {
			handlers = append(handlers, b)
		}
	}
	handlerName := map[*doc.Binding]string{}
	e.prepareModel(mi, screenMembers, handlers, handlerName, roots...)
	toggled := e.gen.a.toggledOverlays(s)
	toggle := map[*doc.Node]string{}
	stops := e.gen.a.focusOrder(s)
	evs := e.gen.a.eventBindings(s, stops)
	eventOf := map[*doc.Binding]eventBinding{}
	for _, ev := range evs {
		eventOf[ev.b.b] = ev
	}
	// Bindings nothing fires get no code (see wiredBindings).
	wiredSet := e.gen.wiredBindings(s)
	wired := func(b *doc.Binding) bool { return wiredSet[b] }
	keyed, _ := e.gen.keyedBindings(s, s.Keys)
	for _, o := range s.Overlays {
		if toggled[o.ID] {
			mi.show[o] = unique("show"+upperCamel(e.ident(o)), mi.members)
		}
	}
	// Overlays a binding toggles and that hold widgets taking the keyboard
	// get a method that moves the keyboard with them.
	stopsIn := map[*doc.Node][]int{}
	for i, st := range stops {
		if st.overlay != nil && mi.show[st.overlay] != "" {
			stopsIn[st.overlay] = append(stopsIn[st.overlay], i)
		}
	}
	ret := map[*doc.Node]string{}
	// The springs of the screen, and those of each overlay: an overlay that
	// holds some gets a method that starts them as it shows.
	allMovers := e.screenMovers(s)
	moversIn := map[*doc.Node][]smover{}
	for _, mv := range allMovers {
		if mv.overlay != nil {
			moversIn[mv.overlay] = append(moversIn[mv.overlay], mv)
		}
	}
	for _, o := range s.Overlays {
		if (len(stopsIn[o]) > 0 || len(moversIn[o]) > 0) && overlayToggled(s, o.ID, wired) {
			toggle[o] = unique("toggle"+upperCamel(e.ident(o)), mi.members)
		}
		if len(stopsIn[o]) > 0 && toggle[o] != "" {
			ret[o] = uniqueField(e.ident(o)+"Return", mi.members)
		}
	}
	ctor := e.setupFields(mi)
	stopExpr := func(st focusStop) string {
		path := "m"
		model := mi
		for _, in := range st.insts {
			path += "." + model.field[in]
			model = e.gen.compModel[instanceRef(in)]
		}
		return path + "." + model.field[st.node]
	}
	e.recordWidgets(s, mi)

	// The view, and the sizes of the root and of the overlays.
	var lines, resize []string
	node := func(n *doc.Node, root bool) ([]string, []string, string) {
		var sizes []string
		stmts, expr := e.capture(func() string {
			saved := e.sizes
			e.sizes = nil
			defer func() { sizes, e.sizes = e.sizes, saved }()
			return e.node(n, "m.width", "m.height", inherit{}, root)
		})
		return stmts, sizes, expr
	}
	stmts, rsizes, rootExpr := node(s.Root, true)
	rootGuard := e.outerGuard(s.Root)
	switch {
	case rootGuard != "":
		// A spring moves its size: at 0 or less it draws nothing.
		if len(rsizes) > 0 {
			resize = append(resize, "if "+drawnIf(rootGuard)+" {\n"+strings.Join(rsizes, "\n")+"\n}")
		}
	default:
		resize = append(resize, rsizes...)
	}
	if len(s.Overlays) == 0 {
		if rootGuard != "" {
			lines = append(lines, "if "+rootGuard+" {\n\t\treturn \"\"\n\t}")
		}
		lines = append(lines, stmts...)
		lines = append(lines, "return "+rootExpr)
	} else {
		if rootGuard != "" {
			lines = append(lines, "base := \"\"\nif "+drawnIf(rootGuard)+" {\n"+strings.Join(append(append([]string(nil), stmts...), "base = "+rootExpr), "\n")+"\n}")
		} else {
			lines = append(lines, stmts...)
			lines = append(lines, "base := "+rootExpr)
		}
		dynamic := len(mi.show) > 0
		if dynamic {
			lines = append(lines, "layers := []*lipgloss.Layer{lipgloss.NewLayer(base)}")
		}
		layers := []string{"lipgloss.NewLayer(base)"}
		for i, o := range s.Overlays {
			name := e.varName(o)
			ostmts, osizes, oexpr := node(o, false)
			oguard := e.outerGuard(o)
			if oguard != "" && len(osizes) > 0 {
				osizes = []string{"if " + drawnIf(oguard) + " {\n" + strings.Join(osizes, "\n") + "\n}"}
			}
			if f := mi.show[o]; f != "" && len(osizes) > 0 {
				resize = append(resize, "if m."+f+" {\n"+strings.Join(osizes, "\n")+"\n}")
			} else {
				resize = append(resize, osizes...)
			}
			k := e.gen.reg.Kind(o.Kind)
			p := props{node: o, kind: k}
			x, y := overlayCode(p.String("anchor"), name, p.Int("offsetX"), p.Int("offsetY"))
			draw := append(append([]string(nil), ostmts...), name+" := "+oexpr)
			if oguard != "" {
				// A spring moves its size: at 0 or less it draws nothing.
				draw = []string{name + " := \"\"\nif " + drawnIf(oguard) + " {\n" + strings.Join(append(append([]string(nil), ostmts...), name+" = "+oexpr), "\n") + "\n}"}
			}
			if mo := o.Motion; mo != nil && (mo.Prop == doc.MoveX || mo.Prop == doc.MoveY) {
				// Its spring moves it on the screen, which cuts it.
				ux, uy := overlayPlaceCode(p.String("anchor"), name, p.Int("offsetX"), p.Int("offsetY"))
				if mo.Prop == doc.MoveX {
					ux += "+" + e.cellsOf(o)
				} else {
					uy += "+" + e.cellsOf(o)
				}
				x, y = e.localVar(name+"X"), e.localVar(name+"Y")
				draw = append(draw, fmt.Sprintf("%s, %s, %s := %s(%s, %s, %s, m.width, m.height)", name, x, y, e.gen.useMotion("Cut"), name, ux, uy))
			}
			layer := fmt.Sprintf("lipgloss.NewLayer(%s).\n\t\t\tX(%s).\n\t\t\tY(%s).\n\t\t\tZ(%d)", name, x, y, i+1)
			if !dynamic {
				lines = append(lines, draw...)
				layers = append(layers, layer)
				continue
			}
			block := append(append([]string(nil), draw...), "layers = append(layers, "+layer+")")
			if f := mi.show[o]; f != "" {
				lines = append(lines, "if m."+f+" {\n"+strings.Join(block, "\n")+"\n}")
			} else {
				lines = append(lines, block...)
			}
		}
		if dynamic {
			lines = append(lines, "return lipgloss.NewCompositor(layers...).Render()")
		} else {
			lines = append(lines, "return lipgloss.NewCompositor(\n\t\t"+strings.Join(layers, ",\n\t\t")+",\n\t).Render()")
		}
	}

	var b strings.Builder
	if keys != nil {
		b.WriteString(keys.decl("of the screen "+strconv.Quote(s.Name), km.app) + "\n")
	}

	// The type.
	fmt.Fprintf(&b, "// %s is the screen %q.", t, s.Name)
	if len(mi.nodes) > 0 {
		b.WriteString(" Its widgets are fields: read and set them\n// from your own code.")
	}
	fmt.Fprintf(&b, "\ntype %s struct {\n\twidth  int\n\theight int\n", t)
	if len(stops) > 0 {
		var names []string
		for i, st := range stops {
			names = append(names, fmt.Sprintf("%d %s", i, strings.TrimPrefix(stopExpr(st), "m.")))
		}
		fmt.Fprintf(&b, "\t// focus is the place in the focus order of the widget that has the\n\t// keyboard (-1: none): %s.\n\tfocus int\n", strings.Join(names, ", "))
	}
	for _, o := range s.Overlays {
		if f := mi.show[o]; f != "" {
			fmt.Fprintf(&b, "\t// %s tells whether the overlay %s is shown.\n\t%s bool\n", f, e.overlayName(o), f)
		}
		if f := ret[o]; f != "" {
			fmt.Fprintf(&b, "\t// %s is the place in the focus order the keyboard goes back to when\n\t// the overlay %s hides (-1: the next widget on screen).\n\t%s int\n", f, e.overlayName(o), f)
		}
	}
	movers := e.screenMovers(s)
	if len(movers) > 0 {
		b.WriteString("\t// loop counts the loops of frames that move the springs of the screen,\n\t// and framing tells that a frame is on its way (see animate).\n\tloop    int\n\tframing bool\n")
	}
	if len(mi.nodes) > 0 {
		b.WriteString("\n")
		for _, n := range mi.nodes {
			fmt.Fprintf(&b, "\t%s %s\n", mi.field[n], e.fieldType(n))
		}
		e.contentFields(&b, mi)
	}
	e.motionFields(&b, mi)
	b.WriteString("}\n\n")

	// Focus: the widgets in overlays that can be hidden take the keyboard
	// only while shown.
	conditional := false
	for _, st := range stops {
		conditional = conditional || (st.overlay != nil && mi.show[st.overlay] != "")
	}
	setFocus := func(i, step string) string {
		if conditional {
			return "m.setFocus(" + i + ", " + step + ")"
		}
		return "m.setFocus(" + i + ")"
	}

	// The constructor.
	init := []string{"width: 80", "height: 24"}
	for _, o := range s.Overlays {
		if f := mi.show[o]; f != "" && !(props{node: o, kind: e.gen.reg.Kind(o.Kind)}).Bool("hidden") {
			init = append(init, f+": true")
		}
	}
	lit := t + "{" + strings.Join(init, ", ") + "}"
	fmt.Fprintf(&b, "// %s returns the screen at 80x24 until the terminal reports its size.\nfunc %s() %s {\n", info.New, info.New, t)
	if len(ctor) == 0 && len(stops) == 0 && len(e.appearLines(movers)) == 0 {
		fmt.Fprintf(&b, "\treturn %s\n}\n\n", lit)
	} else {
		fmt.Fprintf(&b, "\tm := %s\n", lit)
		for _, l := range ctor {
			b.WriteString("\t" + l + "\n")
		}
		for _, o := range s.Overlays {
			if f := ret[o]; f != "" {
				b.WriteString("\tm." + f + " = -1\n")
			}
		}
		// A form that never takes the keyboard looks as if it had it until
		// it is blurred.
		for _, w := range e.gen.a.blurredAtStart(s, stops) {
			_, blur, _ := w.kind.Widget.impl.focusCode()
			b.WriteString("\t" + fill(blur, stopExprOf(mi, e.gen, w.insts, w.node), "") + "\n")
		}
		if len(stops) > 0 {
			b.WriteString("\t" + setFocus("0", "1") + "\n")
		}
		if len(e.appearLines(movers)) > 0 {
			// Bubble Tea draws the first frame before any message: it draws
			// the blocks that appear from somewhere there already.
			b.WriteString("\tm.appear()\n")
		}
		b.WriteString("\treturn m\n}\n\n")
	}
	if f := initFunc(mi, "the screen"); f != "" {
		b.WriteString(f + "\n")
		sg.init = true
	}

	// Update.
	sg.keys = len(keyed) > 0 || len(stops) > 0
	sg.focus = len(stops) > 0
	sg.stopsN = len(stops)
	var cases []string
	cases = append(cases, "case tea.WindowSizeMsg:\n\t\tm.width, m.height = msg.Width, msg.Height")
	if sg.keys {
		cases = append(cases, "case tea.KeyPressMsg:\n\t\tm, cmd = m.keyPress(msg)")
	}
	if len(stops) > 0 {
		cases = append(cases, "case tea.PasteMsg:\n\t\tm, cmd = m.updateFocused(msg)")
	}
	if replyCases := e.replyCases(mi, e.base, nil, ""); len(replyCases) > 0 {
		cases = append(cases, "case "+declTok("reply")+":\n\t\tm, cmd = m.takeReply(msg)")
		sg.takeReply = fmt.Sprintf("// takeReply passes a widget the reply its command answered with, by the\n// address its command was wrapped with (see "+declTok("routed")+"), wherever\n// the keyboard is. A reply whose address has no case here is dropped: it\n// was not meant for this screen.\nfunc (m %[1]s) takeReply(msg %[2]s) (%[1]s, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch msg.to {\n\t%[3]s\n\t}\n\treturn m, cmd\n}\n\n",
			t, declTok("reply"), strings.Join(replyCases, "\n\t"))
	}
	// The mouse wheel scrolls the widget that has the keyboard.
	var wheelCases []string
	for i, st := range stops {
		wh := st.kind.Widget.impl.wheel()
		if wh == nil {
			continue
		}
		expr := stopExpr(st)
		c := fmt.Sprintf("case %d:\n", i)
		if wh.native {
			c += expr + ", cmd = " + expr + ".Update(msg)"
			for _, a := range e.afterUpdate(st.node, expr) {
				c += "\n" + a
			}
		} else {
			c += "switch msg.Button {\ncase tea.MouseWheelUp:\n" + fill(wh.up, expr, "") + "\ncase tea.MouseWheelDown:\n" + fill(wh.down, expr, "") + "\n}"
		}
		wheelCases = append(wheelCases, c)
	}
	sg.wheel = len(wheelCases) > 0
	// The messages that fire events (a timer's timeout) run their bindings.
	var msgTypes []string
	byType := map[string][]eventBinding{}
	for _, ev := range evs {
		if ev.ev.trigger != onMsg {
			continue
		}
		if byType[ev.ev.msgType] == nil {
			msgTypes = append(msgTypes, ev.ev.msgType)
		}
		byType[ev.ev.msgType] = append(byType[ev.ev.msgType], ev)
	}
	for _, typ := range msgTypes {
		var lines []string
		for _, ev := range byType[typ] {
			if !firstOfEvent(byType[typ], ev) {
				continue
			}
			group := sameEvent(byType[typ], ev)
			lines = append(lines, "// "+e.eventSentences(group)+"\n"+fill(ev.ev.guard(""), stopExprOf(mi, e.gen, ev.insts, ev.node), "")+" {\n"+
				e.actionsReturn(s, group, handlerName, "", "", toggle)+"\n}")
		}
		cases = append(cases, "case "+typ+":\n"+strings.Join(lines, "\n"))
	}
	if len(movers) > 0 {
		cases = append(cases, "case frameMsg:\n\t\tm, cmd = m.frame(msg)")
	}
	if len(mi.updates) > 0 {
		cases = append(cases, "default:\n\t\tm, cmd = m.updateAll(msg)")
	}
	// The events of a widget's state (a form completed) compare it before and
	// after the message, so that each fires once.
	var before, edges []string
	was := map[string]string{}
	locals := map[string]bool{"m": true, "msg": true, "cmd": true, "next": true}
	var edgeEvs []eventBinding
	for _, ev := range evs {
		if ev.ev.trigger == onEdge && wired(ev.b.b) {
			edgeEvs = append(edgeEvs, ev)
		}
	}
	for _, ev := range edgeEvs {
		if !firstOfEvent(edgeEvs, ev) {
			continue
		}
		group := sameEvent(edgeEvs, ev)
		expr := stopExprOf(mi, e.gen, ev.insts, ev.node)
		state := fill(ev.ev.stateCode, expr, "")
		v, ok := was[state]
		if !ok {
			v = unique(localName(lowerCamel(strings.TrimPrefix(expr, "m."), "widget")+"Was", "state"), locals)
			was[state] = v
			before = append(before, v+" := "+state)
		}
		args := ""
		if ev.ev.argCode != "" {
			args = fill(ev.ev.argCode, expr, "")
		}
		edges = append(edges, "// "+e.eventSentences(group)+"\nif "+ev.ev.edgeCode(v, state)+" {\n"+e.actionsReturn(s, group, handlerName, args, "cmd", toggle)+"\n}")
	}
	switch {
	case len(edges) > 0:
		fmt.Fprintf(&b, "// Update handles a message for the screen. Key presses come from the app\n// while the screen is shown, after the app-wide bindings; every other\n// message reaches every screen. The events of a widget's state follow.\nfunc (m %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {\n\t%[2]s\n\tvar cmd tea.Cmd\n\tswitch msg := msg.(type) {\n\t%[3]s\n\t}\n\t%[4]s\n\treturn m, cmd\n}\n\n",
			t, strings.Join(before, "\n\t"), strings.Join(cases, "\n\t"), strings.Join(edges, "\n\t"))
	case len(cases) == 1:
		fmt.Fprintf(&b, "// Update keeps the terminal size: the layout follows it.\nfunc (m %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {\n\tif size, ok := msg.(tea.WindowSizeMsg); ok {\n\t\tm.width, m.height = size.Width, size.Height\n\t}\n\treturn m, nil\n}\n\n", t)
	default:
		fmt.Fprintf(&b, "// Update handles a message for the screen. Key presses come from the app\n// while the screen is shown, after the app-wide bindings; every other\n// message reaches every screen.\nfunc (m %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch msg := msg.(type) {\n\t%[2]s\n\t}\n\treturn m, cmd\n}\n\n", t, strings.Join(cases, "\n\t"))
	}

	// What a handler can do from here.
	other := screens[0].info.Const
	for _, sc := range screens {
		if sc.info.ID != s.ID {
			other = sc.info.Const
			break
		}
	}
	can := []string{e.gen.moveOn(other)}
	for _, o := range s.Overlays {
		if f := toggle[o]; f != "" {
			can = append(can, "m."+f+"() shows or hides the overlay "+e.overlayName(o)+".")
		} else if f := mi.show[o]; f != "" {
			can = append(can, "Set m."+f+" to show or hide the overlay "+e.overlayName(o)+".")
		}
	}
	sg.focusNext = len(stops) > 0 && (e.gen.screenBinds(s, doc.ActionFocusNext) || bindsAction(e.gen.doc.Keys, doc.ActionFocusNext))
	sg.focusPrev = len(stops) > 0 && (e.gen.screenBinds(s, doc.ActionFocusPrev) || bindsAction(e.gen.doc.Keys, doc.ActionFocusPrev))
	if len(stops) > 0 {
		var moves []string
		if sg.focusNext {
			moves = append(moves, "m.focusNext()")
		}
		if sg.focusPrev {
			moves = append(moves, "m.focusPrev()")
		}
		moves = append(moves, setFocus("i", "1"))
		verb := "moves"
		if len(moves) > 1 {
			verb = "move"
		}
		can = append(can, joinWords(moves)+" "+verb+" the keyboard.")
	}

	if sg.keys {
		var body []string
		var bcases []string
		for _, k := range s.Keys {
			if k.Event != nil {
				continue
			}
			c := "case key.Matches(msg, " + keys.name + "." + keys.field[k] + "):\n"
			if (k.Action == doc.ActionFocusNext || k.Action == doc.ActionFocusPrev) && len(stops) == 0 {
				c += "// No widget on this screen takes the keyboard.\n"
			}
			bcases = append(bcases, c+e.actionReturn(s, k, handlerName[k], "", "", toggle))
		}
		// The key that toggles the overlay holding the keyboard closes it,
		// whatever the focused widget does with that key.
		for _, k := range s.Keys {
			if k.Event != nil || k.Action != doc.ActionOverlay {
				continue
			}
			for _, o := range s.Overlays {
				if o.ID != k.Target || toggle[o] == "" || len(stopsIn[o]) == 0 {
					continue
				}
				var holds []string
				for _, i := range stopsIn[o] {
					holds = append(holds, "m.focus == "+strconv.Itoa(i))
				}
				cond := strings.Join(holds, " || ")
				if len(holds) > 1 {
					cond = "(" + cond + ")"
				}
				body = append(body, fmt.Sprintf("// %s closes the overlay %s even while one of its widgets has the keyboard.\n\tif %s && key.Matches(msg, %s.%s) {\n\t\tcmd := m.%s()\n\t\treturn m, cmd\n\t}",
					strings.Join(k.Keys, ", "), e.overlayName(o), cond, keys.name, keys.field[k], toggle[o]))
			}
		}
		// The events a key fires while their widget has the keyboard (enter
		// chooses a list's item): the widget keeps those keys.
		var keyEvs []eventBinding
		for _, ev := range evs {
			if ev.ev.trigger == onKey && ev.stop >= 0 {
				keyEvs = append(keyEvs, ev)
			}
		}
		for _, ev := range keyEvs {
			if !firstOfEvent(keyEvs, ev) {
				continue
			}
			group := sameEvent(keyEvs, ev)
			param, args := "", ""
			for _, g := range group {
				if g.b.b.Action == doc.ActionNone && ev.ev.param != "" {
					param, args = ev.ev.param, ev.ev.param
				}
			}
			body = append(body, fmt.Sprintf("// %s\nif m.focus == %d && key.Matches(msg, %s.%s) {\n%s {\n%s\n}\n}",
				e.eventSentences(group), ev.stop, keys.name, keys.field[ev.b.b],
				fill(ev.ev.guard(param), stopExprOf(mi, e.gen, ev.insts, ev.node), ""),
				e.actionsReturn(s, group, handlerName, args, "", toggle)))
		}
		// takesKey is asked here before the screen's bindings, and by the app
		// before its own.
		sg.quitClaim = e.gen.a.claimsQuit(s)
		sg.takes = len(stops) > 0 && (len(bcases) > 0 || len(e.gen.doc.Keys) > 0 || sg.quitClaim)
		if len(bcases) > 0 {
			sw := "switch {\n\t\t" + strings.Join(bcases, "\n\t\t") + "\n\t\t}"
			if len(stops) > 0 {
				body = append(body, "if !m.takesKey(msg) {\n\t\t"+sw+"\n\t}")
			} else {
				body = append(body, sw)
			}
		}
		if len(stops) > 0 {
			body = append(body, "return m.updateFocused(msg)")
		} else {
			body = append(body, "return m, nil")
		}
		what := "the screen's bindings, then the widget\n// that has the keyboard. The widget keeps the keys it handles itself (see\n// takesKey)."
		if len(stops) == 0 {
			what = "the screen's bindings."
		} else if !sg.takes {
			what = "the widget that has the keyboard."
		}
		fmt.Fprintf(&b, "// keyPress handles a key press: %s\nfunc (m %[2]s) keyPress(msg tea.KeyPressMsg) (%[2]s, tea.Cmd) {\n\t%s\n}\n\n", what, t, strings.Join(body, "\n\t"))
	}
	if len(stops) > 0 {
		var cs []string
		for i, st := range stops {
			c := fmt.Sprintf("case %d:\n\t\t%[2]s, cmd = %[2]s.Update(msg)", i, stopExpr(st))
			for _, a := range e.afterUpdate(st.node, stopExpr(st)) {
				c += "\n\t\t" + a
			}
			if e.gen.hasReplies(st.node) {
				c += "\n\t\tcmd = " + e.gen.replyCall(st.node, e.gen.replyAddr(e.base+"."+strings.TrimPrefix(stopExpr(st), "m."), ""), stopExpr(st), "cmd")
			}
			// The events that follow an update (a file picker's selection).
			var afterEvs []eventBinding
			for _, ev := range evs {
				if ev.ev.trigger == onAfter && ev.stop == i {
					afterEvs = append(afterEvs, ev)
				}
			}
			for _, ev := range afterEvs {
				if !firstOfEvent(afterEvs, ev) {
					continue
				}
				group := sameEvent(afterEvs, ev)
				param, args := "", ""
				for _, g := range group {
					if g.b.b.Action == doc.ActionNone && ev.ev.param != "" {
						param, args = ev.ev.param, ev.ev.param
					}
				}
				c += "\n// " + e.eventSentences(group) + "\n" + fill(ev.ev.guard(param), stopExpr(st), "") + " {\n" +
					e.actionsReturn(s, group, handlerName, args, "cmd", toggle) + "\n}"
			}
			cs = append(cs, c)
		}
		fmt.Fprintf(&b, "// updateFocused passes a message to the widget that has the keyboard.\nfunc (m %[1]s) updateFocused(msg tea.Msg) (%[1]s, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch m.focus {\n\t%s\n\t}\n\treturn m, cmd\n}\n\n", t, strings.Join(cs, "\n\t"))

	}
	if sg.takes {
		var tc []string
		for i, st := range stops {
			var conds []string
			if tw := st.kind.Widget.impl.textWhen(); tw != nil {
				c := "msg.Text != \"\""
				if tw.code != "" {
					c += " && " + fill(tw.code, stopExpr(st), "")
				}
				conds = append(conds, c)
			}
			if c := st.kind.Widget.impl.ownKeys(); c != nil {
				conds = append(conds, "key.Matches(msg, "+e.gen.keyHelper(st.kind)+"("+fill(c.code, stopExpr(st), "")+")...)")
			}
			if c := st.kind.Widget.impl.keyTest(); c != nil {
				conds = append(conds, fill(c.code, stopExpr(st), ""))
			}
			for _, ev := range evs {
				if ev.ev.trigger == onKey && ev.stop == i {
					conds = append(conds, "key.Matches(msg, "+keys.name+"."+keys.field[ev.b.b]+")")
				}
			}
			if len(conds) == 0 {
				conds = []string{"false"}
			}
			tc = append(tc, fmt.Sprintf("case %d:\n\t\treturn %s", i, strings.Join(conds, " ||\n")))
		}
		fmt.Fprintf(&b, "// takesKey reports whether the widget that has the keyboard keeps a key\n// itself: typed text in an input, a key of its own key map (a new line\n// in a text area, a scroll in a viewport) or the key of one of its events.\n// The key bindings get the rest.\nfunc (m %s) takesKey(msg tea.KeyPressMsg) bool {\n\tswitch m.focus {\n\t%s\n\t}\n\treturn false\n}\n\n", t, strings.Join(tc, "\n\t"))
	}
	if len(mi.updates) > 0 {
		fmt.Fprintf(&b, "// updateAll passes a message to every widget: each one keeps only the\n// messages meant for it, such as its spinner ticks and cursor blinks.\nfunc (m %[1]s) updateAll(msg tea.Msg) (%[1]s, tea.Cmd) {\n\t%s\n}\n\n", t, e.updateAllBody(mi, e.base+"."))
	}
	if len(stops) > 0 {
		var blur, cs []string
		for i, st := range stops {
			focus, bl, _ := st.kind.Widget.impl.focusCode()
			// The others lose the keyboard; the one that keeps it is not
			// blurred on the way (a form checks the field it blurs).
			if bl != "" && (conditional || len(stops) > 1) {
				blur = append(blur, fmt.Sprintf("if m.focus != %d {\n\t\t%s\n\t}", i, fill(bl, stopExpr(st), "")))
			}
			if focus != "" {
				if st.kind.Widget.impl.focusCmd() {
					cs = append(cs, fmt.Sprintf("case %d:\n\t\treturn %s", i, fill(focus, stopExpr(st), "")))
				} else {
					cs = append(cs, fmt.Sprintf("case %d:\n\t\t%s", i, fill(focus, stopExpr(st), "")))
				}
			}
		}
		n := len(stops)
		sw := ""
		if len(cs) > 0 {
			sw = "\n\tswitch m.focus {\n\t" + strings.Join(cs, "\n\t") + "\n\t}"
		}
		// The place counting round; with one widget, always 0.
		round := fmt.Sprintf("(i%%%d + %d) %% %d", n, n, n)
		if n == 1 {
			round = "0"
		}
		if conditional {
			loop := fmt.Sprintf("for range %d {\n\t\ti = %s\n\t\tif m.onScreen(i) {\n\t\t\tm.focus = i\n\t\t\tbreak\n\t\t}\n\t\ti += step\n\t}", n, round)
			if n == 1 {
				loop = "if m.onScreen(0) {\n\t\tm.focus = 0\n\t}"
			}
			fmt.Fprintf(&b, "// setFocus gives the keyboard to the widget at place i of the focus order,\n// or to the next one on screen in the direction of step (counting round),\n// and takes it from the others. Widgets in hidden overlays are skipped.\nfunc (m *%s) setFocus(i, step int) tea.Cmd {\n\tm.focus = -1\n\t%s%s%s\n\treturn nil\n}\n\n",
				t, loop, blursAfter(blur), sw)
			var oc []string
			for i, st := range stops {
				if st.overlay != nil && mi.show[st.overlay] != "" {
					oc = append(oc, fmt.Sprintf("case %d:\n\t\treturn m.%s", i, mi.show[st.overlay]))
				}
			}
			fmt.Fprintf(&b, "// onScreen reports whether the widget at place i of the focus order is on\n// screen: widgets in hidden overlays do not take the keyboard.\nfunc (m %s) onScreen(i int) bool {\n\tswitch i {\n\t%s\n\t}\n\treturn true\n}\n\n", t, strings.Join(oc, "\n\t"))
		} else {
			blurs := blursAfter(blur)
			fmt.Fprintf(&b, "// setFocus gives the keyboard to the widget at place i of the focus order\n// (counting round) and takes it from the others.\nfunc (m *%s) setFocus(i int) tea.Cmd {\n\tm.focus = %s%s%s\n\treturn nil\n}\n\n",
				t, round, blurs, sw)
		}
		if sg.focusNext {
			fmt.Fprintf(&b, "// focusNext gives the keyboard to the next widget of the focus order.\nfunc (m *%s) focusNext() tea.Cmd {\n\treturn %s\n}\n\n", t, setFocus("m.focus+1", "1"))
		}
		if sg.focusPrev {
			fmt.Fprintf(&b, "// focusPrev gives the keyboard to the previous widget of the focus order.\nfunc (m *%s) focusPrev() tea.Cmd {\n\treturn %s\n}\n\n", t, setFocus("m.focus-1", "-1"))
		}
	}
	for _, o := range s.Overlays {
		f := toggle[o]
		if f == "" {
			continue
		}
		idx := stopsIn[o]
		if movers := moversIn[o]; len(movers) > 0 {
			// It holds springs: those that appear from somewhere start
			// there as it shows, and what was moving when it hid goes on.
			var appear []string
			for _, mv := range movers {
				if from := mv.node.Motion.From; from != nil {
					appear = append(appear, mv.expr+"."+e.gen.useMotion("Appear")+"("+strconv.Itoa(*from)+")")
				}
			}
			shown := append(append([]string(nil), appear...), "var next tea.Cmd", "if m.moving() {\n\t\t\tnext = m.animate()\n\t\t}")
			comment := fmt.Sprintf("// %s shows or hides the overlay %s. Shown, the blocks in it\n// that appear from somewhere start there", f, e.overlayName(o))
			hide := "return nil"
			if len(idx) > 0 {
				var cases []string
				for _, i := range idx {
					cases = append(cases, strconv.Itoa(i))
				}
				comment += ", and it takes the keyboard; hidden,\n// it gives the keyboard back to the widget that had it before, or to the\n// next one on screen."
				shown = append(shown, "m."+ret[o]+" = m.focus", fmt.Sprintf("return tea.Batch(next, m.setFocus(%d, 1))", idx[0]))
				hide = fmt.Sprintf("switch m.focus {\n\tcase %s:\n\t\tif m.%[2]s < 0 {\n\t\t\treturn m.setFocus(m.focus+1, 1)\n\t\t}\n\t\treturn m.setFocus(m.%[2]s, 1)\n\t}\n\treturn nil", strings.Join(cases, ", "), ret[o])
			} else {
				comment += "."
				shown = append(shown, "return next")
			}
			fmt.Fprintf(&b, "%s\nfunc (m *%s) %s() tea.Cmd {\n\tm.%[4]s = !m.%[4]s\n\tif m.%[4]s {\n\t\t%[5]s\n\t}\n\t%[6]s\n}\n\n",
				comment, t, f, mi.show[o], strings.Join(shown, "\n\t\t"), hide)
			continue
		}
		var cases []string
		for _, i := range idx {
			cases = append(cases, strconv.Itoa(i))
		}
		fmt.Fprintf(&b, "// %s shows or hides the overlay %s. Shown, it takes the keyboard;\n// hidden, it gives the keyboard back to the widget that had it before, or\n// to the next one on screen.\nfunc (m *%s) %s() tea.Cmd {\n\tm.%[5]s = !m.%[5]s\n\tif m.%[5]s {\n\t\tm.%[8]s = m.focus\n\t\treturn m.setFocus(%[6]d, 1)\n\t}\n\tswitch m.focus {\n\tcase %[7]s:\n\t\tif m.%[8]s < 0 {\n\t\t\treturn m.setFocus(m.focus+1, 1)\n\t\t}\n\t\treturn m.setFocus(m.%[8]s, 1)\n\t}\n\treturn nil\n}\n\n",
			f, e.overlayName(o), t, f, mi.show[o], idx[0], strings.Join(cases, ", "), ret[o])
	}
	// The springs of the screen and its loop of frames, and what goes on as
	// the screen shows.
	if e.gen.a.animates(roots...) {
		var rest []restCode
		for _, ev := range evs {
			if ev.ev.trigger != onRest {
				continue
			}
			rest = append(rest, restCode{at: ev.b.b.Event.At, expr: motionExpr(mi, e.gen, ev.insts, ev.node),
				comment: e.eventSentence(ev), stmts: e.actionNext(s, ev.b.b, handlerName[ev.b.b], "", toggle)})
		}
		e.motionMethods(&b, t, allMovers, rest, e.resumeCode(mi, "m"))
		sg.animates = true
	}
	b.WriteString(sg.takeReply)
	if sg.wheel {
		fmt.Fprintf(&b, "// wheel scrolls the widget that has the keyboard with the mouse wheel.\nfunc (m %[1]s) wheel(msg tea.MouseWheelMsg) (%[1]s, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch m.focus {\n\t%s\n\t}\n\treturn m, cmd\n}\n\n", t, strings.Join(wheelCases, "\n\t"))
	}
	for _, k := range handlers {
		fn := handlerName[k]
		if !wired(k) {
			continue
		}
		if ev, ok := eventOf[k]; ok {
			params, comment := "", fmt.Sprintf("// %s runs on the event binding %q: %s.\n// It does nothing yet: this is the place for your code.", fn, k.Name, e.eventWhat(ev))
			if ev.ev.param != "" {
				typ := ev.ev.typ
				if ev.ev.paramOf != nil {
					typ = ev.ev.paramOf(props{node: ev.node, kind: ev.kind})
				}
				params = ev.ev.param + " " + typ
				comment += fmt.Sprintf("\n// %s is %s.", ev.ev.param, ev.ev.spec.Value)
			}
			for _, line := range can {
				comment += "\n// " + line
			}
			fmt.Fprintf(&b, "%s\nfunc (m %[2]s) %[3]s(%[4]s) (%[2]s, tea.Cmd) {\n\treturn m, nil\n}\n\n", comment, t, fn, params)
			continue
		}
		fmt.Fprintf(&b, "%s\nfunc (m %[2]s) %[3]s() (%[2]s, tea.Cmd) {\n\treturn m, nil\n}\n\n", handlerComment(fn, k, "on this screen", can), t, fn)
	}
	if sg.sized {
		fmt.Fprintf(&b, "// resize gives the widgets that fill space their size at the terminal\n// size. The app calls it while the screen is shown, after each message.\nfunc (m *%s) resize() {\n\t%s\n}\n\n", t, strings.Join(resize, "\n\t"))
	}
	fmt.Fprintf(&b, "// View draws the screen at the current terminal size.\nfunc (m %s) View() string {\n\t%s\n}\n", t, strings.Join(lines, "\n\t"))
	sg.body = b.String()
	return sg
}

// overlayName names an overlay for comments.
func (e *Emitter) overlayName(o *doc.Node) string {
	if o.Name != "" {
		return strconv.Quote(o.Name)
	}
	return e.ident(o)
}

// recordWidgets records the Go expression of every widget of a screen from
// the app value a, for the tests.
func (e *Emitter) recordWidgets(s *doc.Screen, mi *modelInfo) {
	var walk func(model *modelInfo, expr string, insts []string)
	walk = func(model *modelInfo, expr string, insts []string) {
		for _, n := range model.nodes {
			f := expr + "." + model.field[n]
			if n.Kind == "instance" {
				walk(e.gen.compModel[instanceRef(n)], f, append(append([]string(nil), insts...), n.ID))
				continue
			}
			e.gen.widgets[s.ID+" "+doc.FocusPath(insts, n.ID)] = widgetRef{kind: n.Kind, expr: f}
		}
	}
	walk(mi, "\x00", nil)
}

// mainFile writes main.go: the app model, which shows one screen at a time
// and moves between them, the messages that move between screens, and main.
func (g *generator) mainFile(design string, screens []*screenGen, km *keyMaps) (string, error) {
	members := map[string]bool{}
	for _, m := range []string{"current", "history", "Init", "Update", "View", "keyPress", "updateScreen", "takesKey", "resize", "show", "back", "wheel", "shown", "frame"} {
		members[m] = true
	}
	var handlers []*doc.Binding
	handlerName := map[*doc.Binding]string{}
	for _, b := range g.doc.Keys {
		if b.Action == doc.ActionNone {
			handlers = append(handlers, b)
			handlerName[b] = unique(localName(lowerCamel(b.Name, "key"), "key"), members)
		}
	}
	for _, s := range screens {
		s.field = unique(localName(s.base, "screen"), members)
	}
	for k, v := range g.widgets {
		v.expr = strings.Replace(v.expr, "\x00", "a."+screenFieldOf(screens, strings.SplitN(k, " ", 2)[0]), 1)
		g.widgets[k] = v
	}
	anyTakes, anySized, anyWheel, quitClaim, animates := false, false, false, false, false
	for _, s := range screens {
		anyTakes = anyTakes || s.takes
		anySized = anySized || s.sized
		anyWheel = anyWheel || s.wheel
		quitClaim = quitClaim || s.quitClaim
		animates = animates || s.animates
	}
	// What moves: springs (frames of the app's own), progress bars (frames
	// of Bubbles'), or both.
	springs, bars := false, false
	for _, s := range screens {
		springs = springs || e0springs(g, s.s)
	}
	for _, s := range screens {
		bars = bars || s.animates && g.barsOn(s.s)
	}

	var b strings.Builder
	if km.app != nil {
		b.WriteString(km.app.decl("that work on every screen", nil) + "\n")
	}

	b.WriteString("// screenID names a screen of the app.\ntype screenID int\n\n// The screens of the app.\nconst (\n")
	for i, s := range screens {
		if i == 0 {
			fmt.Fprintf(&b, "\t%s screenID = iota\n", s.info.Const)
		} else {
			fmt.Fprintf(&b, "\t%s\n", s.info.Const)
		}
	}
	b.WriteString(")\n\n")
	b.WriteString("// showScreenMsg asks the app to show a screen.\ntype showScreenMsg struct{ screen screenID }\n\n// backMsg asks the app to show the screen shown before.\ntype backMsg struct{}\n\n")
	// The commands that send them: part of the program's API for your
	// handlers whenever there is another screen to go to, used by the
	// bindings or not (then marked for the linter).
	if g.hasNav(doc.ActionScreen) {
		g.declNames["showScreen"] = "showScreen"
		b.WriteString(`// showScreen returns the command that shows a screen. Return it from your
// code, as in "return m, showScreen(` + screens[len(screens)-1].info.Const + `)".
` + g.forHandlers(doc.ActionScreen) + `func showScreen(s screenID) tea.Cmd {
	return func() tea.Msg { return showScreenMsg{screen: s} }
}

`)
	}
	if g.hasNav(doc.ActionBack) {
		g.declNames["goBack"] = "goBack"
		b.WriteString(`// goBack is the command that shows the screen shown before. Return it from
// your code, as in "return m, goBack".
` + g.forHandlers(doc.ActionBack) + `func goBack() tea.Msg {
	return backMsg{}
}

`)
	}

	if springs {
		g.useMotion("FrameRate")
		b.WriteString(`// frameMsg is the next frame of the springs of a screen: loop tells the
// screen's current loop of frames from one it left (see animate).
type frameMsg struct {
	screen screenID
	loop   int
}

// nextFrame is the command that asks for the next frame of the springs of a
// screen, a frame from now.
func nextFrame(s screenID, loop int) tea.Cmd {
	return tea.Tick(time.Second/` + g.motionUsed["FrameRate"] + `, func(time.Time) tea.Msg {
		return frameMsg{screen: s, loop: loop}
	})
}

`)
	}
	if animates {
		g.declNames["started"] = "started"
		b.WriteString(`// startedMsg tells the app that the program started: the screen it shows is
// shown for the first time.
type startedMsg struct{}

// started is the command that tells the app the program started.
func started() tea.Msg {
	return startedMsg{}
}

`)
	}
	b.WriteString("// app shows one screen at a time. Key presses and pastes go to the screen\n// shown, after the key bindings; every other message goes to every screen,\n// so that each keeps the terminal size and its spinners keep turning.\ntype app struct {\n\tcurrent screenID   // the screen shown\n\thistory []screenID // the screens shown before, the last one first to come back\n\n")
	for _, s := range screens {
		fmt.Fprintf(&b, "\t%s %s\n", s.field, s.info.Type)
	}
	b.WriteString("}\n\n")
	var inits []string
	fields := []string{"current: start"}
	for _, s := range screens {
		fields = append(fields, s.field+": "+s.info.New+"()")
		if s.init {
			inits = append(inits, "a."+s.field+".Init()")
		}
	}
	if anySized {
		// Bubble Tea draws the first frame before any message, the terminal
		// size included: the start screen is laid out at 80x24 for it.
		fmt.Fprintf(&b, "// newApp returns the app on its start screen, laid out for the first frame\n// (Bubble Tea draws it before any message).\nfunc newApp(start screenID) app {\n\ta := app{\n\t\t%s,\n\t}\n\ta.resize()\n\treturn a\n}\n\n", strings.Join(fields, ",\n\t\t"))
	} else {
		fmt.Fprintf(&b, "// newApp returns the app on its start screen.\nfunc newApp(start screenID) app {\n\treturn app{\n\t\t%s,\n\t}\n}\n\n", strings.Join(fields, ",\n\t\t"))
	}
	if animates {
		inits = append(inits, "started")
		fmt.Fprintf(&b, "// Init starts what the screens need, and tells the app the program\n// started: what moves on the first screen starts there.\nfunc (a app) Init() tea.Cmd {\n\treturn %s\n}\n\n", batchOf(inits))
		inits = nil
	}
	switch {
	case animates:
	case len(inits) == 0:
		b.WriteString("// Init starts nothing: no screen has a spinner or a blinking cursor.\nfunc (a app) Init() tea.Cmd {\n\treturn nil\n}\n\n")
	case len(inits) == 1:
		fmt.Fprintf(&b, "// Init starts what the screens need.\nfunc (a app) Init() tea.Cmd {\n\treturn %s\n}\n\n", inits[0])
	default:
		fmt.Fprintf(&b, "// Init starts what the screens need.\nfunc (a app) Init() tea.Cmd {\n\treturn tea.Batch(%s)\n}\n\n", strings.Join(inits, ", "))
	}

	// Update.
	var all string
	if len(screens) == 1 {
		all = fmt.Sprintf("a.%[1]s, cmd = a.%[1]s.Update(msg)", screens[0].field)
	} else {
		lines := []string{fmt.Sprintf("cmds := make([]tea.Cmd, %d)", len(screens))}
		for i, s := range screens {
			lines = append(lines, fmt.Sprintf("a.%[1]s, cmds[%[2]d] = a.%[1]s.Update(msg)", s.field, i))
		}
		lines = append(lines, "cmd = tea.Batch(cmds...)")
		all = strings.Join(lines, "\n\t\t")
	}
	wheelCase := ""
	if anyWheel {
		wheelCase = "\n\tcase tea.MouseWheelMsg:\n\t\ta, cmd = a.wheel(msg)"
	}
	resizeCall := ""
	if anySized {
		resizeCall = "\ta.resize()\n"
	}
	moves := "\n\tcase showScreenMsg:\n\t\ta = a.show(msg.screen)\n\tcase backMsg:\n\t\ta = a.back()"
	if animates {
		var frames []string
		if springs {
			frames = append(frames, "frameMsg")
		}
		if bars {
			frames = append(frames, "progress.FrameMsg")
		}
		moves = "\n\tcase showScreenMsg:\n\t\ta, cmd = a.show(msg.screen)\n\tcase backMsg:\n\t\ta, cmd = a.back()\n\tcase startedMsg:\n\t\ta, cmd = a.shown()\n\tcase " + strings.Join(frames, ", ") + ":\n\t\t// Only the screen shown moves: a frame of another one is dropped.\n\t\ta, cmd = a.frame(msg)"
	}
	fmt.Fprintf(&b, `// Update passes key presses and pastes to the screen shown, after the key
// bindings, moves between screens, and passes every other message to every
// screen.
func (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		a, cmd = a.keyPress(msg)
	case %s:
		a, cmd = a.updateScreen(msg)%s%s
	default:
		%s
	}
%s	return a, cmd
}

`, "tea.PasteMsg", wheelCase, moves, all, resizeCall)

	// keyPress
	var body []string
	if !bindsKey(g.doc.Keys, quitKey) {
		cond := "k.String() == " + strconv.Quote(quitKey)
		for _, s := range screens {
			if s.ctrlC {
				cond += " && a.current != " + s.info.Const
			}
		}
		why := "// " + quitKey + " quits when no key binding takes it, so that the program\n\t// can always be left."
		if quitClaim {
			cond += " && !a.takesKey(k)"
			why = "// " + quitKey + " quits when no key binding takes it and the widget that has\n\t// the keyboard does not (a form whose abort key it is), so that the\n\t// program can always be left."
		}
		body = append(body, why+"\n\tif "+cond+" {\n\t\treturn a, tea.Quit\n\t}")
	}
	var appCases []string
	if km.app != nil {
		for _, k := range g.doc.Keys {
			c := "case key.Matches(k, appKeys." + km.app.field[k] + "):\n\t\t\t"
			switch k.Action {
			case doc.ActionQuit:
				c += "return a, tea.Quit"
			case doc.ActionBack:
				c += "return a, goBack"
			case doc.ActionScreen:
				c += "return a, showScreen(" + screenConstOf(screens, k.Target) + ")"
			case doc.ActionFocusNext, doc.ActionFocusPrev:
				fn := "focusNext"
				if k.Action == doc.ActionFocusPrev {
					fn = "focusPrev"
				}
				var cs []string
				for _, s := range screens {
					if s.focus {
						cs = append(cs, fmt.Sprintf("case %s:\n\t\t\t\tcmd = a.%s.%s()", s.info.Const, s.field, fn))
					}
				}
				if len(cs) == 0 {
					c += "return a, nil"
				} else {
					c += "var cmd tea.Cmd\n\t\t\tswitch a.current {\n\t\t\t" + strings.Join(cs, "\n\t\t\t") + "\n\t\t\t}\n\t\t\treturn a, cmd"
				}
			case doc.ActionNone:
				c += "return a." + handlerName[k] + "()"
			}
			appCases = append(appCases, c)
		}
	}
	if len(appCases) > 0 {
		sw := "switch {\n\t\t" + strings.Join(appCases, "\n\t\t") + "\n\t\t}"
		if anyTakes {
			body = append(body, "if !a.takesKey(k) {\n\t\t"+sw+"\n\t}")
		} else {
			body = append(body, sw)
		}
	}
	body = append(body, "return a.updateScreen(k)")
	fmt.Fprintf(&b, "// keyPress handles a key press: the app-wide bindings, unless the widget\n// that has the keyboard keeps the key, then the screen shown.\nfunc (a app) keyPress(k tea.KeyPressMsg) (app, tea.Cmd) {\n\t%s\n}\n\n", strings.Join(body, "\n\t"))

	var pass []string
	for _, s := range screens {
		if s.keys {
			pass = append(pass, fmt.Sprintf("case %s:\n\t\ta.%[2]s, cmd = a.%[2]s.Update(msg)", s.info.Const, s.field))
		}
	}
	if len(pass) > 0 {
		fmt.Fprintf(&b, "// updateScreen passes a key press or a paste to the screen shown.\nfunc (a app) updateScreen(msg tea.Msg) (app, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch a.current {\n\t%s\n\t}\n\treturn a, cmd\n}\n\n", strings.Join(pass, "\n\t"))
	} else {
		b.WriteString("// updateScreen passes a key press or a paste to the screen shown: no\n// screen takes them yet.\nfunc (a app) updateScreen(tea.Msg) (app, tea.Cmd) {\n\treturn a, nil\n}\n\n")
	}
	if anyTakes && (len(appCases) > 0 || quitClaim) {
		var cs []string
		for _, s := range screens {
			if s.takes {
				cs = append(cs, fmt.Sprintf("case %s:\n\t\treturn a.%s.takesKey(k)", s.info.Const, s.field))
			}
		}
		fmt.Fprintf(&b, "// takesKey reports whether the widget that has the keyboard on the screen\n// shown keeps a key itself (typed text, or a key of its own key map).\nfunc (a app) takesKey(k tea.KeyPressMsg) bool {\n\tswitch a.current {\n\t%s\n\t}\n\treturn false\n}\n\n", strings.Join(cs, "\n\t"))
	}
	if anySized {
		var cs []string
		for _, s := range screens {
			if s.sized {
				cs = append(cs, fmt.Sprintf("case %s:\n\t\ta.%s.resize()", s.info.Const, s.field))
			}
		}
		fmt.Fprintf(&b, "// resize gives the widgets of the screen shown their size: a screen is\n// laid out while it is shown.\nfunc (a *app) resize() {\n\tswitch a.current {\n\t%s\n\t}\n}\n\n", strings.Join(cs, "\n\t"))
	}
	if anyWheel {
		var cs []string
		for _, s := range screens {
			if s.wheel {
				cs = append(cs, fmt.Sprintf("case %s:\n\t\ta.%[2]s, cmd = a.%[2]s.wheel(msg)", s.info.Const, s.field))
			}
		}
		fmt.Fprintf(&b, "// wheel passes a turn of the mouse wheel to the screen shown, if it scrolls.\nfunc (a app) wheel(msg tea.MouseWheelMsg) (app, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch a.current {\n\t%s\n\t}\n\treturn a, cmd\n}\n\n", strings.Join(cs, "\n\t"))
	}
	can := []string{g.moveOn(screens[0].info.Const)}
	for _, k := range handlers {
		fn := handlerName[k]
		fmt.Fprintf(&b, "%s\nfunc (a app) %s() (app, tea.Cmd) {\n\treturn a, nil\n}\n\n", handlerComment(fn, k, "on any screen", can), fn)
	}

	// View
	// The mouse is on while the screen shown scrolls with the wheel: on the
	// other screens the terminal keeps it, to select text.
	mouse := ""
	var wheelScreens []string
	for _, s := range screens {
		if s.wheel {
			wheelScreens = append(wheelScreens, s.info.Const)
		}
	}
	const turnOn = "// The mouse wheel scrolls lists, tables and viewports. While the program\n\t// has the mouse, most terminals select text with shift held down.\n\t"
	switch {
	case len(wheelScreens) == 0:
	case len(wheelScreens) == len(screens):
		mouse = "\n\t" + turnOn + "v.MouseMode = tea.MouseModeCellMotion"
	default:
		var conds []string
		for _, w := range wheelScreens {
			conds = append(conds, "a.current == "+w)
		}
		mouse = "\n\t// The mouse wheel scrolls the lists, tables and viewports of these screens;\n\t// on the others the terminal keeps the mouse. While the program has it,\n\t// most terminals select text with shift held down.\n\tif " +
			strings.Join(conds, " || ") + " {\n\t\tv.MouseMode = tea.MouseModeCellMotion\n\t}"
	}
	if len(screens) == 1 {
		fmt.Fprintf(&b, "func (a app) View() tea.View {\n\tv := tea.NewView(a.%s.View())\n\tv.AltScreen = true%s\n\treturn v\n}\n\n", screens[0].field, mouse)
	} else {
		var cs []string
		for _, s := range screens {
			cs = append(cs, fmt.Sprintf("case %s:\n\t\tcontent = a.%s.View()", s.info.Const, s.field))
		}
		fmt.Fprintf(&b, "func (a app) View() tea.View {\n\tvar content string\n\tswitch a.current {\n\t%s\n\t}\n\tv := tea.NewView(content)\n\tv.AltScreen = true%s\n\treturn v\n}\n\n", strings.Join(cs, "\n\t"), mouse)
	}
	if animates {
		b.WriteString("// show shows a screen, and keeps the one it leaves for back.\nfunc (a app) show(s screenID) (app, tea.Cmd) {\n\tif s == a.current {\n\t\treturn a, nil\n\t}\n\ta.history = append(a.history, a.current)\n\ta.current = s\n\treturn a.shown()\n}\n\n")
		b.WriteString("// back shows the screen shown before the current one, if any.\nfunc (a app) back() (app, tea.Cmd) {\n\tn := len(a.history)\n\tif n == 0 {\n\t\treturn a, nil\n\t}\n\ta.current, a.history = a.history[n-1], a.history[:n-1]\n\treturn a.shown()\n}\n\n")
		var cs, fs []string
		for _, s := range screens {
			if s.animates {
				cs = append(cs, fmt.Sprintf("case %s:\n\t\ta.%[2]s, cmd = a.%[2]s.shown()", s.info.Const, s.field))
				fs = append(fs, fmt.Sprintf("case %s:\n\t\ta.%[2]s, cmd = a.%[2]s.Update(msg)", s.info.Const, s.field))
			}
		}
		fmt.Fprintf(&b, "// shown tells the screen shown that it is: what appears there starts, and\n// what was moving when it was left goes on.\nfunc (a app) shown() (app, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch a.current {\n\t%s\n\t}\n\treturn a, cmd\n}\n\n", strings.Join(cs, "\n\t"))
		fmt.Fprintf(&b, "// frame passes a frame to the screen shown: the others do not move, and\n// what moves there goes on when they show again.\nfunc (a app) frame(msg tea.Msg) (app, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch a.current {\n\t%s\n\t}\n\treturn a, cmd\n}\n\n", strings.Join(fs, "\n\t"))
	} else {
		b.WriteString("// show shows a screen, and keeps the one it leaves for back.\nfunc (a app) show(s screenID) app {\n\tif s != a.current {\n\t\ta.history = append(a.history, a.current)\n\t\ta.current = s\n\t}\n\treturn a\n}\n\n")
		b.WriteString("// back shows the screen shown before the current one, if any.\nfunc (a app) back() app {\n\tif n := len(a.history); n > 0 {\n\t\ta.current, a.history = a.history[n-1], a.history[:n-1]\n\t}\n\treturn a\n}\n\n")
	}

	// The key lists of the widgets that keep keys.
	for _, k := range g.keyKinds {
		c := k.Widget.impl.ownKeys()
		var items []string
		for _, f := range c.fields {
			items = append(items, "k."+f)
		}
		name := g.keyHelpers[k.Name]
		fmt.Fprintf(&b, "// %s lists the keys a %s handles itself: while it has the keyboard,\n// they go to it before the key bindings.\nfunc %s(k %s) []key.Binding {\n\treturn []key.Binding{\n\t\t%s,\n\t}\n}\n\n",
			name, strings.ToLower(k.Label), name, c.typ, strings.Join(items, ",\n\t\t"))
	}

	var flags, names []string
	for _, s := range screens {
		flags = append(flags, fmt.Sprintf("%q: %s,", s.info.Flag, s.info.Const))
		names = append(names, s.info.Flag)
	}
	fmt.Fprintf(&b, "// screenFlags are the names -screen takes.\nvar screenFlags = map[string]screenID{\n\t%s\n}\n\n", strings.Join(flags, "\n\t"))
	fmt.Fprintf(&b, `func main() {
	name := flag.String("screen", %q, "screen to start on: %s")
	flag.Parse()
	start, ok := screenFlags[*name]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown screen %%q (have: %s)\n", *name)
		os.Exit(2)
	}
	if _, err := tea.NewProgram(newApp(start)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
`, screens[0].info.Flag, strings.Join(names, ", "), strings.Join(names, ", "))
	return goFile(design, b.String())
}

func screenConstOf(screens []*screenGen, id string) string {
	for _, s := range screens {
		if s.s.ID == id {
			return s.info.Const
		}
	}
	return ""
}

func screenFieldOf(screens []*screenGen, id string) string {
	for _, s := range screens {
		if s.s.ID == id {
			return s.field
		}
	}
	return ""
}

// stopExprOf is the Go expression of a widget of a screen model, through
// the stateful components that lead to it.
func stopExprOf(mi *modelInfo, g *generator, insts []*doc.Node, n *doc.Node) string {
	path := "m"
	model := mi
	for _, in := range insts {
		path += "." + model.field[in]
		model = g.compModel[instanceRef(in)]
	}
	return path + "." + model.field[n]
}

// eventWhat says what fires an event binding: "the item of the list "Files"
// is chosen (enter)".
func (e *Emitter) eventWhat(ev eventBinding) string {
	if ev.ev.trigger == onRest {
		name := e.nameOfNode(ev.node)
		if ev.node.Name == "" {
			name = motionExpr(e.model, e.gen, ev.insts, ev.node)
		}
		return "the block " + name + " " + restWhat(ev.b.b.Event.At)
	}
	// An unnamed widget is named by its field (through the instances that
	// hold it), which the code has.
	name := e.nameOfNode(ev.node)
	if ev.node.Name == "" {
		name = stopExprOf(e.model, e.gen, ev.insts, ev.node)
	}
	what := strings.ToLower(ev.ev.spec.Label) + " in the " + strings.ToLower(ev.kind.Label) + " " + name
	if len(ev.ev.spec.Keys) > 0 {
		what += " (" + strings.Join(ev.ev.spec.Keys, ", ") + ")"
	}
	return what
}

// eventSentence is the comment over the code that fires an event binding.
func (e *Emitter) eventSentence(ev eventBinding) string {
	return upperFirst(e.eventWhat(ev)) + ": the event binding " + strconv.Quote(ev.b.b.Name) + "."
}

// actionReturn writes the statements that run a binding's action on a
// screen model and return: the handler (called with args) for your own
// code. With prior set, the command returned batches prior's first.
func (e *Emitter) actionReturn(s *doc.Screen, b *doc.Binding, handler, args, prior string, toggle map[*doc.Node]string) string {
	ret := func(cmd string) string {
		switch {
		case prior == "":
			return "return m, " + cmd
		case cmd == "nil":
			return "return m, " + prior
		}
		return "return m, tea.Batch(" + prior + ", " + cmd + ")"
	}
	call := func(method string) string {
		return "next := m." + method + "()\n" + ret("next")
	}
	switch b.Action {
	case doc.ActionFocusNext, doc.ActionFocusPrev:
		if len(e.gen.a.focusOrder(s)) == 0 {
			return ret("nil")
		}
		if b.Action == doc.ActionFocusNext {
			return call("focusNext")
		}
		return call("focusPrev")
	case doc.ActionOverlay:
		for _, o := range s.Overlays {
			if o.ID != b.Target {
				continue
			}
			if f := toggle[o]; f != "" {
				return call(f)
			}
			f := e.model.show[o]
			return "m." + f + " = !m." + f + "\n" + ret("nil")
		}
	case doc.ActionScreen:
		return ret("showScreen(" + e.gen.screenConsts[b.Target] + ")")
	case doc.ActionBack:
		return ret("goBack")
	case doc.ActionQuit:
		return ret("tea.Quit")
	case doc.ActionWidget:
		n, insts := resolveWidget(e.gen.reg, e.gen.doc, s, b.Target)
		k := e.gen.reg.Kind(n.Kind)
		expr := stopExprOf(e.model, e.gen, insts, n)
		stmts, cmd := k.Widget.verb(b.Verb).code(props{node: n, kind: k}, b)
		var out []string
		for _, st := range stmts {
			out = append(out, fill(st, expr, ""))
		}
		cmd = fill(cmd, expr, "")
		if e.gen.hasReplies(n) {
			cmd = e.gen.replyCall(n, e.gen.replyAddr(e.base+"."+strings.TrimPrefix(expr, "m."), ""), expr, cmd)
		}
		return strings.Join(append(out, ret(cmd)), "\n")
	case doc.ActionAnimate:
		stmts, cmd := e.animateStmts(s, b)
		return strings.Join(append(stmts, "next := "+cmd, ret("next")), "\n")
	case doc.ActionNone:
		if prior == "" {
			return "return m." + handler + "(" + args + ")"
		}
		return "var next tea.Cmd\nm, next = m." + handler + "(" + args + ")\n" + ret("next")
	}
	return ret("nil")
}

// actionNext writes the statements that run a binding's action on a
// screen model and set next to its command, without returning: the events
// of springs that came to rest in one frame each run theirs.
func (e *Emitter) actionNext(s *doc.Screen, b *doc.Binding, handler, args string, toggle map[*doc.Node]string) string {
	switch b.Action {
	case doc.ActionFocusNext, doc.ActionFocusPrev:
		if len(e.gen.a.focusOrder(s)) == 0 {
			return "// No widget on this screen takes the keyboard."
		}
		if b.Action == doc.ActionFocusNext {
			return "next = m.focusNext()"
		}
		return "next = m.focusPrev()"
	case doc.ActionOverlay:
		for _, o := range s.Overlays {
			if o.ID != b.Target {
				continue
			}
			if f := toggle[o]; f != "" {
				return "next = m." + f + "()"
			}
			f := e.model.show[o]
			return "m." + f + " = !m." + f
		}
	case doc.ActionScreen:
		return "next = showScreen(" + e.gen.screenConsts[b.Target] + ")"
	case doc.ActionBack:
		return "next = goBack"
	case doc.ActionQuit:
		return "next = tea.Quit"
	case doc.ActionWidget:
		n, insts := resolveWidget(e.gen.reg, e.gen.doc, s, b.Target)
		k := e.gen.reg.Kind(n.Kind)
		expr := stopExprOf(e.model, e.gen, insts, n)
		stmts, cmd := k.Widget.verb(b.Verb).code(props{node: n, kind: k}, b)
		var out []string
		for _, st := range stmts {
			out = append(out, fill(st, expr, ""))
		}
		cmd = fill(cmd, expr, "")
		if e.gen.hasReplies(n) {
			cmd = e.gen.replyCall(n, e.gen.replyAddr(e.base+"."+strings.TrimPrefix(expr, "m."), ""), expr, cmd)
		}
		return strings.Join(append(out, "next = "+cmd), "\n")
	case doc.ActionAnimate:
		stmts, cmd := e.animateStmts(s, b)
		return strings.Join(append(stmts, "next = "+cmd), "\n")
	case doc.ActionNone:
		return "m, next = m." + handler + "(" + args + ")"
	}
	return ""
}

// sameEvent are the bindings of evs on the event of ev, in document order:
// an event may have several, which run together, in that order.
func sameEvent(evs []eventBinding, ev eventBinding) []eventBinding {
	var out []eventBinding
	for _, x := range evs {
		if *x.b.b.Event == *ev.b.b.Event {
			out = append(out, x)
		}
	}
	return out
}

// firstOfEvent reports whether ev is the first binding of its event in evs:
// the code that fires an event is written there, for all of its bindings.
func firstOfEvent(evs []eventBinding, ev eventBinding) bool {
	return sameEvent(evs, ev)[0].b.b == ev.b.b
}

// eventSentences is eventSentence for the bindings of one event.
func (e *Emitter) eventSentences(group []eventBinding) string {
	if len(group) == 1 {
		return e.eventSentence(group[0])
	}
	var names []string
	for _, ev := range group {
		names = append(names, strconv.Quote(ev.b.b.Name))
	}
	return upperFirst(e.eventWhat(group[0])) + ": the event bindings " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + ", in this order."
}

// actionsReturn is actionReturn for the bindings of one event: each
// binding's action in turn, then their commands together, in that order
// (after prior's).
func (e *Emitter) actionsReturn(s *doc.Screen, group []eventBinding, handlerName map[*doc.Binding]string, args, prior string, toggle map[*doc.Node]string) string {
	if len(group) == 1 {
		a := ""
		if group[0].b.b.Action == doc.ActionNone {
			a = args
		}
		return e.actionReturn(s, group[0].b.b, handlerName[group[0].b.b], a, prior, toggle)
	}
	lines := []string{"var cmds []tea.Cmd"}
	if prior != "" {
		lines = []string{"cmds := []tea.Cmd{" + prior + "}"}
	}
	for _, ev := range group {
		a := ""
		if ev.b.b.Action == doc.ActionNone {
			a = args
		}
		body := nextToCmds(e.actionNext(s, ev.b.b, handlerName[ev.b.b], a, toggle))
		lines = append(lines, "// "+strconv.Quote(ev.b.b.Name)+":\n"+ownScope(body))
	}
	return strings.Join(append(lines, "return m, tea.Batch(cmds...)"), "\n")
}

// ownScope puts statements that declare names in a block of their own, so
// that the actions of one event's bindings, one after the other, do not
// declare a name twice.
func ownScope(stmts string) string {
	if strings.Contains(stmts, ":=") || strings.Contains(stmts, "var ") {
		return "{\n" + stmts + "\n}"
	}
	return stmts
}

// nextToCmds turns the statements of actionNext, which set next, into
// statements that append the command to cmds.
func nextToCmds(stmts string) string {
	lines := strings.Split(stmts, "\n")
	last := lines[len(lines)-1]
	switch {
	case stmts == "" || strings.HasPrefix(last, "//"):
		return stmts
	case strings.HasPrefix(last, "next = "):
		lines[len(lines)-1] = "cmds = append(cmds, " + strings.TrimPrefix(last, "next = ") + ")"
		return strings.Join(lines, "\n")
	case strings.HasPrefix(last, "m, next = "):
		return "var next tea.Cmd\n" + stmts + "\ncmds = append(cmds, next)"
	}
	return stmts
}

// usesAction reports whether a binding of the document, at app or screen
// level, key or event, has an action: the helpers it needs are declared only
// then.
func (g *generator) usesAction(action string) bool {
	if bindsAction(g.doc.Keys, action) {
		return true
	}
	for _, s := range g.doc.Screens {
		if g.screenBinds(s, action) {
			return true
		}
	}
	return false
}

// screenBinds reports whether a binding of a screen that something fires
// (see wiredBindings) has an action.
func (g *generator) screenBinds(s *doc.Screen, action string) bool {
	w := g.wiredBindings(s)
	for _, b := range s.Keys {
		if b.Action == action && w[b] {
			return true
		}
	}
	return false
}

// wiredBindings returns the bindings of a screen something fires: a key
// binding always; an event a message fires always; an event fired by a key
// or by the widget's update only when the widget is in the focus order. The
// others get no code.
func (g *generator) wiredBindings(s *doc.Screen) map[*doc.Binding]bool {
	if w, ok := g.wired[s]; ok {
		return w
	}
	w := map[*doc.Binding]bool{}
	for _, b := range s.Keys {
		w[b] = b.Event == nil
	}
	for _, ev := range g.a.eventBindings(s, g.a.focusOrder(s)) {
		w[ev.b.b] = ev.ev.trigger == onMsg || ev.ev.trigger == onEdge || ev.ev.trigger == onRest || ev.stop >= 0
	}
	g.wired[s] = w
	return w
}

func bindsAction(bs []*doc.Binding, action string) bool {
	for _, b := range bs {
		if b.Action == action {
			return true
		}
	}
	return false
}

// overlayToggled reports whether a binding of a screen shows or hides an
// overlay.
func overlayToggled(s *doc.Screen, id string, wired func(*doc.Binding) bool) bool {
	for _, b := range s.Keys {
		if b.Action == doc.ActionOverlay && b.Target == id && wired(b) {
			return true
		}
	}
	return false
}

// hasNav reports whether the export declares the command of a move
// between screens (showScreen, goBack): when a binding uses it, or when the
// app has another screen to go to, for your handlers.
func (g *generator) hasNav(action string) bool {
	return len(g.doc.Screens) > 1 || g.usesAction(action)
}

// forHandlers is the directive over a move's command that only your
// handlers may call, for golangci-lint's unused check.
func (g *generator) forHandlers(action string) string {
	if g.usesAction(action) {
		return ""
	}
	return "//nolint:unused // for your handlers\n"
}

// moveOn says, in a handler's comment, which commands move on from there.
func (g *generator) moveOn(screen string) string {
	var cmds []string
	if g.hasNav(doc.ActionScreen) {
		cmds = append(cmds, "showScreen("+screen+")")
	}
	if g.hasNav(doc.ActionBack) {
		cmds = append(cmds, "goBack")
	}
	if len(cmds) == 0 {
		return "Return tea.Quit as the command to quit."
	}
	return "Return " + joinWords(append(cmds, "tea.Quit")) + " as the command to move on."
}

// joinWords joins "a", "b" and "c" as "a, b and c" (with "or" for the last
// of the commands to move on).
func joinWords(ws []string) string {
	sep := " and "
	if len(ws) > 0 && ws[len(ws)-1] == "tea.Quit" {
		sep = " or "
	}
	if len(ws) == 1 {
		return ws[0]
	}
	return strings.Join(ws[:len(ws)-1], ", ") + sep + ws[len(ws)-1]
}

// blursAfter is the blur statements of setFocus, each on its line, after
// the focus is set ("" without any).
func blursAfter(blur []string) string {
	if len(blur) == 0 {
		return ""
	}
	return "\n\t" + strings.Join(blur, "\n\t")
}
