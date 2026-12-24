package core

import (
	"fmt"
	"reflect"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
)

// Widget makes a kind stateful. Each node of the kind is a Bubbles model:
// the generated screen (or component) model keeps it in a field, sets it up
// in its constructor, passes it messages in Update and draws it in its view;
// the core's runtime does the same with the same model, so Play mode and the
// exported program agree.
type Widget struct {
	// Package is the import path of the model's package.
	Package string `json:"-"`
	// Type is the Go type of the field, such as textinput.Model.
	Type string `json:"-"`
	// Focusable widgets can take the keyboard: the screen's focus order
	// lists them.
	Focusable bool `json:"focusable,omitempty"`
	// Text widgets can take typed characters when they have the keyboard,
	// before the key bindings do: always (a text input) or in some states
	// only (a list while its filter is being typed).
	Text bool `json:"text,omitempty"`
	// Keys are the keys the widget handles itself while it has the
	// keyboard, from its default key map: they go to it, not to the key
	// bindings (the editor warns about bindings that use them).
	Keys []string `json:"keys,omitempty"`
	// Events are what the widget can tell the screen: an event binding runs
	// an action on one of them.
	Events []EventSpec `json:"events,omitempty"`
	// Verbs are what a binding can tell the widget to do (start a timer).
	Verbs []VerbSpec `json:"verbs,omitempty"`

	impl widgetImpl
}

// verb returns the verb of the kind with the given name, or nil.
func (w *Widget) verb(name string) *verbImpl {
	for _, v := range w.impl.verbs() {
		if v.spec.Name == name {
			return v
		}
	}
	return nil
}

// VerbSpec describes a verb of a widget kind for the editor: an action
// binding (doc.ActionWidget) tells the widget to do it.
type VerbSpec struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Value, for a verb that takes a number (a progress bar set to 80%),
	// says what the binding's value is (doc.Binding.Value).
	Value *VerbValue `json:"value,omitempty"`
}

// VerbValue is the number a verb takes: its unit, as the editor shows it,
// and its range.
type VerbValue struct {
	Unit    string `json:"unit"`
	Min     int    `json:"min"`
	Max     int    `json:"max"`
	Default int    `json:"default"`
}

// verbImpl is how a verb runs, in the generated code and in the runtime.
// Both are given the binding, so that a verb that takes a value (an
// animation's target) can read it from there.
type verbImpl struct {
	spec VerbSpec
	// code returns the statements that do it and the command they return,
	// with fieldTok for the widget.
	code func(p Props, b *doc.Binding) (stmts []string, cmd string)
	// run does the same at run time.
	run func(w live, p Props, b *doc.Binding) tea.Cmd
}

// callVerb is a verb that calls a method of the model returning a
// command: Start, Stop, Toggle, Reset. (Not generic: the wasm binary keeps
// one copy.)
func callVerb(name, label, help, method string, fn func(w live) tea.Cmd) *verbImpl {
	return &verbImpl{
		spec: VerbSpec{Name: name, Label: label, Help: help},
		code: func(Props, *doc.Binding) ([]string, string) { return nil, fieldTok + "." + method + "()" },
		run:  func(w live, _ Props, _ *doc.Binding) tea.Cmd { return fn(w) },
	}
}

// event returns the event of the kind with the given name, or nil.
func (w *Widget) event(name string) *eventImpl {
	for _, e := range w.impl.events() {
		if e.spec.Name == name {
			return e
		}
	}
	return nil
}

// EventSpec describes an event of a widget kind for the editor.
type EventSpec struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Keys fire the event while the widget has the keyboard (enter chooses
	// the item of a list); the widget then keeps them.
	Keys []string `json:"keys,omitempty"`
	// Value names what the handler of the event receives ("the item"), or "".
	Value string `json:"value,omitempty"`
}

// Event triggers.
const (
	onKey   = iota // a key of the event, while the widget has the keyboard
	onMsg          // a message the widget's commands send (timer.TimeoutMsg)
	onAfter        // the widget's update of a message (a file picker's selection)
	onEdge         // the widget's state changed with a message (a form completed)
	onRest         // the spring of a block with motion came to rest (see motions.go)
)

// eventImpl is how an event fires, in the runtime and in the generated
// code.
type eventImpl struct {
	spec    EventSpec
	trigger int
	// param and typ are the handler's parameter and its Go type, or "".
	param, typ string
	// guard is the Go of the if statement that checks the event fired and
	// binds its value to the name given ("_" when unused); fieldTok stands
	// for the widget and msg is the message.
	guard func(param string) string
	// fires is the same check at run time.
	fires func(w live, msg tea.Msg) bool
	// msgType is the Go type of the message of an onMsg event, and isMsg
	// tells it at run time.
	msgType string
	isMsg   func(msg tea.Msg) bool
	// An onEdge event compares the widget's state before and after the
	// screen handled a message, so that it fires once, when the state
	// changes (a form that is complete stays complete): state reads it at
	// run time and stateCode in Go (fieldTok for the widget); edge tells
	// whether a change fires the event, and edgeCode is the same check in
	// Go, given the Go of both states.
	state     func(w live) int
	stateCode string
	edge      func(before, after int) bool
	edgeCode  func(before, after string) string
	// paramOf is the Go type of the handler's parameter when it depends on
	// the node (a form's values), with declTok for its names; it replaces
	// typ.
	paramOf func(p Props) string
	// argCode is the Go of the handler's argument for an onEdge event, with
	// fieldTok for the widget.
	argCode string
}

// decl is a package-level declaration the code of a widget needs: a type
// shared by every widget of the kind (the item of a list), a variable of
// one node (the columns of a table), or the types and functions of one
// node (a form's model, its values and its checks). Code refers to it with
// declTok.
type decl struct {
	key  string // the token's key
	name string // the name it asks for (shared, full) or its suffix (per node)
	// shared declarations are made once for the project, in widgets.go;
	// the others once for their node, in its file.
	shared bool
	// full declarations of a node are written whole by code, with their
	// comment, in the node's file, under the name asked for.
	full bool
	// code writes the declaration of the given name; a shared or full one
	// is a declaration with its comment, a node's variable is its value.
	code func(name string) string
	// doc is the comment of a node's variable.
	doc string
}

// declTok stands for the name of a package-level declaration in code.
func declTok(key string) string { return "\x03" + key + "\x03" }

// widgetImpl is what a widget kind implements, for the runtime and for the
// generator side by side.
type widgetImpl interface {
	// newLive sets the widget up from the node's props.
	newLive(p Props) live
	// setup returns the constructor statements; fieldTok is the field.
	setup(p Props) []string
	// initCmd is the command the model's Init returns for the widget, with
	// fieldTok for the field, or "".
	initCmd(p Props) string
	// runInit is the same command at run time, or nil.
	runInit(p Props, w live) tea.Cmd
	// updates reports whether the widget takes messages other than keys
	// (spinner ticks, cursor blinks).
	updates() bool
	// textWhen is when the widget takes typed text while it has the
	// keyboard: Go code with fieldTok ("" for always) and the same check at
	// run time; nil when it never does.
	textWhen() *textCond
	// replies reports whether the messages the widget's commands give are
	// addressed back to it (see isReply): every kind's are, unless each of
	// them carries the widget's own ID, which Bubbles checks (a spinner's
	// ticks). A message without one (a list's filter matches, a text input's
	// clipboard paste, Huh's moves between fields) would otherwise reach
	// every widget that takes it, on every screen.
	replies() bool
	// instance is what tells a running widget from one a verb put in its
	// place (a form's "Start again" makes a new Huh form), or nil for a kind
	// no verb replaces: a reply for the one replaced is dropped (see
	// routed). instanceCode is the same in Go, with fieldTok for the widget.
	instance(l live) any
	instanceCode() string
	// startsFocused: the widget looks as if it had the keyboard until it is
	// blurred (a form focuses its first field as it starts), so a screen
	// blurs it when it is no stop of its focus order.
	startsFocused() bool
	// events are the widget's events, and verbs what a binding can tell it
	// to do.
	events() []*eventImpl
	verbs() []*verbImpl
	// decls are the package-level declarations its code needs.
	decls(p Props) []decl
	// readsClock reports whether its view reads the clock.
	readsClock() bool
	// wheel is how the mouse wheel scrolls the widget while it has the
	// keyboard, or nil when it does not.
	wheel() *wheelImpl
	// focusCode returns the statements that give the keyboard to the widget
	// and take it away, and the expression that tells whether it has it;
	// "" for widgets without focus state.
	// focusCmd reports whether the focus statement returns a command (a
	// text input's cursor blink), which setFocus returns.
	focusCode() (focus, blur, focused string)
	focusCmd() bool
	// sized reports whether the layout gives the widget a size it keeps
	// (on an axis the box does not hug).
	sized(b *box) bool
	// render draws the widget; with size set, it first gives it its inner
	// box size (as the generated resize does).
	render(l *Leaf, w live, width, height dim, size bool) string
	// emit writes the same: the statements that size the widget, and the
	// expression that draws it, with fieldTok for the field.
	emit(l *Leaf, width, height dim) (stmts []string, expr string)
	// moving, for a widget that animates itself (a progress bar), tells
	// whether it moves and how to start its frames again: a screen shown
	// again goes on with what it left in flight.
	moving() *movingImpl
	// waits, for a widget whose commands include tea.Tick (a spinner's next
	// frame, a timer's next second, a progress bar's next frame), is how long
	// they wait in the widget's state; nil for a kind that gives none.
	waits() func(w live) time.Duration
	// afterUpdate returns the statements that follow every Update of the
	// widget, with fieldTok for the field; the runtime applies the same ops.
	afterUpdate(p Props) []string
	// ownKeys describes the keys the widget handles itself while it has the
	// keyboard, or nil.
	ownKeys() *keyClaim
	// keyTest is a condition on the running widget that tells whether it
	// keeps a key while it has the keyboard (for keys that depend on its
	// state: a form's focused field), or nil.
	keyTest() *keyCond
	// typeOf is the Go type of the widget's field for a node: the kind's
	// Widget.Type, or a type generated for the node (a form), with declTok
	// for its name.
	typeOf(p Props) string
}

// keyCond tells whether a running widget keeps a key: Go code with fieldTok
// for the widget and msg for the key press, and the same check at run time.
type keyCond struct {
	code string
	fn   func(w live, k tea.KeyPressMsg) bool
}

// keyClaim is the part of a widget's key map that it keeps while it has the
// keyboard: those keys go to it before the key bindings. The fields are
// read from the widget's real KeyMap type, so a Bubbles update that adds a
// key cannot leave it out; a kind only names the fields that yield to the
// bindings (a text input's suggestion keys).
type keyClaim struct {
	// typ is the Go type of the key map, such as textarea.KeyMap; code is the
	// expression of the widget's key map, with fieldTok for the widget.
	typ, code string
	// fields are the key.Binding fields of the key map the widget keeps.
	fields []string
	// takes reports whether the running widget keeps a key.
	takes func(w live, k tea.KeyPressMsg) bool
	// defaults are the keys of those fields in the default key map.
	defaults []string
}

// textCond is when a widget takes typed text.
type textCond struct {
	code string
	fn   func(w live) bool
}

// dim is one axis of a widget's inner size: the runtime value and the Go
// expression of the same size, set when the box does not hug on that axis.
type dim struct {
	ok   bool
	n    int
	code string
}

// fieldTok stands for the widget's field (or local variable) in the code of
// ops, and contentTok for the joined children of a container widget. User
// text only reaches code through strconv.Quote, which escapes these bytes,
// so the tokens cannot be forged.
const (
	fieldTok   = "\x00"
	contentTok = "\x01"
)

// fill puts the field (and the content) into the code of an op.
func fill(code, field, content string) string {
	return strings.NewReplacer(fieldTok, field, contentTok, content).Replace(code)
}

// op is one statement about a widget: its Go code, with fieldTok for the
// widget's field, and the same statement for the runtime. A widget's setup
// is a list of ops, so the core and the export cannot set it up differently.
type op[T any] struct {
	code  string
	apply func(*T)
	// pre ops are statements that come before the constructor (a list's
	// delegate): their apply does nothing, the constructor's does it.
	pre bool
}

// preTok marks the code of an op that comes before the constructor.
const preTok = "\x04"

func opf[T any](apply func(*T), format string, args ...any) op[T] {
	return op[T]{code: fmt.Sprintf(format, args...), apply: apply}
}

// live is the running state of one widget.
type live interface {
	update(msg tea.Msg) tea.Cmd
	focus() tea.Cmd
	blur()
	focused() bool
	// copy returns an independent copy, as assigning the model's struct
	// value does in Go.
	copy() live
	// laid is the layout state of a container widget's content.
	laid() *laidOut
}

// widgetOf implements widgetImpl for a Bubbles model of type T.
type widgetOf[T any] struct {
	setupOps func(p Props) []op[T]
	// init is the command the model's Init returns for the widget: its Go
	// and the same command at run time.
	init   func(p Props) *cmdOp[T]
	update func(t *T, msg tea.Msg) tea.Cmd // nil: the widget takes no messages
	// keysOnly widgets take key presses and pastes alone (a table): the
	// model does not pass them every other message.
	keysOnly bool
	// Focus handling; nil for widgets without focus state.
	// focusFn gives the widget the keyboard and returns the command its
	// Focus returns, if it returns one (focusReturns).
	focusFn      func(t *T) tea.Cmd
	focusReturns bool
	blurFn       func(t *T)
	focusedFn    func(t *T) bool
	focusSrc     [3]string // focus, blur and focused code
	// sizeOn reports on which axes the layout sizes the widget.
	sizeOn func(b *box) (w, h bool)
	// sizeOps are the statements that give the widget its inner size.
	sizeOps func(p Props, width, height dim) []op[T]
	// view draws the widget.
	view func(l *Leaf) (code string, apply func(*T) string)
	// wait is how long the widget's tea.Tick commands wait, in its state
	// (see widgetImpl.waits); nil when it gives none.
	wait func(t *T) time.Duration
	// moves is set on a widget that animates itself (see widgetImpl.moving).
	moves *movesOp[T]
	// after are the ops that follow every Update of the widget (a
	// workaround of a Bubbles bug, for instance).
	after func(p Props) []op[T]
	// always is set on widgets the layout sizes whatever their box does (a
	// viewport that hugs takes its content's size).
	always bool
	// clock is set on widgets whose view reads the clock (a running
	// stopwatch): a frame with one is drawn again whatever happened.
	clock bool
	// scroll is how the mouse wheel scrolls the widget, or nil.
	scroll *wheelOf[T]
	// keys is the widget's key map: its Go type, how to read it, and the
	// fields that yield to the key bindings.
	keys *ownKeys[T]
	// text is when the widget takes typed text; nil: never.
	text *cond[T]
	// selfAddressed: no message the widget's commands give needs an
	// address, because each carries the widget's ID, which Bubbles checks (a
	// spinner's ticks, a file picker's listing), or it gives none (a
	// viewport). Every other kind's are addressed (see widgetImpl.replies).
	selfAddressed bool
	// instanceOf, for a kind a verb replaces, is what tells one running
	// widget from the next (see widgetImpl.instance).
	instanceOf *instanceOp[T]
	// focusedAtStart: see widgetImpl.startsFocused.
	focusedAtStart bool
	// evs are the widget's events, verbList its verbs and declsOf its
	// declarations.
	evs      []*eventImpl
	verbList []*verbImpl
	declsOf  func(p Props) []decl
	// keysWhen is when the running widget keeps a key, for keys that depend
	// on its state (see widgetImpl.keyTest).
	keysWhen *keyWhen[T]
	// typeFor is the Go type of a node's field when it is generated for the
	// node (see widgetImpl.typeOf).
	typeFor func(p Props) string
	// typ is the kind's Go type (Widget.Type), set at registration.
	typ string

	claim *keyClaim
}

// keyWhen is a condition on a widget and a key press: Go code with fieldTok
// for the widget and msg for the key, and the same check at run time.
type keyWhen[T any] struct {
	code string
	fn   func(t *T, k tea.KeyPressMsg) bool
}

// cmdOp is a command: its Go, with fieldTok for the widget, and the same
// command at run time.
type cmdOp[T any] struct {
	code string
	run  func(*T) tea.Cmd
}

// cond is a condition on a widget: its Go, with fieldTok for the widget
// ("" for always true), and the same check at run time.
type cond[T any] struct {
	code string
	fn   func(*T) bool
}

// ownKeys describes a widget's key map.
type ownKeys[T any] struct {
	typ   string
	get   func(t *T) any
	yield []string
	// fresh makes a widget with the default key map.
	fresh func() T
}

// movesOp tells whether a widget animates (Go with fieldTok, and the same
// at run time), and how to start its frames again.
type movesOp[T any] struct {
	code       string
	fn         func(t *T) bool
	resume     string
	resumeFunc func(t *T) tea.Cmd
}

// movingImpl is movesOp for the runtime and the generator.
type movingImpl struct {
	code, resume string
	moving       func(l live) bool
	resumeCmd    func(l live) tea.Cmd
}

func (w *widgetOf[T]) moving() *movingImpl {
	if w.moves == nil {
		return nil
	}
	m := w.moves
	return &movingImpl{
		code: m.code, resume: m.resume,
		moving:    func(l live) bool { return m.fn(&l.(*liveOf[T]).v) },
		resumeCmd: func(l live) tea.Cmd { return m.resumeFunc(&l.(*liveOf[T]).v) },
	}
}

func (w *widgetOf[T]) waits() func(l live) time.Duration {
	if w.wait == nil {
		return nil
	}
	wait := w.wait
	return func(l live) time.Duration { return wait(&l.(*liveOf[T]).v) }
}

func (w *widgetOf[T]) ownKeys() *keyClaim {
	if w.keys == nil {
		return nil
	}
	if w.claim == nil {
		w.claim = claimKeys(w.keys)
	}
	return w.claim
}

// claimKeys reads the key.Binding fields of a widget's key map type.
func claimKeys[T any](k *ownKeys[T]) *keyClaim {
	def := k.fresh()
	km := reflect.ValueOf(k.get(&def))
	yield := map[string]bool{}
	for _, f := range k.yield {
		yield[f] = true
	}
	c := &keyClaim{typ: k.typ, code: fieldTok + ".KeyMap"}
	defMap := km
	seen := map[string]bool{}
	for i := range km.NumField() {
		f := km.Type().Field(i)
		if f.Type != reflect.TypeFor[key.Binding]() || yield[f.Name] {
			continue
		}
		c.fields = append(c.fields, f.Name)
		b := defMap.Field(i).Interface().(key.Binding)
		if !b.Enabled() {
			continue // off in the widget as set up (a list's filter keys, until it filters)
		}
		for _, s := range b.Keys() {
			if !seen[s] {
				seen[s] = true
				c.defaults = append(c.defaults, s)
			}
		}
	}
	fields := c.fields
	c.takes = func(l live, msg tea.KeyPressMsg) bool {
		v := reflect.ValueOf(k.get(&l.(*liveOf[T]).v))
		for _, name := range fields {
			if key.Matches(msg, v.FieldByName(name).Interface().(key.Binding)) {
				return true
			}
		}
		return false
	}
	return c
}

// valueOf is the Bubbles model of a running widget of type T.
func valueOf[T any](l live) *T {
	if v, ok := l.(*liveOf[T]); ok {
		return &v.v
	}
	return nil
}

func (w *widgetOf[T]) newLive(p Props) live {
	l := &liveOf[T]{w: w, content: laidOut{width: -1}}
	for _, o := range w.setupOps(p) {
		o.apply(&l.v)
	}
	if w.after != nil {
		l.after = w.after(p)
	}
	return l
}

func (w *widgetOf[T]) afterUpdate(p Props) []string {
	if w.after == nil {
		return nil
	}
	var out []string
	for _, o := range w.after(p) {
		out = append(out, o.code)
	}
	return out
}

func (w *widgetOf[T]) setup(p Props) []string {
	var out []string
	for _, o := range w.setupOps(p) {
		if o.pre {
			out = append(out, preTok+o.code)
			continue
		}
		out = append(out, o.code)
	}
	return out
}

func (w *widgetOf[T]) initCmd(p Props) string {
	if w.init == nil {
		return ""
	}
	if c := w.init(p); c != nil {
		return c.code
	}
	return ""
}

func (w *widgetOf[T]) runInit(p Props, l live) tea.Cmd {
	if w.init == nil {
		return nil
	}
	if c := w.init(p); c != nil {
		return c.run(&l.(*liveOf[T]).v)
	}
	return nil
}

func (w *widgetOf[T]) textWhen() *textCond {
	if w.text == nil {
		return nil
	}
	fn := w.text.fn
	return &textCond{code: w.text.code, fn: func(l live) bool { return fn(&l.(*liveOf[T]).v) }}
}

func (w *widgetOf[T]) replies() bool { return !w.selfAddressed }

func (w *widgetOf[T]) instance(l live) any {
	if w.instanceOf == nil || l == nil {
		return nil
	}
	return w.instanceOf.fn(&l.(*liveOf[T]).v)
}

func (w *widgetOf[T]) startsFocused() bool { return w.focusedAtStart }

func (w *widgetOf[T]) instanceCode() string {
	if w.instanceOf == nil {
		return ""
	}
	return w.instanceOf.code
}

// instanceOp is what tells one running widget from another: Go code with
// fieldTok for the widget, and the same at run time.
type instanceOp[T any] struct {
	code string
	fn   func(t *T) any
}

func (w *widgetOf[T]) keyTest() *keyCond {
	if w.keysWhen == nil {
		return nil
	}
	fn := w.keysWhen.fn
	return &keyCond{code: w.keysWhen.code, fn: func(l live, k tea.KeyPressMsg) bool { return fn(&l.(*liveOf[T]).v, k) }}
}

func (w *widgetOf[T]) typeOf(p Props) string {
	if w.typeFor != nil {
		return w.typeFor(p)
	}
	return w.typ
}

func (w *widgetOf[T]) events() []*eventImpl { return w.evs }

func (w *widgetOf[T]) verbs() []*verbImpl { return w.verbList }

func (w *widgetOf[T]) readsClock() bool { return w.clock }

func (w *widgetOf[T]) wheel() *wheelImpl {
	if w.scroll == nil {
		return nil
	}
	if w.scroll.native {
		return &wheelImpl{native: true}
	}
	up, down := w.scroll.up, w.scroll.down
	return &wheelImpl{
		up: up.code, down: down.code,
		turn: func(l live, isUp bool) {
			if isUp {
				up.apply(&l.(*liveOf[T]).v)
			} else {
				down.apply(&l.(*liveOf[T]).v)
			}
		},
	}
}

// wheelOf is how the mouse wheel scrolls a widget: its own Update takes the
// wheel (a viewport), or a statement for each way (a list's cursor).
type wheelOf[T any] struct {
	native   bool
	up, down op[T]
}

// wheelImpl is wheelOf for the runtime and the generator.
type wheelImpl struct {
	native   bool
	up, down string
	turn     func(w live, up bool)
}

func (w *widgetOf[T]) decls(p Props) []decl {
	if w.declsOf == nil {
		return nil
	}
	return w.declsOf(p)
}

func (w *widgetOf[T]) updates() bool { return w.update != nil && !w.keysOnly }

func (w *widgetOf[T]) focusCode() (string, string, string) {
	return w.focusSrc[0], w.focusSrc[1], w.focusSrc[2]
}

func (w *widgetOf[T]) focusCmd() bool { return w.focusReturns }

func (w *widgetOf[T]) sized(b *box) bool {
	if w.always {
		return true
	}
	if w.sizeOn == nil {
		return false
	}
	sw, sh := w.sizeOn(b)
	return (sw && b.width.Mode != Hug) || (sh && b.height.Mode != Hug)
}

func (w *widgetOf[T]) render(l *Leaf, lv live, width, height dim, size bool) string {
	t := &lv.(*liveOf[T]).v
	if size && w.sizeOps != nil {
		for _, o := range w.sizeOps(l.P, width, height) {
			o.apply(t)
		}
	}
	_, view := w.view(l)
	return view(t)
}

func (w *widgetOf[T]) emit(l *Leaf, width, height dim) ([]string, string) {
	var stmts []string
	if w.sizeOps != nil {
		for _, o := range w.sizeOps(l.P, width, height) {
			stmts = append(stmts, o.code)
		}
	}
	code, _ := w.view(l)
	return stmts, code
}

// liveOf is a running widget of type T.
type liveOf[T any] struct {
	w       *widgetOf[T]
	v       T
	content laidOut
	after   []op[T] // applied after every update, as the generated code does
}

func (l *liveOf[T]) laid() *laidOut { return &l.content }

func (l *liveOf[T]) update(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if l.w.update != nil {
		cmd = l.w.update(&l.v, msg)
	}
	for _, o := range l.after {
		o.apply(&l.v)
	}
	return cmd
}

func (l *liveOf[T]) focus() tea.Cmd {
	if l.w.focusFn != nil {
		return l.w.focusFn(&l.v)
	}
	return nil
}

func (l *liveOf[T]) blur() {
	if l.w.blurFn != nil {
		l.w.blurFn(&l.v)
	}
}

func (l *liveOf[T]) focused() bool {
	return l.w.focusedFn != nil && l.w.focusedFn(&l.v)
}

func (l *liveOf[T]) copy() live {
	c := *l
	return &c
}

// Layout makes a container kind lay its children out as the content of its
// widget: a viewport scrolls them. The children are laid out in a column at
// the widget's inner width, again whenever that width changes, as long as
// the widget still shows them: content the developer's code sets replaces
// them for good. They cannot hold widgets.
type Layout struct {
	// Set gives the running widget its content and Get reads it back; Code
	// and GetCode are the same in Go, with fieldTok for the widget and
	// contentTok for the content.
	Set     func(w live, content string)
	Code    string
	Get     func(w live) string
	GetCode string
	// Offset returns how far the widget scrolled its content, so that the
	// boxes of the children follow.
	Offset func(w live) (x, y int)
}

// laidOut is what a container widget's model keeps about the design
// content: the width it was laid out at (-1: not yet) and the content as
// the widget gave it back.
type laidOut struct {
	width int
	shown string
}

func (w *widgetOf[T]) setType(t string) { w.typ = t }
