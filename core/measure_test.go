package core

import (
	"math/rand/v2"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

// TestSizeMeasuresLikeLipGloss: the core's fast measure gives what
// lipgloss.Size gives, for styled text, wide runes, control bytes and
// escape sequences of every kind.
func TestSizeMeasuresLikeLipGloss(t *testing.T) {
	parts := []string{"a", "Z", " ", "~", "é", "日", "👍🏽", "\t", "\x1b[31m", "\x1b[1;38;2;1;2;3m", "\x1b[m", "\x1b]8;;x\x07", "\x1b[", "\x1b", "\x7f", "\x00", "\n", "\r", "\u200b"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		var b strings.Builder
		for range r.IntN(12) {
			b.WriteString(parts[r.IntN(len(parts))])
		}
		s := b.String()
		w, h := size(s)
		lw, lh := lipgloss.Size(s)
		if w != lw || h != lh {
			t.Fatalf("%q: %dx%d, lipgloss %dx%d", s, w, h, lw, lh)
		}
	}
}
