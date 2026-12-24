package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/adzpm/parfait/core/doc"
	bgjoin "github.com/adzpm/parfait/core/fill"
	"github.com/adzpm/parfait/core/motion"
)

// RenderRequest asks for one screen (or one component) at a terminal size.
type RenderRequest struct {
	Screen    string `json:"screen,omitempty"`
	Component string `json:"component,omitempty"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`

	// External holds content rendered by another wasm binary for kinds whose
	// Module is not the core, keyed by ExternalKey.
	External map[string]string `json:"external,omitempty"`

	// Show lists overlays to draw even though they start hidden: the editor
	// shows the one being edited.
	Show []string `json:"show,omitempty"`

	// Select is the node selected in the editor: a form shows the group
	// that holds it.
	Select string `json:"select,omitempty"`

	// Replay puts blocks with motion where the editor replays their spring,
	// by node ID, in cells, over their designed value.
	Replay map[string]int `json:"replay,omitempty"`

	// Renderer renders external content natively (see Renderer).
	Renderer Renderer `json:"-"`
}

// Rect is a rectangle of cells.
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Box is where one node landed on the canvas.
type Box struct {
	ID     string `json:"id"`
	Parent string `json:"parent,omitempty"`
	Kind   string `json:"kind"`
	Depth  int    `json:"depth"`
	// Rect is the border box: what Style.Width and Style.Height measure.
	Rect
	// Outer adds the margin.
	Outer Rect `json:"outer"`
	// Inner is the content area inside border and padding.
	Inner Rect `json:"inner"`
	// Dir is "row" or "column" for containers.
	Dir string `json:"dir,omitempty"`
	// Overlay is set on the root of a screen overlay.
	Overlay bool `json:"overlay,omitempty"`
	// Focus is set on the widget that has the keyboard.
	Focus bool `json:"focus,omitempty"`
}

// Warning points at a node that renders in a way the user may not expect.
type Warning struct {
	ID string `json:"id"`
	// Prop is the prop the warning is about, shown under its field, or "".
	Prop    string `json:"prop,omitempty"`
	Message string `json:"message"`
}

// ExternalRequest asks the host for the content of a node rendered by
// another module: the module renders it from Args (for Markdown, the
// arguments of markdown.Render), and the host gives it back under Key,
// which is made of the module and the arguments.
type ExternalRequest struct {
	Key    string         `json:"key"`
	Module string         `json:"module"`
	Kind   string         `json:"kind"`
	Args   map[string]any `json:"args"`
}

// Renderer renders external content where the core runs natively (the
// command-line tool, the tests): what it gives is used as if the host had
// sent it, and nothing is missing. ok is false for a module it does not
// render.
type Renderer func(r ExternalRequest) (content string, ok bool)

// RenderResult is what the canvas shows.
type RenderResult struct {
	// View is the exact string the generated screen's View() returns.
	View string `json:"view"`
	// Width and Height are the terminal size.
	Width  int `json:"width"`
	Height int `json:"height"`
	// ContentWidth and ContentHeight measure View, which can be larger than
	// the terminal; a terminal cuts what does not fit.
	ContentWidth  int               `json:"contentWidth"`
	ContentHeight int               `json:"contentHeight"`
	Grid          *Grid             `json:"grid"`
	Boxes         []Box             `json:"boxes"`
	Warnings      []Warning         `json:"warnings"`
	Missing       []ExternalRequest `json:"missing,omitempty"`
	// External lists the keys of the external content the frame drew from
	// what the host gave: the host gives them again with the next render.
	External []string `json:"external,omitempty"`
	// Focus lists the screen's focus order: the focus path and the label of
	// each widget that takes the keyboard.
	Focus []FocusEntry `json:"focus,omitempty"`
	// Events lists the widgets of the screen that have events (a list, a
	// timer...), for event bindings.
	Events []EventSource `json:"events,omitempty"`
	// GoNames are the Go names the export gives the parts of the frame's
	// forms, by node ID: each field's value (values.Email), so the editor can
	// show it.
	GoNames map[string]string `json:"goNames,omitempty"`
}

// EventSource is a widget of a screen whose kind has events or verbs, or a
// block with motion (Motion set: it has the "came to rest" event, and the
// animate action moves it).
type EventSource struct {
	Path   string `json:"path"`
	Label  string `json:"label"`
	Kind   string `json:"kind"`
	Motion bool   `json:"motion,omitempty"`
}

// FocusEntry is one place of a screen's focus order.
type FocusEntry struct {
	Path  string `json:"path"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	// Overlay names the overlay the widget is in, and Hidden tells that the
	// overlay starts hidden: its widgets take the keyboard only once shown.
	Overlay   string `json:"overlay,omitempty"`
	OverlayID string `json:"overlayId,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
}

// RenderContext is the state of one render.
type RenderContext struct {
	a        *analysis
	reg      *Registry
	doc      *doc.Document
	external map[string]string
	used     []string // the keys of external content drawn
	warnings []Warning
	missing  []ExternalRequest
	stack    []string // component IDs being rendered, against runaway recursion

	model   *modelState     // the widgets of the screen or component drawn
	keys    helpKeys        // what help widgets show here
	appKeys helpKeys        // the app-wide bindings
	show    map[string]bool // hidden overlays to draw anyway
	focused live            // the widget that has the keyboard
	// sizing is set while the layout gives the widgets their size (the
	// generated resize); drawing (View) leaves their sizes as they are.
	sizing bool
	// designed is set when the canvas draws the design at rest (Render),
	// not a running program (App.Render).
	designed bool
	// replay holds where the editor's replay of a spring puts blocks, by
	// node ID, over their designed value.
	replay map[string]int
}

func (a *analysis) context(external map[string]string) *RenderContext {
	appKeys := withHelp(newBindings(a.doc.Keys))
	return &RenderContext{a: a, reg: a.reg, doc: a.doc, external: external, appKeys: appKeys, keys: appKeys}
}

func (c *RenderContext) result(view string, boxes []Box, width, height int) *RenderResult {
	w, h := size(view)
	return &RenderResult{
		View:          view,
		Width:         width,
		Height:        height,
		ContentWidth:  w,
		ContentHeight: h,
		Grid:          NewGrid(view, width, height),
		Boxes:         boxes,
		Warnings:      c.warnings,
		Missing:       c.missing,
		External:      c.used,
		GoNames:       goNames(c.model, nil),
	}
}

// goNames collects the Go names of the fields of a model's forms, through
// its components, into out.
func goNames(m *modelState, out map[string]string) map[string]string {
	if m == nil {
		return out
	}
	for _, w := range m.widgets {
		if f := valueOf[formState](w); f != nil && f.plan != nil {
			for _, fp := range f.plan.fields {
				if fp.value != nil {
					if out == nil {
						out = map[string]string{}
					}
					out[fp.node.ID] = fp.value.name
				}
			}
		}
	}
	for _, p := range m.parts {
		out = goNames(p, out)
	}
	return out
}

// MaxTerminal is the largest terminal size the core renders.
const MaxTerminal = 1000

// Render lays out and renders one screen or component.
func Render(reg *Registry, d *doc.Document, req RenderRequest) (*RenderResult, error) {
	if err := reg.Validate(d); err != nil {
		return nil, err
	}
	return RenderValid(reg, d, req)
}

// RenderValid is Render for a document Validate accepted: the editor
// validates a document once when it loads it into the core, then renders
// it at will.
func RenderValid(reg *Registry, d *doc.Document, req RenderRequest) (*RenderResult, error) {
	if req.Width < 1 || req.Height < 1 || req.Width > MaxTerminal || req.Height > MaxTerminal {
		return nil, fmt.Errorf("terminal size %dx%d is out of range", req.Width, req.Height)
	}
	a := analyze(reg, d)
	if req.Renderer != nil {
		a.renderer = req.Renderer
	}
	// The sizing of the widgets reads the content too (a viewport lays out
	// a Markdown block).
	a.external = req.External
	c := a.context(req.External)
	c.designed = true
	c.replay = req.Replay
	var view string
	var boxes []Box
	var focus []FocusEntry
	var events []EventSource
	switch {
	case req.Screen != "":
		s := d.Screen(req.Screen)
		if s == nil {
			return nil, fmt.Errorf("no screen %q", req.Screen)
		}
		// The screen as the program shows it after it started (its Init
		// and what that leads to) and its first window size: a screen in
		// its initial state. Play mode draws running ones (App.Render).
		a.files = a.samples()
		st := a.newScreen(s)
		st.start(a.files)
		c.warnRestarts(s, st)
		st.send(tea.WindowSizeMsg{Width: req.Width, Height: req.Height})
		if req.Select != "" && a.showGroups(st.model, req.Select) && st.sized {
			// The form shows another group: lay it out again.
			st.resize()
		}
		if st.sized {
			st.resize()
		}
		c.show = map[string]bool{}
		for _, id := range req.Show {
			c.show[id] = true
		}
		view, boxes = c.screen(st.copy())
		for _, stop := range st.stops {
			e := FocusEntry{Path: stop.path, Label: a.focusLabel(stop), Kind: stop.node.Kind}
			if stop.overlay != nil {
				e.Overlay = a.label(stop.overlay)
				e.OverlayID = stop.overlay.ID
				e.Hidden = st.hidden[stop.overlay.ID]
			}
			focus = append(focus, e)
		}
		events = a.eventSources(s)
		// An overlay that starts hidden and that no binding shows is never
		// seen, unless your code shows it.
		for _, o := range s.Overlays {
			if !st.hidden[o.ID] {
				continue
			}
			shown := false
			for _, b := range s.Keys {
				shown = shown || (b.Action == doc.ActionOverlay && b.Target == o.ID)
			}
			if !shown {
				c.warn(o.ID, "It starts hidden and no binding shows it: only your own code can.")
			}
		}
	case req.Component != "":
		comp := d.Component(req.Component)
		if comp == nil {
			return nil, fmt.Errorf("no component %q", req.Component)
		}
		c.model = a.newModel(comp.Root)
		if req.Select != "" {
			a.showGroups(c.model, req.Select)
		}
		r := c.node(comp.Root, req.Width, req.Height, true, true, inherit{}, 0, "")
		view, boxes = r.s, r.boxes
	default:
		return nil, errors.New("render needs a screen or a component")
	}
	res := c.result(view, boxes, req.Width, req.Height)
	res.Focus = focus
	res.Events = events
	return res, nil
}

// start runs a screen's Init and the messages it leads to, for this screen
// alone (Init's messages concern its own widgets: a stopwatch starting, a
// file picker's first directory).
func (s *screenState) start(files sampleFS) {
	queue := expand(s.init(), nil, nil)
	for n := 0; len(queue) > 0 && n < maxFollowUps; n++ {
		msg := queue[0]
		if r, ok := msg.(readRequest); ok {
			msg = files.answer(r)
		}
		queue = expand(s.send(msg), queue[1:], nil)
	}
}

// eventSources lists the widgets of a screen whose kind has events or
// verbs, through the components placed on it, in document order: what an
// event binding runs on, or an action binding tells something.
func (a *analysis) eventSources(s *doc.Screen) []EventSource {
	var out []EventSource
	var walk func(n *doc.Node, insts []*doc.Node)
	walk = func(n *doc.Node, insts []*doc.Node) {
		if n.Kind == "instance" {
			if n.Motion != nil {
				ids := make([]string, len(insts))
				for i, in := range insts {
					ids[i] = in.ID
				}
				out = append(out, EventSource{Path: doc.FocusPath(ids, n.ID), Label: a.label(n), Kind: n.Kind, Motion: true})
			}
			if c := a.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]*doc.Node(nil), insts...), n))
			}
			return
		}
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil && len(k.Widget.Events)+len(k.Widget.Verbs) > 0 || n.Motion != nil {
			ids := make([]string, len(insts))
			for i, in := range insts {
				ids[i] = in.ID
			}
			out = append(out, EventSource{Path: doc.FocusPath(ids, n.ID), Label: a.focusLabel(focusStop{node: n, kind: k, insts: insts}), Kind: n.Kind, Motion: n.Motion != nil})
		}
		if a.reg.owns(n) {
			return
		}
		for _, ch := range n.Children {
			walk(ch, insts)
		}
	}
	walk(s.Root, nil)
	for _, o := range s.Overlays {
		walk(o, nil)
	}
	return out
}

// focusLabel names a focus stop in the editor: the instances that lead to
// it, then the widget. An unnamed widget is named by its kind and its
// placeholder, if it has one.
func (a *analysis) focusLabel(st focusStop) string {
	var parts []string
	for _, in := range st.insts {
		parts = append(parts, a.label(in))
	}
	label := a.label(st.node)
	if st.node.Name == "" && st.kind.has("placeholder") {
		if ph := (props{node: st.node, kind: st.kind}).String("placeholder"); ph != "" {
			label += " “" + ph + "”"
		}
	}
	return strings.Join(append(parts, label), " › ")
}

// label is how the editor names a node.
func (a *analysis) label(n *doc.Node) string {
	if n.Name != "" {
		return n.Name
	}
	k := a.reg.Kind(n.Kind)
	if k.NameProp != "" {
		p := props{node: n, kind: k}
		if k.Prop(k.NameProp).Type == TypeComponent {
			if comp := a.doc.Component(p.String(k.NameProp)); comp != nil {
				return comp.Name
			}
		} else if line := strings.TrimSpace(strings.SplitN(p.String(k.NameProp), "\n", 2)[0]); line != "" {
			return line
		}
	}
	return k.LabelOf(n)
}

// screen renders a screen from its state: its root, then its overlays as
// Lip Gloss layers, as the generated View does.
func (c *RenderContext) screen(st *screenState) (string, []Box) {
	s := st.screen
	width, height := st.width, st.height
	c.model = st.model
	c.keys = withHelp(st.help, newBindings(c.doc.Keys))
	c.focused = nil
	if st.focus >= 0 {
		c.focused = st.model.widget(st.stops[st.focus])
	}
	root := c.node(s.Root, width, height, true, true, inherit{}, 0, "")
	if len(s.Overlays) == 0 {
		return root.s, root.boxes
	}
	boxes := root.boxes
	layers := []*lipgloss.Layer{lipgloss.NewLayer(root.s)}
	for i, o := range s.Overlays {
		if st.hidden[o.ID] && !c.show[o.ID] {
			continue
		}
		// An overlay's place is the screen: its offset moves it there, and
		// the screen cuts it.
		r := c.place(o, width, height, true, true, inherit{}, 0, "")
		k := c.reg.Kind(o.Kind)
		p := props{node: o, kind: k}
		x, y := overlayPosition(p.String("anchor"), width, height, r.w, r.h, p.Int("offsetX"), p.Int("offsetY"))
		if mo := o.Motion; mo != nil && (mo.Prop == doc.MoveX || mo.Prop == doc.MoveY) {
			ux, uy := overlayPlace(p.String("anchor"), width, height, r.w, r.h, p.Int("offsetX"), p.Int("offsetY"))
			if mo.Prop == doc.MoveX {
				ux += c.cells(o)
			} else {
				uy += c.cells(o)
			}
			r.s, x, y = motion.Cut(r.s, ux, uy, width, height)
			self := r.boxes[0].shift(ux, uy)
			self.Rect, self.Outer, self.Inner = clipRect(self.Rect, width, height), clipRect(self.Outer, width, height), clipRect(self.Inner, width, height)
			r.boxes = append([]Box{self.shift(-x, -y)}, clipBoxes(r.boxes[1:], ux, uy, width, height)...)
			for j := 1; j < len(r.boxes); j++ {
				r.boxes[j] = r.boxes[j].shift(-x, -y)
			}
		}
		layers = append(layers, lipgloss.NewLayer(r.s).X(x).Y(y).Z(i+1))
		for j, b := range r.boxes {
			b = b.shift(x, y)
			if j == 0 {
				b.Overlay = true
			}
			boxes = append(boxes, b)
		}
	}
	return lipgloss.NewCompositor(layers...).Render(), boxes
}

// overlayPosition places a block of w x h cells in the terminal by anchor
// and offset. The generated code uses the same arithmetic.
func overlayPosition(anchor string, tw, th, w, h, dx, dy int) (int, int) {
	x, y := overlayPlace(anchor, tw, th, w, h, dx, dy)
	return max(0, x), max(0, y)
}

// overlayPlace is overlayPosition before it keeps the block on the screen:
// a moving overlay is cut there instead (see motion.Cut).
func overlayPlace(anchor string, tw, th, w, h, dx, dy int) (int, int) {
	x, y := dx, dy
	switch anchor {
	case "top", "center", "bottom":
		x = (tw-w)/2 + dx
	case "topRight", "right", "bottomRight":
		x = tw - w + dx
	}
	switch anchor {
	case "left", "center", "right":
		y = (th-h)/2 + dy
	case "bottomLeft", "bottom", "bottomRight":
		y = th - h + dy
	}
	return x, y
}

type rendered struct {
	s     string
	w, h  int
	boxes []Box // relative to the top-left corner of s
}

// MarshalJSON writes a box as an array, which a canvas of thousands of
// blocks decodes much faster than objects: [id, parent, kind, depth,
// x, y, w, h, outer x, y, w, h, inner x, y, w, h, dir, flags], with flags
// 1 for an overlay's root and 2 for the widget that has the keyboard.
func (b Box) MarshalJSON() ([]byte, error) {
	flags := 0
	if b.Overlay {
		flags |= 1
	}
	if b.Focus {
		flags |= 2
	}
	return json.Marshal([]any{b.ID, b.Parent, b.Kind, b.Depth,
		b.X, b.Y, b.W, b.H, b.Outer.X, b.Outer.Y, b.Outer.W, b.Outer.H, b.Inner.X, b.Inner.Y, b.Inner.W, b.Inner.H, b.Dir, flags})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (b *Box) UnmarshalJSON(data []byte) error {
	var v [18]json.RawMessage
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	ptrs := []any{&b.ID, &b.Parent, &b.Kind, &b.Depth, &b.X, &b.Y, &b.W, &b.H, &b.Outer.X, &b.Outer.Y, &b.Outer.W, &b.Outer.H, &b.Inner.X, &b.Inner.Y, &b.Inner.W, &b.Inner.H, &b.Dir}
	for i, p := range ptrs {
		if err := json.Unmarshal(v[i], p); err != nil {
			return err
		}
	}
	var flags int
	if err := json.Unmarshal(v[17], &flags); err != nil {
		return err
	}
	b.Overlay, b.Focus = flags&1 != 0, flags&2 != 0
	return nil
}

func (b Box) shift(dx, dy int) Box {
	b.X += dx
	b.Y += dy
	b.Outer.X += dx
	b.Outer.Y += dy
	b.Inner.X += dx
	b.Inner.Y += dy
	return b
}

// sizes returns how a node sizes itself on each axis, looking through
// instances to their component's root.
func (c *RenderContext) sizes(n *doc.Node) (Size, Size) {
	if n.Kind == "instance" {
		if comp := c.doc.Component(instanceRef(n)); comp != nil {
			return c.sizes(comp.Root)
		}
		return Size{Mode: Hug}, Size{Mode: Hug}
	}
	k := c.reg.Kind(n.Kind)
	b := props{node: n, kind: k}
	w, h := Size{Mode: Hug}, Size{Mode: Hug}
	if k.has("width") {
		w = b.Size("width")
	}
	if k.has("height") {
		h = b.Size("height")
	}
	return w, h
}

func instanceRef(n *doc.Node) string {
	s, _ := n.Props["component"].(string)
	return s
}

// node renders one node. aw and ah are the outer space (margins included)
// its container offers on each axis; hasW and hasH tell whether it offers
// any. A node only uses the space when it fills on that axis.
func (c *RenderContext) node(n *doc.Node, aw, ah int, hasW, hasH bool, inh inherit, depth int, parent string) rendered {
	r := c.place(n, aw, ah, hasW, hasH, inh, depth, parent)
	if mo := n.Motion; mo != nil && (mo.Prop == doc.MoveX || mo.Prop == doc.MoveY) {
		// An offset moves the block inside the place it takes: what leaves
		// it is cut, what it uncovers takes the background around it.
		dx, dy := 0, 0
		if cells := c.cells(n); mo.Prop == doc.MoveX {
			dx = cells
		} else {
			dy = cells
		}
		r.s = motion.Shift(r.s, dx, dy, fillStyle(inh.bg))
		self := r.boxes[0].shift(dx, dy)
		self.Rect, self.Outer, self.Inner = clipRect(self.Rect, r.w, r.h), clipRect(self.Outer, r.w, r.h), clipRect(self.Inner, r.w, r.h)
		r.boxes = append([]Box{self}, clipBoxes(r.boxes[1:], dx, dy, r.w, r.h)...)
	}
	return r
}

// moveFrame is what a block whose size a spring moves takes on that axis
// for its border and padding: narrower (or 0 cells), it draws nothing; as
// wide, its border and padding with nothing inside.
func moveFrame(b *box) int {
	if b.moveW {
		return b.border.H() + b.padding.H()
	}
	return b.border.V() + b.padding.V()
}

// warnRestarts says, on the binding, when an event's "Start again" does
// nothing: its form completed (or was aborted) as it started, with nothing
// to fill in, and is not started again from an event (see startsAgain).
func (c *RenderContext) warnRestarts(s *doc.Screen, st *screenState) {
	for _, b := range s.Keys {
		if b.Event == nil || b.Action != doc.ActionWidget || b.Verb != "reset" {
			continue
		}
		n, insts := resolveWidget(c.reg, c.a.doc, s, b.Target)
		if n == nil || n.Kind != "form" {
			continue
		}
		l := st.model.widgetOn(insts, n)
		if l == nil {
			continue
		}
		if t := valueOf[formState](l); !startsAgain(t, b) {
			c.warn(b.ID, "This form has nothing to fill in: it completes as soon as it shows, so Start again from an event does nothing here (a key still starts it again).")
		}
	}
}

// wrappedLines is how many lines a block's content takes once Lip Gloss
// wraps it at width cells (0: not wrapped).
func wrappedLines(content string, width int) int {
	content = strings.ReplaceAll(content, "\t", "    ")
	if width > 0 {
		content = lipgloss.Wrap(content, width, "")
	}
	return strings.Count(content, "\n") + 1
}

// fillStyle is the style of the cells a moved block uncovers: the
// background around it, if any.
func fillStyle(bg string) lipgloss.Style {
	if bg == "" {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Background(lipgloss.Color(bg))
}

// clipRect keeps the part of a rectangle inside w x h cells from the
// origin.
func clipRect(r Rect, w, h int) Rect {
	x0, y0 := max(0, r.X), max(0, r.Y)
	x1, y1 := min(w, r.X+r.W), min(h, r.Y+r.H)
	return Rect{min(x0, w), min(y0, h), max(0, x1-x0), max(0, y1-y0)}
}

// cells is where the spring of a block with motion is: the running one of
// the model drawn, or the designed value on the canvas (or where the editor
// replays it).
func (c *RenderContext) cells(n *doc.Node) int {
	if v, ok := c.replay[n.ID]; ok {
		return v
	}
	if c.model != nil {
		if mo := c.model.motions[n.ID]; mo != nil {
			return mo.Cells()
		}
	}
	return motionHome(c.reg, n)
}

// place renders one node where its container puts it, before its offset
// moves it (see node).
func (c *RenderContext) place(n *doc.Node, aw, ah int, hasW, hasH bool, inh inherit, depth int, parent string) rendered {
	if n.Kind == "instance" {
		return c.instance(n, aw, ah, hasW, hasH, depth, parent)
	}
	k := c.reg.Kind(n.Kind)
	b := resolveBox(n, k, inh)
	// A block whose size a spring moves is cut to its size in flight; where
	// the spring stands at its designed value, it draws as designed.
	cut := false
	if b.moveW || b.moveH {
		// A spring moves its fixed size: away from its designed value, no
		// wider (or taller) than its border and padding, it draws nothing (Lip Gloss joins an empty block as one empty line of
		// no width). See motion.Hidden.
		cells := c.cells(n)
		cut = cells != motionHome(c.reg, n)
		if frame := moveFrame(b); cut && cells <= frame {
			return rendered{s: "", w: 0, h: 1, boxes: []Box{{ID: n.ID, Parent: parent, Kind: n.Kind, Depth: depth}}}
		}
		if b.moveW {
			b.width.Value = cells
		} else {
			b.height.Value = cells
		}
	}
	if k.Warn != nil {
		for _, w := range k.Warn(props{node: n, kind: k}) {
			c.warnProp(n.ID, w.Prop, w.Message)
		}
	}
	if readsSamples(n.Kind) && c.a != nil {
		for _, m := range c.a.sampleConflicts()[n] {
			c.warnProp(n.ID, "files", m)
		}
	}
	if k.Owns {
		// The parts of a widget (a form's groups and fields) are not laid
		// out: what is wrong with them is said here.
		for _, ch := range n.Children {
			doc.Walk(ch, func(p *doc.Node) bool {
				pk := c.reg.Kind(p.Kind)
				if pk == nil {
					return false
				}
				if pk.Warn != nil {
					for _, w := range pk.Warn(props{node: p, kind: pk}) {
						c.warnProp(p.ID, w.Prop, w.Message)
					}
				}
				if readsSamples(p.Kind) && c.a != nil {
					for _, m := range c.a.sampleConflicts()[p] {
						c.warnProp(p.ID, "files", m)
					}
				}
				return true
			})
		}
	}

	// Box size (0 = hug) and inner size (known only when the box size is).
	boxW, boxH := 0, 0
	innerW, innerH := 0, 0
	knownW, knownH := false, false
	switch {
	case b.width.Mode == Fixed:
		boxW, knownW = b.width.Value, true
		innerW = max(0, b.width.Value-b.border.H()-b.padding.H())
	case b.width.Mode == Fill && hasW:
		boxW, knownW = max(0, aw-b.margin.H()), true
		innerW = max(0, aw-b.frameH())
	}
	switch {
	case b.height.Mode == Fixed:
		boxH, knownH = b.height.Value, true
		innerH = max(0, b.height.Value-b.border.V()-b.padding.V())
	case b.height.Mode == Fill && hasH:
		boxH, knownH = max(0, ah-b.margin.V()), true
		innerH = max(0, ah-b.frameV())
	}

	var content string
	var kids []Box
	var lv live
	if k.Widget != nil && c.model != nil {
		lv = c.model.widgets[n.ID]
	}
	l := &Leaf{Node: n, P: b.p, text: b.text, fg: b.fg, bg: b.bg, InnerW: innerW, InnerH: innerH, KnownW: knownW, KnownH: knownH, keys: keyScope{runtime: c.keys}, designed: c.designed}
	wd := dim{ok: knownW, n: innerW}
	hd := dim{ok: knownH, n: innerH}
	switch {
	case k.Layout != nil:
		// Sizing lays the children out at the widget's inner width when it
		// changed, while the widget still shows them (the generated code
		// does the same); the widget then shows its content, and the
		// children are laid out again for their boxes, where it scrolled
		// them.
		if c.sizing {
			laid := lv.laid()
			if w := innerW; w != laid.width && k.Layout.Get(lv) == laid.shown {
				laid.width = w
				missing := len(c.missing)
				text, _ := c.content(n, b, innerW, knownW, depth)
				k.Layout.Set(lv, text)
				laid.shown = k.Layout.Get(lv)
				if len(c.missing) > missing {
					// Content the host has not rendered yet (a Markdown
					// block): laid out again once it has.
					laid.width = -1
				}
			}
		}
		content = k.Widget.impl.render(l, lv, wd, hd, c.sizing)
		_, kids = c.content(n, b, innerW, knownW, depth)
		dx, dy := k.Layout.Offset(lv)
		cw, ch := size(content)
		kids = clipBoxes(kids, -dx, -dy, cw, ch)
	case k.Container:
		content, kids = c.layout(n, b, innerW, innerH, knownW, knownH, depth, false)
	case k.Module != "":
		// Rendered by another module (Markdown), at the block's inner
		// width; the export renders it at the same width when sized.
		if lv != nil && c.sizing {
			k.Widget.impl.render(l, lv, wd, hd, true)
		}
		content = c.externalContent(n, k, innerW, knownW)
		if knownH && lv != nil {
			// A block of a set height shows its first lines (see the
			// export's markdown.View).
			lines := strings.SplitN(content, "\n", innerH+1)
			content = strings.Join(lines[:min(innerH, len(lines))], "\n")
		}
	case k.Widget != nil:
		content = k.Widget.impl.render(l, lv, wd, hd, c.sizing)
	case k.Content != nil:
		content = k.Content(c, l)
	}

	spec := b.style
	isFocused := lv != nil && lv == c.focused
	if b.focusStyle != nil && lv != nil && lv.focused() {
		spec = b.focusStyle
	}
	st := spec.Style()
	fillW, fillH := b.width.Mode == Fill && hasW, b.height.Mode == Fill && hasH
	if fillW || b.moveW {
		st = st.Width(boxW)
	}
	if fillH || b.moveH {
		st = st.Height(boxH)
	}
	if cut {
		// A block a spring sizes is cut to its size, on the axes it has one:
		// what it holds can be wider or taller than the block on the way.
		// The outer size: its cells or its fixed size and its margins, or
		// the space it fills (as the generated code writes it).
		switch {
		case fillW:
			st = st.MaxWidth(aw)
		case knownW:
			st = st.MaxWidth(boxW + b.margin.H())
		}
		switch {
		case fillH:
			st = st.MaxHeight(ah)
		case knownH:
			st = st.MaxHeight(boxH + b.margin.V())
		}
	}
	if cut && knownW {
		// In flight, what a block whose size a spring moves holds is cut
		// inside its border and padding across (see motion.FitWidth): a
		// widget wider than its block would push the border out, or wrap
		// into more lines.
		content = motion.FitWidth(content, innerW, k.Widget == nil)
	}
	if b.moveH && knownH {
		// In flight, what a block whose height a spring moves holds is cut
		// inside its border and padding (see motion.FitHeight).
		wrapAt := 0
		if knownW {
			wrapAt = innerW
		}
		if c.designed && !cut {
			if lines := wrappedLines(content, wrapAt); lines > innerH {
				c.warn(n.ID, fmt.Sprintf("Its content is %d lines but only %d fit: Lip Gloss draws it taller at rest, and its spring cuts it to its height as it moves. Give it a height of %d to keep it whole.", lines, innerH, lines+b.border.V()+b.padding.V()))
			}
		}
		if cut {
			content = motion.FitHeight(content, wrapAt, innerH)
		}
	}
	out := content
	if len(spec) > 0 || fillW || fillH || b.moveW || b.moveH {
		// The generated code skips an empty style too.
		out = st.Render(content)
	}
	ow, oh := size(out)

	cw, ch := size(content)
	if knownW && cw > innerW && innerW >= 0 && k.Container {
		c.warn(n.ID, fmt.Sprintf("Its content is %d cells wide but only %d fit, so Lip Gloss wraps it.", cw, innerW))
	}

	self := Box{ID: n.ID, Parent: parent, Kind: n.Kind, Depth: depth, Focus: isFocused}
	self.Outer = Rect{0, 0, ow, oh}
	self.Rect = Rect{b.margin[3], b.margin[0], max(0, ow-b.margin.H()), max(0, oh-b.margin.V())}
	self.Inner = Rect{
		X: self.X + b.border[3] + b.padding[3],
		Y: self.Y + b.border[0] + b.padding[0],
		W: max(0, self.W-b.border.H()-b.padding.H()),
		H: max(0, self.H-b.border.V()-b.padding.V()),
	}
	if k.Container {
		self.Dir = "column"
		if isRow(k, b.p) {
			self.Dir = "row"
		}
	}
	boxes := []Box{self}
	if len(kids) > 0 {
		// Where Style.Render put the content block: alignTextHorizontal and
		// alignTextVertical shift the padded block inside the box.
		tw := 0
		if boxW > 0 {
			tw = boxW - b.border.H()
		}
		th := 0
		if boxH > 0 {
			th = boxH - b.border.V()
		}
		short := max(0, tw-(cw+b.padding.H()))
		sx := 0
		switch b.hAlign {
		case "center":
			sx = short / 2
		case "right":
			sx = short
		}
		tall := max(0, th-(ch+b.padding.V()))
		sy := 0
		switch b.vAlign {
		case "middle":
			sy = tall / 2
		case "bottom":
			sy = tall
		}
		ox := b.margin[3] + b.border[3] + sx + b.padding[3]
		oy := b.margin[0] + b.border[0] + sy + b.padding[0]
		for _, kb := range kids {
			boxes = append(boxes, kb.shift(ox, oy))
		}
	}
	return rendered{s: out, w: ow, h: oh, boxes: boxes}
}

func (c *RenderContext) warn(id, msg string) {
	c.warnProp(id, "", msg)
}

// warnProp adds a warning once, however many times the node is laid out.
func (c *RenderContext) warnProp(id, prop, msg string) {
	w := Warning{ID: id, Prop: prop, Message: msg}
	if !slices.Contains(c.warnings, w) {
		c.warnings = append(c.warnings, w)
	}
}

// instance renders a component in place. Components are self-contained:
// they do not inherit colors from where they are placed, because their
// generated functions have fixed styles.
func (c *RenderContext) instance(n *doc.Node, aw, ah int, hasW, hasH bool, depth int, parent string) rendered {
	ref := instanceRef(n)
	comp := c.doc.Component(ref)
	for _, id := range c.stack {
		if id == ref {
			comp = nil
		}
	}
	if comp == nil {
		return rendered{s: "", w: 0, h: 1, boxes: []Box{{ID: n.ID, Parent: parent, Kind: n.Kind, Depth: depth}}}
	}
	c.stack = append(c.stack, ref)
	model, keys := c.model, c.keys
	defer func() { c.stack, c.model, c.keys = c.stack[:len(c.stack)-1], model, keys }()
	if c.model == nil {
		// The content of a container widget: no widgets there.
	} else if part := c.model.parts[n.ID]; part != nil {
		c.model = part
	}
	// In a component, help shows the app-wide bindings.
	c.keys = c.appKeys
	// The component function takes a size argument for every axis its root
	// fills; without space on that axis the caller passes 0.
	w, h := c.sizes(comp.Root)
	if w.Mode == Fill && !hasW {
		aw, hasW = 0, true
	}
	if h.Mode == Fill && !hasH {
		ah, hasH = 0, true
	}
	r := c.node(comp.Root, aw, ah, hasW, hasH, inherit{}, depth, parent)
	root := r.boxes[0]
	root.ID, root.Kind, root.Dir = n.ID, n.Kind, ""
	r.boxes = []Box{root}
	return r
}

// externalContent is the content of a node another module renders, from
// the content the host gave (or the native renderer, when there is one);
// what neither has is listed in missing, and a placeholder stands for it.
func (c *RenderContext) externalContent(n *doc.Node, k *Kind, w int, known bool) string {
	args := k.External(props{node: n, kind: k}, w, known)
	key := externalKeyOf(k.Module, args)
	if c.a != nil && c.a.used != nil {
		c.a.used[key] = true
	}
	if s, ok := c.external[key]; ok {
		if !slices.Contains(c.used, key) {
			c.used = append(c.used, key)
		}
		return s
	}
	req := ExternalRequest{Key: key, Module: k.Module, Kind: k.Name, Args: args}
	if c.a != nil && c.a.renderer != nil {
		if s, ok := c.a.rendered[key]; ok {
			return s
		}
		if s, ok := c.a.renderer(req); ok {
			if c.a.rendered == nil {
				c.a.rendered = map[string]string{}
			}
			c.a.rendered[key] = s
			return s
		}
	}
	for _, m := range c.missing {
		if m.Key == key {
			return externalPlaceholder
		}
	}
	c.missing = append(c.missing, req)
	return externalPlaceholder
}

// AskHost is a Renderer that renders nothing: every piece of external
// content is asked of the host, as in the browser.
func AskHost(ExternalRequest) (string, bool) { return "", false }

// externalPlaceholder stands for content the host has not rendered yet.
const externalPlaceholder = "…"

// child placement on the main axis of a container.
type slot struct {
	node      *doc.Node
	mainFill  bool
	crossFill bool
	r         rendered
}

// layout renders the children of a container and joins them. Children are
// rendered in phases, and the generated code follows the same phases:
//
//  1. children that fill neither axis;
//  2. children that fill only the cross axis, given the container's inner
//     cross size, or, when the container hugs, the largest cross size of the
//     phase 1 children (they stretch to it);
//  3. children that fill the main axis share what is left equally, the
//     earlier ones taking the odd cells.
//
// A child cannot fill the main axis of a container that hugs it; it hugs.
func (c *RenderContext) layout(n *doc.Node, b *box, innerW, innerH int, knownW, knownH bool, depth int, column bool) (string, []Box) {
	row := !column && isRow(b.kind, b.p)
	gap := b.p.Int("gap")
	mainKnown, crossKnown := knownW, knownH
	mainInner, crossInner := innerW, innerH
	if !row {
		mainKnown, crossKnown = knownH, knownW
		mainInner, crossInner = innerH, innerW
	}
	slots := make([]*slot, len(n.Children))
	for i, ch := range n.Children {
		ws, hs := c.sizes(ch)
		ms, cs := ws, hs
		if !row {
			ms, cs = hs, ws
		}
		slots[i] = &slot{node: ch, mainFill: ms.Mode == Fill && mainKnown, crossFill: cs.Mode == Fill}
	}
	inh := b.child()
	render := func(s *slot, mainAvail int, hasMain bool, crossAvail int, hasCross bool) {
		if row {
			s.r = c.node(s.node, mainAvail, crossAvail, hasMain, hasCross, inh, depth+1, n.ID)
		} else {
			s.r = c.node(s.node, crossAvail, mainAvail, hasCross, hasMain, inh, depth+1, n.ID)
		}
	}
	mainOf := func(r rendered) int {
		if row {
			return r.w
		}
		return r.h
	}
	crossOf := func(r rendered) int {
		if row {
			return r.h
		}
		return r.w
	}

	// Phase 1.
	var stretch int
	stretchFrom := 0
	for _, s := range slots {
		if !s.mainFill && !s.crossFill {
			render(s, 0, false, 0, false)
			stretch = max(stretch, crossOf(s.r))
			stretchFrom++
		}
	}
	crossAvail, hasCross := crossInner, crossKnown
	if !crossKnown {
		crossAvail, hasCross = stretch, stretchFrom > 0
	}
	// Phase 2.
	for _, s := range slots {
		if s.crossFill && !s.mainFill {
			render(s, 0, false, crossAvail, hasCross)
		}
	}
	// Phase 3.
	var fills []*slot
	used := 0
	for _, s := range slots {
		if s.mainFill {
			fills = append(fills, s)
		} else {
			used += mainOf(s.r)
		}
	}
	if len(fills) > 0 {
		rest := max(0, mainInner-used-gap*(len(slots)-1))
		nf := len(fills)
		for i, s := range fills {
			share := rest*(i+1)/nf - rest*i/nf
			render(s, share, true, crossAvail, s.crossFill && hasCross)
		}
	}

	// Join, in document order, with the gaps. A container with a
	// background fills what the join adds with it.
	var content string
	if b.bg != "" && len(slots) > 1 {
		blocks := make([]string, len(slots))
		for i, s := range slots {
			blocks[i] = s.r.s
		}
		bg := lipgloss.NewStyle().Background(lipgloss.Color(b.bg))
		if row {
			content = bgjoin.JoinRow(bg, vAlign[b.vAlign].pos, gap, blocks...)
		} else {
			content = bgjoin.JoinColumn(bg, hAlign[b.hAlign].pos, gap, blocks...)
		}
	} else {
		parts := make([]string, 0, 2*len(slots))
		for i, s := range slots {
			if i > 0 && gap > 0 {
				parts = append(parts, gapString(row, gap))
			}
			parts = append(parts, s.r.s)
		}
		if row {
			content = lipgloss.JoinHorizontal(vAlign[b.vAlign].pos, parts...)
		} else {
			content = lipgloss.JoinVertical(hAlign[b.hAlign].pos, parts...)
		}
	}

	// Child positions inside the joined block.
	maxCross := 0
	for i, s := range slots {
		maxCross = max(maxCross, crossOf(s.r))
		if i > 0 && gap > 0 {
			if row {
				maxCross = max(maxCross, 1)
			}
		}
	}
	var boxes []Box
	pos := 0
	align := b.vAlign
	if !row {
		align = b.hAlign
	}
	for i, s := range slots {
		if i > 0 && gap > 0 {
			pos += gap
		}
		free := maxCross - crossOf(s.r)
		off := 0
		switch align {
		case "middle", "center":
			off = (free + 1) / 2 // JoinHorizontal and JoinVertical round half up
		case "bottom", "right":
			off = free
		}
		for _, kb := range s.r.boxes {
			if row {
				boxes = append(boxes, kb.shift(pos, off))
			} else {
				boxes = append(boxes, kb.shift(off, pos))
			}
		}
		pos += mainOf(s.r)
	}
	return content, boxes
}

// content lays the children of a container widget out as its content: a
// column at the widget's inner width (when it has one) that grows as tall
// as its blocks.
func (c *RenderContext) content(n *doc.Node, b *box, width int, known bool, depth int) (string, []Box) {
	if !known {
		return c.layout(n, b, 0, 0, false, false, depth, true)
	}
	text, boxes := c.layout(n, b, width, 0, true, false, depth, true)
	// The column takes the full width, its blocks aligned in it, as in a
	// container of that width.
	return contentStyle(b, width).Render(text), boxes
}

// contentStyle is the style that sets a container widget's content in its
// width, with the alignment of its blocks.
func contentStyle(b *box, width int) lipgloss.Style {
	st := lipgloss.NewStyle().Width(width)
	if b.bg != "" {
		st = st.Background(lipgloss.Color(b.bg))
	}
	if b.hAlign != "left" {
		st = st.AlignHorizontal(hAlign[b.hAlign].pos)
	}
	return st
}

// isRow reports whether a container lays its children out in a row.
func isRow(k *Kind, p props) bool {
	return k.has("direction") && p.String("direction") == "row"
}

// clipBoxes moves the boxes of children a container widget scrolled, and
// keeps the part of each inside the w x h block it shows.
func clipBoxes(boxes []Box, dx, dy, w, h int) []Box {
	clip := func(r Rect) Rect {
		x0, y0 := max(0, r.X), max(0, r.Y)
		x1, y1 := min(w, r.X+r.W), min(h, r.Y+r.H)
		return Rect{x0, y0, max(0, x1-x0), max(0, y1-y0)}
	}
	var out []Box
	for _, b := range boxes {
		b = b.shift(dx, dy)
		if b.Outer.Y >= h || b.Outer.Y+b.Outer.H <= 0 || b.Outer.X >= w || b.Outer.X+b.Outer.W <= 0 {
			continue
		}
		b.Rect, b.Outer, b.Inner = clip(b.Rect), clip(b.Outer), clip(b.Inner)
		out = append(out, b)
	}
	return out
}

// gapString is the block put between two children of a container.
func gapString(row bool, gap int) string {
	if row {
		return strings.Repeat(" ", gap)
	}
	return strings.Repeat("\n", gap-1)
}
