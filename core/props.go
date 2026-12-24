package core

import (
	"fmt"
	"math"
	"regexp"

	"github.com/adzpm/parfait/core/doc"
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
	TypeList      PropType = "list"      // ordered items, each an object of Fields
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
	// Fields describe the items of a list prop: each item is an object with
	// one value per field (string, text, int, bool, enum or color).
	Fields []PropSpec `json:"fields,omitempty"`
	// MaxItems caps the items of a list prop, and Item names one of them
	// ("Column"): the editor's "+ Column" and "Remove column 2".
	MaxItems int    `json:"maxItems,omitempty"`
	Item     string `json:"item,omitempty"`
	// Follows makes the fields of a list prop follow another list prop of
	// the same node: each item of that list (a table column) has an "id"
	// field, and each item of this one (a row) holds a string for each of
	// those ids. Renaming or moving a column keeps the cells; the editor
	// drops the cells of a column it deletes.
	Follows string `json:"follows,omitempty"`
	// When, if set, is when the prop does anything: while another prop of
	// the node has one of these values. The editor shows it only then; the
	// value is kept either way.
	When *PropWhen `json:"when,omitempty"`
}

// PropWhen is a condition on another prop of the same node: its value is
// one of Values.
type PropWhen struct {
	Prop   string   `json:"prop"`
	Values []string `json:"values"`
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
	// bg is the background a widget sits on: its own, or the one it
	// inherits from its containers (see behind).
	bg string
	// files are the sample files a widget's file pickers read (a form's), or
	// nil.
	files sampleFS
}

type props = Props

func (p props) raw(name string) (any, *PropSpec) {
	spec := p.kind.Prop(name)
	if spec == nil {
		panic(fmt.Sprintf("parfait: kind %q has no prop %q", p.kind.Name, name))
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

// List returns the items of a list prop. Items or fields that are not
// valid fall back to the field defaults, like every other prop.
func (p props) List(name string) []map[string]any {
	v, spec := p.raw(name)
	items, ok := v.([]any)
	if !ok || validateProp(spec, v) != nil {
		items, _ = spec.Default.([]any)
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		obj, _ := it.(map[string]any)
		item := map[string]any{}
		for i := range spec.Fields {
			f := &spec.Fields[i]
			item[f.Name] = f.Default
			if fv, ok := obj[f.Name]; ok && validateProp(f, fv) == nil {
				item[f.Name] = fv
			}
		}
		out = append(out, item)
	}
	return out
}

// Rows returns the items of a list prop that follows another (Follows):
// one string per item of the followed list, in its order.
func (p props) Rows(name string) [][]string {
	_, spec := p.raw(name)
	ids := p.ids(spec.Follows)
	v, _ := p.raw(name)
	items, _ := v.([]any)
	if checkFollowing(spec, items, ids) != nil {
		items, _ = spec.Default.([]any)
	}
	out := make([][]string, 0, len(items))
	for _, it := range items {
		obj, _ := it.(map[string]any)
		row := make([]string, len(ids))
		for i, id := range ids {
			row[i], _ = obj[id].(string)
		}
		out = append(out, row)
	}
	return out
}

// ids returns the "id" fields of the items of a list prop.
func (p props) ids(name string) []string {
	var out []string
	for _, it := range p.List(name) {
		id, _ := it["id"].(string)
		out = append(out, id)
	}
	return out
}

// itemIDPattern is the shape of the ids of the items a list follows.
var itemIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,31}$`)

// checkFollowed checks the ids of a list that another follows: each item
// has one, unique.
func checkFollowed(spec *PropSpec, items []any) error {
	seen := map[string]bool{}
	for i, it := range items {
		obj, _ := it.(map[string]any)
		id, _ := obj["id"].(string)
		if !itemIDPattern.MatchString(id) {
			return fmt.Errorf("%s: item %d has an invalid id %q", spec.Name, i+1, id)
		}
		if seen[id] {
			return fmt.Errorf("%s: id %q is used twice", spec.Name, id)
		}
		seen[id] = true
	}
	return nil
}

// checkFollowing checks the items of a list that follows another: each
// holds strings for ids of the followed items only.
func checkFollowing(spec *PropSpec, items []any, ids []string) error {
	known := make(map[string]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	for i, it := range items {
		obj, ok := it.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: item %d is not an object", spec.Name, i+1)
		}
		for k, v := range obj {
			if !known[k] {
				return fmt.Errorf("%s: item %d has a value for %q, which is not one of the %s", spec.Name, i+1, k, spec.Follows)
			}
			s, ok := v.(string)
			if !ok {
				return fmt.Errorf("%s: item %d: the value for %q is not text", spec.Name, i+1, k)
			}
			if len(s) > maxCell {
				return fmt.Errorf("%s: item %d: the value for %q is longer than %d bytes", spec.Name, i+1, k, maxCell)
			}
		}
	}
	return nil
}

// maxCell is the longest value of a cell.
const maxCell = 1000

// Fraction returns an int prop as a fraction of its maximum (a percentage).
func (p props) Fraction(name string) float64 {
	_, spec := p.raw(name)
	if spec.Max == nil || *spec.Max == 0 {
		return 0
	}
	return float64(p.Int(name)) / float64(*spec.Max)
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
	case TypeList:
		items, ok := v.([]any)
		if !ok {
			return bad()
		}
		if spec.MaxItems > 0 && len(items) > spec.MaxItems {
			return fmt.Errorf("%s: more than %d items", spec.Name, spec.MaxItems)
		}
		if spec.Follows != "" {
			// The fields depend on the followed prop: Registry.Validate
			// checks them with the node.
			for i, it := range items {
				if _, ok := it.(map[string]any); !ok {
					return fmt.Errorf("%s: item %d is not an object", spec.Name, i+1)
				}
			}
			return nil
		}
		for i, it := range items {
			obj, ok := it.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: item %d is not an object", spec.Name, i+1)
			}
			for k, fv := range obj {
				var f *PropSpec
				for j := range spec.Fields {
					if spec.Fields[j].Name == k {
						f = &spec.Fields[j]
					}
				}
				if f == nil {
					return fmt.Errorf("%s: item %d has an unknown field %q", spec.Name, i+1, k)
				}
				if err := validateProp(f, fv); err != nil {
					return fmt.Errorf("%s: item %d: %w", spec.Name, i+1, err)
				}
			}
		}
	}
	return nil
}
