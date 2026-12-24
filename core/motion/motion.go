// Package motion is the spring of a block of a parfait design: a number of
// cells (an offset, a width, a height) that a spring of
// github.com/charmbracelet/harmonica moves to a target, one frame at a time,
// and the way a block it moves is drawn.
//
// The parfait core moves and draws blocks with this code, and an exported
// program that needs it gets it as its own (motion.go): both move and draw
// a block the same way, frame by frame.
package motion

import (
	_ "embed" // Source
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/x/ansi"
)

// Source is this file: the generator copies what an export uses into it.
//
//go:embed motion.go
var Source string

// FrameRate is how many frames a second a spring moves.
const FrameRate = 60

// Motion is a number of cells a spring moves toward a target, one frame at
// a time: the width of a sidebar that opens, the offset of a panel that
// slides in. Its zero value does not move.
type Motion struct {
	spring    harmonica.Spring
	frequency float64
	pos       float64 // where it is, in cells
	vel       float64 // how fast it moves, in cells a second
	target    float64 // where it comes to rest
	home      float64 // the value the block was designed with
}

// New returns a motion at rest at home, the designed value,
// with a spring of the given angular frequency (how fast) and damping
// ratio (below 1 it overshoots, then settles), as harmonica.NewSpring
// takes them.
func New(home, frequency, damping float64) Motion {
	return Motion{
		spring:    harmonica.NewSpring(harmonica.FPS(FrameRate), frequency, damping),
		frequency: frequency,
		pos:       home,
		target:    home,
		home:      home,
	}
}

// Cells is where it is, in whole cells: rounded to the nearest, halves
// away from zero.
func (m Motion) Cells() int {
	return int(math.Round(m.pos))
}

// Hidden reports whether a block whose size the spring moves draws nothing:
// away from its designed value, no wider (or taller) than frame, its border
// and padding (Lip Gloss cannot draw a box with no line inside, and would
// cut its border). At its designed value it draws as designed.
func (m Motion) Hidden(frame int) bool {
	c := m.Cells()
	return c != int(m.home) && c <= frame
}

// Limit is what a block whose size the spring moves is cut to: size, or
// -1 (no cut) where the spring stands at the block's designed value, where
// the block draws as designed.
func (m Motion) Limit(size int) int {
	if m.Cells() == int(m.home) {
		return -1
	}
	return size
}

// Moving reports whether it has not come to rest at its target.
func (m Motion) Moving() bool {
	return m.pos != m.target || m.vel != 0
}

// To sets the target it moves to, from where it is, at the speed it
// has. Call the screen's animate next, to run the frames.
func (m *Motion) To(target float64) {
	m.target = target
}

// Back sets its target back to the designed value.
func (m *Motion) Back() {
	m.target = m.home
}

// Toggle moves it to away, or back to the designed value when away is
// where it is going already: pressed again in flight, it turns round.
func (m *Motion) Toggle(away float64) {
	if m.target == away {
		m.target = m.home
		return
	}
	m.target = away
}

// Appear puts it at from, still, on its way to the designed value: the
// block appears from there.
func (m *Motion) Appear(from float64) {
	m.pos, m.vel, m.target = from, 0, m.home
}

// State is where it is and how fast it moves, for the tests.
func (m Motion) State() (pos, vel float64) {
	return m.pos, m.vel
}

// Target is where it comes to rest.
func (m Motion) Target() float64 {
	return m.target
}

// AtHome reports whether its target is the designed value.
func (m Motion) AtHome() bool {
	return m.target == m.home
}

// Step moves it one frame, and reports whether it came to rest with it.
// It comes to rest once it is within a quarter of a cell of its target and
// slow enough that the spring would not take it a cell away again: it then
// stands at its target exactly.
func (m *Motion) Step() bool {
	if !m.Moving() {
		return false
	}
	m.pos, m.vel = m.spring.Update(m.pos, m.vel, m.target)
	if math.Abs(m.pos-m.target) < 0.25 && math.Abs(m.vel) < m.frequency/4 {
		m.pos, m.vel = m.target, 0
		return true
	}
	return false
}

// Shift draws a block moved by dx cells to the right and dy
// down inside the place it takes: what leaves the place is cut, wide
// characters cut in half included, and what it uncovers takes the
// background of fill.
func Shift(block string, dx, dy int, fill lipgloss.Style) string {
	if dx == 0 && dy == 0 {
		return block
	}
	lines := strings.Split(block, "\n")
	width := lipgloss.Width(block)
	space := func(n int) string {
		if n <= 0 {
			return ""
		}
		return fill.Render(strings.Repeat(" ", n))
	}
	out := make([]string, len(lines))
	for y := range lines {
		from := y - dy
		if from < 0 || from >= len(lines) || dx >= width || -dx >= width {
			out[y] = space(width)
			continue
		}
		line := lines[from] + space(width-ansi.StringWidth(lines[from]))
		if dx > 0 {
			kept := ansi.Truncate(line, width-dx, "")
			out[y] = space(dx) + kept + space(width-dx-ansi.StringWidth(kept))
			continue
		}
		kept, gap := cutLeft(line, -dx)
		out[y] = space(gap) + kept + space(width-gap-ansi.StringWidth(kept))
	}
	return strings.Join(out, "\n")
}

// FitWidth cuts what a block whose width a spring moves holds to the cells
// inside its border and padding, width (-1: no cut): text is wrapped first,
// as Lip Gloss wraps the text of a block that wide (wrap), and every line
// is cut to width, so that what draws wider than its block (a list, a
// table, which Lip Gloss would wrap into more lines) does not push its
// border out. The block keeps its border and padding.
func FitWidth(content string, width int, wrap bool) string {
	if width < 0 {
		return content
	}
	fitted := content
	if wrap {
		fitted = lipgloss.Wrap(strings.ReplaceAll(content, "\t", "    "), max(1, width), "")
	}
	lines := strings.Split(fitted, "\n")
	cut := false
	for i, l := range lines {
		if ansi.StringWidth(l) > width {
			lines[i] = ansi.Truncate(l, width, "")
			cut = true
		}
	}
	if !cut {
		return content
	}
	return strings.Join(lines, "\n")
}

// FitHeight cuts what a block whose height a spring moves holds to the
// lines inside its border and padding: wrapped first at width cells, as Lip
// Gloss wraps the text of a block that wide (0: not wrapped), then its
// first height lines (-1: all of them). The block keeps its border and
// padding.
func FitHeight(content string, width, height int) string {
	if height < 0 {
		return content
	}
	wrapped := strings.ReplaceAll(content, "\t", "    ")
	if width > 0 {
		wrapped = lipgloss.Wrap(wrapped, width, "")
	}
	lines := strings.Split(wrapped, "\n")
	if len(lines) <= height {
		return content
	}
	return strings.Join(lines[:max(0, height)], "\n")
}

// Cut keeps the part of a block placed at x, y that a screen
// of width by height cells shows, and says where that part goes: nothing
// at 0, 0 when the block is off the screen.
func Cut(block string, x, y, width, height int) (string, int, int) {
	lines := strings.Split(block, "\n")
	top, bottom := max(0, -y), min(len(lines), height-y)
	left, right := max(0, -x), width-x
	if top >= bottom || left >= min(right, lipgloss.Width(block)) {
		return "", 0, 0
	}
	lines = lines[top:bottom]
	for i, line := range lines {
		if left > 0 {
			kept, gap := cutLeft(line, left)
			line = strings.Repeat(" ", gap) + kept
		}
		if right < ansi.StringWidth(line)+left {
			line = ansi.Truncate(line, max(0, right-left), "")
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n"), max(0, x), max(0, y)
}

// cutLeft cuts n cells off the left of a line, keeping its styles. A wide
// character cut in half goes: gap is the cell it leaves before the rest.
func cutLeft(line string, n int) (string, int) {
	kept := ansi.TruncateLeft(line, n, "")
	if ansi.StringWidth(kept) > ansi.StringWidth(line)-n {
		return ansi.TruncateLeft(line, n+1, ""), 1
	}
	return kept, 0
}
