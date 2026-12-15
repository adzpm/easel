package core

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"testing"

	"github.com/adzpm/easel/core/doc"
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
	// The sweep must really test replies: lists filtered, their replies
	// held past later inputs. Fewer than 10 replies and 5 held per seed on
	// average means the sessions stopped reaching them, and the sweep would
	// pass for nothing.
	var stats replyStats
	t.Cleanup(func() {
		r, h := stats.replies.Load(), stats.held.Load()
		t.Logf("replies: %d, held past an input: %d", r, h)
		if r < 10*int64(seeds) || h < 5*int64(seeds) {
			t.Errorf("only %d replies (%d held) over %d seeds: the sessions no longer filter lists", r, h, seeds)
		}
	})
	for i := range seeds {
		seed := uint64(base + i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			g := &randomDoc{r: rand.New(rand.NewPCG(seed, seed*7+1)), reg: Builtin}
			d := g.doc(8)
			withFilteredLists(g, d)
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
				runs = append(runs, run{name: s.Name + " sweep", start: s.ID, events: evs, hold: holdSome(seed*131 + uint64(len(runs))), stats: &stats})
			}
			checkRunsLint(t, Builtin, d, runs, seed%uint64(every) == 0)
		})
	}
}

// withFilteredLists gives every screen of a random document a list first in
// its column, and a component holding a list and a timer placed twice (the
// second copy in an overlay), with event bindings on each copy, so that
// the sweep filters lists on screens and through instances and their
// replies cross the focus moving, the overlay hiding and the screen
// changing (from the review of stage 2b: a mutant that lost replies to a
// list inside a component survived the sweep without it).
func withFilteredLists(g *randomDoc, d *doc.Document) {
	r := g.r
	items := func(words ...string) []any {
		var out []any
		for _, w := range words {
			out = append(out, map[string]any{"title": w})
		}
		return out
	}
	comp := &doc.Component{ID: g.id(), Name: "Picker card", Root: &doc.Node{ID: g.id(), Kind: "container", Children: []*doc.Node{
		{ID: "czl", Kind: "itemlist", Props: map[string]any{"title": "Inner", "items": items("alpha", "beta", "gamma", "delta")}},
		{ID: "czt", Kind: "timer", Props: map[string]any{"timeout": float64(1 + r.IntN(2))}},
	}}}
	d.Components = append(d.Components, comp)
	acts := []string{doc.ActionNone, doc.ActionScreen, doc.ActionBack, doc.ActionFocusNext, doc.ActionFocusPrev, doc.ActionOverlay}
	for _, s := range d.Screens {
		if s.Root.Kind != "container" {
			continue
		}
		lid, i1, i2, ov := g.id(), g.id(), g.id(), g.id()
		s.Root.Children = append([]*doc.Node{{ID: lid, Kind: "itemlist", Props: map[string]any{"items": items("apple", "apricot", "banana", "日本", "cherry")}}}, s.Root.Children...)
		s.Root.Children = append(s.Root.Children, &doc.Node{ID: i1, Kind: "instance", Props: map[string]any{"component": comp.ID}})
		s.Overlays = append(s.Overlays, &doc.Node{ID: ov, Kind: "container", Props: map[string]any{"hidden": r.IntN(2) == 0, "background": "#223344"},
			Children: []*doc.Node{{ID: i2, Kind: "instance", Props: map[string]any{"component": comp.ID}}}})
		for _, ev := range []doc.Event{{Path: lid, Name: "chosen"}, {Path: i1 + "/czl", Name: "chosen"}, {Path: i2 + "/czl", Name: "chosen"}, {Path: i2 + "/czt", Name: "timeout"}} {
			b := &doc.Binding{ID: g.id(), Name: "On " + ev.Name, Event: &doc.Event{Path: ev.Path, Name: ev.Name}, Action: acts[r.IntN(len(acts))]}
			switch b.Action {
			case doc.ActionScreen:
				b.Target = d.Screens[r.IntN(len(d.Screens))].ID
			case doc.ActionOverlay:
				b.Target = ov
			}
			s.Keys = append(s.Keys, b)
		}
		// The focus order, when the document set one, takes the new lists.
		if len(s.Focus) > 0 {
			s.Focus = append([]string{lid}, append(s.Focus, i1+"/czl", i2+"/czl")...)
		}
	}
}
