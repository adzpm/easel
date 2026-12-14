package core

import (
	"fmt"
	"math"
	"regexp"

	"github.com/adzpm/easel/core/doc"
)

// PropType is the type of a component property. The properties panel picks
// its editor from it.
type PropType string

// Property types.
const (
	TypeString    PropType = "string"    // one line of text
	TypeText      PropType = "text"      // several lines of text
	TypeInt       PropType = "int"       // whole number, Min..Max
	TypeBool      PropType = "bool"      // on or off
	TypeEnum      PropType = "enum"      // one of Options
	TypeColor     PropType = "color"     // "" (inherit/none), "#rrggbb", "#rgb" or "0".."255"
	TypeSides     PropType = "sides"     // [top, right, bottom, left] cells
	TypeEdges     PropType = "edges"     // [top, right, bottom, left] on/off
	TypeSize      PropType = "size"      // {"mode": "hug"|"fixed"|"fill", "value": cells}
	TypeComponent PropType = "component" // ID of a user component
)

// Option is one choice of an enum property.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// PropSpec describes one property of a component kind.
type PropSpec struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Type    PropType `json:"type"`
	Group   string   `json:"group"`
	Default any      `json:"default"`
	Options []Option `json:"options,omitempty"`
	Min     *int     `json:"min,omitempty"`
	Max     *int     `json:"max,omitempty"`
	Help    string   `json:"help,omitempty"`
	// Scope "overlay" marks props that only apply to the root of an overlay.
	Scope string `json:"scope,omitempty"`
}

// Size modes.
const (
	Hug   = "hug"
	Fixed = "fixed"
	Fill  = "fill"
)

// Size is the sizing of a node on one axis.
type Size struct {
	Mode  string `json:"mode"`
	Value int    `json:"value,omitempty"`
}

// Sides holds four cell counts in CSS order: top, right, bottom, left.
type Sides [4]int

// H returns left + right.
func (s Sides) H() int { return s[1] + s[3] }

// V returns top + bottom.
func (s Sides) V() int { return s[0] + s[2] }

// Zero reports whether all sides are 0.
func (s Sides) Zero() bool { return s == Sides{} }

var colorPattern = regexp.MustCompile(`^(#[0-9a-fA-F]{6}|#[0-9a-fA-F]{3}|[0-9]{1,3})$`)

// ValidColor reports whether s is an accepted color value. The empty string
// means "no color" (or "inherit" where the property inherits).
func ValidColor(s string) bool {
	if s == "" {
		return true
	}
	if !colorPattern.MatchString(s) {
		return false
	}
	if s[0] != '#' {
		var n int
		_, _ = fmt.Sscanf(s, "%d", &n)
		return n <= 255
	}
	return true
}

func intp(v int) *int { return &v }

// Props reads the typed values of a node, falling back to the defaults of its
// kind. Invalid values fall back to the default too, so rendering never
// fails on a hand-edited document; Validate reports them.
type Props struct {
	node *doc.Node
	kind *Kind
}

type props = Props

func (p props) raw(name string) (any, *PropSpec) {
	spec := p.kind.Prop(name)
	if spec == nil {
		panic(fmt.Sprintf("easel: kind %q has no prop %q", p.kind.Name, name))
	}
	if v, ok := p.node.Props[name]; ok && v != nil {
		return v, spec
	}
	return spec.Default, spec
}

func (p props) String(name string) string {
	v, spec := p.raw(name)
	if s, ok := v.(string); ok {
		if spec.Type == TypeEnum && !hasOption(spec, s) {
			return spec.Default.(string)
		}
		if spec.Type == TypeColor && !ValidColor(s) {
			return ""
		}
		return s
	}
	d, _ := spec.Default.(string)
	return d
}

func hasOption(spec *PropSpec, v string) bool {
	for _, o := range spec.Options {
		if o.Value == v {
			return true
		}
	}
	return false
}

func clampSpec(spec *PropSpec, n int) int {
	if spec.Min != nil && n < *spec.Min {
		n = *spec.Min
	}
	if spec.Max != nil && n > *spec.Max {
		n = *spec.Max
	}
	return n
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x != math.Trunc(x) || math.IsInf(x, 0) || math.IsNaN(x) {
			return 0, false
		}
		return int(x), true
	case int:
		return x, true
	}
	return 0, false
}

func (p props) Int(name string) int {
	v, spec := p.raw(name)
	if n, ok := toInt(v); ok {
		return clampSpec(spec, n)
	}
	n, _ := toInt(spec.Default)
	return n
}

func (p props) Bool(name string) bool {
	v, spec := p.raw(name)
	if b, ok := v.(bool); ok {
		return b
	}
	b, _ := spec.Default.(bool)
	return b
}

func (p props) Sides(name string) Sides {
	v, spec := p.raw(name)
	if s, ok := sidesOf(v); ok {
		for i := range s {
			s[i] = clampSpec(spec, s[i])
		}
		return s
	}
	s, _ := sidesOf(spec.Default)
	return s
}

func sidesOf(v any) (Sides, bool) {
	var s Sides
	switch x := v.(type) {
	case []any:
		if len(x) != 4 {
			return s, false
		}
		for i, e := range x {
			n, ok := toInt(e)
			if !ok || n < 0 {
				return s, false
			}
			s[i] = n
		}
		return s, true
	case Sides:
		return x, true
	case []int:
		if len(x) != 4 {
			return s, false
		}
		copy(s[:], x)
		return s, true
	}
	return s, false
}

func (p props) Edges(name string) [4]bool {
	v, spec := p.raw(name)
	if e, ok := edgesOf(v); ok {
		return e
	}
	e, _ := edgesOf(spec.Default)
	return e
}

func edgesOf(v any) ([4]bool, bool) {
	var e [4]bool
	switch x := v.(type) {
	case []any:
		if len(x) != 4 {
			return e, false
		}
		for i, b := range x {
			bv, ok := b.(bool)
			if !ok {
				return e, false
			}
			e[i] = bv
		}
		return e, true
	case [4]bool:
		return x, true
	case []bool:
		if len(x) != 4 {
			return e, false
		}
		copy(e[:], x)
		return e, true
	}
	return e, false
}

func (p props) Size(name string) Size {
	v, spec := p.raw(name)
	if s, ok := sizeOf(v); ok {
		if s.Mode == Fixed {
			s.Value = clampSpec(spec, s.Value)
		}
		return s
	}
	s, _ := sizeOf(spec.Default)
	return s
}

func sizeOf(v any) (Size, bool) {
	switch x := v.(type) {
	case Size:
		return x, true
	case map[string]any:
		mode, _ := x["mode"].(string)
		var s Size
		switch mode {
		case Hug, Fill:
			s.Mode = mode
		case Fixed:
			s.Mode = mode
			n, ok := toInt(x["value"])
			if !ok {
				return s, false
			}
			s.Value = n
		default:
			return s, false
		}
		return s, true
	}
	return Size{}, false
}

// validateProp checks one raw prop value against its spec.
func validateProp(spec *PropSpec, v any) error {
	bad := func() error { return fmt.Errorf("%s: %v is not a valid %s", spec.Name, v, spec.Type) }
	inRange := func(n int) error {
		if (spec.Min != nil && n < *spec.Min) || (spec.Max != nil && n > *spec.Max) {
			return fmt.Errorf("%s: %d is out of range", spec.Name, n)
		}
		return nil
	}
	switch spec.Type {
	case TypeString, TypeText, TypeComponent:
		if _, ok := v.(string); !ok {
			return bad()
		}
	case TypeEnum:
		s, ok := v.(string)
		if !ok || !hasOption(spec, s) {
			return bad()
		}
	case TypeColor:
		s, ok := v.(string)
		if !ok || !ValidColor(s) {
			return bad()
		}
	case TypeInt:
		n, ok := toInt(v)
		if !ok {
			return bad()
		}
		return inRange(n)
	case TypeBool:
		if _, ok := v.(bool); !ok {
			return bad()
		}
	case TypeSides:
		s, ok := sidesOf(v)
		if !ok {
			return bad()
		}
		for _, n := range s {
			if err := inRange(n); err != nil {
				return err
			}
		}
	case TypeEdges:
		if _, ok := edgesOf(v); !ok {
			return bad()
		}
	case TypeSize:
		s, ok := sizeOf(v)
		if !ok {
			return bad()
		}
		if s.Mode == Fixed {
			return inRange(s.Value)
		}
	}
	return nil
}
