package core

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/progress"
	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/motion"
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
	// several counts the events that ran more than one binding, for the
	// tests (see motionStats).
	several int
	// reverse, set by the tests, delivers the messages of the bindings of
	// an event that runs several last binding first (see bindings); groups
	// numbers those events.
	reverse   bool
	groups    int
	reg       *Registry
	doc       *doc.Document
	stateful  map[string]bool    // component ID -> it has widgets
	sized     map[string]bool    // component ID -> its layout sizes widgets
	nodeSized map[*doc.Node]bool // node -> its subtree holds widgets the layout sizes
	// bgs holds the background each widget sits on (see widgetProps).
	bgs map[*doc.Node]string
	// conflicts caches sampleConflicts.
	conflicts map[*doc.Node][]string
	// content holds the nodes in the content of container widgets (see
	// inContent).
	content map[*doc.Node]bool
	// files are the sample files the widgets read (see widgetProps).
	files sampleFS
	// renderer renders external content natively, or nil (see Renderer).
	renderer Renderer
	// external is the external content the host gave a running app, for its
	// sizing (see App.Render); used notes what of it the app laid out since
	// the last frame, and rendered caches what renderer gave.
	external map[string]string
	used     map[string]bool
	rendered map[string]string
}

func analyze(reg *Registry, d *doc.Document) *analysis {
	a := &analysis{reg: reg, doc: d, stateful: map[string]bool{}, sized: map[string]bool{}, nodeSized: map[*doc.Node]bool{}, renderer: defaultRenderer}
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
			// A spring is state of the model too.
			stateful = stateful || n.Motion != nil
			return !k.holdsParts()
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
	if a.inContent(n) {
		// The content of a container widget (a viewport's blocks) is laid
		// out by the widget's content method, which sizes nothing.
		a.nodeSized[n] = false
		return false
	}
	var v bool
	if n.Kind == "instance" {
		_, v = a.compState(instanceRef(n))
	} else {
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil {
			v = a.widgetSized(n, k)
		}
		if !k.holdsParts() {
			for _, ch := range n.Children {
				v = a.sizes(ch) || v
			}
		}
	}
	a.nodeSized[n] = v
	return v
}

// inContent reports whether a node is in the content of a container widget
// (a viewport's blocks).
func (a *analysis) inContent(n *doc.Node) bool {
	if a.content == nil {
		a.content = map[*doc.Node]bool{}
		var mark func(n *doc.Node, in bool)
		mark = func(n *doc.Node, in bool) {
			if in {
				a.content[n] = true
			}
			k := a.reg.Kind(n.Kind)
			for _, ch := range n.Children {
				mark(ch, in || (k != nil && k.Layout != nil))
			}
		}
		for _, s := range a.doc.Screens {
			mark(s.Root, false)
			for _, o := range s.Overlays {
				mark(o, false)
			}
		}
		for _, c := range a.doc.Components {
			mark(c.Root, false)
		}
	}
	return a.content[n]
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
			k := a.reg.Kind(n.Kind)
			if k.Widget != nil {
				out = append(out, n)
			}
			return !k.holdsParts()
		})
	}
	return out
}

// readsClock reports whether a tree holds widgets whose view reads the
// clock (a stopwatch), directly or in components.
func (a *analysis) readsClock(roots ...*doc.Node) bool {
	for _, n := range a.widgetNodes(roots...) {
		if n.Kind == "instance" {
			if a.readsClock(a.doc.Component(instanceRef(n)).Root) {
				return true
			}
		} else if a.reg.Kind(n.Kind).Widget.impl.readsClock() {
			return true
		}
	}
	return false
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
		if k.holdsParts() {
			return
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

// newEventBinding makes the key.Binding of an event binding: the keys of
// its event, if a key fires it.
func newEventBinding(b *doc.Binding, ev *eventImpl) binding {
	c := *b
	c.Keys = ev.spec.Keys
	if len(c.Keys) == 0 {
		return binding{b: b, k: key.NewBinding(key.WithDisabled())}
	}
	nb := newBinding(&c)
	nb.b = b
	return nb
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
	// motions are the springs of its blocks by node ID (see motion), and
	// moved the blocks that have one, in document order.
	motions map[string]*motion.Motion
	moved   []*doc.Node
}

// newModel mirrors a generated constructor: the widgets in document order,
// each set up. A container widget gets its content when it is first sized.
func (a *analysis) newModel(roots ...*doc.Node) *modelState {
	m := &modelState{widgets: map[string]live{}, parts: map[string]*modelState{}, motions: map[string]*motion.Motion{}}
	for _, n := range a.motionNodes(roots...) {
		mo := newMotion(a.reg, n)
		m.motions[n.ID] = &mo
		m.moved = append(m.moved, n)
	}
	for _, n := range a.widgetNodes(roots...) {
		m.order = append(m.order, n)
		if n.Kind == "instance" {
			m.parts[n.ID] = a.newModel(a.doc.Component(instanceRef(n)).Root)
			continue
		}
		k := a.reg.Kind(n.Kind)
		m.widgets[n.ID] = k.Widget.impl.newLive(a.widgetProps(n))
	}
	return m
}

// widgetProps are the props a widget is set up from, with the background
// it sits on: its own, or what its containers give it, as the canvas draws
// it. A component's blocks inherit nothing from where it is placed.
func (a *analysis) widgetProps(n *doc.Node) Props {
	if a.bgs == nil {
		a.bgs = map[*doc.Node]string{}
		var walk func(n *doc.Node, inh inherit)
		walk = func(n *doc.Node, inh inherit) {
			k := a.reg.Kind(n.Kind)
			if k == nil || n.Kind == "instance" {
				return
			}
			b := resolveBox(n, k, inh)
			if k.Widget != nil {
				a.bgs[n] = b.bg
			}
			if k.Owns {
				return
			}
			for _, ch := range n.Children {
				walk(ch, b.child())
			}
		}
		for _, s := range a.doc.Screens {
			walk(s.Root, inherit{})
			for _, o := range s.Overlays {
				walk(o, inherit{})
			}
		}
		for _, c := range a.doc.Components {
			walk(c.Root, inherit{})
		}
	}
	k := a.reg.Kind(n.Kind)
	return Props{node: n, kind: k, bg: a.bgs[n], files: a.files}
}

// copy is the model's struct value copied, as Go copies a model passed by
// value.
func (m *modelState) copy() *modelState {
	c := &modelState{widgets: make(map[string]live, len(m.widgets)), parts: make(map[string]*modelState, len(m.parts)), order: m.order,
		motions: make(map[string]*motion.Motion, len(m.motions)), moved: m.moved}
	for id, w := range m.widgets {
		c.widgets[id] = w.copy()
	}
	for id, mo := range m.motions {
		v := *mo
		c.motions[id] = &v
	}
	for id, p := range m.parts {
		c.parts[id] = p.copy()
	}
	return c
}

// updateAll passes a message to every widget that takes messages, as the
// generated updateAll does (and, in components, Update), and batches their
// commands in the same order.
func (m *modelState) updateAll(a *analysis, msg tea.Msg, screen string, insts []string) tea.Cmd {
	var cmds []tea.Cmd
	for _, n := range m.order {
		if p, ok := m.parts[n.ID]; ok {
			cmds = append(cmds, p.updateAll(a, msg, screen, append(append([]string(nil), insts...), n.ID)))
			continue
		}
		if k := a.reg.Kind(n.Kind); k.Widget.impl.updates() {
			w := m.widgets[n.ID]
			cmds = append(cmds, route(k, screen, doc.FocusPath(insts, n.ID), w, w.update(msg)))
		}
	}
	return tea.Batch(cmds...)
}

// claimsQuit reports whether a widget of the screen's focus order can keep
// ctrl+c (a form whose abort key it is): the app then asks the screen
// before it quits.
func (a *analysis) claimsQuit(s *doc.Screen) bool {
	for _, st := range a.focusOrder(s) {
		if c, ok := st.kind.Widget.impl.(interface {
			claimsKey(p Props, key string) bool
		}); ok && c.claimsKey(props{node: st.node, kind: st.kind}, quitKey) {
			return true
		}
	}
	return false
}

// route wraps a widget's command so that its replies come back to it (see
// routed), for kinds that have replies, and so that the tea.Tick commands it
// leads to are held for as long as the widget makes them wait.
func route(k *Kind, screen, path string, w live, cmd tea.Cmd) tea.Cmd {
	r := &routed{screen: screen, path: path, address: k.Widget.impl.replies()}
	if r.address {
		r.from = k.Widget.impl.instance(w)
	}
	if wait := k.Widget.impl.waits(); wait != nil {
		r.wait = func() time.Duration { return wait(w) }
	}
	if !r.address && r.wait == nil {
		return cmd
	}
	return r.wrap(cmd)
}

// timed wraps a widget's command so that its tea.Tick commands are held for
// as long as the widget makes them wait, without addressing its replies:
// what Init and Focus return, which the generated code does not wrap.
func timed(k *Kind, w live, cmd tea.Cmd) tea.Cmd {
	wait := k.Widget.impl.waits()
	if wait == nil {
		return cmd
	}
	return (&routed{wait: func() time.Duration { return wait(w) }}).wrap(cmd)
}

// widget finds the running widget of a focus stop.
func (m *modelState) widget(st focusStop) live {
	return m.widgetOn(st.insts, st.node)
}

// widgetOn finds a running widget through the instances that lead to it.
func (m *modelState) widgetOn(insts []*doc.Node, n *doc.Node) live {
	for _, in := range insts {
		m = m.parts[in.ID]
	}
	return m.widgets[n.ID]
}

// Messages a binding asks the app for: the generated program sends them as
// commands (showScreen, goBack) and the app handles them.
type (
	showScreenMsg struct{ screen string }
	backMsg       struct{}
)

// eventBinding is an event binding of a screen, with the widget it is
// about.
type eventBinding struct {
	b     binding
	ev    *eventImpl
	node  *doc.Node
	kind  *Kind
	insts []*doc.Node
	// stop is the widget's place in the focus order, or -1.
	stop int
}

// eventBindings resolves the event bindings of a screen.
func (a *analysis) eventBindings(s *doc.Screen, stops []focusStop) []eventBinding {
	var out []eventBinding
	for _, b := range s.Keys {
		if b.Event == nil {
			continue
		}
		if b.Event.Name == doc.EventRest {
			n, insts := resolveBlock(a.reg, a.doc, s, b.Event.Path)
			if n == nil || n.Motion == nil {
				continue // Validate refuses it
			}
			out = append(out, eventBinding{b: binding{b: b, k: key.NewBinding(key.WithDisabled())}, ev: restEvent, node: n, kind: a.reg.Kind(n.Kind), insts: insts, stop: -1})
			continue
		}
		n, insts := resolveWidget(a.reg, a.doc, s, b.Event.Path)
		if n == nil {
			continue // Validate refuses it
		}
		k := a.reg.Kind(n.Kind)
		ev := k.Widget.event(b.Event.Name)
		if ev == nil {
			continue
		}
		eb := eventBinding{b: newEventBinding(b, ev), ev: ev, node: n, kind: k, insts: insts, stop: -1}
		for i, st := range stops {
			if st.path == b.Event.Path {
				eb.stop = i
			}
		}
		out = append(out, eb)
	}
	return out
}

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
	keys    []binding // the key bindings
	events  []eventBinding
	// help is what a help widget of the screen shows: the bindings with
	// keys (key bindings, events fired by a key) that have a help text.
	help  []binding
	sized bool
	// clock is set when a widget of the screen reads the clock when drawn.
	clock bool
	// replies is set when a widget of the screen has replies (routed).
	replies bool
	// handlesKeys is set when the screen has bindings or widgets that take
	// the keyboard: the app then passes it key presses and pastes.
	handlesKeys bool
	// The loop of frames of the screen's springs (see motions.go): loop
	// counts the loops started, framing tells that a frame is on its way.
	loop    int
	framing bool
	// animates is set when the screen has springs or widgets that animate
	// themselves: it then has shown, which the app calls.
	animates bool
}

// newScreen mirrors the generated constructor.
func (a *analysis) newScreen(s *doc.Screen) *screenState {
	st := &screenState{a: a, screen: s, width: 80, height: 24, focus: -1, hidden: map[string]bool{}, returns: map[string]int{}}
	for _, b := range s.Keys {
		if b.Event == nil {
			st.keys = append(st.keys, newBinding(b))
		}
	}
	for _, o := range s.Overlays {
		st.returns[o.ID] = -1
	}
	st.model = a.newModel(append([]*doc.Node{s.Root}, s.Overlays...)...)
	st.stops = a.focusOrder(s)
	st.events = a.eventBindings(s, st.stops)
	for _, b := range s.Keys {
		if b.Event == nil {
			st.help = append(st.help, newBinding(b))
			continue
		}
		for _, e := range st.events {
			// An event whose widget never has the keyboard never fires: the
			// help leaves it out, as the export does (see wiredBindings).
			if e.b.b == b && e.ev.trigger == onKey && e.stop >= 0 {
				st.help = append(st.help, e.b)
			}
		}
	}
	st.sized = a.screenSized(s)
	st.animates = a.animates(append([]*doc.Node{s.Root}, s.Overlays...)...)
	st.replies = st.hasReplies()
	st.clock = a.readsClock(append([]*doc.Node{s.Root}, s.Overlays...)...)
	for _, o := range s.Overlays {
		if (props{node: o, kind: a.reg.Kind(o.Kind)}).Bool("hidden") {
			st.hidden[o.ID] = true
		}
	}
	st.handlesKeys = len(st.keys) > 0 || len(st.stops) > 0
	for _, w := range a.blurredAtStart(s, st.stops) {
		st.model.widgetOn(w.insts, w.node).blur()
	}
	if len(st.stops) > 0 {
		st.setFocus(0, 1)
	}
	return st
}

// blurredAtStart are the widgets of a screen that look as if they had the
// keyboard as they start (a form focuses its first field) but are no stop
// of its focus order (a form that does not take focus): the screen blurs
// them when it is made, as the generated constructor does.
func (a *analysis) blurredAtStart(s *doc.Screen, stops []focusStop) []focusStop {
	stop := map[string]bool{}
	for _, st := range stops {
		stop[st.path] = true
	}
	var out []focusStop
	var walk func(roots []*doc.Node, insts []*doc.Node)
	walk = func(roots []*doc.Node, insts []*doc.Node) {
		for _, n := range a.widgetNodes(roots...) {
			if n.Kind == "instance" {
				walk([]*doc.Node{a.doc.Component(instanceRef(n)).Root}, append(append([]*doc.Node(nil), insts...), n))
				continue
			}
			k := a.reg.Kind(n.Kind)
			if !k.Widget.impl.startsFocused() {
				continue
			}
			ids := make([]string, len(insts))
			for i, in := range insts {
				ids[i] = in.ID
			}
			if path := doc.FocusPath(ids, n.ID); !stop[path] {
				out = append(out, focusStop{path: path, node: n, kind: k, insts: insts})
			}
		}
	}
	walk(append([]*doc.Node{s.Root}, s.Overlays...), nil)
	return out
}

// init mirrors the generated Init: the commands of the widgets, in order.
func (s *screenState) init() tea.Cmd {
	return s.model.init(s.a)
}

// init batches the Init commands of a model's widgets, as the generated
// Init does (a component's in its own Init).
func (m *modelState) init(a *analysis) tea.Cmd {
	var cmds []tea.Cmd
	seen := map[string]bool{}
	for _, n := range m.order {
		if p, ok := m.parts[n.ID]; ok {
			cmds = append(cmds, p.init(a))
			continue
		}
		k := a.reg.Kind(n.Kind)
		p := props{node: n, kind: k}
		// The generated Init lists each command once: a widget whose Init
		// is a package function (textinput.Blink) shares it.
		code := k.Widget.impl.initCmd(p)
		if code == "" || (!strings.Contains(code, fieldTok) && seen[code]) {
			continue
		}
		seen[code] = true
		w := m.widgets[n.ID]
		cmds = append(cmds, timed(k, w, k.Widget.impl.runInit(p, w)))
	}
	return tea.Batch(cmds...)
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

// takesReplies reports whether a widget of the screen has replies (see
// routed): the screen then takes the replies addressed to it.
func (s *screenState) takesReplies() bool { return s.replies }

// hasReplies computes takesReplies.
func (s *screenState) hasReplies() bool {
	takes := false
	var walk func(m *modelState)
	walk = func(m *modelState) {
		for _, n := range m.order {
			if p, ok := m.parts[n.ID]; ok {
				walk(p)
			} else if s.a.reg.Kind(n.Kind).Widget.impl.replies() {
				takes = true
			}
		}
	}
	walk(s.model)
	return takes
}

// send mirrors the generated screen Update, and returns its command: the
// message, then the events whose widget changed state with it (a form
// completed), each compared with its state before the message, so that it
// fires once.
func (s *screenState) send(msg tea.Msg) tea.Cmd {
	var before []int
	for _, e := range s.events {
		if e.ev.trigger == onEdge {
			before = append(before, e.ev.state(s.model.widgetOn(e.insts, e.node)))
		}
	}
	cmd := s.handle(msg)
	i := 0
	for _, e := range s.events {
		if e.ev.trigger != onEdge {
			continue
		}
		after := e.ev.state(s.model.widgetOn(e.insts, e.node))
		if e.ev.edge(before[i], after) {
			return tea.Batch(cmd, s.runEvent(e))
		}
		i++
	}
	return cmd
}

// handle mirrors the body of the generated screen Update.
func (s *screenState) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
		return nil
	case frameMsg:
		return s.frame(msg)
	case tea.KeyPressMsg:
		if s.handlesKeys {
			return s.keyPress(msg)
		}
	case tea.PasteMsg:
		if len(s.stops) > 0 {
			return s.updateFocused(msg)
		}
	}
	if r, ok := msg.(replyMsg); ok && s.takesReplies() {
		// A reply goes back to the widget whose command gave it, wherever
		// the keyboard is.
		if r.screen != s.screen.ID {
			return nil
		}
		n, w := s.model.widgetAt(r.path)
		if w == nil {
			return nil
		}
		k := s.a.reg.Kind(n.Kind)
		if r.from != nil && r.from != k.Widget.impl.instance(w) {
			// A reply for the widget a verb replaced ("Start again"): the
			// one in its place did not ask for it.
			return nil
		}
		return route(k, r.screen, r.path, w, w.update(r.msg))
	}
	if evs := s.eventsOf(msg); evs != nil {
		// The message of an event (a timer's timeout) runs its binding; the
		// widgets do not take it.
		for _, e := range evs {
			if e.ev.fires(s.model.widgetOn(e.insts, e.node), msg) {
				return s.runEvent(e)
			}
		}
		return nil
	}
	return s.model.updateAll(s.a, msg, s.screen.ID, nil)
}

// takesWheel reports whether a widget of the focus order takes the mouse
// wheel: the screen then has a wheel method.
func (s *screenState) takesWheel() bool {
	for _, st := range s.stops {
		if st.kind.Widget.impl.wheel() != nil {
			return true
		}
	}
	return false
}

// wheel mirrors the generated wheel: the mouse wheel scrolls the widget
// that has the keyboard, if it scrolls.
func (s *screenState) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	if s.focus < 0 {
		return nil
	}
	st := s.stops[s.focus]
	wh := st.kind.Widget.impl.wheel()
	if wh == nil {
		return nil
	}
	w := s.model.widget(st)
	if wh.native {
		return w.update(msg)
	}
	switch msg.Button {
	case tea.MouseWheelUp:
		wh.turn(w, true)
	case tea.MouseWheelDown:
		wh.turn(w, false)
	}
	return nil
}

// eventsOf returns the event bindings fired by messages of msg's type (a
// timer's timeout), or nil when the screen has none.
func (s *screenState) eventsOf(msg tea.Msg) []eventBinding {
	var out []eventBinding
	for _, e := range s.events {
		if e.ev.trigger == onMsg && e.ev.isMsg(msg) {
			out = append(out, e)
		}
	}
	return out
}

// resize mirrors the generated resize: it lays the screen out and keeps the
// sizes it gives the widgets.
func (s *screenState) resize() {
	c := s.a.context(s.a.external)
	c.sizing = true
	c.screen(s)
}

// run runs a binding's action, as the generated keyPress (or the handler
// of an event) does.
func (s *screenState) run(b *doc.Binding) tea.Cmd {
	switch b.Action {
	case doc.ActionFocusNext:
		return s.focusNext()
	case doc.ActionFocusPrev:
		return s.focusPrev()
	case doc.ActionOverlay:
		return s.toggle(b.Target)
	case doc.ActionScreen:
		return msgCmd(showScreenMsg{b.Target})
	case doc.ActionBack:
		return msgCmd(backMsg{})
	case doc.ActionQuit:
		return tea.Quit
	case doc.ActionWidget:
		n, insts := resolveWidget(s.a.reg, s.a.doc, s.screen, b.Target)
		k := s.a.reg.Kind(n.Kind)
		w := s.model.widgetOn(insts, n)
		cmd := k.Widget.verb(b.Verb).run(w, props{node: n, kind: k}, b)
		return route(k, s.screen.ID, b.Target, w, cmd)
	case doc.ActionAnimate:
		return s.animateBlock(b)
	}
	return nil
}

// runEvent runs the bindings of the event e fired, in document order: one
// event may have several. Their commands go together, in one batch, after
// all of their actions ran; Bubble Tea delivers their messages in any
// order, so at most one of them leaves the screen (see eventRace). The
// generated code does the same.
func (s *screenState) runEvent(e eventBinding) tea.Cmd {
	var cmds []tea.Cmd
	n := 0
	for _, x := range s.events {
		if *x.b.b.Event == *e.b.b.Event {
			cmds = append(cmds, s.run(x.b.b))
			n++
		}
	}
	if n > 1 {
		s.a.several++
	}
	return tea.Batch(s.bindings(cmds)...)
}

// bindings returns the commands of the bindings of one event. Bubble Tea
// runs them, in one batch, each in a goroutine of its own: their messages
// come in any order. The executor delivers them in order; in a test that
// reverses them (analysis.reverse), each binding's command is marked
// (markBinding) and its messages tagged, and the executor delivers the
// messages of the last binding first (see pick).
func (s *screenState) bindings(cmds []tea.Cmd) []tea.Cmd {
	if !s.a.reverse || len(cmds) < 2 {
		return cmds
	}
	s.a.groups++
	out := make([]tea.Cmd, len(cmds))
	for i, c := range cmds {
		out[i] = markBinding(s.a.groups, i, c)
	}
	return out
}

// keyPress mirrors the generated keyPress: the key that closes the overlay
// holding the keyboard, then the events of the widget that has the keyboard
// (enter chooses an item), then the screen's bindings unless that widget
// takes the key, then the widget.
func (s *screenState) keyPress(k tea.KeyPressMsg) tea.Cmd {
	// The key that toggles the overlay holding the keyboard closes it,
	// whatever the focused widget does with that key.
	if o := s.holder(); o != "" {
		for _, b := range s.keys {
			if b.b.Action == doc.ActionOverlay && b.b.Target == o && key.Matches(k, b.k) {
				return s.toggle(o)
			}
		}
	}
	for _, e := range s.events {
		if e.ev.trigger == onKey && e.stop >= 0 && e.stop == s.focus && key.Matches(k, e.b.k) && e.ev.fires(s.model.widget(s.stops[e.stop]), k) {
			return s.runEvent(e)
		}
	}
	if !s.takesKey(k) {
		for _, b := range s.keys {
			if key.Matches(k, b.k) {
				return s.run(b.b)
			}
		}
	}
	return s.updateFocused(k)
}

// takesKey mirrors the generated takesKey: whether the widget that has the
// keyboard keeps a key, as typed text, as a key of its own key map or as
// the key of one of its events.
func (s *screenState) takesKey(k tea.KeyPressMsg) bool {
	if s.focus < 0 {
		return false
	}
	st := s.stops[s.focus]
	w := s.model.widget(st)
	if t := st.kind.Widget.impl.textWhen(); t != nil && k.Text != "" && t.fn(w) {
		return true
	}
	if c := st.kind.Widget.impl.ownKeys(); c != nil && c.takes(w, k) {
		return true
	}
	if c := st.kind.Widget.impl.keyTest(); c != nil && c.fn(w, k) {
		return true
	}
	for _, e := range s.events {
		if e.ev.trigger == onKey && e.stop == s.focus && key.Matches(k, e.b.k) {
			return true
		}
	}
	return false
}

// updateFocused mirrors the generated updateFocused: the message goes to
// the widget that has the keyboard, and its events that follow an update
// (a file picker's selection) run their bindings.
func (s *screenState) updateFocused(msg tea.Msg) tea.Cmd {
	if s.focus < 0 {
		return nil
	}
	st := s.stops[s.focus]
	w := s.model.widget(st)
	cmd := route(st.kind, s.screen.ID, st.path, w, w.update(msg))
	for _, e := range s.events {
		if e.ev.trigger == onAfter && e.stop == s.focus && e.ev.fires(w, msg) {
			return tea.Batch(cmd, s.runEvent(e))
		}
	}
	return cmd
}

// stopShown reports whether the stop at place i is on screen: a widget in a
// hidden overlay does not take the keyboard.
func (s *screenState) stopShown(i int) bool {
	o := s.stops[i].overlay
	return o == nil || !s.hidden[o.ID]
}

// setFocus mirrors the generated setFocus: the keyboard goes to the stop at
// place i, or the next shown one in the direction of step, counting round.
func (s *screenState) setFocus(i, step int) tea.Cmd {
	n := len(s.stops)
	if n == 0 {
		return nil
	}
	s.focus = -1
	for range n {
		i = (i%n + n) % n
		if s.stopShown(i) {
			s.focus = i
			break
		}
		i += step
	}
	// The others lose the keyboard; the one that keeps it is not blurred on
	// the way (a form checks the field it blurs).
	for j, st := range s.stops {
		if j != s.focus {
			s.model.widget(st).blur()
		}
	}
	if s.focus >= 0 {
		st := s.stops[s.focus]
		w := s.model.widget(st)
		return timed(st.kind, w, w.focus())
	}
	return nil
}

func (s *screenState) focusNext() tea.Cmd { return s.setFocus(s.focus+1, 1) }

func (s *screenState) focusPrev() tea.Cmd { return s.setFocus(s.focus-1, -1) }

// toggle mirrors the generated toggle of an overlay: shown, it takes the
// keyboard if it holds a widget that takes it; hidden, it passes the
// keyboard on.
func (s *screenState) toggle(id string) tea.Cmd {
	s.hidden[id] = !s.hidden[id]
	if !s.hidden[id] && s.overlayMoves(id) {
		// Its blocks that appear from somewhere start there, and what was
		// moving when it hid goes on.
		return tea.Batch(s.appear(id), s.toggleFocus(id))
	}
	return s.toggleFocus(id)
}

// toggleFocus moves the keyboard as an overlay shows or hides: shown, it
// takes the keyboard if it holds a widget that takes it; hidden, it passes
// the keyboard on.
func (s *screenState) toggleFocus(id string) tea.Cmd {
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
		return nil
	}
	switch {
	case !s.hidden[id]:
		s.returns[id] = s.focus
		return s.setFocus(first, 1)
	case holds && s.returns[id] < 0:
		return s.setFocus(s.focus+1, 1)
	case holds:
		// Back to where the keyboard was when the overlay showed, or the
		// next stop on screen after it.
		return s.setFocus(s.returns[id], 1)
	}
	return nil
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
	files   sampleFS
	// Quit is set when the program quit.
	Quit bool
	// Crash is set when a widget panicked: the program crashes there too
	// (a Bubbles bug the export does not work around). The app takes no
	// more messages.
	Crash string
	// Unknown lists the commands the executor did not know (none, unless
	// Bubbles grew one): they were left out.
	Unknown []string
	// Truncated is set when a chain of commands answering each other ran
	// past maxFollowUps messages: the rest were left out.
	Truncated bool
	// quitClaim is set when a widget of a screen can keep ctrl+c (a form
	// whose abort key it is): the app asks the screen shown before it quits.
	quitClaim bool
	// shownChanged is set when a message reached the screen shown (or the
	// screen shown changed) since the last frame.
	shownChanged bool
	frame        *RenderResult
	frameKey     string
	// The clock (see clock.go): now is the time since the app started, and
	// held are the commands waiting for their time, in the order they were
	// held.
	now   time.Duration
	held  []*heldCmd
	holds int
	// background, set in the browser, runs a held command without waiting
	// for its timer (see runHeld).
	background bool
	// onClock, when set, is told the clock as it moves (see OnClock).
	onClock func(now time.Duration)
}

// AppOption sets up an App.
type AppOption func(*App)

// defaultRenderer renders external content where nothing else is said:
// nil, so that the host fills what is missing (the tests of this package
// set it to the native Markdown renderer).
var defaultRenderer Renderer

// WithRenderer renders external content natively (see Renderer); nil asks
// the host for all of it, as in the browser.
func WithRenderer(r Renderer) AppOption {
	return func(app *App) { app.a.renderer = r }
}

// WithFiles makes file pickers read the directory root on disk instead of
// the design's sample files: the tests create those files there.
func WithFiles(root string) AppOption {
	return func(app *App) { app.files = diskFS{root: root} }
}

// NewApp starts a design on a screen, as `go run . -screen` does. Run Init
// next, as Bubble Tea does.
func NewApp(reg *Registry, d *doc.Document, start string, opts ...AppOption) (*App, error) {
	if err := reg.Validate(d); err != nil {
		return nil, err
	}
	if d.Screen(start) == nil {
		return nil, fmt.Errorf("no screen %q", start)
	}
	a := analyze(reg, d)
	a.used = map[string]bool{}
	app := &App{a: a, byID: map[string]*screenState{}, current: start, keys: newBindings(d.Keys), shownChanged: true}
	app.files = a.samples()
	for _, o := range opts {
		o(app)
	}
	a.files = app.files
	for _, s := range d.Screens {
		st := a.newScreen(s)
		// As the generated constructor does: the program's first frame,
		// drawn before any message, draws what appears from somewhere
		// there. (The canvas draws the design at rest: not here.)
		st.appearAll()
		app.screens = append(app.screens, st)
		app.byID[s.ID] = st
		app.quitClaim = app.quitClaim || a.claimsQuit(s)
	}
	// Bubble Tea draws the first frame before any message, the terminal
	// size included: the start screen is laid out at 80x24 for it, as the
	// generated newApp does.
	if cur := app.byID[start]; cur.sized {
		cur.resize()
	}
	return app, nil
}

// Init mirrors the generated app's Init: the commands of every screen, in
// order.
func (app *App) Init() tea.Cmd {
	var cmds []tea.Cmd
	for _, s := range app.screens {
		cmds = append(cmds, s.init())
	}
	if app.animates() {
		// The screen shown first is shown: what appears there starts.
		cmds = append(cmds, msgCmd(startedMsg{}))
	}
	return tea.Batch(cmds...)
}

// animates reports whether a screen of the app animates (see
// screenState.animates): the app then tells each screen it shows.
func (app *App) animates() bool {
	for _, s := range app.screens {
		if s.animates {
			return true
		}
	}
	return false
}

// Start runs Init and the messages it leads to, as Bubble Tea does when a
// program starts.
func (app *App) Start() {
	app.follow(app.Init())
}

// Screen returns the ID of the screen shown.
func (app *App) Screen() string { return app.current }

// Send passes a message to the app, as the generated app's Update does, and
// returns the command Update returns.
func (app *App) Send(msg tea.Msg) (cmd tea.Cmd) {
	if app.Quit || app.Crash != "" {
		return nil
	}
	defer func() {
		if r := recover(); r != nil {
			app.Crash = fmt.Sprint(r)
			cmd = nil
		}
	}()
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		cmd = app.keyPress(msg)
	case tea.PasteMsg:
		cmd = app.updateScreen(msg)
	case tea.MouseWheelMsg:
		if app.wheels() {
			// The wheel goes to the screen shown, if it scrolls.
			if cur := app.byID[app.current]; cur.takesWheel() {
				cmd = cur.wheel(msg)
			}
		} else {
			cmd = app.broadcast(msg)
		}
	case showScreenMsg:
		cmd = app.show(msg.screen)
	case backMsg:
		cmd = app.back()
	case startedMsg:
		cmd = app.shown()
	case frameMsg, progress.FrameMsg:
		// Only the screen shown animates: a frame of another one is
		// dropped, and its springs stay where they are until it shows.
		if cur := app.byID[app.current]; cur.animates {
			cmd = cur.send(msg)
		}
	case tea.QuitMsg:
		app.Quit = true
		return nil
	case readRequest:
		// A file picker read a directory: the program's readDir command
		// answers with its entries, which every screen gets.
		cmd = app.broadcast(app.files.answer(msg))
	case replyMsg:
		// The same read made by a widget whose replies come back to it.
		if r, ok := msg.msg.(readRequest); ok {
			msg.msg = app.files.answer(r)
		}
		cmd = app.broadcast(msg)
	default:
		cmd = app.broadcast(msg)
	}
	// Every message reaches the screen shown, which the app then sizes, as
	// the generated one does. Other screens are never laid out or drawn.
	app.shownChanged = true
	if cur := app.byID[app.current]; cur.sized {
		cur.resize()
	}
	return cmd
}

// Mouse reports whether the app has the mouse: while the screen shown
// takes the mouse wheel, as the generated View turns it on.
func (app *App) Mouse() bool { return app.byID[app.current].takesWheel() }

// wheels reports whether a screen of the app takes the mouse wheel: the
// app then passes the wheel to the screen shown.
func (app *App) wheels() bool {
	for _, s := range app.screens {
		if s.takesWheel() {
			return true
		}
	}
	return false
}

// broadcast passes a message to every screen, as the generated app's
// Update passes it every message but keys and pastes.
func (app *App) broadcast(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, len(app.screens))
	for i, s := range app.screens {
		cmds[i] = s.send(msg)
	}
	return tea.Batch(cmds...)
}

// Run sends a message, then the messages its commands lead to (see
// executor.go), until there are none, the program quits or crashes.
func (app *App) Run(msg tea.Msg) {
	app.follow(app.Send(msg))
}

// follow delivers the messages a command leads to, in order.
func (app *App) follow(cmd tea.Cmd) {
	queue := app.expand(cmd, nil)
	for n := 0; len(queue) > 0 && !app.Quit && app.Crash == ""; n++ {
		if n == maxFollowUps {
			app.Truncated = true
			return
		}
		at := pick(queue, 0, nil)
		msg := untag(queue[at])
		queue = app.expand(app.Send(msg), append(queue[:at:at], queue[at+1:]...))
	}
}

// expand runs the commands of cmd that answer at once (see executor.go),
// and holds those that wait for time (see hold).
func (app *App) expand(cmd tea.Cmd, queue []tea.Msg) []tea.Msg {
	n := len(queue)
	queue = expand(cmd, queue, func(name string) { app.Unknown = append(app.Unknown, name) })
	out := queue[:n]
	for _, msg := range queue[n:] {
		if h, ok := msg.(heldMsg); ok {
			app.hold(h)
			continue
		}
		out = append(out, msg)
	}
	return out
}

// updateScreen passes a key press, a paste or a reply to the screen shown.
func (app *App) updateScreen(msg tea.Msg) tea.Cmd {
	if cur := app.byID[app.current]; cur.handlesKeys {
		return cur.send(msg)
	}
	return nil
}

func (app *App) keyPress(k tea.KeyPressMsg) tea.Cmd {
	cur := app.byID[app.current]
	// ctrl+c quits unless a binding takes it, or the widget that has the
	// keyboard does (a form whose abort key it is).
	claimed := app.quitClaim && cur.takesKey(k)
	if k.String() == quitKey && !bindsKey(app.a.doc.Keys, quitKey) && !bindsKey(cur.screen.Keys, quitKey) && !claimed {
		return tea.Quit
	}
	if !cur.takesKey(k) {
		for _, b := range app.keys {
			if !key.Matches(k, b.k) {
				continue
			}
			switch b.b.Action {
			case doc.ActionQuit:
				return tea.Quit
			case doc.ActionBack:
				return msgCmd(backMsg{})
			case doc.ActionScreen:
				return msgCmd(showScreenMsg{b.b.Target})
			case doc.ActionFocusNext:
				return cur.focusNext()
			case doc.ActionFocusPrev:
				return cur.focusPrev()
			}
			return nil
		}
	}
	return app.updateScreen(k)
}

func (app *App) show(id string) tea.Cmd {
	if id == app.current {
		return nil
	}
	app.history = append(app.history, app.current)
	app.current = id
	return app.shown()
}

func (app *App) back() tea.Cmd {
	if n := len(app.history); n > 0 {
		app.current, app.history = app.history[n-1], app.history[:n-1]
		return app.shown()
	}
	return nil
}

// shown tells the screen shown that it is (see screenState.shown).
func (app *App) shown() tea.Cmd {
	if cur := app.byID[app.current]; cur.animates {
		return cur.shown()
	}
	return nil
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

// Render draws the screen shown, as the generated app's View does. Content
// rendered by another module comes from external (see RenderRequest); what
// is missing is listed in the result. A frame is drawn again only when a
// message reached the screen shown since the last one, or when the screen
// shows the time (a stopwatch).
func (app *App) Render(external map[string]string) (*RenderResult, error) {
	if len(external) > 0 {
		// Content the host rendered since: keep it for the sizing of the
		// messages to come, and lay the screen out again with it (a
		// viewport lays out content that was missing).
		if app.a.external == nil {
			app.a.external = map[string]string{}
		}
		for k, v := range external {
			app.a.external[k] = v
		}
		if cur := app.byID[app.current]; cur.sized {
			cur.resize()
		}
	}
	cur := app.byID[app.current]
	if app.frame != nil && !app.shownChanged && externalKey(app.a.external) == app.frameKey && !cur.clock {
		return app.frame, nil
	}
	s := app.byID[app.current].copy()
	c := app.a.context(app.a.external)
	view, boxes := c.screen(s)
	// Keep what this frame and the sizing since the last one used: the host
	// gives the rest again if it is needed again.
	for k := range app.a.external {
		if !app.a.used[k] {
			delete(app.a.external, k)
		}
	}
	app.a.used = map[string]bool{}
	app.frame, app.frameKey, app.shownChanged = c.result(view, boxes, s.width, s.height), externalKey(app.a.external), false
	return app.frame, nil
}

// externalKey identifies a set of external content.
func externalKey(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%q=%d:%x;", k, len(m[k]), fnv32(m[k]))
	}
	return b.String()
}

func fnv32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

// resolveFocus finds the node a focus path leads to on a screen: each ID
// but the last is an instance, the last a widget of a focusable kind. It
// returns nil when the path leads nowhere.
func (a *analysis) resolveFocus(s *doc.Screen, path string) *doc.Node {
	n, _ := resolveWidget(a.reg, a.doc, s, path)
	if n == nil || !a.reg.Kind(n.Kind).Widget.Focusable {
		return nil
	}
	return n
}

// resolveWidget finds the widget a path leads to on a screen (see
// doc.FocusPath), with the instances on the way; nil when it leads
// nowhere.
func resolveWidget(reg *Registry, d *doc.Document, s *doc.Screen, path string) (*doc.Node, []*doc.Node) {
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
	var insts []*doc.Node
	for i, id := range ids {
		n := find(roots, id)
		if n == nil {
			return nil, nil
		}
		if i == len(ids)-1 {
			k := reg.Kind(n.Kind)
			if k == nil || k.Widget == nil {
				return nil, nil
			}
			return n, insts
		}
		if n.Kind != "instance" {
			return nil, nil
		}
		c := d.Component(instanceRef(n))
		if c == nil {
			return nil, nil
		}
		insts = append(insts, n)
		roots = []*doc.Node{c.Root}
	}
	return nil, nil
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
