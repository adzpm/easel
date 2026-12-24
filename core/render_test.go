package core

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/adzpm/parfait/core/doc"
)

func cellAt(g *Grid, x, y int) string {
	for _, r := range g.Rows[y] {
		if x >= r.X && x < r.X+r.W {
			if r.W == len([]rune(r.T)) {
				return string([]rune(r.T)[x-r.X])
			}
			return r.T
		}
	}
	return ""
}

// TestBoxesMatchRendering checks the boxes the canvas uses for selection
// and hit-testing against the rendered cells: with a border on every box,
// each box's corners must be border corners.
func TestBoxesMatchRendering(t *testing.T) {
	g := &randomDoc{r: rand.New(rand.NewPCG(3, 4)), reg: Builtin, borders: true}
	d := g.doc(100)
	checked := 0
	for _, s := range d.Screens {
		for _, size := range [][2]int{{80, 24}, {160, 50}, {30, 10}} {
			r, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Warnings) > 0 {
				continue // content wrapped by Lip Gloss: boxes are approximate
			}
			byID := map[string]Box{}
			for _, b := range r.Boxes {
				byID[b.ID] = b
			}
			// A viewport wraps and cuts its content: the boxes inside it
			// are where the blocks would be unwrapped.
			inViewport := func(b Box) bool {
				for p, ok := byID[b.Parent]; ok; p, ok = byID[p.Parent] {
					if p.Kind == "viewport" {
						return true
					}
				}
				return false
			}
			inMoved := movedAway(s, byID)
			for _, b := range r.Boxes {
				if b.Kind != "container" && b.Kind != "text" && b.Kind != "list" && b.Kind != "tree" || inViewport(b) || inMoved(b) {
					continue
				}
				if b.W < 2 || b.H < 2 || b.X+b.W > r.Width || b.Y+b.H > r.Height {
					continue
				}
				corners := map[[2]int]string{
					{b.X, b.Y}:                     "┌",
					{b.X + b.W - 1, b.Y}:           "┐",
					{b.X, b.Y + b.H - 1}:           "└",
					{b.X + b.W - 1, b.Y + b.H - 1}: "┘",
				}
				for at, want := range corners {
					if got := cellAt(r.Grid, at[0], at[1]); got != want {
						t.Fatalf("screen %s at %v: box %s %+v: cell %v is %q, want %q\n%s", s.Name, size, b.ID, b.Rect, at, got, want, r.View)
					}
				}
				checked++
			}
		}
	}
	if checked < 200 {
		t.Fatalf("only %d boxes checked", checked)
	}
}

// movedAway returns whether a box is of a block its spring designs away
// from its place, or sizes (or inside one): it is cut at the edges of the
// place, of the screen for an overlay, or of its size, and so are the
// boxes inside it.
func movedAway(s *doc.Screen, byID map[string]Box) func(b Box) bool {
	moved := map[string]bool{}
	for _, root := range append([]*doc.Node{s.Root}, s.Overlays...) {
		doc.Walk(root, func(n *doc.Node) bool {
			if mo := n.Motion; mo != nil && (mo.Prop == doc.MoveX || mo.Prop == doc.MoveY) && (mo.Value != 0 || n != s.Root && root == n) {
				moved[n.ID] = true
			}
			// A block a spring sizes is cut to its size: what it holds can
			// be cut with it.
			if mo := n.Motion; mo != nil && (mo.Prop == doc.MoveWidth || mo.Prop == doc.MoveHeight) {
				moved[n.ID] = true
			}
			return true
		})
	}
	return func(b Box) bool {
		if moved[b.ID] {
			return true
		}
		for p, ok := byID[b.Parent]; ok; p, ok = byID[p.Parent] {
			if moved[p.ID] {
				return true
			}
		}
		return false
	}
}

func mustDoc(t *testing.T, js string) *doc.Document {
	t.Helper()
	d, err := doc.Parse([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestFillSharesRest(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":1,"name":"t","screens":[{"id":"s","name":"S","root":
	{"id":"r","kind":"container","props":{"direction":"row","width":{"mode":"fill"},"gap":1},"children":[
		{"id":"a","kind":"text","props":{"text":"ab"}},
		{"id":"b","kind":"spacer","props":{"height":{"mode":"hug"}}},
		{"id":"c","kind":"spacer","props":{"height":{"mode":"hug"}}},
		{"id":"d","kind":"text","props":{"text":"xyz","width":{"mode":"fixed","value":5}}}]}}]}`)
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 20, Height: 3})
	if err != nil {
		t.Fatal(err)
	}
	// 20 - 2 - 5 - 3 gaps = 10 cells for two fills: 5 and 5.
	want := map[string]Rect{"r": {0, 0, 20, 1}, "a": {0, 0, 2, 1}, "b": {3, 0, 5, 1}, "c": {9, 0, 5, 1}, "d": {15, 0, 5, 1}}
	for _, b := range r.Boxes {
		if b.Rect != want[b.ID] {
			t.Errorf("box %s = %+v, want %+v", b.ID, b.Rect, want[b.ID])
		}
	}
	if r.View != "ab             xyz  " {
		t.Errorf("view %q", r.View)
	}
}

func TestStretchInHugContainer(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":1,"name":"t","screens":[{"id":"s","name":"S","root":
	{"id":"r","kind":"container","props":{"direction":"row"},"children":[
		{"id":"a","kind":"text","props":{"text":"1\n2\n3"}},
		{"id":"b","kind":"divider","props":{"orientation":"vertical","height":{"mode":"fill"}}}]}}]}`)
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 10, Height: 10})
	if err != nil {
		t.Fatal(err)
	}
	if r.View != "1─\n2─\n3─" && r.View != "1│\n2│\n3│" {
		t.Errorf("view %q", r.View)
	}
}

func TestOverlayPlacement(t *testing.T) {
	cases := []struct {
		anchor string
		x, y   int
	}{{"topLeft", 1, 2}, {"center", 5, 6}, {"bottomRight", 9, 10}, {"top", 5, 2}, {"left", 1, 6}}
	for _, c := range cases {
		x, y := overlayPosition(c.anchor, 20, 10, 12, 2, 1, 2)
		if x != c.x || y != c.y {
			t.Errorf("%s: got %d,%d want %d,%d", c.anchor, x, y, c.x, c.y)
		}
	}
	if x, y := overlayPosition("topLeft", 5, 5, 9, 9, -3, -3); x != 0 || y != 0 {
		t.Errorf("negative positions are clamped, got %d,%d", x, y)
	}
}

// TestExternalContent: a Markdown block is laid out from content the host
// renders, under a key made of what it is rendered from: its text, style,
// options and width. Content of an edited text, or of another width, never
// stands for it.
func TestExternalContent(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":3,"name":"t","screens":[{"id":"s","name":"S","root":
	{"id":"r","kind":"container","props":{"width":{"mode":"fill"}},"children":[{"id":"md","kind":"markdown","props":{"source":"# Hi"}}]}}]}`)
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 30, Height: 5, Renderer: AskHost})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 1 || r.Missing[0].Module != "glamour" || r.Missing[0].Args["source"] != "# Hi" || r.Missing[0].Args["width"] != 30 {
		t.Fatalf("missing = %+v", r.Missing)
	}
	key := r.Missing[0].Key
	r, err = Render(Builtin, d, RenderRequest{Screen: "s", Width: 30, Height: 5, External: map[string]string{key: "HI"}, Renderer: AskHost})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 0 || !strings.HasPrefix(r.View, "HI") {
		t.Fatalf("view %q missing %+v", r.View, r.Missing)
	}
	// Another width, another text, another style: other keys.
	for _, change := range []func(){
		func() {},
		func() { d.Screens[0].Root.Children[0].Props["source"] = "# Ho" },
		func() { d.Screens[0].Root.Children[0].Props["style"] = "light" },
		func() { d.Screens[0].Root.Children[0].Props["emoji"] = true },
	} {
		change()
		r, err = Render(Builtin, d, RenderRequest{Screen: "s", Width: 31, Height: 5, External: map[string]string{key: "HI"}, Renderer: AskHost})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Missing) != 1 || r.Missing[0].Key == key || strings.Contains(r.View, "HI") {
			t.Fatalf("stale content: view %q missing %+v", r.View, r.Missing)
		}
		key = r.Missing[0].Key
	}
}

func TestGridDecodesStyles(t *testing.T) {
	g := NewGrid("\x1b[1;38;2;255;0;0;48;5;4mab\x1b[m日x", 6, 2)
	row := g.Rows[0]
	if len(row) != 3 {
		t.Fatalf("runs %+v", row)
	}
	if row[0].T != "ab" || row[0].Fg != TrueColor|0xff0000 || row[0].Bg != 4 || row[0].A&1 == 0 {
		t.Errorf("styled run %+v", row[0])
	}
	if row[1].T != "日" || row[1].W != 2 || row[1].X != 2 {
		t.Errorf("wide run %+v", row[1])
	}
	if row[2].T != "x " || row[2].X != 4 || row[2].Fg != -1 {
		t.Errorf("plain run %+v", row[2])
	}
	if len(g.Rows[1]) != 1 || g.Rows[1][0].W != 6 {
		t.Errorf("empty row %+v", g.Rows[1])
	}
}

func TestRenderRejectsBadSizes(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":1,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`)
	for _, s := range [][2]int{{0, 5}, {5, 0}, {MaxTerminal + 1, 5}} {
		if _, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: s[0], Height: s[1]}); err == nil {
			t.Errorf("size %v accepted", s)
		}
	}
	if _, err := Render(Builtin, d, RenderRequest{Screen: "nope", Width: 5, Height: 5}); err == nil {
		t.Error("unknown screen accepted")
	}
}

// TestBoxesRoundTrip: a box written as an array reads back the same.
func TestBoxesRoundTrip(t *testing.T) {
	in := []Box{{ID: "a", Parent: "p", Kind: "text", Depth: 2, Rect: Rect{1, 2, 3, 4}, Outer: Rect{0, 1, 5, 6}, Inner: Rect{2, 3, 1, 2}, Dir: "row", Overlay: true, Focus: true}, {ID: "b"}}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out []Box
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("%s\n%+v", data, out)
	}
}
