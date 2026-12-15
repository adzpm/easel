package motion

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// cells splits a block into its lines without styles, and checks every
// line is width cells wide.
func cells(t *testing.T, block string, width int) []string {
	t.Helper()
	lines := strings.Split(block, "\n")
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != width {
			t.Fatalf("line %d is %d cells wide, not %d: %q", i, w, width, l)
		}
		lines[i] = ansi.Strip(l)
	}
	return lines
}

// TestShiftKeepsThePlace: a shifted block keeps its size whatever the
// offset; what leaves is cut, what is uncovered is blank; a wide rune cut
// in half leaves a blank cell; borders are cut like the rest.
func TestShiftKeepsThePlace(t *testing.T) {
	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Render("日本語 ab")
	w, h := lipgloss.Width(box), lipgloss.Height(box)
	for dx := -w - 2; dx <= w+2; dx++ {
		for dy := -h - 1; dy <= h+1; dy++ {
			out := Shift(box, dx, dy, lipgloss.NewStyle())
			got := cells(t, out, w)
			if len(got) != h {
				t.Fatalf("%d,%d: %d lines, not %d", dx, dy, len(got), h)
			}
		}
	}
	got := cells(t, Shift(box, 2, 0, lipgloss.NewStyle()), w)
	if got[1] != "  │日本語 a" {
		t.Fatalf("moved right by 2: %q", got[1])
	}
	got = cells(t, Shift(box, -2, 0, lipgloss.NewStyle()), w)
	if got[1] != " 本語 ab│  " {
		t.Fatalf("moved left by 2, the first wide rune cut in half: %q", got[1])
	}
	got = cells(t, Shift(box, 0, -1, lipgloss.NewStyle()), w)
	if !strings.HasPrefix(got[0], "│日本語") || strings.TrimSpace(got[2]) != "" {
		t.Fatalf("moved up by 1: %q", got)
	}
}

// TestShiftFillsWithTheBackground: what a shifted block uncovers takes the
// background it is given.
func TestShiftFillsWithTheBackground(t *testing.T) {
	out := Shift("ab", 1, 0, lipgloss.NewStyle().Background(lipgloss.Color("#ff0000")))
	if !strings.Contains(out, "48;2;255;0;0m ") || ansi.Strip(out) != " a" {
		t.Fatalf("%q", out)
	}
}

// TestCutKeepsWhatTheScreenShows: a block placed partly off a screen keeps
// the part on it, placed at the screen's edge; a block wholly off it
// draws nothing.
func TestCutKeepsWhatTheScreenShows(t *testing.T) {
	block := "日本語\nabcdef"
	for _, c := range []struct {
		x, y         int
		want         string
		wantX, wantY int
	}{
		{0, 0, "日本語\nabcdef", 0, 0},
		{-1, 0, " 本語\nbcdef", 0, 0},
		{-2, 1, "本語\ncdef", 0, 1},
		{8, 0, "日\nab", 8, 0},
		{9, 0, "\na", 9, 0},
		{0, -2, "", 0, 0},
		{10, 0, "", 0, 0},
		{-6, 0, "", 0, 0},
		{0, 4, "", 0, 0},
	} {
		got, x, y := Cut(block, c.x, c.y, 10, 4)
		if ansi.Strip(got) != c.want || x != c.wantX || y != c.wantY {
			t.Errorf("at %d,%d: %q at %d,%d; want %q at %d,%d", c.x, c.y, ansi.Strip(got), x, y, c.want, c.wantX, c.wantY)
		}
	}
}

// TestMotionComesToRestAtItsTarget: a motion moves, overshooting with a
// bouncy spring (below zero on its way to 0), and stands at its target
// exactly once it rests.
func TestMotionComesToRestAtItsTarget(t *testing.T) {
	m := New(0, 9, 0.35)
	m.Appear(24)
	below := false
	for range 600 {
		if m.Step() {
			break
		}
		below = below || m.Cells() < 0
	}
	if m.Moving() || m.Cells() != 0 || m.pos != 0 || m.vel != 0 || !below {
		t.Fatalf("pos %v vel %v, went below zero %t", m.pos, m.vel, below)
	}
	if m.Step() {
		t.Fatal("a spring at rest came to rest again")
	}
	var zero Motion
	if zero.Moving() || zero.Step() {
		t.Fatal("the zero motion moves")
	}
}
