package core

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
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
	// Text widgets take typed characters when they have the keyboard, before
	// the key bindings do.
	Text bool `json:"text,omitempty"`

	impl widgetImpl
}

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
	// updates reports whether the widget takes messages other than keys
	// (spinner ticks, cursor blinks).
	updates() bool
	// focusCode returns the statements that give the keyboard to the widget
	// and take it away, and the expression that tells whether it has it;
	// "" for widgets without focus state.
	focusCode() (focus, blur, focused string)
	// sized reports whether the layout gives the widget a size it keeps
	// (on an axis the box does not hug).
	sized(b *box) bool
	// render sizes and draws the widget at its inner box size.
	render(l *Leaf, w live, width, height dim) string
	// emit writes the same: the statements that size the widget, and the
	// expression that draws it, with fieldTok for the field.
	emit(l *Leaf, width, height dim) (stmts []string, expr string)
	// ticker is non-nil for widgets that move on their own (spinners): Play
	// mode and the tests send their ticks as messages.
	ticker() *tickSpec
}

// tickSpec describes the ticks of a widget that moves on its own. In the
// exported program the widget's own commands send them; Play mode sends
// them on a timer, and the tests at chosen steps, so that every frame can
// be compared.
type tickSpec struct {
	// interval is how often the widget ticks, in milliseconds.
	interval func(p Props) int
	// msg is the tick of one widget, and code the same tick in Go from the
	// widget's expression.
	msg  func(w live) tea.Msg
	code func(expr string) string
	// all is the tick every widget of the kind takes, and allCode its Go.
	all     tea.Msg
	allCode string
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
}

func opf[T any](apply func(*T), format string, args ...any) op[T] {
	return op[T]{code: fmt.Sprintf(format, args...), apply: apply}
}

// live is the running state of one widget.
type live interface {
	update(msg tea.Msg)
	focus()
	blur()
	focused() bool
	// copy returns an independent copy, as assigning the model's struct
	// value does in Go.
	copy() live
}

// widgetOf implements widgetImpl for a Bubbles model of type T.
type widgetOf[T any] struct {
	setupOps func(p Props) []op[T]
	init     func(p Props) string
	update   func(t *T, msg tea.Msg) // nil: the widget takes no messages but keys
	// Focus handling; nil for widgets without focus state.
	focusFn   func(t *T)
	blurFn    func(t *T)
	focusedFn func(t *T) bool
	focusSrc  [3]string // focus, blur and focused code
	// sizeOn reports on which axes the layout sizes the widget.
	sizeOn func(b *box) (w, h bool)
	// sizeOps are the statements that give the widget its inner size.
	sizeOps func(p Props, width, height dim) []op[T]
	// view draws the widget.
	view  func(l *Leaf) (code string, apply func(*T) string)
	ticks *tickSpec
}

func (w *widgetOf[T]) ticker() *tickSpec { return w.ticks }

// valueOf is the Bubbles model of a running widget of type T.
func valueOf[T any](l live) *T {
	if v, ok := l.(*liveOf[T]); ok {
		return &v.v
	}
	return nil
}

func (w *widgetOf[T]) newLive(p Props) live {
	l := &liveOf[T]{w: w}
	for _, o := range w.setupOps(p) {
		o.apply(&l.v)
	}
	return l
}

func (w *widgetOf[T]) setup(p Props) []string {
	var out []string
	for _, o := range w.setupOps(p) {
		out = append(out, o.code)
	}
	return out
}

func (w *widgetOf[T]) initCmd(p Props) string {
	if w.init == nil {
		return ""
	}
	return w.init(p)
}

func (w *widgetOf[T]) updates() bool { return w.update != nil }

func (w *widgetOf[T]) focusCode() (string, string, string) {
	return w.focusSrc[0], w.focusSrc[1], w.focusSrc[2]
}

func (w *widgetOf[T]) sized(b *box) bool {
	if w.sizeOn == nil {
		return false
	}
	sw, sh := w.sizeOn(b)
	return (sw && b.width.Mode != Hug) || (sh && b.height.Mode != Hug)
}

func (w *widgetOf[T]) render(l *Leaf, lv live, width, height dim) string {
	t := &lv.(*liveOf[T]).v
	if w.sizeOps != nil {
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
	w *widgetOf[T]
	v T
}

func (l *liveOf[T]) update(msg tea.Msg) {
	if l.w.update != nil {
		l.w.update(&l.v, msg)
	}
}

func (l *liveOf[T]) focus() {
	if l.w.focusFn != nil {
		l.w.focusFn(&l.v)
	}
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

// Layout is a container kind's own layout: it lays the children out like
// a container, then wraps the joined block (a viewport scrolls it). Later
// stages use it for form groups and tabs.
type Layout struct {
	// Column lays the children out in a column whatever the direction prop
	// says, and Unbounded lets the column grow past the box's height (its
	// children cannot fill the height).
	Column, Unbounded bool
	// Render wraps the joined children at the box's inner size (0 and false
	// when the box hugs on an axis) and returns the block and how far the
	// children moved, so that their boxes follow.
	Render func(l *Leaf, w live, content string, width, height dim) (out string, dx, dy int)
	// Emit writes the same: statements, then the expression of the block,
	// with fieldTok for the widget's field and %[2]s for the joined children.
	Emit func(l *Leaf, width, height dim) (stmts []string, expr string)
}
