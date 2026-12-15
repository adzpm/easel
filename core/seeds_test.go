package core

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"
)

// Hostile input for the seed sweep: control bytes, emoji with modifiers
// and joiners, wide runes, many lines; and keys the widgets bind.
var (
	sweepPastes = []string{"\x1b[31mred\x1b[0m", "a\r\nb", "tab\there", "nul\x00byte", "👍🏽 ok", "👨‍👩‍👧 fam", "é", "日本語テキスト",
		"\x7f\x08bs", "line1\nline2\nline3\nline4\nline5", "\u200b zero", ""}
	sweepKeys = []string{"👍", "日", "é", "ctrl+u", "ctrl+d", "ctrl+h", "ctrl+n", "ctrl+p", "alt+f", "alt+d", "ctrl+v", "j", "k", "g", "G",
		"f", "b", "u", "d", "shift+down", "ctrl+left", "ctrl+right", "ctrl+c", "esc", "enter", "tab", "shift+tab"}
)

// TestInvariantSeeds sweeps seeds of the random generator: each makes a
// document of 8 screens and a 40-event session per screen, sprinkled with
// hostile pastes, extra keys and tiny terminals, and holds the export to
// the invariant. EASEL_SEEDS sets how many seeds (CI runs a few hundred in
// its own job, from a base that changes with every run) and
// EASEL_SEED_BASE where they start; without them, a handful run. Each
// subtest is named after its seed.
func TestInvariantSeeds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	seeds, _ := strconv.Atoi(os.Getenv("EASEL_SEEDS"))
	if seeds == 0 {
		seeds = 4
	}
	base, _ := strconv.Atoi(os.Getenv("EASEL_SEED_BASE"))
	// One seed in every lints the export (EASEL_LINT_EVERY, 8 by default).
	every, _ := strconv.Atoi(os.Getenv("EASEL_LINT_EVERY"))
	if every <= 0 {
		every = 8
	}
	t.Logf("seeds %d to %d: replay one with EASEL_SEEDS=1 EASEL_SEED_BASE=<seed> go test -run TestInvariantSeeds ./core", base, base+seeds-1)
	for i := range seeds {
		seed := uint64(base + i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			g := &randomDoc{r: rand.New(rand.NewPCG(seed, seed*7+1)), reg: Builtin}
			d := g.doc(8)
			var runs []run
			for _, s := range d.Screens {
				evs := g.events(d, s, 40)
				r := g.r
				for j := range evs {
					if j == 0 {
						continue
					}
					switch r.IntN(10) {
					case 0:
						evs[j] = Event{Type: "paste", Text: sweepPastes[r.IntN(len(sweepPastes))]}
					case 1:
						evs[j] = Event{Type: "key", Key: sweepKeys[r.IntN(len(sweepKeys))]}
					case 2:
						evs[j] = Event{Type: "resize", Width: 1 + r.IntN(12), Height: 1 + r.IntN(6)}
					}
				}
				// Replies arrive up to three inputs late, as they can in Bubble
				// Tea, where commands run in goroutines.
				runs = append(runs, run{name: s.Name + " sweep", start: s.ID, events: evs, hold: holdSome(seed*131 + uint64(len(runs)))})
			}
			checkRunsLint(t, Builtin, d, runs, seed%uint64(every) == 0)
		})
	}
}
