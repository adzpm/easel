// Package fill joins blocks as lipgloss.JoinHorizontal and JoinVertical
// do, with gaps between them, and fills the space a join adds (the gaps,
// the lines beside a shorter block, the cells after a narrower line) with
// a background, so that a container's background has no holes.
//
// The parfait core lays containers out with these functions, and an exported
// program that needs them gets their code as its own (layout.go): both
// join blocks the same way.
package fill

import (
	_ "embed" // Source
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// Source is this file: the generator copies its functions into exports.
//
//go:embed fill.go
var Source string

// JoinRow joins blocks side by side, with gap cells between them, aligned
// at pos as lipgloss.JoinHorizontal aligns them. The gaps and the space
// around shorter blocks take the background of s.
func JoinRow(s lipgloss.Style, pos lipgloss.Position, gap int, blocks ...string) string {
	bg := lipgloss.NewStyle().Background(s.GetBackground())
	space := func(n int) string {
		if n <= 0 {
			return ""
		}
		return bg.Render(strings.Repeat(" ", n))
	}
	lines := make([][]string, len(blocks))
	widths := make([]int, len(blocks))
	height := 0
	for i, b := range blocks {
		lines[i] = strings.Split(b, "\n")
		widths[i] = lipgloss.Width(b)
		height = max(height, len(lines[i]))
	}
	var out strings.Builder
	for row := range height {
		for i := range blocks {
			if i > 0 {
				out.WriteString(space(gap))
			}
			// The lines above a shorter block, as JoinHorizontal places it.
			above := int(math.Round(float64(height-len(lines[i])) * float64(pos)))
			if j := row - above; j >= 0 && j < len(lines[i]) {
				out.WriteString(lines[i][j])
				out.WriteString(space(widths[i] - lipgloss.Width(lines[i][j])))
			} else {
				out.WriteString(space(widths[i]))
			}
		}
		if row < height-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

// JoinColumn joins blocks one under the other, with gap lines between
// them, aligned at pos as lipgloss.JoinVertical aligns them. The gaps and
// the space beside narrower lines take the background of s.
func JoinColumn(s lipgloss.Style, pos lipgloss.Position, gap int, blocks ...string) string {
	bg := lipgloss.NewStyle().Background(s.GetBackground())
	space := func(n int) string {
		if n <= 0 {
			return ""
		}
		return bg.Render(strings.Repeat(" ", n))
	}
	width := 0
	for _, b := range blocks {
		width = max(width, lipgloss.Width(b))
	}
	var out []string
	for i, b := range blocks {
		if i > 0 {
			for range gap {
				out = append(out, space(width))
			}
		}
		for _, line := range strings.Split(b, "\n") {
			short := width - lipgloss.Width(line)
			left := int(math.Round(float64(short) * float64(pos)))
			out = append(out, space(left)+line+space(short-left))
		}
	}
	return strings.Join(out, "\n")
}
