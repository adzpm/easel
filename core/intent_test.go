package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/parfait/core/doc"
)

// The invariant compares the canvas with the export, so it cannot see a
// layout both get wrong the same way. These tests check the design intent
// against something the generator plays no part in.

// intentDocs are the samples and random documents.
func intentDocs(t *testing.T) map[string]*doc.Document {
	docs := loadSamples(t)
	g := &randomDoc{r: rand.New(rand.NewPCG(21, 22)), reg: Builtin}
	docs["random"] = g.doc(40)
	for i := range uint64(4) {
		g := &randomDoc{r: rand.New(rand.NewPCG(23+i, 24+i)), reg: Builtin}
		docs[fmt.Sprintf("random-%d", i+2)] = g.doc(40)
	}
	// These check the layout at rest: springs have tests of their own
	// (motion_test.go).
	for _, d := range docs {
		stripMotion(d)
	}
	return docs
}

// stripMotion takes the motion out of a document: the springs, the
// bindings that move them and their events.
func stripMotion(d *doc.Document) {
	eachNode(d, func(n *doc.Node) { n.Motion = nil })
	for _, s := range d.Screens {
		var keep []*doc.Binding
		for _, b := range s.Keys {
			if b.Action == doc.ActionAnimate || b.Event != nil && b.Event.Name == doc.EventRest {
				continue
			}
			keep = append(keep, b)
		}
		s.Keys = keep
	}
}

func copyDoc(t *testing.T, d *doc.Document) *doc.Document {
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	c, err := doc.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// eachNode calls fn for every node of a document.
func eachNode(d *doc.Document, fn func(n *doc.Node)) {
	visit := func(n *doc.Node) bool { fn(n); return true }
	for _, s := range d.Screens {
		doc.Walk(s.Root, visit)
		for _, o := range s.Overlays {
			doc.Walk(o, visit)
		}
	}
	for _, c := range d.Components {
		doc.Walk(c.Root, visit)
	}
}

// TestViewportShowsItsBlocksLikeAColumn: a viewport tall enough to show
// all its blocks draws them as a plain column of the same width does, at
// several terminal sizes and after resizes.
func TestViewportShowsItsBlocksLikeAColumn(t *testing.T) {
	docs := intentDocs(t)
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		shardRun(t, name, func(t *testing.T) {
			t.Parallel()
			// On a fake clock: a stopwatch shows the same time in both renders.
			synctest.Test(t, func(t *testing.T) {
				// The random documents are made to hold viewports: each
				// compares well over a hundred renders.
				if n := viewportsLikeColumns(t, name, docs[name]); strings.HasPrefix(name, "random") && n < 100 {
					t.Fatalf("only %d renders with viewports checked", n)
				}
			})
		})
	}
}

// viewportsLikeColumns compares the screens of a document with its
// viewports and with columns in their place, and returns how many renders
// it compared.
func viewportsLikeColumns(t *testing.T, name string, d *doc.Document) int {
	vk := Builtin.Kind("viewport")
	ck := Builtin.Kind("container")
	sizes := [][2]int{{80, 24}, {44, 14}, {120, 40}, {30, 9}}
	checked := 0
	withViewports := copyDoc(t, d)
	withColumns := copyDoc(t, d)
	found := false
	hug := map[string]any{"mode": Hug}
	eachNode(withViewports, func(n *doc.Node) {
		if n.Kind == "viewport" {
			found = true
			if n.Props == nil {
				n.Props = map[string]any{}
			}
			n.Props["height"] = hug
		}
	})
	if !found {
		return 0
	}
	eachNode(withColumns, func(n *doc.Node) {
		if n.Kind != "viewport" {
			return
		}
		// The same width (the kinds' defaults differ), the other props
		// the two kinds share.
		w := (props{node: n, kind: vk}).Size("width")
		p := map[string]any{"height": hug, "width": map[string]any{"mode": w.Mode, "value": float64(w.Value)}}
		for k, v := range n.Props {
			if ck.Prop(k) != nil && k != "height" && k != "width" {
				p[k] = v
			}
		}
		n.Kind = "container"
		n.Props = p
	})
	// A viewport cuts blocks wider than itself (it scrolls sideways),
	// where a column grows, and Lip Gloss wraps the lines of a block
	// wider than its box: compare the screens where everything fits.
	tooWide := func(r *RenderResult) bool { return len(r.Warnings) > 0 }
	for _, s := range d.Screens {
		for _, size := range sizes {
			a, err := Render(Builtin, withViewports, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
			if err != nil {
				t.Fatal(err)
			}
			b, err := Render(Builtin, withColumns, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
			if err != nil {
				t.Fatal(err)
			}
			if tooWide(b) {
				continue
			}
			if ansi.Strip(a.View) != ansi.Strip(b.View) {
				t.Errorf("%s, screen %s at %v: the viewports differ from columns:\n%s", name, s.Name, size, lineDiff(ansi.Strip(a.View), ansi.Strip(b.View)))
				return checked
			}
			checked++
		}
		// After resizes: content laid out again at the new widths.
		last, err := Render(Builtin, withColumns, RenderRequest{Screen: s.ID, Width: sizes[len(sizes)-1][0], Height: sizes[len(sizes)-1][1]})
		if err != nil {
			t.Fatal(err)
		}
		if tooWide(last) {
			continue
		}
		views := [2]string{}
		for i, dd := range []*doc.Document{withViewports, withColumns} {
			app, err := NewApp(Builtin, dd, s.ID)
			if err != nil {
				t.Fatal(err)
			}
			app.Start()
			for _, size := range sizes {
				app.Run(tea_resize(size))
			}
			r, err := app.Render(nil)
			if err != nil {
				t.Fatal(err)
			}
			views[i] = ansi.Strip(r.View)
		}
		if views[0] != views[1] {
			t.Errorf("%s, screen %s after resizes: the viewports differ from columns:\n%s", name, s.Name, lineDiff(views[0], views[1]))
			return checked
		}
	}
	return checked
}

func tea_resize(size [2]int) any {
	msgs, _ := (&App{}).Msgs(Event{Type: "resize", Width: size[0], Height: size[1]})
	return msgs[0]
}

// TestFixedWidgetsKeepTheirSize: a widget the layout sizes, whose box has a
// fixed width or height with room for it (12 cells, 3 lines inside the
// border and padding), draws a box of exactly that size whatever its
// content: a text area, a help, a progress bar, an input or a viewport
// cannot spill over its box. (A smaller box than a widget can be drawn in
// grows, as Lip Gloss does with a word wider than its box.)
func TestFixedWidgetsKeepTheirSize(t *testing.T) {
	checked := 0
	for name, d := range intentDocs(t) {
		nodes := map[string]*doc.Node{}
		eachNode(d, func(n *doc.Node) { nodes[n.ID] = n })
		for _, s := range d.Screens {
			for _, size := range [][2]int{{80, 24}, {44, 14}, {150, 50}} {
				r, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
				if err != nil {
					t.Fatal(err)
				}
				byID := map[string]Box{}
				for _, b := range r.Boxes {
					byID[b.ID] = b
				}
				inMoved := movedAway(s, byID)
				for _, b := range r.Boxes {
					n := nodes[b.ID]
					// A Markdown block is text, Glamour's, which Lip Gloss lays
					// out like a text block's: a tab Glamour keeps grows to four
					// cells once Lip Gloss has wrapped the line.
					if n == nil || Builtin.Kind(n.Kind).Widget == nil || inViewportBox(byID, b) || n.Kind == "markdown" || inMoved(b) {
						continue
					}
					k := Builtin.Kind(n.Kind)
					p := props{node: n, kind: k}
					bx := resolveBox(n, k, inherit{})
					if !k.Widget.impl.sized(bx) {
						continue
					}
					for _, axis := range []string{"width", "height"} {
						if !k.has(axis) {
							continue
						}
						sz := p.Size(axis)
						if sz.Mode != Fixed {
							continue
						}
						room := sz.Value - bx.border.H() - bx.padding.H()
						least := max(12, leastWidth(p))
						if axis == "height" {
							room, least = sz.Value-bx.border.V()-bx.padding.V(), 3
						}
						// Lines wrap when the box is narrow (a text area's
						// placeholder below its prompt and line numbers, a
						// table's header): the height holds only with room
						// across.
						if room < least || (axis == "height" && b.Inner.W < max(20, leastWidth(p))) {
							continue
						}
						got := b.W
						if axis == "height" {
							got = b.H
						}
						if got != sz.Value {
							t.Errorf("%s, screen %s at %v: the %s %s is %d cells on its %s, not the %d it is set to", name, s.Name, size, n.Kind, n.ID, got, axis, sz.Value)
						}
						checked++
					}
				}
			}
		}
	}
	if checked < 60 {
		t.Fatalf("only %d fixed sizes checked", checked)
	}
}

// leastWidth is the width a widget needs not to wrap: a table's columns, a
// file picker's rows.
func leastWidth(p Props) int {
	switch p.kind.Name {
	case "datatable":
		n := 0
		for _, c := range tableColumns(p) {
			n += c.Width + 2
		}
		return n
	case "filepicker":
		return 60
	}
	return 0
}

// inViewportBox reports whether a box is inside a viewport, which cuts it.
func inViewportBox(byID map[string]Box, b Box) bool {
	for p, ok := byID[b.Parent]; ok; p, ok = byID[p.Parent] {
		if p.Kind == "viewport" {
			return true
		}
	}
	return false
}

// TestSignupTermsWrap: the Terms dialog of the sign-up sample shows its
// text word-wrapped at the viewport's width, the first lines together.
func TestSignupTermsWrap(t *testing.T) {
	d := loadSamples(t)["signup"]
	app := play(t, d, "s_form", seq(resize(80, 30), keys("f1")))
	r, err := app.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	view := ansi.Strip(r.View)
	for _, want := range []string{"1. Be kind.", "2. Keep your password to", "yourself, and change it when"} {
		if !strings.Contains(view, want) {
			t.Errorf("the terms do not show %q:\n%s", want, view)
		}
	}
}

// lineDiff shows the lines where a viewport render and a column render
// differ.
func lineDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	var out []string
	for i := range max(len(al), len(bl)) {
		var x, y string
		if i < len(al) {
			x = al[i]
		}
		if i < len(bl) {
			y = bl[i]
		}
		if x != y {
			out = append(out, fmt.Sprintf("line %d\n  viewport %q\n  column   %q", i, x, y))
		}
	}
	return strings.Join(out, "\n")
}

// TestBackgroundsHaveNoHoles: a container with a background shows it in
// every cell its children leave: the gaps between them, the lines beside a
// shorter child and the cells after a narrower one. (Version 2 documents
// drew those cells without it.)
func TestBackgroundsHaveNoHoles(t *testing.T) {
	checked := 0
	for name, d := range intentDocs(t) {
		d = copyDoc(t, d)
		nodes := map[string]*doc.Node{}
		eachNode(d, func(n *doc.Node) { nodes[n.ID] = n })
		for _, s := range d.Screens {
			s.Overlays, s.Keys = nil, nil // overlays cover the screen
			for _, size := range [][2]int{{80, 24}, {120, 40}, {44, 14}} {
				r, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
				if err != nil {
					t.Fatal(err)
				}
				if len(r.Warnings) > 0 {
					continue // content wider than its box wraps
				}
				bg := make([][]int, r.Height)
				for y := range bg {
					bg[y] = make([]int, r.Width)
					for x := range bg[y] {
						bg[y][x] = -1
					}
					if y < len(r.Grid.Rows) {
						for _, run := range r.Grid.Rows[y] {
							for x := run.X; x < run.X+run.W && x < r.Width; x++ {
								bg[y][x] = run.Bg
							}
						}
					}
				}
				children := map[string][]Box{}
				for _, b := range r.Boxes {
					children[b.Parent] = append(children[b.Parent], b)
				}
				for _, b := range r.Boxes {
					n := nodes[b.ID]
					if n == nil || n.Kind != "container" {
						continue
					}
					c, _ := n.Props["background"].(string)
					if c == "" || b.Inner.X+b.Inner.W > r.Width || b.Inner.Y+b.Inner.H > r.Height {
						continue
					}
					want := colorInt(lipgloss.Color(c))
					for y := b.Inner.Y; y < b.Inner.Y+b.Inner.H; y++ {
					cells:
						for x := b.Inner.X; x < b.Inner.X+b.Inner.W; x++ {
							for _, ch := range children[b.ID] {
								o := ch.Outer
								if x >= o.X && x < o.X+o.W && y >= o.Y && y < o.Y+o.H {
									continue cells
								}
							}
							if bg[y][x] != want {
								t.Fatalf("%s, screen %s at %v: the container %s has a hole at %d,%d (background %x, want %x)", name, s.Name, size, n.ID, x, y, bg[y][x], want)
							}
							checked++
						}
					}
				}
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d cells checked", checked)
	}
}
