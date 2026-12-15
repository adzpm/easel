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
	reg       *Registry
	doc       *doc.Document
	stateful  map[string]bool    // component ID -> it has widgets
	sized     map[string]bool    // component ID -> its layout sizes widgets
	nodeSized map[*doc.Node]bool // node -> its subtree holds widgets the layout sizes
}

func analyze(reg *Registry, d *doc.Document) *analysis {
	a := &analysis{reg: reg, doc: d, stateful: map[string]bool{}, sized: map[string]bool{}, nodeSized: map[*doc.Node]bool{}}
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
				sized = sized || a.widgetSized(n, k)
			}
			return true
		})
	}
	return stateful, sized
}

// widgetSized reports whether the layout gives a widget its size.
func (a *analysis) widgetSized(n *doc.Node, k *Kind) bool {
	return k.Widget.impl.sized(resolveBox(n, k, inherit{}))
}

// sizes reports whether a node's subtree holds widgets that the layout
// sizes: its sizing code then has work to do.
func (a *analysis) sizes(n *doc.Node) bool {
	if v, ok := a.nodeSized[n]; ok {
		return v
	}
	var v bool
	if n.Kind == "instance" {
		_, v = a.compState(instanceRef(n))
	} else {
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil {
			v = a.widgetSized(n, k)
		}
		for _, ch := range n.Children {
			v = a.sizes(ch) || v
		}
	}
	a.nodeSized[n] = v
	return v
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
	path    string
	node    *doc.Node
	kind    *Kind
	insts   []*doc.Node // the instances that lead to the widget
	overlay *doc.Node   // the overlay it is in, or nil
}

// focusOrder returns the focus order of a screen: the paths its Focus
// lists, then the other focusable widgets in document order.
func (a *analysis) focusOrder(s *doc.Screen) []focusStop {
	var all []focusStop
	var walk func(n *doc.Node, insts []*doc.Node, overlay *doc.Node)
	walk = func(n *doc.Node, insts []*doc.Node, overlay *doc.Node) {
		if n.Kind == "instance" {
			if c := a.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]*doc.Node(nil), insts...), n), overlay)
			}
			return
		}
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil && k.Widget.Focusable && (props{node: n, kind: k}).Bool("focusable") {
			ids := make([]string, len(insts))
			for i, in := range insts {
				ids[i] = in.ID
			}
			all = append(all, focusStop{path: doc.FocusPath(ids, n.ID), node: n, kind: k, insts: insts, overlay: overlay})
		}
		for _, ch := range n.Children {
			walk(ch, insts, overlay)
		}
	}
	walk(s.Root, nil, nil)
	for _, o := range s.Overlays {
		walk(o, nil, o)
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

// screenSized reports whether a screen's layout sizes widgets: the app
// then sizes them while the screen is shown.
func (a *analysis) screenSized(s *doc.Screen) bool {
	_, sized := a.treeState(append([]*doc.Node{s.Root}, s.Overlays...)...)
	return sized
}

// toggledOverlays returns the overlays of a screen that can be hidden: those
// a binding toggles and those hidden at start. The others are always shown.
func (a *analysis) toggledOverlays(s *doc.Screen) map[string]bool {
	out := map[string]bool{}
	for _, b := range s.Keys {
		if b.Action == doc.ActionOverlay {
			out[b.Target] = true
		}
	}
	for _, o := range s.Overlays {
		if (props{node: o, kind: a.reg.Kind(o.Kind)}).Bool("hidden") {
			out[o.ID] = true
		}
	}
	return out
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

// quitKey is the key that quits a program no binding of the screen shown
// takes it for: an exported program must always be left.
const quitKey = "ctrl+c"

// bindsKey reports whether a binding of the list uses a key.
func bindsKey(bs []*doc.Binding, k string) bool {
	for _, b := range bs {
		for _, x := range b.Keys {
			if x == k {
				return true
			}
		}
	}
	return false
}

// modelState is the state of a screen or component model: its widgets by
// node ID and the models of the stateful components placed in it.
type modelState struct {
	widgets map[string]live
	parts   map[string]*modelState
	order   []*doc.Node // the widgets and parts, in document order
}

// newModel mirrors a generated constructor: the widgets in document order,
// each set up. A container widget gets its content when it is first sized.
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

// Messages a key press asks the app for: the generated program sends them
// as commands (showScreen, goBack, tea.Quit) and the app handles them.
type (
	showScreenMsg struct{ screen string }
	backMsg       struct{}
)

// screenState mirrors a generated screen model.
type screenState struct {
	a             *analysis
	screen        *doc.Screen
	model         *modelState
	width, height int
	// focus is the place of the widget that has the keyboard in stops, or
	// -1 when none has it.
	focus  int
	stops  []focusStop
	hidden map[string]bool // overlay root ID -> hidden
	// returns is, for each overlay that takes the keyboard when shown, the
	// place the keyboard goes back to when it hides (-1: the next one).
	returns map[string]int
	keys    []binding
	sized   bool
	// handlesKeys is set when the screen has bindings or widgets that take
	// the keyboard: the app then passes it key presses and pastes.
	handlesKeys bool
}

// newScreen mirrors the generated constructor.
func (a *analysis) newScreen(s *doc.Screen) *screenState {
	st := &screenState{a: a, screen: s, width: 80, height: 24, focus: -1, hidden: map[string]bool{}, returns: map[string]int{}, keys: newBindings(s.Keys)}
	for _, o := range s.Overlays {
		st.returns[o.ID] = -1
	}
	st.model = a.newModel(append([]*doc.Node{s.Root}, s.Overlays...)...)
	st.stops = a.focusOrder(s)
	st.sized = a.screenSized(s)
	for _, o := range s.Overlays {
		if (props{node: o, kind: a.reg.Kind(o.Kind)}).Bool("hidden") {
			st.hidden[o.ID] = true
		}
	}
	st.handlesKeys = len(s.Keys) > 0 || len(st.stops) > 0
	if len(st.stops) > 0 {
		st.setFocus(0, 1)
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
	c.returns = make(map[string]int, len(s.returns))
	for k, v := range s.returns {
		c.returns[k] = v
	}
	return &c
}

// send mirrors the generated screen Update. It returns the message a key
// binding asks the app for (showScreenMsg, backMsg, tea.QuitMsg), or nil.
func (s *screenState) send(msg tea.Msg) tea.Msg {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		if s.handlesKeys {
			return s.keyPress(msg)
		}
		s.model.updateAll(s.a, msg)
	case tea.PasteMsg:
		if len(s.stops) > 0 {
			s.updateFocused(msg)
		} else {
			s.model.updateAll(s.a, msg)
		}
	default:
		s.model.updateAll(s.a, msg)
	}
	return nil
}

// resize mirrors the generated resize: it lays the screen out and keeps the
// sizes it gives the widgets.
func (s *screenState) resize() {
	c := s.a.context(nil)
	c.sizing = true
	c.screen(s)
}

// keyPress mirrors the generated keyPress: the screen's bindings, unless
// the widget that has the keyboard takes the key, then the widget.
func (s *screenState) keyPress(k tea.KeyPressMsg) tea.Msg {
	// The key that toggles the overlay holding the keyboard closes it,
	// whatever the focused widget does with that key.
	if o := s.holder(); o != "" {
		for _, b := range s.keys {
			if b.b.Action == doc.ActionOverlay && b.b.Target == o && key.Matches(k, b.k) {
				s.toggle(o)
				return nil
			}
		}
	}
	if !s.takesKey(k) {
		for _, b := range s.keys {
			if !key.Matches(k, b.k) {
				continue
			}
			switch b.b.Action {
			case doc.ActionFocusNext:
				s.focusNext()
			case doc.ActionFocusPrev:
				s.focusPrev()
			case doc.ActionOverlay:
				s.toggle(b.b.Target)
			case doc.ActionScreen:
				return showScreenMsg{b.b.Target}
			case doc.ActionBack:
				return backMsg{}
			case doc.ActionQuit:
				return tea.QuitMsg{}
			}
			return nil
		}
	}
	s.updateFocused(k)
	return nil
}

// takesKey mirrors the generated takesKey: whether the widget that has the
// keyboard keeps a key, as typed text or as a key of its own key map.
func (s *screenState) takesKey(k tea.KeyPressMsg) bool {
	if s.focus < 0 {
		return false
	}
	st := s.stops[s.focus]
	w := s.model.widget(st)
	if st.kind.Widget.Text && k.Text != "" {
		return true
	}
	if c := st.kind.Widget.impl.ownKeys(); c != nil {
		return c.takes(w, k)
	}
	return false
}

func (s *screenState) updateFocused(msg tea.Msg) {
	if s.focus < 0 {
		return
	}
	s.model.widget(s.stops[s.focus]).update(msg)
}

// shown reports whether the stop at place i is on screen: a widget in a
// hidden overlay does not take the keyboard.
func (s *screenState) shown(i int) bool {
	o := s.stops[i].overlay
	return o == nil || !s.hidden[o.ID]
}

// setFocus mirrors the generated setFocus: the keyboard goes to the stop at
// place i, or the next shown one in the direction of step, counting round.
func (s *screenState) setFocus(i, step int) {
	n := len(s.stops)
	if n == 0 {
		return
	}
	for _, st := range s.stops {
		s.model.widget(st).blur()
	}
	s.focus = -1
	for range n {
		i = (i%n + n) % n
		if s.shown(i) {
			s.focus = i
			break
		}
		i += step
	}
	if s.focus >= 0 {
		s.model.widget(s.stops[s.focus]).focus()
	}
}

func (s *screenState) focusNext() { s.setFocus(s.focus+1, 1) }

func (s *screenState) focusPrev() { s.setFocus(s.focus-1, -1) }

// toggle mirrors the generated toggle of an overlay: shown, it takes the
// keyboard if it holds a widget that takes it; hidden, it passes the
// keyboard on.
func (s *screenState) toggle(id string) {
	s.hidden[id] = !s.hidden[id]
	first := -1
	holds := false
	for i, st := range s.stops {
		if st.overlay != nil && st.overlay.ID == id {
			if first < 0 {
				first = i
			}
			holds = holds || i == s.focus
		}
	}
	if first < 0 {
		return
	}
	switch {
	case !s.hidden[id]:
		s.returns[id] = s.focus
		s.setFocus(first, 1)
	case holds && s.returns[id] < 0:
		s.setFocus(s.focus+1, 1)
	case holds:
		// Back to where the keyboard was when the overlay showed, or the
		// next stop on screen after it.
		s.setFocus(s.returns[id], 1)
	}
}

// holder returns the overlay that holds the keyboard, or "".
func (s *screenState) holder() string {
	if s.focus < 0 || s.stops[s.focus].overlay == nil {
		return ""
	}
	return s.stops[s.focus].overlay.ID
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
	// Quit is set when the program quit.
	Quit bool
	// Crash is set when a widget panicked: the program crashes there too
	// (a Bubbles bug, such as a text input accepting a stale suggestion).
	// The app takes no more messages.
	Crash string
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

// Send passes a message to the app, as the generated app's Update does. It
// returns the message the program would get next from the command Update
// returned, when that command shows a screen, goes back or quits (nil
// otherwise): Play delivers it at once, the tests check the command gives
// it and then send it.
func (app *App) Send(msg tea.Msg) (next tea.Msg) {
	if app.Quit || app.Crash != "" {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			app.Crash = fmt.Sprint(r)
			next = nil
		}
	}()
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		next = app.keyPress(msg)
	case tea.PasteMsg:
		next = app.updateScreen(msg)
	case showScreenMsg:
		app.show(msg.screen)
	case backMsg:
		app.back()
	case tea.QuitMsg:
		app.Quit = true
		return nil
	default:
		for _, s := range app.screens {
			s.send(msg)
		}
	}
	if cur := app.byID[app.current]; cur.sized {
		cur.resize()
	}
	return next
}

// Run sends a message and then the messages it leads to, as the program
// would: a screen change, back, quit.
func (app *App) Run(msg tea.Msg) {
	for msg != nil {
		msg = app.Send(msg)
	}
}

// updateScreen passes a key press or a paste to the screen shown.
func (app *App) updateScreen(msg tea.Msg) tea.Msg {
	if cur := app.byID[app.current]; cur.handlesKeys {
		return cur.send(msg)
	}
	return nil
}

func (app *App) keyPress(k tea.KeyPressMsg) tea.Msg {
	cur := app.byID[app.current]
	if k.String() == quitKey && !bindsKey(app.a.doc.Keys, quitKey) && !bindsKey(cur.screen.Keys, quitKey) {
		return tea.QuitMsg{}
	}
	if !cur.takesKey(k) {
		for _, b := range app.keys {
			if !key.Matches(k, b.k) {
				continue
			}
			switch b.b.Action {
			case doc.ActionQuit:
				return tea.QuitMsg{}
			case doc.ActionBack:
				return backMsg{}
			case doc.ActionScreen:
				return showScreenMsg{b.b.Target}
			case doc.ActionFocusNext:
				cur.focusNext()
			case doc.ActionFocusPrev:
				cur.focusPrev()
			}
			return nil
		}
	}
	return app.updateScreen(k)
}

func (app *App) show(id string) {
	if id == app.current {
		return
	}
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
	if s.focus < 0 {
		return ""
	}
	return s.stops[s.focus].path
}

// FocusLabel names the widget that has the keyboard on the screen shown.
func (app *App) FocusLabel() string {
	s := app.byID[app.current]
	if s.focus < 0 {
		return ""
	}
	return app.a.focusLabel(s.stops[s.focus])
}

// Render draws the screen shown, as the generated app's View does.
func (app *App) Render() (*RenderResult, error) {
	s := app.byID[app.current].copy()
	c := app.a.context(nil)
	view, boxes := c.screen(s)
	return c.result(view, boxes, s.width, s.height), nil
}

// resolveFocus finds the node a focus path leads to on a screen: each ID
// but the last is an instance, the last a widget of a focusable kind. It
// returns nil when the path leads nowhere.
func (a *analysis) resolveFocus(s *doc.Screen, path string) *doc.Node {
	ids := splitPath(path)
	roots := append([]*doc.Node{s.Root}, s.Overlays...)
	find := func(roots []*doc.Node, id string) *doc.Node {
		var found *doc.Node
		for _, r := range roots {
			doc.Walk(r, func(n *doc.Node) bool {
				if n.ID == id {
					found = n
				}
				return found == nil && n.Kind != "instance"
			})
		}
		return found
	}
	for i, id := range ids {
		n := find(roots, id)
		if n == nil {
			return nil
		}
		if i == len(ids)-1 {
			k := a.reg.Kind(n.Kind)
			if k == nil || k.Widget == nil || !k.Widget.Focusable {
				return nil
			}
			return n
		}
		if n.Kind != "instance" {
			return nil
		}
		c := a.doc.Component(instanceRef(n))
		if c == nil {
			return nil
		}
		roots = []*doc.Node{c.Root}
	}
	return nil
}

// Normalize drops what a document holds that leads nowhere: the focus
// paths of a screen that no longer reach a widget (after a block moved
// into a component, was detached or deleted) and repeated ones. It
// reports whether it changed the document.
func Normalize(reg *Registry, d *doc.Document) bool {
	a := analyze(reg, d)
	changed := false
	for _, s := range d.Screens {
		var keep []string
		seen := map[string]bool{}
		for _, p := range s.Focus {
			if !seen[p] && a.resolveFocus(s, p) != nil {
				keep = append(keep, p)
			}
			seen[p] = true
		}
		if len(keep) != len(s.Focus) {
			s.Focus = keep
			changed = true
		}
	}
	return changed
}
