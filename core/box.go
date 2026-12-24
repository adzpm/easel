package core

import (
	"charm.land/lipgloss/v2"

	"github.com/adzpm/parfait/core/doc"
)

// inherit carries the colors a node takes from its container when it does
// not set its own. Like CSS, only colors inherit.
type inherit struct {
	fg, bg string
}

// box is the resolved box model of one node: the part of rendering and code
// generation that both share.
type box struct {
	node *doc.Node
	kind *Kind
	p    props

	width, height Size
	margin        Sides
	padding       Sides
	border        Sides // cells the border takes on each side
	hAlign        string
	vAlign        string

	fg, bg string // effective colors, inherited by children

	// style is the static part of the node's style: everything but the
	// sizes that depend on the terminal.
	style styleSpec
	// focusStyle replaces style while the node's widget has the keyboard;
	// nil when it looks the same.
	focusStyle styleSpec
	// text is the color and attribute part alone, for kinds that style their
	// own items (lists, trees, tables).
	text styleSpec
	// moveW and moveH are set when a spring moves the node's fixed width or
	// height: style leaves it out, and the size comes from the spring.
	moveW, moveH bool
}

func (k *Kind) has(name string) bool { return k.props[name] != nil }

// resolveBox computes the box of a node of a registered kind.
func resolveBox(n *doc.Node, k *Kind, inh inherit) *box {
	p := props{node: n, kind: k}
	b := &box{node: n, kind: k, p: p, hAlign: "left", vAlign: "top"}
	b.width = Size{Mode: Hug}
	b.height = Size{Mode: Hug}
	if k.has("width") {
		b.width = p.Size("width")
	}
	if k.has("height") {
		b.height = p.Size("height")
	}
	if k.has("margin") {
		b.margin = p.Sides("margin")
	}
	if k.has("padding") {
		b.padding = p.Sides("padding")
	}
	if k.has("align") {
		b.hAlign = p.String("align")
	}
	if k.has("valign") {
		b.vAlign = p.String("valign")
	}
	if mo := n.Motion; mo != nil {
		b.moveW = mo.Prop == doc.MoveWidth && b.width.Mode == Fixed
		b.moveH = mo.Prop == doc.MoveHeight && b.height.Mode == Fixed
	}
	b.fg, b.bg = inh.fg, inh.bg
	if k.has("foreground") {
		if c := p.String("foreground"); c != "" {
			b.fg = c
		}
	}
	if k.has("background") {
		if c := p.String("background"); c != "" {
			b.bg = c
		}
	}
	borderName := "none"
	sides := [4]bool{true, true, true, true}
	if k.has("border") {
		borderName = p.String("border")
		sides = p.Edges("borderSides")
		b.border = borderSize(borderName, sides)
	}

	// Text colors and attributes.
	var text styleSpec
	if !k.Container && k.has("foreground") {
		text.foreground(b.fg)
	}
	text.background(b.bg)
	if k.has("bold") {
		text.flag("Bold", p.Bool("bold"), lipgloss.Style.Bold)
		text.flag("Italic", p.Bool("italic"), lipgloss.Style.Italic)
		text.flag("Underline", p.Bool("underline"), lipgloss.Style.Underline)
		text.flag("Strikethrough", p.Bool("strikethrough"), lipgloss.Style.Strikethrough)
		text.flag("Faint", p.Bool("faint"), lipgloss.Style.Faint)
		text.flag("Reverse", p.Bool("reverse"), lipgloss.Style.Reverse)
		text.flag("Blink", p.Bool("blink"), lipgloss.Style.Blink)
	}
	b.text = text

	build := func(borderColor string) styleSpec {
		s := append(styleSpec(nil), text...)
		s.align(b.hAlign, b.vAlign)
		s.padding(b.padding)
		s.margin(b.margin)
		if !b.margin.Zero() {
			s.marginBackground(inh.bg)
		}
		s.border(borderName, sides)
		if !b.border.Zero() {
			bbg := p.String("borderBackground")
			if bbg == "" {
				bbg = b.bg
			}
			s.borderColors(borderColor, bbg)
		}
		if b.width.Mode == Fixed && !b.moveW {
			s.width(b.width.Value)
		}
		if b.height.Mode == Fixed && !b.moveH {
			s.height(b.height.Value)
		}
		return s
	}
	bc := ""
	if k.has("borderColor") {
		bc = p.String("borderColor")
	}
	b.style = build(bc)
	if k.has("focusBorderColor") && !b.border.Zero() {
		if fc := p.String("focusBorderColor"); fc != "" && fc != bc {
			b.focusStyle = build(fc)
		}
	}
	return b
}

// frameH is the horizontal space taken by margin, border and padding.
func (b *box) frameH() int { return b.margin.H() + b.border.H() + b.padding.H() }

// frameV is the vertical space taken by margin, border and padding.
func (b *box) frameV() int { return b.margin.V() + b.border.V() + b.padding.V() }

// child returns the inheritance a box passes to its children.
func (b *box) child() inherit { return inherit{fg: b.fg, bg: b.bg} }

// Leaf is what a leaf kind gets to render or emit its content.
type Leaf struct {
	Node *doc.Node
	P    Props
	text styleSpec

	// fg and bg are the node's effective colors.
	fg, bg string

	// InnerW and InnerH are the content size when rendering, 0 when the box
	// hugs its content on that axis; KnownW and KnownH tell which.
	InnerW, InnerH int
	KnownW, KnownH bool
	// W and H are the same sizes as Go expressions when emitting, "" when
	// the box hugs its content on that axis.
	W, H string

	// keys is the key map help widgets show here.
	keys keyScope
	// designed is set when the canvas draws the design at rest, not a
	// running program: a progress bar shows its percent, not where its
	// spring is.
	designed bool
}

// keyScope is a key map: the Go expression of the generated one and the
// runtime's.
type keyScope struct {
	code    string
	runtime helpKeys
}

// TextStyle is the node's colors and text attributes as a Lip Gloss style.
func (l *Leaf) TextStyle() lipgloss.Style { return l.text.Style() }
