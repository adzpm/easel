package core

import (
	"fmt"
	"go/format"
	"strconv"
	"strings"

	"github.com/adzpm/easel/core/doc"
)

// This file writes the models: the screen models, the models of stateful
// components, the key maps and the app in main.go. Their behaviour mirrors
// the runtime in state.go.

// modelInfo names the members of a generated model type: a screen model or
// the model of a component that holds widgets.
type modelInfo struct {
	typ, ctor string
	comp      bool // a component's model: the root's view method is View
	ptr       bool // its layout sizes widgets: view methods take a pointer
	members   map[string]bool
	field     map[*doc.Node]string // widgets and stateful instances
	helper    map[*doc.Node]string // view methods of containers
	nodes     []*doc.Node          // the fields, in document order
	inits     []string             // the commands Init returns
	updates   []*doc.Node          // the fields that take messages other than keys
	show      map[*doc.Node]string // overlay root -> the field that shows it
}

// screenMembers and compMembers are the methods and fixed fields of the
// models, which the names made from blocks must not take.
var (
	screenMembers = []string{"width", "height", "focus", "Init", "Update", "View", "keyPress", "updateFocused", "updateAll",
		"setFocus", "focusNext", "focusPrev", "typing", "layout"}
	compMembers = []string{"Init", "Update", "View", "updateAll", "layout"}
)

// prepareModel names the members of a model before its code is written.
func (e *Emitter) prepareModel(mi *modelInfo, fixed []string, handlers []*doc.Binding, handlerName map[*doc.Binding]string, roots ...*doc.Node) {
	mi.members = map[string]bool{}
	for _, m := range fixed {
		mi.members[m] = true
	}
	mi.field = map[*doc.Node]string{}
	mi.helper = map[*doc.Node]string{}
	mi.show = map[*doc.Node]string{}
	for _, b := range handlers {
		handlerName[b] = unique(localName(lowerCamel(b.Name, "key"), "key"), mi.members)
	}
	for i, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if n.Kind == "instance" {
				return false
			}
			if e.gen.reg.Kind(n.Kind).Container && (!mi.comp || i != 0 || n != r) {
				mi.helper[n] = unique(e.ident(n)+"View", mi.members)
			}
			return true
		})
	}
	for _, n := range e.gen.a.widgetNodes(roots...) {
		mi.field[n] = uniqueField(e.fieldIdent(n), mi.members)
		mi.nodes = append(mi.nodes, n)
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
		p := props{node: n, kind: k}
		e.Import(k.Widget.Package)
		addInit(fill(k.Widget.impl.initCmd(p), "m."+f, ""))
		if k.Widget.impl.updates() {
			mi.updates = append(mi.updates, n)
		}
		ops := k.Widget.impl.setup(p)
		if len(ops) == 1 {
			lines = append(lines, "m."+f+" = "+ops[0])
			continue
		}
		// A widget with settings gets a constructor of its own.
		word := e.kindWord(n)
		name := "new" + upperCamel(e.base) + upperCamel(f)
		if !strings.HasSuffix(strings.ToLower(f), strings.ToLower(word)) {
			name += upperCamel(word)
		}
		fn := e.gen.globalName(name)
		var body []string
		body = append(body, "t := "+ops[0])
		for _, o := range ops[1:] {
			body = append(body, fill(o, "t", ""))
		}
		body = append(body, "return t")
		comment := fmt.Sprintf("// %s returns the %s %s as designed.", fn, strings.ToLower(k.Label), e.nameOf(n))
		e.funcs = append(e.funcs, ordered{e.key(n, 1), comment + "\nfunc " + fn + "() " + k.Widget.Type + " {\n\t" + strings.Join(body, "\n\t") + "\n}"})
		lines = append(lines, "m."+f+" = "+fn+"()")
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
		return fmt.Sprintf("// Init starts what %s needs: spinner ticks, cursor blinks.\nfunc (m %s) Init() tea.Cmd {\n\treturn %s\n}\n", what, mi.typ, mi.inits[0])
	}
	return fmt.Sprintf("// Init starts what %s needs: spinner ticks, cursor blinks.\nfunc (m %s) Init() tea.Cmd {\n\treturn tea.Batch(%s)\n}\n", what, mi.typ, strings.Join(mi.inits, ", "))
}

// updateAllBody writes the statements that pass msg to every field that
// takes messages other than keys, ending with the return.
func updateAllBody(mi *modelInfo) string {
	if len(mi.updates) == 1 {
		f := mi.field[mi.updates[0]]
		return fmt.Sprintf("var cmd tea.Cmd\n\tm.%[1]s, cmd = m.%[1]s.Update(msg)\n\treturn m, cmd", f)
	}
	lines := []string{fmt.Sprintf("cmds := make([]tea.Cmd, %d)", len(mi.updates))}
	for i, n := range mi.updates {
		lines = append(lines, fmt.Sprintf("m.%[1]s, cmds[%[2]d] = m.%[1]s.Update(msg)", mi.field[n], i))
	}
	lines = append(lines, "return m, tea.Batch(cmds...)")
	return strings.Join(lines, "\n\t")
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
	_, mi.ptr = e.gen.a.compState(c.ID)
	recv := "m " + mi.typ
	if mi.ptr {
		recv = "m *" + mi.typ
	}
	e.resetScope(e.gen.compBase[c.ID], recv, c.Root)
	e.model = mi
	e.keys = "appKeys"
	e.prepareModel(mi, compMembers, nil, nil, c.Root)
	ctor := e.setupFields(mi)

	var view string
	if k.Container {
		e.node(c.Root, aw, ah, inherit{}, true)
	} else {
		stmts, expr := e.capture(func() string { return e.node(c.Root, aw, ah, inherit{}, true) })
		comment := fmt.Sprintf("// View renders the component %q", c.Name)
		if len(params) > 0 {
			comment += " in the given " + strings.Join(params, " and ")
		}
		view = comment + ".\n" + e.funcHeader("View", params) + " {\n\t" + strings.Join(append(stmts, "return "+expr), "\n\t") + "\n}"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "// %s is the component %q. Each copy of it on a screen is a field of that\n// screen's model, with widgets of its own.\ntype %s struct {\n", mi.typ, c.Name, mi.typ)
	for _, n := range mi.nodes {
		fmt.Fprintf(&b, "\t%s %s\n", mi.field[n], e.fieldType(n))
	}
	b.WriteString("}\n\n")
	fmt.Fprintf(&b, "// %s returns the component as designed.\nfunc %s() %s {\n\tvar m %s\n\t%s\n\treturn m\n}\n\n", mi.ctor, mi.ctor, mi.typ, mi.typ, strings.Join(ctor, "\n\t"))
	if f := initFunc(mi, "the component"); f != "" {
		b.WriteString(f + "\n")
	}
	if len(mi.updates) > 0 {
		fmt.Fprintf(&b, "// Update passes a message to the component's widgets: each one keeps only\n// the messages meant for it. Keys reach the widget that has the keyboard\n// from the screen, which holds the focus.\nfunc (m %s) Update(msg tea.Msg) (%s, tea.Cmd) {\n\t%s\n}\n\n", mi.typ, mi.typ, updateAllBody(mi))
	}
	if view != "" {
		b.WriteString(view + "\n")
	}
	e.funcs = append(e.funcs, ordered{e.key(c.Root, -1), strings.TrimRight(b.String(), "\n")})
	e.Import("charm.land/bubbletea/v2")
}

// fieldType is the Go type of a model field.
func (e *Emitter) fieldType(n *doc.Node) string {
	if n.Kind == "instance" {
		return e.gen.compModel[instanceRef(n)].typ
	}
	return e.gen.reg.Kind(n.Kind).Widget.Type
}

// keyMap is a generated key map type and its variable.
type keyMap struct {
	typ, name string
	field     map[*doc.Binding]string
	bindings  []*doc.Binding
	help      bool // it implements help.KeyMap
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
	newMap := func(typ, name string, bs []*doc.Binding) *keyMap {
		m := &keyMap{typ: typ, name: name, field: map[*doc.Binding]string{}, bindings: bs}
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
		appHelp = appHelp || helpIn(c.Root)
	}
	for _, s := range screens {
		sc := g.doc.Screen(s.info.ID)
		roots := append([]*doc.Node{sc.Root}, sc.Overlays...)
		if len(sc.Keys) > 0 {
			m := newMap(g.globalName(s.base+"KeyMap"), g.globalName(s.base+"Keys"), sc.Keys)
			m.help = helpIn(roots...)
			km.screen[sc.ID] = m
		} else if helpIn(roots...) {
			appHelp = true
		}
	}
	if len(g.doc.Keys) > 0 || appHelp {
		km.app = newMap("appKeyMap", "appKeys", g.doc.Keys)
		km.app.help = appHelp
	}
	return km
}

// bindingCode is the key.Binding of a binding.
func bindingCode(b *doc.Binding) string {
	keys := make([]string, len(b.Keys))
	for i, k := range b.Keys {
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
			fmt.Fprintf(&b, "\t%s: %s,\n", m.field[k], bindingCode(k))
		}
	}
	b.WriteString("}\n")
	return b.String()
}

// screenGen is what main.go needs to know of a generated screen.
type screenGen struct {
	base   string
	s      *doc.Screen
	info   ExportScreen
	model  *modelInfo
	body   string
	field  string // its field in the app
	init   bool
	typing bool // it has typing()
	focus  bool // it has focusNext and focusPrev
	update bool // its Update does more than keep the size: keys reach it
}

// handlerComment explains a handler method: the place for the developer's
// own code.
func handlerComment(fn string, b *doc.Binding, where string) string {
	return fmt.Sprintf("// %s runs when the key binding %q (%s) is pressed %s.\n// It does nothing yet: this is the place for your code.", fn, b.Name, strings.Join(b.Keys, ", "), where)
}

// screen writes a screen's model and returns it for main.go.
func (e *Emitter) screen(s *doc.Screen, info ExportScreen, km *keyMaps) *screenGen {
	roots := append([]*doc.Node{s.Root}, s.Overlays...)
	mi := &modelInfo{typ: info.Type, ctor: info.New}
	mi.ptr = e.gen.a.screenSized(s)
	recv := "m " + info.Type
	if mi.ptr {
		recv = "m *" + info.Type
	}
	e.resetScope(e.base, recv, roots...)
	e.model = mi
	e.currentComp = ""
	e.Import("charm.land/bubbletea/v2")
	sg := &screenGen{base: e.base, s: s, info: info, model: mi}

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
	toggled := map[string]bool{}
	for _, b := range s.Keys {
		if b.Action == doc.ActionOverlay {
			toggled[b.Target] = true
		}
	}
	for _, o := range s.Overlays {
		if toggled[o.ID] || (props{node: o, kind: e.gen.reg.Kind(o.Kind)}).Bool("hidden") {
			mi.show[o] = unique("show"+upperCamel(e.ident(o)), mi.members)
		}
	}
	ctor := e.setupFields(mi)
	stops := e.gen.a.focusOrder(s)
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

	// The view.
	var lines []string
	stmts, rootExpr := e.capture(func() string { return e.node(s.Root, "m.width", "m.height", inherit{}, true) })
	lines = append(lines, stmts...)
	if len(s.Overlays) == 0 {
		lines = append(lines, "return "+rootExpr)
	} else {
		lines = append(lines, "base := "+rootExpr)
		dynamic := len(mi.show) > 0
		if dynamic {
			lines = append(lines, "layers := []*lipgloss.Layer{lipgloss.NewLayer(base)}")
		}
		layers := []string{"lipgloss.NewLayer(base)"}
		for i, o := range s.Overlays {
			name := e.varName(o)
			ostmts, oexpr := e.capture(func() string { return e.node(o, "m.width", "m.height", inherit{}, false) })
			k := e.gen.reg.Kind(o.Kind)
			p := props{node: o, kind: k}
			x, y := overlayCode(p.String("anchor"), name, p.Int("offsetX"), p.Int("offsetY"))
			layer := fmt.Sprintf("lipgloss.NewLayer(%s).\n\t\t\tX(%s).\n\t\t\tY(%s).\n\t\t\tZ(%d)", name, x, y, i+1)
			if !dynamic {
				lines = append(lines, ostmts...)
				lines = append(lines, name+" := "+oexpr)
				layers = append(layers, layer)
				continue
			}
			block := append(append([]string(nil), ostmts...), name+" := "+oexpr, "layers = append(layers, "+layer+")")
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

	t := info.Type
	var b strings.Builder
	if keys != nil {
		e.Import("charm.land/bubbles/v2/key")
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
		fmt.Fprintf(&b, "\t// focus is the place in the focus order of the widget that has the\n\t// keyboard: %s.\n\tfocus int\n", strings.Join(names, ", "))
	}
	for _, o := range s.Overlays {
		if f := mi.show[o]; f != "" {
			fmt.Fprintf(&b, "\t// %s tells whether the overlay %s is shown.\n\t%s bool\n", f, e.overlayName(o), f)
		}
	}
	if len(mi.nodes) > 0 {
		b.WriteString("\n")
		for _, n := range mi.nodes {
			fmt.Fprintf(&b, "\t%s %s\n", mi.field[n], e.fieldType(n))
		}
	}
	b.WriteString("}\n\n")

	// The constructor.
	init := []string{"width: 80", "height: 24"}
	for _, o := range s.Overlays {
		if f := mi.show[o]; f != "" && !(props{node: o, kind: e.gen.reg.Kind(o.Kind)}).Bool("hidden") {
			init = append(init, f+": true")
		}
	}
	lit := t + "{" + strings.Join(init, ", ") + "}"
	fmt.Fprintf(&b, "// %s returns the screen at 80x24 until the terminal reports its size.\nfunc %s() %s {\n", info.New, info.New, t)
	if len(ctor) == 0 && len(stops) == 0 {
		fmt.Fprintf(&b, "\treturn %s\n}\n\n", lit)
	} else {
		fmt.Fprintf(&b, "\tm := %s\n", lit)
		for _, l := range ctor {
			b.WriteString("\t" + l + "\n")
		}
		if len(stops) > 0 {
			b.WriteString("\tm.setFocus(0)\n")
		}
		b.WriteString("\treturn m\n}\n\n")
	}
	if f := initFunc(mi, "the screen"); f != "" {
		b.WriteString(f + "\n")
		sg.init = true
	}

	// Update.
	var own []*doc.Binding // the bindings the screen handles itself
	for _, k := range s.Keys {
		if !navAction(k.Action) {
			own = append(own, k)
		}
	}
	typing := false
	for _, st := range stops {
		typing = typing || st.kind.Widget.Text
	}
	hasKeys := len(own) > 0 || len(stops) > 0
	sg.typing, sg.focus, sg.update = typing, len(stops) > 0, hasKeys
	var cases []string
	cases = append(cases, "case tea.WindowSizeMsg:\n\t\tm.width, m.height = msg.Width, msg.Height")
	if hasKeys {
		cases = append(cases, "case tea.KeyPressMsg:\n\t\tm, cmd = m.keyPress(msg)")
	}
	if len(stops) > 0 {
		cases = append(cases, "case tea.PasteMsg:\n\t\tm, cmd = m.updateFocused(msg)")
	}
	if len(mi.updates) > 0 {
		cases = append(cases, "default:\n\t\tm, cmd = m.updateAll(msg)")
	}
	if len(cases) == 1 {
		relayout := ""
		if mi.ptr {
			relayout = "\tm.layout()\n"
		}
		fmt.Fprintf(&b, "// Update keeps the terminal size: the layout follows it.\nfunc (m %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {\n\tif size, ok := msg.(tea.WindowSizeMsg); ok {\n\t\tm.width, m.height = size.Width, size.Height\n\t}\n%[2]s\treturn m, nil\n}\n\n", t, relayout)
	} else {
		fmt.Fprintf(&b, "// Update handles a message for the screen. Key presses come from the app\n// while the screen is shown, after the app-wide bindings; every other\n// message reaches every screen.\nfunc (m %[1]s) Update(msg tea.Msg) (%[1]s, tea.Cmd) {\n", t)
		b.WriteString("\tvar cmd tea.Cmd\n")
		fmt.Fprintf(&b, "\tswitch msg := msg.(type) {\n\t%s\n\t}\n", strings.Join(cases, "\n\t"))
		if mi.ptr {
			b.WriteString("\t// Lay the screen out again, so that the widgets that fill space know\n\t// their size before the next key.\n\tm.layout()\n")
		}
		b.WriteString("\treturn m, cmd\n}\n\n")
	}

	if hasKeys {
		var body []string
		var bcases []string
		for _, k := range own {
			c := "case key.Matches(msg, " + keys.name + "." + keys.field[k] + "):\n\t\t\t"
			switch k.Action {
			case doc.ActionFocusNext, doc.ActionFocusPrev:
				switch {
				case len(stops) == 0:
					c += "// No widget on this screen takes the keyboard.\n\t\t\treturn m, nil"
				case k.Action == doc.ActionFocusNext:
					c += "cmd := m.focusNext()\n\t\t\treturn m, cmd"
				default:
					c += "cmd := m.focusPrev()\n\t\t\treturn m, cmd"
				}
			case doc.ActionOverlay:
				f := ""
				for _, o := range s.Overlays {
					if o.ID == k.Target {
						f = mi.show[o]
					}
				}
				c += "m." + f + " = !m." + f + "\n\t\t\treturn m, nil"
			case doc.ActionNone:
				c += "return m." + handlerName[k] + "()"
			}
			bcases = append(bcases, c)
		}
		if len(bcases) > 0 {
			e.Import("charm.land/bubbles/v2/key")
			sw := "switch {\n\t\t" + strings.Join(bcases, "\n\t\t") + "\n\t\t}"
			if typing {
				body = append(body, "if msg.Text == \"\" || !m.typing() {\n\t\t"+sw+"\n\t}")
			} else {
				body = append(body, sw)
			}
		}
		if len(stops) > 0 {
			body = append(body, "return m.updateFocused(msg)")
		} else {
			body = append(body, "return m, nil")
		}
		what := "the screen's bindings, then the widget\n// that has the keyboard."
		if typing {
			what = "the screen's bindings, then the widget\n// that has the keyboard. While a widget that takes text has it, typed\n// characters go to the widget, not to the bindings."
		}
		if len(stops) == 0 {
			what = "the screen's bindings."
		}
		fmt.Fprintf(&b, "// keyPress handles a key press: %s\nfunc (m %[2]s) keyPress(msg tea.KeyPressMsg) (%[2]s, tea.Cmd) {\n\t%s\n}\n\n", what, t, strings.Join(body, "\n\t"))
	}
	if len(stops) > 0 {
		var cs []string
		for i, st := range stops {
			cs = append(cs, fmt.Sprintf("case %d:\n\t\t%[2]s, cmd = %[2]s.Update(msg)", i, stopExpr(st)))
		}
		fmt.Fprintf(&b, "// updateFocused passes a message to the widget that has the keyboard.\nfunc (m %[1]s) updateFocused(msg tea.Msg) (%[1]s, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch m.focus {\n\t%s\n\t}\n\treturn m, cmd\n}\n\n", t, strings.Join(cs, "\n\t"))
	}
	if len(mi.updates) > 0 {
		fmt.Fprintf(&b, "// updateAll passes a message to every widget: each one keeps only the\n// messages meant for it, such as its spinner ticks and cursor blinks.\nfunc (m %[1]s) updateAll(msg tea.Msg) (%[1]s, tea.Cmd) {\n\t%s\n}\n\n", t, updateAllBody(mi))
	}
	if len(stops) > 0 {
		var blur, cs []string
		for i, st := range stops {
			focus, bl, _ := st.kind.Widget.impl.focusCode()
			if bl != "" {
				blur = append(blur, fill(bl, stopExpr(st), ""))
			}
			if focus != "" {
				cs = append(cs, fmt.Sprintf("case %d:\n\t\treturn %s", i, fill(focus, stopExpr(st), "")))
			}
		}
		n := len(stops)
		sw := ""
		if len(cs) > 0 {
			sw = "\n\tswitch m.focus {\n\t" + strings.Join(cs, "\n\t") + "\n\t}"
		}
		fmt.Fprintf(&b, "// setFocus gives the keyboard to the widget at place i of the focus order\n// (counting round) and takes it from the others.\nfunc (m *%s) setFocus(i int) tea.Cmd {\n\tm.focus = (i%%%d + %d) %% %d\n\t%s%s\n\treturn nil\n}\n\n",
			t, n, n, n, strings.Join(blur, "\n\t"), sw)
		fmt.Fprintf(&b, "// focusNext gives the keyboard to the next widget of the focus order.\nfunc (m *%[1]s) focusNext() tea.Cmd {\n\treturn m.setFocus(m.focus + 1)\n}\n\n", t)
		fmt.Fprintf(&b, "// focusPrev gives the keyboard to the previous widget of the focus order.\nfunc (m *%[1]s) focusPrev() tea.Cmd {\n\treturn m.setFocus(m.focus - 1)\n}\n\n", t)
	}
	if typing {
		var ors []string
		for _, st := range stops {
			if st.kind.Widget.Text {
				_, _, has := st.kind.Widget.impl.focusCode()
				ors = append(ors, fill(has, stopExpr(st), ""))
			}
		}
		fmt.Fprintf(&b, "// typing reports whether a widget that takes text has the keyboard.\nfunc (m %s) typing() bool {\n\treturn %s\n}\n\n", t, strings.Join(ors, " ||\n\t\t"))
	}
	for _, k := range handlers {
		fn := handlerName[k]
		fmt.Fprintf(&b, "%s\nfunc (m %[2]s) %[3]s() (%[2]s, tea.Cmd) {\n\treturn m, nil\n}\n\n", handlerComment(fn, k, "on this screen"), t, fn)
	}
	if mi.ptr {
		fmt.Fprintf(&b, "// View draws the screen at the current terminal size.\nfunc (m %s) View() string {\n\treturn m.layout()\n}\n\n", t)
		fmt.Fprintf(&b, "// layout draws the screen at the current terminal size and gives the\n// widgets that fill space their size. Update calls it too, so that they\n// know their size before the next key.\nfunc (m *%s) layout() string {\n\t%s\n}\n", t, strings.Join(lines, "\n\t"))
	} else {
		fmt.Fprintf(&b, "// View draws the screen at the current terminal size.\nfunc (m %s) View() string {\n\t%s\n}\n", t, strings.Join(lines, "\n\t"))
	}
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
// and moves between them, and main.
func (g *generator) mainFile(design string, screens []*screenGen, km *keyMaps) (string, error) {
	members := map[string]bool{}
	for _, m := range []string{"current", "history", "Init", "Update", "View", "keyPress", "updateScreen", "typing", "show", "back"} {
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
	usesBack := false
	for _, b := range g.doc.Keys {
		usesBack = usesBack || b.Action == doc.ActionBack
	}
	for _, s := range screens {
		for _, b := range s.s.Keys {
			usesBack = usesBack || b.Action == doc.ActionBack
		}
	}
	anyTyping := false
	for _, s := range screens {
		anyTyping = anyTyping || s.typing
	}

	var b strings.Builder
	fmt.Fprintf(&b, fileHeader, design)
	b.WriteString("package main\n\nimport (\n\t\"flag\"\n\t\"fmt\"\n\t\"os\"\n\n")
	usesKey := km.app != nil
	for _, s := range screens {
		for _, k := range s.s.Keys {
			usesKey = usesKey || navAction(k.Action)
		}
	}
	if usesKey {
		b.WriteString("\t\"charm.land/bubbles/v2/key\"\n")
	}
	b.WriteString("\ttea \"charm.land/bubbletea/v2\"\n)\n\n")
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

	b.WriteString("// app shows one screen at a time. Key presses go to the screen shown,\n// after the key bindings; every other message goes to every screen, so\n// that each keeps the terminal size and its spinners keep turning.\ntype app struct {\n\tcurrent screenID // the screen shown\n")
	if usesBack {
		b.WriteString("\thistory []screenID // the screens Back returns to\n")
	}
	b.WriteString("\n")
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
	fmt.Fprintf(&b, "// newApp returns the app on its start screen.\nfunc newApp(start screenID) app {\n\treturn app{\n\t\t%s,\n\t}\n}\n\n", strings.Join(fields, ",\n\t\t"))
	switch len(inits) {
	case 0:
		b.WriteString("// Init starts nothing: no screen has a spinner or a blinking cursor.\nfunc (a app) Init() tea.Cmd {\n\treturn nil\n}\n\n")
	case 1:
		fmt.Fprintf(&b, "// Init starts what the screens need.\nfunc (a app) Init() tea.Cmd {\n\treturn %s\n}\n\n", inits[0])
	default:
		fmt.Fprintf(&b, "// Init starts what the screens need.\nfunc (a app) Init() tea.Cmd {\n\treturn tea.Batch(%s)\n}\n\n", strings.Join(inits, ", "))
	}

	b.WriteString("// Update passes key presses and pastes to the screen shown, after the key\n// bindings, and every other message to every screen.\nfunc (a app) Update(msg tea.Msg) (tea.Model, tea.Cmd) {\n\tswitch msg := msg.(type) {\n\tcase tea.KeyPressMsg:\n\t\treturn a.keyPress(msg)\n\tcase tea.PasteMsg:\n\t\treturn a.updateScreen(msg)\n\t}\n")
	if len(screens) == 1 {
		fmt.Fprintf(&b, "\tvar cmd tea.Cmd\n\ta.%[1]s, cmd = a.%[1]s.Update(msg)\n\treturn a, cmd\n}\n\n", screens[0].field)
	} else {
		fmt.Fprintf(&b, "\tcmds := make([]tea.Cmd, %d)\n", len(screens))
		for i, s := range screens {
			fmt.Fprintf(&b, "\ta.%[1]s, cmds[%[2]d] = a.%[1]s.Update(msg)\n", s.field, i)
		}
		b.WriteString("\treturn a, tea.Batch(cmds...)\n}\n\n")
	}

	// keyPress
	var body []string
	var appCases []string
	if km.app != nil {
		for _, k := range g.doc.Keys {
			c := "case key.Matches(k, appKeys." + km.app.field[k] + "):\n\t\t\t"
			switch k.Action {
			case doc.ActionQuit:
				c += "return a, tea.Quit"
			case doc.ActionBack:
				c += "return a.back(), nil"
			case doc.ActionScreen:
				c += "return a.show(" + screenConstOf(screens, k.Target) + "), nil"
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
	var inner []string
	if len(appCases) > 0 {
		inner = append(inner, "switch {\n\t\t"+strings.Join(appCases, "\n\t\t")+"\n\t\t}")
	}
	var navCases []string
	for _, s := range screens {
		sk := km.screen[s.s.ID]
		var cs []string
		for _, k := range s.s.Keys {
			if !navAction(k.Action) {
				continue
			}
			c := "case key.Matches(k, " + sk.name + "." + sk.field[k] + "):\n\t\t\t\t"
			switch k.Action {
			case doc.ActionQuit:
				c += "return a, tea.Quit"
			case doc.ActionBack:
				c += "return a.back(), nil"
			case doc.ActionScreen:
				c += "return a.show(" + screenConstOf(screens, k.Target) + "), nil"
			}
			cs = append(cs, c)
		}
		if len(cs) > 0 {
			navCases = append(navCases, "case "+s.info.Const+":\n\t\t\tswitch {\n\t\t\t"+strings.Join(cs, "\n\t\t\t")+"\n\t\t\t}")
		}
	}
	if len(navCases) > 0 {
		inner = append(inner, "switch a.current {\n\t\t"+strings.Join(navCases, "\n\t\t")+"\n\t\t}")
	}
	if len(inner) > 0 {
		if anyTyping {
			body = append(body, "if k.Text == \"\" || !a.typing() {\n\t\t"+strings.Join(inner, "\n\t\t")+"\n\t}")
		} else {
			body = append(body, strings.Join(inner, "\n\t"))
		}
	}
	body = append(body, "return a.updateScreen(k)")
	what := "the app-wide bindings, then the bindings\n// of the screen shown that lead to another screen, then the screen."
	fmt.Fprintf(&b, "// keyPress handles a key press: %s\nfunc (a app) keyPress(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {\n\t%s\n}\n\n", what, strings.Join(body, "\n\t"))
	var pass []string
	for _, s := range screens {
		if s.update {
			pass = append(pass, fmt.Sprintf("case %s:\n\t\ta.%[2]s, cmd = a.%[2]s.Update(msg)", s.info.Const, s.field))
		}
	}
	if len(pass) > 0 {
		fmt.Fprintf(&b, "// updateScreen passes a key press or a paste to the screen shown.\nfunc (a app) updateScreen(msg tea.Msg) (tea.Model, tea.Cmd) {\n\tvar cmd tea.Cmd\n\tswitch a.current {\n\t%s\n\t}\n\treturn a, cmd\n}\n\n", strings.Join(pass, "\n\t"))
	} else {
		b.WriteString("// updateScreen passes a key press or a paste to the screen shown: no\n// screen takes them yet.\nfunc (a app) updateScreen(tea.Msg) (tea.Model, tea.Cmd) {\n\treturn a, nil\n}\n\n")
	}
	if anyTyping {
		var cs []string
		for _, s := range screens {
			if s.typing {
				cs = append(cs, fmt.Sprintf("case %s:\n\t\treturn a.%s.typing()", s.info.Const, s.field))
			}
		}
		fmt.Fprintf(&b, "// typing reports whether a widget that takes text has the keyboard on the\n// screen shown: typed characters then go to it, not to the bindings.\nfunc (a app) typing() bool {\n\tswitch a.current {\n\t%s\n\t}\n\treturn false\n}\n\n", strings.Join(cs, "\n\t"))
	}
	for _, k := range handlers {
		fn := handlerName[k]
		fmt.Fprintf(&b, "%s\nfunc (a app) %s() (tea.Model, tea.Cmd) {\n\treturn a, nil\n}\n\n", handlerComment(fn, k, "on any screen"), fn)
	}

	// View
	if len(screens) == 1 {
		fmt.Fprintf(&b, "func (a app) View() tea.View {\n\tv := tea.NewView(a.%s.View())\n\tv.AltScreen = true\n\treturn v\n}\n\n", screens[0].field)
	} else {
		var cs []string
		for _, s := range screens {
			cs = append(cs, fmt.Sprintf("case %s:\n\t\tcontent = a.%s.View()", s.info.Const, s.field))
		}
		fmt.Fprintf(&b, "func (a app) View() tea.View {\n\tvar content string\n\tswitch a.current {\n\t%s\n\t}\n\tv := tea.NewView(content)\n\tv.AltScreen = true\n\treturn v\n}\n\n", strings.Join(cs, "\n\t"))
	}
	usesShow := false
	for _, k := range g.doc.Keys {
		usesShow = usesShow || k.Action == doc.ActionScreen
	}
	for _, s := range screens {
		for _, k := range s.s.Keys {
			usesShow = usesShow || k.Action == doc.ActionScreen
		}
	}
	if usesShow {
		if usesBack {
			b.WriteString("// show shows a screen; Back returns to the one shown before.\nfunc (a app) show(s screenID) app {\n\ta.history = append(a.history, a.current)\n\ta.current = s\n\treturn a\n}\n\n")
		} else {
			b.WriteString("// show shows a screen.\nfunc (a app) show(s screenID) app {\n\ta.current = s\n\treturn a\n}\n\n")
		}
	}
	if usesBack {
		b.WriteString("// back shows the screen shown before the current one, if any.\nfunc (a app) back() app {\n\tif n := len(a.history); n > 0 {\n\t\ta.current, a.history = a.history[n-1], a.history[:n-1]\n\t}\n\treturn a\n}\n\n")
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
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("easel generated invalid Go (please report it): %w\n%s", err, b.String())
	}
	return string(src), nil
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
