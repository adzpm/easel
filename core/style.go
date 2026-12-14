package core

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// styleCall is one method call of a Lip Gloss style chain. The same value
// is applied by the renderer and printed by the code generator, so the
// canvas and the exported code cannot disagree about a style.
type styleCall struct {
	code  string
	apply func(lipgloss.Style) lipgloss.Style
}

// styleSpec is an ordered Lip Gloss style chain.
type styleSpec []styleCall

// Style builds the Lip Gloss style.
func (s styleSpec) Style() lipgloss.Style {
	st := lipgloss.NewStyle()
	for _, c := range s {
		st = c.apply(st)
	}
	return st
}

// Code prints the style as Go. Short chains stay on one line; longer ones
// put each call on its own line, indented by indent+1 tabs.
func (s styleSpec) Code(indent int) string {
	if len(s) == 0 {
		return "lipgloss.NewStyle()"
	}
	parts := []string{"lipgloss.NewStyle()"}
	for _, c := range s {
		parts = append(parts, c.code)
	}
	if line := strings.Join(parts, "."); len(line) <= 72 || len(s) == 1 {
		return line
	}
	var b strings.Builder
	b.WriteString("lipgloss.NewStyle().")
	pad := strings.Repeat("\t", indent+1)
	for i, c := range s {
		b.WriteString("\n" + pad + c.code)
		if i < len(s)-1 {
			b.WriteString(".")
		}
	}
	return b.String()
}

func (s *styleSpec) add(code string, apply func(lipgloss.Style) lipgloss.Style) {
	*s = append(*s, styleCall{code: code, apply: apply})
}

// colorCode returns the Go expression of a color value.
func colorCode(c string) string {
	return "lipgloss.Color(" + strconv.Quote(c) + ")"
}

func (s *styleSpec) foreground(c string) {
	if c == "" {
		return
	}
	s.add("Foreground("+colorCode(c)+")", func(st lipgloss.Style) lipgloss.Style { return st.Foreground(lipgloss.Color(c)) })
}

func (s *styleSpec) background(c string) {
	if c == "" {
		return
	}
	s.add("Background("+colorCode(c)+")", func(st lipgloss.Style) lipgloss.Style { return st.Background(lipgloss.Color(c)) })
}

func (s *styleSpec) flag(name string, on bool, set func(lipgloss.Style, bool) lipgloss.Style) {
	if !on {
		return
	}
	s.add(name+"(true)", func(st lipgloss.Style) lipgloss.Style { return set(st, true) })
}

// sidesArgs returns the shortest CSS-style argument list for four sides.
func sidesArgs(v Sides) []int {
	t, r, b, l := v[0], v[1], v[2], v[3]
	switch {
	case t == r && r == b && b == l:
		return []int{t}
	case t == b && r == l:
		return []int{t, r}
	case r == l:
		return []int{t, r, b}
	}
	return []int{t, r, b, l}
}

func intsCode(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

func (s *styleSpec) padding(v Sides) {
	if v.Zero() {
		return
	}
	args := sidesArgs(v)
	s.add("Padding("+intsCode(args)+")", func(st lipgloss.Style) lipgloss.Style { return st.Padding(args...) })
}

func (s *styleSpec) margin(v Sides) {
	if v.Zero() {
		return
	}
	args := sidesArgs(v)
	s.add("Margin("+intsCode(args)+")", func(st lipgloss.Style) lipgloss.Style { return st.Margin(args...) })
}

func (s *styleSpec) marginBackground(c string) {
	if c == "" {
		return
	}
	s.add("MarginBackground("+colorCode(c)+")", func(st lipgloss.Style) lipgloss.Style { return st.MarginBackground(lipgloss.Color(c)) })
}

func (s *styleSpec) width(n int) {
	s.add(fmt.Sprintf("Width(%d)", n), func(st lipgloss.Style) lipgloss.Style { return st.Width(n) })
}

func (s *styleSpec) height(n int) {
	s.add(fmt.Sprintf("Height(%d)", n), func(st lipgloss.Style) lipgloss.Style { return st.Height(n) })
}

// Horizontal and vertical alignment values.
var (
	hAlign = map[string]struct {
		code string
		pos  lipgloss.Position
	}{
		"left":   {"lipgloss.Left", lipgloss.Left},
		"center": {"lipgloss.Center", lipgloss.Center},
		"right":  {"lipgloss.Right", lipgloss.Right},
	}
	vAlign = map[string]struct {
		code string
		pos  lipgloss.Position
	}{
		"top":    {"lipgloss.Top", lipgloss.Top},
		"middle": {"lipgloss.Center", lipgloss.Center},
		"bottom": {"lipgloss.Bottom", lipgloss.Bottom},
	}
)

func (s *styleSpec) align(h, v string) {
	hp, vp := hAlign[h], vAlign[v]
	switch {
	case h != "left" && v != "top":
		s.add("Align("+hp.code+", "+vp.code+")", func(st lipgloss.Style) lipgloss.Style { return st.Align(hp.pos, vp.pos) })
	case h != "left":
		s.add("AlignHorizontal("+hp.code+")", func(st lipgloss.Style) lipgloss.Style { return st.AlignHorizontal(hp.pos) })
	case v != "top":
		s.add("AlignVertical("+vp.code+")", func(st lipgloss.Style) lipgloss.Style { return st.AlignVertical(vp.pos) })
	}
}

// Border styles offered by the border property.
var borders = map[string]struct {
	code   string
	border func() lipgloss.Border
}{
	"normal":         {"lipgloss.NormalBorder()", lipgloss.NormalBorder},
	"rounded":        {"lipgloss.RoundedBorder()", lipgloss.RoundedBorder},
	"thick":          {"lipgloss.ThickBorder()", lipgloss.ThickBorder},
	"double":         {"lipgloss.DoubleBorder()", lipgloss.DoubleBorder},
	"block":          {"lipgloss.BlockBorder()", lipgloss.BlockBorder},
	"outerHalfBlock": {"lipgloss.OuterHalfBlockBorder()", lipgloss.OuterHalfBlockBorder},
	"innerHalfBlock": {"lipgloss.InnerHalfBlockBorder()", lipgloss.InnerHalfBlockBorder},
	"hidden":         {"lipgloss.HiddenBorder()", lipgloss.HiddenBorder},
	"ascii":          {"lipgloss.ASCIIBorder()", lipgloss.ASCIIBorder},
	"markdown":       {"lipgloss.MarkdownBorder()", lipgloss.MarkdownBorder},
}

var borderOptions = []Option{
	{"none", "None"}, {"normal", "Normal"}, {"rounded", "Rounded"}, {"thick", "Thick"},
	{"double", "Double"}, {"block", "Block"}, {"outerHalfBlock", "Outer half block"},
	{"innerHalfBlock", "Inner half block"}, {"hidden", "Hidden"}, {"ascii", "ASCII"},
}

// borderSize returns the cells a border takes on each side.
func borderSize(name string, sides [4]bool) Sides {
	b, ok := borders[name]
	if !ok {
		return Sides{}
	}
	bd := b.border()
	var s Sides
	if sides[0] {
		s[0] = bd.GetTopSize()
	}
	if sides[1] {
		s[1] = bd.GetRightSize()
	}
	if sides[2] {
		s[2] = bd.GetBottomSize()
	}
	if sides[3] {
		s[3] = bd.GetLeftSize()
	}
	return s
}

func (s *styleSpec) border(name string, sides [4]bool) {
	b, ok := borders[name]
	if !ok || sides == [4]bool{} {
		return
	}
	if sides == [4]bool{true, true, true, true} {
		s.add("Border("+b.code+")", func(st lipgloss.Style) lipgloss.Style { return st.Border(b.border()) })
		return
	}
	code := fmt.Sprintf("Border(%s, %t, %t, %t, %t)", b.code, sides[0], sides[1], sides[2], sides[3])
	s.add(code, func(st lipgloss.Style) lipgloss.Style {
		return st.Border(b.border(), sides[0], sides[1], sides[2], sides[3])
	})
}

func (s *styleSpec) borderColors(fg, bg string) {
	if fg != "" {
		s.add("BorderForeground("+colorCode(fg)+")", func(st lipgloss.Style) lipgloss.Style { return st.BorderForeground(lipgloss.Color(fg)) })
	}
	if bg != "" {
		s.add("BorderBackground("+colorCode(bg)+")", func(st lipgloss.Style) lipgloss.Style { return st.BorderBackground(lipgloss.Color(bg)) })
	}
}
