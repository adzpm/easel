package core

import (
	"testing"

	"github.com/adzpm/easel/core/doc"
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
}

// TestWidgetsCarryTheirBackground puts every widget kind, as the editor
// creates it, with a padding, in a container with a background, at several
// sizes, and checks that no cell of the screen shows the terminal's
// background: the widget's own styles carry the container's (see behind).
// The content of the kinds in holesKnown is exempt, and must have holes.
func TestWidgetsCarryTheirBackground(t *testing.T) {
	for _, k := range Builtin.Kinds() {
		if k.Widget == nil {
			continue
		}
		props := map[string]any{"padding": []any{1.0, 1.0, 1.0, 1.0}}
		for name, v := range k.Create {
			props[name] = v
		}
		d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "bg", Screens: []*doc.Screen{{
			ID: "s", Name: "Main", Root: &doc.Node{ID: "root", Kind: "container", Props: map[string]any{"background": "#203040", "padding": []any{1.0, 2.0, 1.0, 2.0}},
				Children: []*doc.Node{{ID: "w", Kind: k.Name, Props: props}}},
		}}}
		inside := 0
		for _, size := range [][2]int{{60, 20}, {30, 12}, {100, 30}} {
			r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: size[0], Height: size[1]})
			if err != nil {
				t.Fatalf("%s: %v", k.Name, err)
			}
			var content, screen Rect
			for _, b := range r.Boxes {
				switch b.ID {
				case "w":
					content = b.Inner
				case "root":
					screen = b.Rect
				}
			}
			around := 0
			for y, row := range r.Grid.Rows {
				for _, run := range row {
					// A reversed cell (a text cursor) shows its foreground.
					if run.Bg != -1 || run.A&32 != 0 {
						continue
					}
					for x := run.X; x < run.X+run.W; x++ {
						if x < screen.X || x >= screen.X+screen.W || y < screen.Y || y >= screen.Y+screen.H {
							continue // the terminal around the design
						}
						if x >= content.X && x < content.X+content.W && y >= content.Y && y < content.Y+content.H {
							inside++
						} else {
							around++
						}
					}
				}
			}
			if around > 0 {
				t.Errorf("%s at %dx%d: %d cells around the widget show the terminal's background", k.Name, size[0], size[1], around)
			}
		}
		switch why, known := holesKnown[k.Name]; {
		case known && inside == 0:
			t.Errorf("%s leaves no hole any more (%s was the cause): drop it from holesKnown", k.Name, why)
		case !known && inside > 0:
			t.Errorf("%s: %d cells it draws show the terminal's background", k.Name, inside)
		}
	}
}
