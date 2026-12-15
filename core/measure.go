package core

import "github.com/charmbracelet/x/ansi"

// size measures a block as lipgloss.Size does: the widest line in cells
// and the number of lines. Lines of printable ASCII and SGR sequences (most
// of a design) are measured byte by byte; any other line goes to
// ansi.StringWidth, as lipgloss measures it, so the result is the same
// (FuzzSize holds them together over every byte).
func size(s string) (width, height int) {
	height = 1
	start := 0
	for i := 0; i <= len(s); i++ {
		if i < len(s) && s[i] != '\n' {
			continue
		}
		width = max(width, lineWidth(s[start:i]))
		if i < len(s) {
			height++
		}
		start = i + 1
	}
	return width, height
}

// lineWidth measures one line.
func lineWidth(l string) int {
	w := 0
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case c >= 0x20 && c < 0x7f:
			w++
		case c == 0x1b && i+1 < len(l) && l[i+1] == '[':
			// Only SGR (ESC [ digits, ';' and ':', then 'm'), which is what
			// Lip Gloss writes: anything else goes to the slow path, whose
			// grammar this does not repeat.
			j := i + 2
			for j < len(l) && (l[j] >= '0' && l[j] <= '9' || l[j] == ';' || l[j] == ':') {
				j++
			}
			if j >= len(l) || l[j] != 'm' {
				return ansi.StringWidth(l)
			}
			i = j
		default:
			return ansi.StringWidth(l)
		}
	}
	return w
}
