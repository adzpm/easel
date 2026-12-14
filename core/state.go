package core

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/easel/core/doc"
)

// The runtime: a design running as the exported program runs, for Play
// mode and for the behavioural invariant. Every type here mirrors a part of
// the generated code, step by step:
//
//	App         the app model in main.go: screens, navigation, app keys
//	screenState a screen model: size, focus, overlays, its widgets
//	modelState  the widgets of a screen or a component, and the models of
//	            the stateful components placed in it
//
// The behavioural invariant (invariant_test.go) sends the same messages to
// this runtime and to the generated program and compares every frame.

// analysis holds what both the runtime and the generator derive from a
// document: which components keep state and which models are sized.
type analysis struct {
	reg      *Registry
	doc      *doc.Document
	stateful map[string]bool // component ID -> it has widgets
	sized    map[string]bool // component ID -> its layout sizes widgets
}

func analyze(reg *Registry, d *doc.Document) *analysis {
	a := &analysis{reg: reg, doc: d, stateful: map[string]bool{}, sized: map[string]bool{}}
	for _, c := range d.Components {
		a.compState(c.ID)
	}
	return a
}

// compState computes whether a component is stateful and sized; Validate
// has ruled out cycles.
func (a *analysis) compState(id string) (stateful, sized bool) {
	if s, ok := a.stateful[id]; ok {
		return s, a.sized[id]
	}
	c := a.doc.Component(id)
	if c == nil {
		return false, false
	}
	stateful, sized = a.treeState(c.Root)
	a.stateful[id], a.sized[id] = stateful, sized
	return stateful, sized
}

// treeState reports whether a tree holds widgets (directly or in stateful
// components) and whether its layout sizes any of them.
func (a *analysis) treeState(roots ...*doc.Node) (stateful, sized bool) {
	for _, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if n.Kind == "instance" {
				s, z := a.compState(instanceRef(n))
				stateful, sized = stateful || s, sized || z
				return false
			}
			k := a.reg.Kind(n.Kind)
			if k.Widget != nil {
				stateful = true
				b := resolveBox(n, k, inherit{})
				if k.Layout != nil || k.Widget.impl.sized(b) {
					sized = true
				}
			}
			return true
		})
	}
	return stateful, sized
}

// widgetNodes lists the widgets of a tree and the instances of stateful
// components in it, in document order: the fields of its model.
func (a *analysis) widgetNodes(roots ...*doc.Node) []*doc.Node {
	var out []*doc.Node
	for _, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if n.Kind == "instance" {
				if s, _ := a.compState(instanceRef(n)); s {
					out = append(out, n)
				}
				return false
			}
			if a.reg.Kind(n.Kind).Widget != nil {
				out = append(out, n)
			}
			return true
		})
	}
	return out
}

// focusStop is one place in a screen's focus order.
type focusStop struct {
	path  string
	node  *doc.Node
	kind  *Kind
	insts []*doc.Node // the instances that lead to the widget
}

// focusOrder returns the focus order of a screen: the paths its Focus
// lists, then the other focusable widgets in document order.
func (a *analysis) focusOrder(s *doc.Screen) []focusStop {
	var all []focusStop
	var walk func(n *doc.Node, insts []*doc.Node)
	walk = func(n *doc.Node, insts []*doc.Node) {
		if n.Kind == "instance" {
			if c := a.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]*doc.Node(nil), insts...), n))
			}
			return
		}
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil && k.Widget.Focusable && (props{node: n, kind: k}).Bool("focusable") {
			ids := make([]string, len(insts))
			for i, in := range insts {
				ids[i] = in.ID
			}
			all = append(all, focusStop{path: doc.FocusPath(ids, n.ID), node: n, kind: k, insts: insts})
		}
		for _, ch := range n.Children {
			walk(ch, insts)
		}
	}
	walk(s.Root, nil)
	for _, o := range s.Overlays {
		walk(o, nil)
	}
	byPath := map[string]int{}
	for i, st := range all {
		byPath[st.path] = i
	}
	used := make([]bool, len(all))
	var out []focusStop
	for _, p := range s.Focus {
		if i, ok := byPath[p]; ok && !used[i] {
			used[i] = true
			out = append(out, all[i])
		}
	}
	for i, st := range all {
		if !used[i] {
			out = append(out, st)
		}
	}
	return out
}

// screenSized reports whether a screen's layout sizes widgets: its Update
// then ends with a layout.
func (a *analysis) screenSized(s *doc.Screen) bool {
	_, sized := a.treeState(append([]*doc.Node{s.Root}, s.Overlays...)...)
	return sized
}

// binding is a key binding at run time.
type binding struct {
	b *doc.Binding
	k key.Binding
}

// newBinding makes the key.Binding the generated key map declares.
func newBinding(b *doc.Binding) binding {
	opts := []key.BindingOpt{key.WithKeys(b.Keys...)}
	if b.Help != "" {
		opts = append(opts, key.WithHelp(b.Keys[0], b.Help))
	}
	return binding{b: b, k: key.NewBinding(opts...)}
}

func newBindings(bs []*doc.Binding) []binding {
	out := make([]binding, len(bs))
	for i, b := range bs {
		out[i] = newBinding(b)
	}
	return out
}

// navAction reports whether a screen binding's action is the app's:
// showing a screen, going back or quitting.
func navAction(action string) bool {
	return action == doc.ActionScreen || action == doc.ActionBack || action == doc.ActionQuit
}

// helpKeys is what help widgets show: the bindings with a help text, as the
// generated ShortHelp lists them.
type helpKeys []key.Binding

func (k helpKeys) ShortHelp() []key.Binding  { return k }
func (k helpKeys) FullHelp() [][]key.Binding { return [][]key.Binding{k} }

func withHelp(bs ...[]binding) helpKeys {
	var out helpKeys
	for _, list := range bs {
		for _, b := range list {
			if b.b.Help != "" {
				out = append(out, b.k)
			}
		}
	}
	return out
}

// modelState is the state of a screen or component model: its widgets by
// node ID and the models of the stateful components placed in it.
type modelState struct {
	widgets map[string]live
	parts   map[string]*modelState
	order   []*doc.Node // the widgets and parts, in document order
}

func (a *analysis) newModel(roots ...*doc.Node) *modelState {
	m := &modelState{widgets: map[string]live{}, parts: map[string]*modelState{}}
	for _, n := range a.widgetNodes(roots...) {
		m.order = append(m.order, n)
		if n.Kind == "instance" {
			m.parts[n.ID] = a.newModel(a.doc.Component(instanceRef(n)).Root)
			continue
		}
		k := a.reg.Kind(n.Kind)
		m.widgets[n.ID] = k.Widget.impl.newLive(props{node: n, kind: k})
	}
	return m
}

// copy is the model's struct value copied, as Go copies a model passed by
// value.
func (m *modelState) copy() *modelState {
	c := &modelState{widgets: make(map[string]live, len(m.widgets)), parts: make(map[string]*modelState, len(m.parts)), order: m.order}
	for id, w := range m.widgets {
		c.widgets[id] = w.copy()
	}
	for id, p := range m.parts {
		c.parts[id] = p.copy()
	}
	return c
}

// updateAll passes a message to every widget that takes messages, as the
// generated updateAll does (and, in components, Update).
func (m *modelState) updateAll(a *analysis, msg tea.Msg) {
	for _, n := range m.order {
		if p, ok := m.parts[n.ID]; ok {
			p.updateAll(a, msg)
			continue
		}
		if a.reg.Kind(n.Kind).Widget.impl.updates() {
			m.widgets[n.ID].update(msg)
		}
	}
}

// widget finds the running widget of a focus stop.
func (m *modelState) widget(st focusStop) live {
	for _, in := range st.insts {
		m = m.parts[in.ID]
	}
	return m.widgets[st.node.ID]
}

// screenState mirrors a generated screen model.
type screenState struct {
	a             *analysis
	screen        *doc.Screen
	model         *modelState
	width, height int
	focus         int
	stops         []focusStop
	hidden        map[string]bool // overlay root ID -> hidden
	keys          []binding
	sized         bool
	// handlesKeys is set when the screen has bindings of its own (other
	// than moving between screens) or widgets that take the keyboard: the
	// app then passes it key presses and pastes.
	handlesKeys bool
}

// newScreen mirrors the generated constructor.
func (a *analysis) newScreen(s *doc.Screen) *screenState {
	st := &screenState{a: a, screen: s, width: 80, height: 24, hidden: map[string]bool{}, keys: newBindings(s.Keys)}
	st.model = a.newModel(append([]*doc.Node{s.Root}, s.Overlays...)...)
	st.stops = a.focusOrder(s)
	st.sized = a.screenSized(s)
	for _, o := range s.Overlays {
		if (props{node: o, kind: a.reg.Kind(o.Kind)}).Bool("hidden") {
			st.hidden[o.ID] = true
		}
	}
	for _, b := range s.Keys {
		st.handlesKeys = st.handlesKeys || !navAction(b.Action)
	}
	st.handlesKeys = st.handlesKeys || len(st.stops) > 0
	if len(st.stops) > 0 {
		st.setFocus(0)
	}
	return st
}

// copy copies the screen model's value, for drawing: View works on a copy.
func (s *screenState) copy() *screenState {
	c := *s
	c.model = s.model.copy()
	c.hidden = make(map[string]bool, len(s.hidden))
	for k, v := range s.hidden {
		c.hidden[k] = v
	}
	return &c
}

// send mirrors the generated screen Update.
func (s *screenState) send(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if s.handlesKeys {
			s.keyPress(msg)
		} else {
			s.model.updateAll(s.a, msg)
		}
	case tea.PasteMsg:
		if len(s.stops) > 0 {
			s.updateFocused(msg)
		} else {
			s.model.updateAll(s.a, msg)
		}
	default:
		s.model.updateAll(s.a, msg)
	}
	if s.sized {
		s.layout()
	}
}

// layout mirrors the generated layout: it draws the screen and keeps the
// sizes it gives the widgets.
func (s *screenState) layout() {
	c := s.a.context(nil)
	c.screen(s)
}

func (s *screenState) keyPress(k tea.KeyPressMsg) {
	if k.Text == "" || !s.typing() {
		for _, b := range s.keys {
			if navAction(b.b.Action) || !key.Matches(k, b.k) {
				continue
			}
			switch b.b.Action {
			case doc.ActionFocusNext:
				s.setFocus(s.focus + 1)
			case doc.ActionFocusPrev:
				s.setFocus(s.focus - 1)
			case doc.ActionOverlay:
				s.hidden[b.b.Target] = !s.hidden[b.b.Target]
			}
			return
		}
	}
	s.updateFocused(k)
}

func (s *screenState) updateFocused(msg tea.Msg) {
	if len(s.stops) == 0 {
		return
	}
	s.model.widget(s.stops[s.focus]).update(msg)
}

// typing mirrors the generated typing: whether a widget that takes text has
// the keyboard.
func (s *screenState) typing() bool {
	for _, st := range s.stops {
		if st.kind.Widget.Text && s.model.widget(st).focused() {
			return true
		}
	}
	return false
}

// setFocus mirrors the generated setFocus.
func (s *screenState) setFocus(i int) {
	n := len(s.stops)
	if n == 0 {
		return
	}
	s.focus = (i%n + n) % n
	for _, st := range s.stops {
		s.model.widget(st).blur()
	}
	s.model.widget(s.stops[s.focus]).focus()
}

// App mirrors the generated app model: the screens, the screen shown and
// the way back, and the app-wide key bindings.
type App struct {
	a       *analysis
	screens []*screenState
	byID    map[string]*screenState
	current string
	history []string
	keys    []binding
	// Quit is set when a binding quit the program.
	Quit bool
}

// NewApp starts a design on a screen, as `go run . -screen` does.
func NewApp(reg *Registry, d *doc.Document, start string) (*App, error) {
	if err := reg.Validate(d); err != nil {
		return nil, err
	}
	if d.Screen(start) == nil {
		return nil, fmt.Errorf("no screen %q", start)
	}
	a := analyze(reg, d)
	app := &App{a: a, byID: map[string]*screenState{}, current: start, keys: newBindings(d.Keys)}
	for _, s := range d.Screens {
		st := a.newScreen(s)
		app.screens = append(app.screens, st)
		app.byID[s.ID] = st
	}
	return app, nil
}

// Screen returns the ID of the screen shown.
func (app *App) Screen() string { return app.current }

// Send passes a message to the app, as the generated app's Update does:
// key presses go to the screen shown, after the bindings; every other
// message goes to every screen.
func (app *App) Send(msg tea.Msg) {
	if app.Quit {
		return
	}
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		app.keyPress(msg)
		return
	case tea.PasteMsg:
		app.updateScreen(msg)
		return
	}
	for _, s := range app.screens {
		s.send(msg)
	}
}

// updateScreen passes a key press or a paste to the screen shown.
func (app *App) updateScreen(msg tea.Msg) {
	if cur := app.byID[app.current]; cur.handlesKeys {
		cur.send(msg)
	}
}

func (app *App) keyPress(k tea.KeyPressMsg) {
	cur := app.byID[app.current]
	if k.Text == "" || !cur.typing() {
		for _, b := range app.keys {
			if key.Matches(k, b.k) {
				switch b.b.Action {
				case doc.ActionQuit:
					app.Quit = true
				case doc.ActionBack:
					app.back()
				case doc.ActionScreen:
					app.show(b.b.Target)
				case doc.ActionFocusNext:
					cur.setFocus(cur.focus + 1)
				case doc.ActionFocusPrev:
					cur.setFocus(cur.focus - 1)
				}
				return
			}
		}
		for _, b := range cur.keys {
			if navAction(b.b.Action) && key.Matches(k, b.k) {
				switch b.b.Action {
				case doc.ActionQuit:
					app.Quit = true
				case doc.ActionBack:
					app.back()
				case doc.ActionScreen:
					app.show(b.b.Target)
				}
				return
			}
		}
	}
	app.updateScreen(k)
}

func (app *App) show(id string) {
	app.history = append(app.history, app.current)
	app.current = id
}

func (app *App) back() {
	if n := len(app.history); n > 0 {
		app.current, app.history = app.history[n-1], app.history[:n-1]
	}
}

// Focus returns the focus path of the widget that has the keyboard on the
// screen shown, or "".
func (app *App) Focus() string {
	s := app.byID[app.current]
	if len(s.stops) == 0 {
		return ""
	}
	return s.stops[s.focus].path
}

// Render draws the screen shown, as the generated app's View does.
func (app *App) Render() (*RenderResult, error) {
	s := app.byID[app.current].copy()
	c := app.a.context(nil)
	view, boxes := c.screen(s)
	return c.result(view, boxes, s.width, s.height), nil
}
