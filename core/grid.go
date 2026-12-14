package core

import (
	"image/color"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Grid is the terminal screen as the canvas draws it: rows of runs of cells
// that share a style. The ANSI string is decoded by Ultraviolet, the cell
// library Bubble Tea renders with, so the canvas sees what a terminal sees.
type Grid struct {
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Rows   [][]Run `json:"rows"`
}

// Run is a stretch of cells on one row with the same style. Cells of a run
// are one cell wide each, except a run of a single wide grapheme (W = 2).
type Run struct {
	X int    `json:"x"`
	W int    `json:"w"` // cells
	T string `json:"t"` // text
	// Fg, Bg and Ul are colors: -1 is the terminal default, 0..255 an ANSI
	// palette index, and 0x1000000|rgb a true color.
	Fg int `json:"fg"`
	Bg int `json:"bg"`
	Ul int `json:"ul"`
	// A holds attributes: 1 bold, 2 faint, 4 italic, 8 blink, 32 reverse,
	// 128 strikethrough, and the underline style shifted left by 8.
	A int `json:"a,omitempty"`
	// L is the hyperlink, if any.
	L string `json:"l,omitempty"`
}

// TrueColor marks a 24-bit color in Run colors.
const TrueColor = 0x1000000

func colorInt(c color.Color) int {
	switch v := c.(type) {
	case nil:
		return -1
	case ansi.BasicColor:
		return int(v)
	case ansi.IndexedColor:
		return int(v)
	default:
		r, g, b, a := c.RGBA()
		if a == 0 {
			return -1
		}
		return TrueColor | int(r>>8)<<16 | int(g>>8)<<8 | int(b>>8)
	}
}

// NewGrid decodes a styled string into a width x height grid. What does not
// fit is cut, as a terminal does.
func NewGrid(s string, width, height int) *Grid {
	buf := uv.NewScreenBuffer(width, height)
	buf.Method = ansi.GraphemeWidth
	uv.NewStyledString(s).Draw(buf, buf.Bounds())
	g := &Grid{Width: width, Height: height, Rows: make([][]Run, height)}
	for y := range height {
		var runs []Run
		for x := 0; x < width; {
			cell := buf.CellAt(x, y)
			if cell == nil || cell.Width == 0 {
				x++
				continue
			}
			r := Run{
				X:  x,
				W:  cell.Width,
				T:  cell.Content,
				Fg: colorInt(cell.Style.Fg),
				Bg: colorInt(cell.Style.Bg),
				Ul: colorInt(cell.Style.UnderlineColor),
				A:  int(cell.Style.Attrs) | int(cell.Style.Underline)<<8,
				L:  cell.Link.URL,
			}
			if r.T == "" {
				r.T = " "
			}
			if n := len(runs); n > 0 && single(r) && single(runs[n-1]) && sameStyle(runs[n-1], r) && runs[n-1].X+runs[n-1].W == x {
				runs[n-1].T += r.T
				runs[n-1].W++
			} else {
				runs = append(runs, r)
			}
			x += cell.Width
		}
		g.Rows[y] = runs
	}
	return g
}

// single reports whether every rune of the run is one cell.
func single(r Run) bool {
	return r.W == len([]rune(r.T))
}

func sameStyle(a, b Run) bool {
	return a.Fg == b.Fg && a.Bg == b.Bg && a.Ul == b.Ul && a.A == b.A && a.L == b.L
}
