package core

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// Property groups shared by the Lip Gloss kinds.

func sizeProps(w, h string) []PropSpec {
	return []PropSpec{
		{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": w}, Min: intp(0), Max: intp(MaxTerminal),
			Help: "Hug fits the content, fixed is a number of cells, fill takes the space the container leaves."},
		{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": h}, Min: intp(0), Max: intp(MaxTerminal),
			Help: "Hug fits the content, fixed is a number of lines, fill takes the space the container leaves."},
	}
}

var alignProps = []PropSpec{
	{Name: "align", Label: "Align", Type: TypeEnum, Group: "Layout", Default: "left",
		Options: []Option{{"left", "Left"}, {"center", "Center"}, {"right", "Right"}}},
	{Name: "valign", Label: "Vertical align", Type: TypeEnum, Group: "Layout", Default: "top",
		Options: []Option{{"top", "Top"}, {"middle", "Middle"}, {"bottom", "Bottom"}}},
}

var spacingProps = []PropSpec{
	{Name: "padding", Label: "Padding", Type: TypeSides, Group: "Spacing", Default: []any{0.0, 0.0, 0.0, 0.0}, Min: intp(0), Max: intp(100)},
	{Name: "margin", Label: "Margin", Type: TypeSides, Group: "Spacing", Default: []any{0.0, 0.0, 0.0, 0.0}, Min: intp(0), Max: intp(100)},
}

var borderProps = []PropSpec{
	{Name: "border", Label: "Border", Type: TypeEnum, Group: "Border", Default: "none", Options: borderOptions},
	{Name: "borderSides", Label: "Sides", Type: TypeEdges, Group: "Border", Default: []any{true, true, true, true}},
	{Name: "borderColor", Label: "Color", Type: TypeColor, Group: "Border", Default: ""},
	{Name: "borderBackground", Label: "Background", Type: TypeColor, Group: "Border", Default: "",
		Help: "Empty takes the background of the block."},
}

var colorProps = []PropSpec{
	{Name: "foreground", Label: "Text color", Type: TypeColor, Group: "Style", Default: "", Help: "Empty inherits from the container."},
	{Name: "background", Label: "Background", Type: TypeColor, Group: "Style", Default: "", Help: "Empty inherits from the container."},
}

var textAttrProps = []PropSpec{
	{Name: "bold", Label: "Bold", Type: TypeBool, Group: "Style", Default: false},
	{Name: "italic", Label: "Italic", Type: TypeBool, Group: "Style", Default: false},
	{Name: "underline", Label: "Underline", Type: TypeBool, Group: "Style", Default: false},
	{Name: "strikethrough", Label: "Strikethrough", Type: TypeBool, Group: "Style", Default: false},
	{Name: "faint", Label: "Faint", Type: TypeBool, Group: "Style", Default: false},
	{Name: "reverse", Label: "Reverse", Type: TypeBool, Group: "Style", Default: false},
	{Name: "blink", Label: "Blink", Type: TypeBool, Group: "Style", Default: false},
}

// overlayProps place the root of a screen overlay. The editor shows them
// only for overlays.
var overlayProps = []PropSpec{
	{Name: "anchor", Label: "Anchor", Type: TypeEnum, Group: "Overlay", Default: "center", Scope: "overlay",
		Options: []Option{
			{"topLeft", "Top left"}, {"top", "Top"}, {"topRight", "Top right"},
			{"left", "Left"}, {"center", "Center"}, {"right", "Right"},
			{"bottomLeft", "Bottom left"}, {"bottom", "Bottom"}, {"bottomRight", "Bottom right"},
		}},
	{Name: "offsetX", Label: "Offset X", Type: TypeInt, Group: "Overlay", Default: 0.0, Min: intp(-MaxTerminal), Max: intp(MaxTerminal), Scope: "overlay"},
	{Name: "offsetY", Label: "Offset Y", Type: TypeInt, Group: "Overlay", Default: 0.0, Min: intp(-MaxTerminal), Max: intp(MaxTerminal), Scope: "overlay"},
	{Name: "hidden", Label: "Hidden at start", Type: TypeBool, Group: "Overlay", Default: false, Scope: "overlay",
		Help: "Start with the overlay hidden; a key binding of the screen shows it."},
}

// fillInColumn makes a block take the full width of a column when it is
// added to one, so that backgrounds line up.
var fillInColumn = map[string]map[string]any{"column": {"width": map[string]any{"mode": Fill}}}

func group(parts ...[]PropSpec) []PropSpec {
	var out []PropSpec
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func registerLipgloss(r *Registry) {
	r.Register(&Kind{
		Name: "container", Label: "Container", Category: "Layout", Icon: "▭", Palette: true, Container: true,
		Variant:     &Variant{Prop: "direction", Labels: map[string]string{"row": "Row", "column": "Column"}, Words: map[string]string{"row": "row", "column": "column"}},
		Description: "Stacks its children in a row or a column (lipgloss.JoinHorizontal / JoinVertical).",
		Props: group([]PropSpec{
			{Name: "direction", Label: "Direction", Type: TypeEnum, Group: "Layout", Default: "column",
				Options: []Option{{"column", "Column"}, {"row", "Row"}}},
			{Name: "gap", Label: "Gap", Type: TypeInt, Group: "Layout", Default: 0.0, Min: intp(0), Max: intp(100),
				Help: "Cells between children."},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, overlayProps),
		Create: map[string]any{"width": map[string]any{"mode": Fill}},
	})

	r.Register(&Kind{
		Name: "text", Label: "Text", Category: "Content", Icon: "T", Palette: true, Word: "text", NameProp: "text", CreateIn: fillInColumn,
		Description: "Styled text (lipgloss.Style.Render). It wraps when its width is fixed or fills.",
		Props: group([]PropSpec{
			{Name: "text", Label: "Text", Type: TypeText, Group: "Content", Default: "Text"},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Content: func(_ *RenderContext, l *Leaf) string { return l.P.String("text") },
		Emit:    func(_ *Emitter, l *Leaf) string { return strconv.Quote(l.P.String("text")) },
	})

	r.Register(&Kind{
		Name: "spacer", Label: "Spacer", Category: "Layout", Icon: "␣", Palette: true, Word: "spacer",
		Description: "Empty space. Filling, it pushes its siblings apart.",
		Props: group(sizeProps(Fill, Fill), []PropSpec{
			{Name: "background", Label: "Background", Type: TypeColor, Group: "Style", Default: "", Help: "Empty inherits from the container."},
		}, overlayProps),
		Content: func(*RenderContext, *Leaf) string { return "" },
		Emit:    func(*Emitter, *Leaf) string { return `""` },
	})

	r.Register(&Kind{
		Name: "divider", Label: "Divider", Category: "Layout", Icon: "─", Palette: true, Word: "rule",
		CreateIn:    map[string]map[string]any{"row": {"orientation": "vertical", "width": map[string]any{"mode": Hug}, "height": map[string]any{"mode": Fill}}},
		Description: "A horizontal or vertical line as long as its box.",
		Props: group([]PropSpec{
			{Name: "orientation", Label: "Orientation", Type: TypeEnum, Group: "Content", Default: "horizontal",
				Options: []Option{{"horizontal", "Horizontal"}, {"vertical", "Vertical"}}},
			{Name: "line", Label: "Line", Type: TypeEnum, Group: "Content", Default: "normal",
				Options: []Option{{"normal", "Normal ─"}, {"thick", "Thick ━"}, {"double", "Double ═"}, {"dashed", "Dashed ╌"}, {"dotted", "Dotted ┈"}, {"ascii", "ASCII -"}}},
		}, sizeProps(Fill, Hug), spacingProps[1:], []PropSpec{colorProps[0], colorProps[1]}, overlayProps),
		Create:  map[string]any{},
		Content: dividerContent,
		Emit:    dividerEmit,
	})

	registerData(r)
}

// registerInstance registers the kind of placed components. It comes last,
// after every kind a component can hold.
func registerInstance(r *Registry) {
	r.Register(&Kind{
		Name: "instance", Label: "Instance", Category: "Components", Icon: "◇", Word: "part", NameProp: "component",
		Description: "A placed copy of one of your components. Edit the component and every instance follows.",
		Props: group([]PropSpec{
			{Name: "component", Label: "Component", Type: TypeComponent, Group: "Component", Default: ""},
		}, overlayProps),
	})
}

var dividerLines = map[string][2]string{
	"normal": {"─", "│"},
	"thick":  {"━", "┃"},
	"double": {"═", "║"},
	"dashed": {"╌", "╎"},
	"dotted": {"┈", "┊"},
	"ascii":  {"-", "|"},
}

func dividerContent(_ *RenderContext, l *Leaf) string {
	glyphs := dividerLines[l.P.String("line")]
	if l.P.String("orientation") == "vertical" {
		return strings.TrimSuffix(strings.Repeat(glyphs[1]+"\n", l.InnerH), "\n")
	}
	return strings.Repeat(glyphs[0], l.InnerW)
}

func dividerEmit(g *Emitter, l *Leaf) string {
	glyphs := dividerLines[l.P.String("line")]
	if l.P.String("orientation") == "vertical" {
		if l.H == "" {
			return `""`
		}
		g.Import("strings")
		return "strings.TrimSuffix(strings.Repeat(" + strconv.Quote(glyphs[1]+"\n") + ", " + l.H + "), \"\\n\")"
	}
	if l.W == "" {
		return `""`
	}
	g.Import("strings")
	return "strings.Repeat(" + strconv.Quote(glyphs[0]) + ", " + l.W + ")"
}

// textCode is the Go code of the leaf's text style, extended by more calls.
func (l *Leaf) textSpec(more ...func(*styleSpec)) styleSpec {
	s := append(styleSpec(nil), l.text...)
	for _, m := range more {
		m(&s)
	}
	return s
}

func paddingRight(n int) func(*styleSpec) {
	return func(s *styleSpec) {
		if n > 0 {
			s.add("PaddingRight("+strconv.Itoa(n)+")", func(st lipgloss.Style) lipgloss.Style { return st.PaddingRight(n) })
		}
	}
}
