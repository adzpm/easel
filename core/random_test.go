package core

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/adzpm/easel/core/doc"
)

// randomDoc builds a document of random screens that uses every kind and
// every property with random values. The invariant test renders it at many
// sizes and compares with the generated code.
type randomDoc struct {
	r     *rand.Rand
	reg   *Registry
	next  int
	comps []*doc.Component
	// borders forces a normal border on every box (for the box test).
	borders bool
}

var randomWords = strings.Fields("ada grace alan linus ken rob dennis barbara edsger tony niklaus inbox sent draft ✉ ★ 日本 café done")

var randomColors = []string{"", "", "#ff5f87", "#7aa2f7", "#1a1b26", "#e0af68", "#9ece6a", "#fff", "8", "12", "203", "0"}

func (g *randomDoc) id() string {
	g.next++
	return fmt.Sprintf("n%d", g.next)
}

func (g *randomDoc) text(maxWords, maxLines int) string {
	var lines []string
	for range 1 + g.r.IntN(maxLines) {
		var ws []string
		for range 1 + g.r.IntN(maxWords) {
			ws = append(ws, randomWords[g.r.IntN(len(randomWords))])
		}
		lines = append(lines, strings.Join(ws, " "))
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) outline() string {
	var lines []string
	depth := 0
	for range 1 + g.r.IntN(5) {
		lines = append(lines, strings.Repeat("  ", depth)+g.text(2, 1))
		depth = max(0, depth+g.r.IntN(3)-1)
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) rows() string {
	cols := 1 + g.r.IntN(3)
	var lines []string
	for range 1 + g.r.IntN(4) {
		var cells []string
		for range cols {
			cells = append(cells, g.text(2, 1))
		}
		lines = append(lines, strings.Join(cells, " | "))
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) value(k *Kind, spec PropSpec) any {
	r := g.r
	switch spec.Name {
	case "text":
		return g.text(4, 3)
	case "items":
		return g.outline()
	case "rows":
		return g.rows()
	case "root":
		return g.text(2, 1)
	case "offsetX", "offsetY":
		return float64(r.IntN(9) - 4)
	case "gap":
		return float64(r.IntN(3))
	}
	switch spec.Type {
	case TypeString:
		return g.text(2, 1)
	case TypeInt:
		return float64(r.IntN(4))
	case TypeBool:
		return r.IntN(2) == 0
	case TypeEnum:
		return spec.Options[r.IntN(len(spec.Options))].Value
	case TypeColor:
		return randomColors[r.IntN(len(randomColors))]
	case TypeSides:
		return []any{float64(r.IntN(3)), float64(r.IntN(3)), float64(r.IntN(2)), float64(r.IntN(3))}
	case TypeEdges:
		return []any{r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0}
	case TypeSize:
		switch r.IntN(3) {
		case 0:
			return map[string]any{"mode": Hug}
		case 1:
			return map[string]any{"mode": Fixed, "value": float64(r.IntN(30))}
		}
		return map[string]any{"mode": Fill}
	}
	return nil
}

func (g *randomDoc) node(depth int, overlay bool) *doc.Node {
	kinds := []string{"container", "container", "text", "text", "spacer", "divider", "list", "tree", "table"}
	if len(g.comps) > 0 {
		kinds = append(kinds, "instance")
	}
	name := kinds[g.r.IntN(len(kinds))]
	if depth == 0 {
		name = "container"
	}
	if depth > 3 && name == "container" {
		name = "text"
	}
	k := g.reg.Kind(name)
	n := &doc.Node{ID: g.id(), Kind: name, Props: map[string]any{}}
	if g.r.IntN(3) == 0 {
		n.Name = g.name()
	}
	if name == "instance" {
		n.Props["component"] = g.comps[g.r.IntN(len(g.comps))].ID
		return n
	}
	for _, spec := range k.Props {
		if spec.Scope == "overlay" && !overlay {
			continue
		}
		if g.r.IntN(5) < 2 {
			n.Props[spec.Name] = g.value(k, spec)
		}
	}
	if g.borders && k.has("border") {
		n.Props["border"] = "normal"
		n.Props["borderSides"] = []any{true, true, true, true}
		delete(n.Props, "padding")
	}
	if k.Container {
		for range g.r.IntN(5) {
			n.Children = append(n.Children, g.node(depth+1, false))
		}
	}
	return n
}

// trickyNames are names that collide with what the generator writes:
// package-level names, locals, imports, keywords, initialisms.
var trickyNames = []string{
	"main", "app", "screens", "base", "width", "height", "w", "h", "m", "rest", "stretch",
	"lipgloss", "tea", "list", "table", "tree", "strings", "func", "type", "string", "int8",
	"View", "Init", "Update", "Card", "Card view", "render card", "Home", "Home Style", "home style",
	"new Home Model", "Home Model", "Screen 1", "Screen 1 Style", "Part 0", "render Part 0", "part0 Style",
	"ASCII table", "url", "Id", "42 things", "_", "日本", "column", "Column View",
}

func (g *randomDoc) name() string {
	if g.r.IntN(2) == 0 {
		return trickyNames[g.r.IntN(len(trickyNames))]
	}
	return g.text(2, 1)
}

func (g *randomDoc) doc(screens int) *doc.Document {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "Random"}
	compNames := []string{"Part 0", "Card", "Home", "Card", "Main"}
	for i := range 5 {
		// Later components can nest earlier ones, several levels deep.
		c := &doc.Component{ID: fmt.Sprintf("c%d", i), Name: compNames[i], Root: g.node(1, false)}
		g.comps = append(g.comps, c)
		d.Components = append(d.Components, c)
	}
	screenNames := []string{"Main", "Components", "Home", "App", "main!", "Card"}
	for i := range screens {
		name := fmt.Sprintf("Screen %d", i)
		if i < len(screenNames) {
			name = screenNames[i]
		}
		root := 0
		if !g.borders && g.r.IntN(8) == 0 {
			root = 1 // any kind, not only a container
		}
		s := &doc.Screen{ID: fmt.Sprintf("s%d", i), Name: name, Root: g.node(root, false)}
		if !g.borders && g.r.IntN(3) == 0 {
			for range 1 + g.r.IntN(2) {
				s.Overlays = append(s.Overlays, g.node(1, true))
			}
		}
		d.Screens = append(d.Screens, s)
	}
	return d
}
