package core

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/adzpm/parfait/core/doc"
)

// holesKnown are the widget kinds whose own drawing still leaves cells with
// the terminal's background on a background: Bubbles writes them with no
// style a widget's Styles reach. The test exempts the cells these kinds
// draw (their content box) and checks every cell around them; it fails
// when one of them stops leaving holes (drop it from here) or another kind
// starts.
var holesKnown = map[string]string{
	// list.Model.View pads every line of its items to the widest with
	// lipgloss.NewStyle().Height(...), a style without a background.
	"itemlist": "list pads its lines with an unstyled lipgloss.NewStyle().Height()",
	// textarea.Model.View pads each line to its width with plain spaces
	// after the line's styled segments.
	"textarea": "textarea pads its lines with plain spaces",
	// filepicker.Model.View joins its columns (permissions, size, name)
	// with a plain " ".
	"filepicker": "filepicker joins its columns with a plain space",
	// progress.Model.ViewAs draws each cell of the bar as a segment of its
	// own with a foreground color only.
	"progress": "progress draws each bar cell with a foreground only",
	// help.Model.FullHelpView joins the key and description columns with a
	// plain " ".
	"help": "help joins its full view's columns with a plain space",
	// table.Model draws its rows in its own viewport (an unexported field),
	// which pads every row of a table wider than its columns with plain
	// spaces.
	"datatable": "table pads its rows in an unexported viewport with plain spaces",
	// Huh draws a form with its theme's styles: its group pads the fields
	// in a viewport with plain spaces, and joins the title, the fields and
	// the help with plain line breaks and spaces.
	"form": "Huh pads a group's fields in its viewport with plain spaces",
	// Glamour writes the margins and the padding of a document, and the
	// space a line leaves to the wrap width, as plain spaces after its own
	// resets.
	"markdown": "Glamour pads its lines and margins with plain spaces",
}

// TestWidgetsCarryTheirBackground puts every widget kind on a background:
// as the editor creates it, then with random props (40 draws), each through
// a few sessions (keys, a filter, resizes), and checks that no cell of the
// screen shows the terminal's background: the widget's own styles carry the
// container's (see behind). The content of the kinds in holesKnown is
// exempt, and must have holes in at least one draw.
func TestWidgetsCarryTheirBackground(t *testing.T) {
	sessions := [][]Event{
		{{Type: "resize", Width: 60, Height: 20}},
		{{Type: "key", Key: "a"}, {Type: "key", Key: "/"}, {Type: "key", Key: "a"}},
		{{Type: "key", Key: "enter"}, {Type: "key", Key: "down"}, {Type: "key", Key: "?"}},
		{{Type: "resize", Width: 25, Height: 8}},
		{{Type: "resize", Width: 100, Height: 30}, {Type: "key", Key: "esc"}},
	}
	for _, k := range Builtin.Kinds() {
		if k.Widget == nil {
			continue
		}
		g := &randomDoc{r: rand.New(rand.NewPCG(5, uint64(len(k.Name)))), reg: Builtin}
		inside := 0
		for trial := range 40 {
			props := map[string]any{"padding": []any{1.0, 1.0, 1.0, 1.0}}
			for name, v := range k.Create {
				props[name] = v
			}
			n := &doc.Node{ID: "w", Kind: k.Name, Props: props}
			withTemplate(Builtin, n)
			if trial > 0 {
				for _, spec := range k.Props {
					// The widget's own background would stand for the
					// container's; the overlay placement does not apply.
					if spec.Scope == "overlay" || spec.Name == "background" || spec.Name == "borderBackground" || g.r.IntN(3) > 0 {
						continue
					}
					n.Props[spec.Name] = g.value(k, spec, n)
				}
			}
			// Bindings with help, for a help widget to show.
			d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "bg", Keys: []*doc.Binding{
				{ID: "k1", Name: "Quit", Keys: []string{"ctrl+c"}, Help: "quit", Action: doc.ActionQuit},
				{ID: "k2", Name: "Next", Keys: []string{"tab"}, Help: "next", Action: doc.ActionFocusNext},
			}, Screens: []*doc.Screen{{
				ID: "s", Name: "Main", Root: &doc.Node{ID: "root", Kind: "container", Props: map[string]any{"background": "#203040", "padding": []any{1.0, 2.0, 1.0, 2.0},
					"width": map[string]any{"mode": "fill"}, "height": map[string]any{"mode": "fill"}},
					Children: []*doc.Node{n}},
			}}}
			if Builtin.Validate(d) != nil {
				continue
			}
			app, err := NewApp(Builtin, d, "s")
			if err != nil {
				t.Fatal(err)
			}
			app.Start()
			for si, evs := range sessions {
				for _, e := range evs {
					msgs, _ := app.Msgs(e)
					for _, m := range msgs {
						app.Run(m)
					}
				}
				if app.Quit || app.Crash != "" {
					break
				}
				r, err := app.Render(nil)
				if err != nil {
					t.Fatal(err)
				}
				in, around := holes(r, "w")
				inside += in
				// Content wider than its box wraps (the canvas warns): a
				// known kind's own cells then land around its content box.
				_, known := holesKnown[k.Name]
				for _, w := range r.Warnings {
					if known && strings.Contains(w.Message, "wraps") {
						around = 0
					}
				}
				if around > 0 {
					t.Errorf("%s (draw %d, session %d, props %v): %d cells around the widget show the terminal's background", k.Name, trial, si, n.Props, around)
				}
				if _, known := holesKnown[k.Name]; !known && in > 0 {
					t.Errorf("%s (draw %d, session %d, props %v): %d cells it draws show the terminal's background", k.Name, trial, si, n.Props, in)
				}
			}
		}
		if why, known := holesKnown[k.Name]; known && inside == 0 {
			t.Errorf("%s leaves no hole any more (%s was the cause): drop it from holesKnown", k.Name, why)
		}
	}
}

// holes counts the cells of the screen's root container that show the
// terminal's background: inside the content box of the widget id, and
// around it. A reversed cell (a text cursor) shows its foreground.
func holes(r *RenderResult, id string) (inside, around int) {
	var content, screen Rect
	for _, b := range r.Boxes {
		switch b.ID {
		case id:
			content = b.Inner
		case "root":
			screen = b.Rect
		}
	}
	for y, row := range r.Grid.Rows {
		for _, run := range row {
			if run.Bg != -1 || run.A&32 != 0 {
				continue
			}
			for x := run.X; x < run.X+run.W; x++ {
				switch {
				case x < screen.X || x >= screen.X+screen.W || y < screen.Y || y >= screen.Y+screen.H:
					// the terminal around the design
				case x >= content.X && x < content.X+content.W && y >= content.Y && y < content.Y+content.H:
					inside++
				default:
					around++
				}
			}
		}
	}
	return inside, around
}

// TestSamplesShowNoHoles: in the shipped samples, no widget on a
// background shows a cell of the terminal's background, except inside the
// kinds in holesKnown (props.json gives those a background of their own),
// on every screen at three sizes.
func TestSamplesShowNoHoles(t *testing.T) {
	for name, d := range loadSamples(t) {
		a := analyze(Builtin, d)
		for _, s := range d.Screens {
			for _, size := range [][2]int{{80, 24}, {120, 40}, {100, 30}} {
				r, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
				if err != nil {
					t.Fatal(err)
				}
				for _, b := range r.Boxes {
					n, _ := findNode(d, b.ID)
					if n == nil || n.Kind == "instance" {
						continue
					}
					k := Builtin.Kind(n.Kind)
					if k == nil || k.Widget == nil || a.widgetProps(n).bg == "" {
						continue
					}
					area := b.Rect
					if _, known := holesKnown[n.Kind]; known {
						area = b.Inner
					}
					count := 0
					for y, row := range r.Grid.Rows {
						for _, run := range row {
							if run.Bg != -1 || run.A&32 != 0 {
								continue
							}
							for x := run.X; x < run.X+run.W; x++ {
								inArea := x >= area.X && x < area.X+area.W && y >= area.Y && y < area.Y+area.H
								inBox := x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H
								if inBox && (area == b.Rect || !inArea) {
									count++
								}
							}
						}
					}
					if count > 0 {
						t.Errorf("%s, screen %s at %dx%d: %s %s shows %d cells of the terminal's background", name, s.Name, size[0], size[1], k.Label, b.ID, count)
					}
				}
			}
		}
	}
}

// findNode finds a node of a document by ID, in screens, overlays and
// components.
func findNode(d *doc.Document, id string) (*doc.Node, bool) {
	var found *doc.Node
	visit := func(n *doc.Node) bool {
		if n.ID == id {
			found = n
		}
		return found == nil
	}
	for _, s := range d.Screens {
		doc.Walk(s.Root, visit)
		for _, o := range s.Overlays {
			doc.Walk(o, visit)
		}
	}
	for _, c := range d.Components {
		doc.Walk(c.Root, visit)
	}
	return found, found != nil
}
