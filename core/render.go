package core

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/adzpm/easel/core/doc"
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
}

// Warning points at a node that renders in a way the user may not expect.
type Warning struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// ExternalRequest asks the host for the content of a node rendered by
// another module, at an inner size.
type ExternalRequest struct {
	Key    string         `json:"key"`
	Module string         `json:"module"`
	Kind   string         `json:"kind"`
	Props  map[string]any `json:"props,omitempty"`
	Width  int            `json:"width"`
	Height int            `json:"height"`
}

// ExternalKey is the key of externally rendered content.
func ExternalKey(id string, w, h int) string {
	return fmt.Sprintf("%s@%dx%d", id, w, h)
}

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
}

// RenderContext is the state of one render.
type RenderContext struct {
	reg      *Registry
	doc      *doc.Document
	external map[string]string
	warnings []Warning
	missing  []ExternalRequest
	stack    []string // component IDs being rendered, against runaway recursion
}

// MaxTerminal is the largest terminal size the core renders.
const MaxTerminal = 1000

// Render lays out and renders one screen or component.
func Render(reg *Registry, d *doc.Document, req RenderRequest) (*RenderResult, error) {
	if req.Width < 1 || req.Height < 1 || req.Width > MaxTerminal || req.Height > MaxTerminal {
		return nil, fmt.Errorf("terminal size %dx%d is out of range", req.Width, req.Height)
	}
	if err := reg.Validate(d); err != nil {
		return nil, err
	}
	c := &RenderContext{reg: reg, doc: d, external: req.External}
	var view string
	var boxes []Box
	switch {
	case req.Screen != "":
		s := d.Screen(req.Screen)
		if s == nil {
			return nil, fmt.Errorf("no screen %q", req.Screen)
		}
		view, boxes = c.screen(s, req.Width, req.Height)
	case req.Component != "":
		comp := d.Component(req.Component)
		if comp == nil {
			return nil, fmt.Errorf("no component %q", req.Component)
		}
		r := c.node(comp.Root, req.Width, req.Height, true, true, inherit{}, 0, "")
		view, boxes = r.s, r.boxes
	default:
		return nil, errors.New("render needs a screen or a component")
	}
	w, h := lipgloss.Size(view)
	return &RenderResult{
		View:          view,
		Width:         req.Width,
		Height:        req.Height,
		ContentWidth:  w,
		ContentHeight: h,
		Grid:          NewGrid(view, req.Width, req.Height),
		Boxes:         boxes,
		Warnings:      c.warnings,
		Missing:       c.missing,
	}, nil
}

// screen renders a screen: its root, then its overlays as Lip Gloss layers.
func (c *RenderContext) screen(s *doc.Screen, width, height int) (string, []Box) {
	root := c.node(s.Root, width, height, true, true, inherit{}, 0, "")
	if len(s.Overlays) == 0 {
		return root.s, root.boxes
	}
	boxes := root.boxes
	layers := []*lipgloss.Layer{lipgloss.NewLayer(root.s)}
	for i, o := range s.Overlays {
		r := c.node(o, width, height, true, true, inherit{}, 0, "")
		k := c.reg.Kind(o.Kind)
		p := props{node: o, kind: k}
		x, y := overlayPosition(p.String("anchor"), width, height, r.w, r.h, p.Int("offsetX"), p.Int("offsetY"))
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
	return max(0, x), max(0, y)
}

type rendered struct {
	s     string
	w, h  int
	boxes []Box // relative to the top-left corner of s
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
	if n.Kind == "instance" {
		return c.instance(n, aw, ah, hasW, hasH, depth, parent)
	}
	k := c.reg.Kind(n.Kind)
	b := resolveBox(n, k, inh)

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
	switch {
	case k.Container:
		content, kids = c.layout(n, b, innerW, innerH, knownW, knownH, depth)
	case k.Content != nil:
		content = k.Content(c, &Leaf{Node: n, P: b.p, text: b.text, fg: b.fg, bg: b.bg, InnerW: innerW, InnerH: innerH, KnownW: knownW, KnownH: knownH})
	default:
		content = c.externalContent(n, k, innerW, innerH)
	}

	st := b.style.Style()
	fillW, fillH := b.width.Mode == Fill && hasW, b.height.Mode == Fill && hasH
	if fillW {
		st = st.Width(boxW)
	}
	if fillH {
		st = st.Height(boxH)
	}
	out := content
	if len(b.style) > 0 || fillW || fillH {
		// The generated code skips an empty style too.
		out = st.Render(content)
	}
	ow, oh := lipgloss.Size(out)

	cw, ch := lipgloss.Size(content)
	if knownW && cw > innerW && innerW >= 0 && k.Container {
		c.warn(n.ID, fmt.Sprintf("Its content is %d cells wide but only %d fit, so Lip Gloss wraps it.", cw, innerW))
	}

	self := Box{ID: n.ID, Parent: parent, Kind: n.Kind, Depth: depth}
	self.Outer = Rect{0, 0, ow, oh}
	self.Rect = Rect{b.margin[3], b.margin[0], max(0, ow-b.margin.H()), max(0, oh-b.margin.V())}
	self.Inner = Rect{
		X: self.X + b.border[3] + b.padding[3],
		Y: self.Y + b.border[0] + b.padding[0],
		W: max(0, self.W-b.border.H()-b.padding.H()),
		H: max(0, self.H-b.border.V()-b.padding.V()),
	}
	if k.Container {
		self.Dir = props{node: n, kind: k}.String("direction")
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
	c.warnings = append(c.warnings, Warning{ID: id, Message: msg})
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
	defer func() { c.stack = c.stack[:len(c.stack)-1] }()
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

func (c *RenderContext) externalContent(n *doc.Node, k *Kind, w, h int) string {
	key := ExternalKey(n.ID, w, h)
	if s, ok := c.external[key]; ok {
		return s
	}
	c.missing = append(c.missing, ExternalRequest{Key: key, Module: k.Module, Kind: k.Name, Props: n.Props, Width: w, Height: h})
	return "…"
}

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
func (c *RenderContext) layout(n *doc.Node, b *box, innerW, innerH int, knownW, knownH bool, depth int) (string, []Box) {
	row := b.p.String("direction") == "row"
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

	// Join, in document order, with the gaps.
	parts := make([]string, 0, 2*len(slots))
	for i, s := range slots {
		if i > 0 && gap > 0 {
			parts = append(parts, gapString(row, gap))
		}
		parts = append(parts, s.r.s)
	}
	var content string
	if row {
		content = lipgloss.JoinHorizontal(vAlign[b.vAlign].pos, parts...)
	} else {
		content = lipgloss.JoinVertical(hAlign[b.hAlign].pos, parts...)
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

// gapString is the block put between two children of a container.
func gapString(row bool, gap int) string {
	if row {
		return strings.Repeat(" ", gap)
	}
	return strings.Repeat("\n", gap-1)
}
