package core

import (
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
)

// FuzzSize: the core's fast measure gives what lipgloss.Size gives, for any
// bytes. CI runs it for a bounded time; the seeds hold every class the fast
// path has to leave to Lip Gloss.
func FuzzSize(f *testing.F) {
	for _, s := range []string{
		"", "a", "\x1b[31mab\x1b[m\ncdé", "日本\n\x1b]8;;x\x07a", "a\tb", "\x1b[1;38;2;1;2;3mxyz\x1b[0m  ",
		"\x1b[ 1mX", "\x1b[ mX", "\x1b[1 mX", "\x1b[?25hX", "\x1b[<0;1;2MX", "\x1b[1:2mX", "\x1b[1\x07mX", "\x1b[", "\x1b",
		"\x7f\x00\r\n", "\u200b", "👍🏽", "\x1bPq\x1b\\x", "\x1b[38:2::1:2:3mx", "\x9b31mX",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		w, h := size(s)
		lw, lh := lipgloss.Size(s)
		if w != lw || h != lh {
			t.Fatalf("%q: %dx%d, lipgloss %dx%d", s, w, h, lw, lh)
		}
	})
}

// TestSizeCSI: every CSI with up to two bytes before its final byte
// measures as Lip Gloss measures it.
func TestSizeCSI(t *testing.T) {
	for a := 0x20; a < 0x80; a++ {
		for b := 0x20; b < 0x80; b++ {
			for _, fin := range []byte{'m', '@', '~', 'H', 'x'} {
				for _, s := range []string{fmt.Sprintf("\x1b[%c%c%cX", a, b, fin), fmt.Sprintf("\x1b[%c%cX", a, fin)} {
					if w, _ := size(s); w != lipgloss.Width(s) {
						t.Fatalf("%q: %d, lipgloss %d", s, w, lipgloss.Width(s))
					}
				}
			}
		}
	}
}
