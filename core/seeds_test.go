package core

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/adzpm/parfait/core/doc"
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
// the invariant. PARFAIT_SEEDS sets how many seeds (CI runs a few hundred in
// its own job, from a base that changes with every run) and
// PARFAIT_SEED_BASE where they start; without them, a handful run. Each
// subtest is named after its seed.
func TestInvariantSeeds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	seeds, _ := strconv.Atoi(os.Getenv("PARFAIT_SEEDS"))
	if seeds == 0 {
		seeds = 4
	}
	base, _ := strconv.Atoi(os.Getenv("PARFAIT_SEED_BASE"))
	// One seed in every lints the export (PARFAIT_LINT_EVERY, 8 by default).
	every, _ := strconv.Atoi(os.Getenv("PARFAIT_LINT_EVERY"))
	if every <= 0 {
		every = 8
	}
	t.Logf("seeds %d to %d: replay one with PARFAIT_SEEDS=1 PARFAIT_SEED_BASE=<seed> go test -run TestInvariantSeeds ./core", base, base+seeds-1)
	// The sweep must really test replies: lists filtered, their replies
	// held past later inputs. Fewer than 10 replies and 5 held per seed on
	// average means the sessions stopped reaching them, and the sweep would
	// pass for nothing.
	var stats replyStats
	// It must really reach forms too: forms completed and aborted, checks
	// failing, fields taking the focus.
	var forms formStats
	// And springs: started, given another target in flight, come to rest,
	// their "came to rest" events fired, and frames delivered.
	var moves motionStats
	t.Cleanup(func() {
		f, st, re, rs, ev := moves.frames.Load(), moves.started.Load(), moves.retargeted.Load(), moves.rested.Load(), moves.events.Load()
		t.Logf("springs: %d held commands delivered, %d started, %d retargeted in flight, %d came to rest, %d came-to-rest events fired", f, st, re, rs, ev)
		ss, sl, to := moves.slowStarted.Load(), moves.slowRested.Load(), moves.timeouts.Load()
		wt, wr := moves.waitTimeouts.Load(), moves.waitRests.Load()
		t.Logf("inside waits of a second or more: %d timers timed out, %d springs came to rest", wt, wr)
		sv, rv, ro := moves.several.Load(), moves.reversed.Load(), moves.reordered.Load()
		t.Logf("%d events ran several bindings; %d did in runs played again last binding first, which delivered %d messages before one that came earlier", sv, rv, ro)
		t.Logf("%d of the slowest springs started, %d came to rest; %d timers timed out", ss, sl, to)
		r, h := stats.replies.Load(), stats.held.Load()
		t.Logf("replies: %d, held past an input: %d", r, h)
		c, a, e, v := forms.completed.Load(), forms.aborted.Load(), forms.errors.Load(), forms.visits.Load()
		t.Logf("forms: %d completed, %d aborted, %d checks failed, %d fields focused", c, a, e, v)
		// What each seed reaches on average, at least: about half of the
		// lowest rate among the parts of a CI run (run 49708984592, twelve
		// parts of 20; in comments, the lowest and the mean a seed), so
		// that a sweep reaching much less fails.
		reached := []struct {
			what    string
			count   int64
			perSeed float64 // in a part, and over all parts unless total
			total   float64 // a seed over all parts, for the rarest
		}{
			{"held commands delivered", f, 1200, 0},         // 2436, 3125
			{"springs started", st, 95, 0},                  // 191, 209
			{"springs retargeted in flight", re, 16, 0},     // 36, 42
			{"springs came to rest", rs, 22, 0},             // 50, 59
			{"came-to-rest events fired", ev, 20, 0},        // 42, 52
			{"events that ran several bindings", sv, 11, 0}, // 22, 30
			// The run played again with an event's bindings' messages last
			// binding first (one a seed): the events that ran several, and
			// the messages that went before one of an earlier binding
			// (runs 49734136252 and 49736417743, 32 parts: lowest 1.93
			// and 0.73 a seed, mean 4.0 and 2.2).
			{"several bindings played last binding first", rv, 1, 0},
			{"messages of a later binding delivered first", ro, 0.35, 0},
			{"replies", r, 16, 0},                    // 37, 48
			{"replies held past an input", h, 12, 0}, // 27, 36
			{"forms completed", c, 0.6, 0},           // 1.25, 4.9
			{"forms aborted", a, 1.1, 0},             // 2.5, 3.1
			{"form checks failed", e, 1, 0},          // 2.0, 2.7
			{"form fields focused", v, 7, 0},         // 15, 20
			{"timers timed out", to, 33, 0},          // 70, 79
			// The rarest: every part reaches it at least once, all parts
			// together about half of what they reach (about one a seed).
			{"slowest springs came to rest", sl, 0.05, 0.5},
			// What happens inside the rare long waits only: a part without
			// them reaches none.
			{"timers timed out inside a long wait", wt, 16, 0},     // 33, 40
			{"springs came to rest inside a long wait", wr, 10, 0}, // 20, 25
		}

		part := struct {
			First   int                `json:"first"`
			Seeds   int                `json:"seeds"`
			Counts  map[string]int64   `json:"counts"`
			PerSeed map[string]float64 `json:"perSeed"`
		}{base, seeds, map[string]int64{}, map[string]float64{}}
		var short []string
		for _, x := range reached {
			part.Counts[x.what], part.PerSeed[x.what] = x.count, x.perSeed
			if x.total > 0 {
				part.PerSeed[x.what] = x.total
			}
			// The rarest (less than one a seed) mean something over a
			// part of the sweep (15 seeds), not over a handful.
			if x.perSeed < 1 && seeds < 15 {
				continue
			}
			if least := int64(math.Ceil(x.perSeed * float64(seeds))); x.count < least {
				short = append(short, fmt.Sprintf("%s %d (at least %d)", x.what, x.count, least))
			}
		}
		if len(short) > 0 {
			t.Errorf("over %d seeds the sessions no longer reach what they test: %s", seeds, strings.Join(short, ", "))
		}
		// PARFAIT_SWEEP_STATS=<file> writes the seeds and the counts, for CI to
		// add up the parts of the sweep (cmd/shardcheck sweep).
		if path := os.Getenv("PARFAIT_SWEEP_STATS"); path != "" {
			data, err := json.Marshal(part)
			if err == nil {
				err = os.WriteFile(path, data, 0o644)
			}
			if err != nil {
				t.Errorf("PARFAIT_SWEEP_STATS: %v", err)
			}
		}
	})
	for i := range seeds {
		seed := uint64(base + i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			g := &randomDoc{r: rand.New(rand.NewPCG(seed, seed*7+1)), mr: rand.New(rand.NewPCG(seed, seed*13+5)), reg: Builtin}
			d := g.doc(8)
			withFilteredLists(g, d)
			withForms(g, d)
			withMotion(g, d)
			withSeveralBindings(rand.New(rand.NewPCG(seed, seed*31+7)), d)
			var runs []run
			paired := false
			for _, s := range d.Screens {
				evs := g.events(d, s, 40)
				long := map[int]bool{}
				r := g.r
				for j := range evs {
					if j == 0 {
						continue
					}
					// About one step in sixty lets a long time pass, 1 to 3 s:
					// the slowest springs and the timers' timeouts come to rest
					// and fire inside a session (counted, with minimums). On a
					// screen with a timer or stopwatch ticking every 10 ms,
					// which a second would tick a hundred times (each tick a
					// frame on both sides, the sweep's slowest seeds), it lets
					// 400 ms pass, as the other time steps do at most.
					if r.IntN(60) == 0 {
						evs[j] = Event{Type: "time", Ms: 1000 + r.IntN(2001)}
						if ticksFast(d, s) {
							evs[j].Ms = 400
						}
						long[j] = true
						continue
					}
					switch r.IntN(10) {
					case 0:
						evs[j] = Event{Type: "paste", Text: sweepPastes[r.IntN(len(sweepPastes))]}
					case 1:
						evs[j] = Event{Type: "key", Key: sweepKeys[r.IntN(len(sweepKeys))]}
					case 2:
						evs[j] = Event{Type: "resize", Width: 1 + r.IntN(12), Height: 1 + r.IntN(6)}
					case 3, 4:
						// The springs: a key that moves one, time for frames.
						evs[j] = Event{Type: "key", Key: []string{"f5", "f6", "f7", "f8", "f9"}[r.IntN(5)]}
					case 5:
						evs[j] = Event{Type: "time", Ms: []int{8, 17, 50, 120, 400, 1500}[r.IntN(6)]}
					}
				}
				// Replies arrive up to three inputs late, as they can in Bubble
				// Tea, where commands run in goroutines.
				sr := run{name: s.Name + " sweep", start: s.ID, events: evs, hold: holdSome(seed*131 + uint64(len(runs))), stats: &stats, forms: &forms, motion: &moves, nodraw: drawSome(seed*17 + uint64(len(runs))), longWaits: long}
				runs = append(runs, sr)
				// On the first screen where an event has two bindings whose
				// messages answer at once, the run plays again in order and
				// with those messages last binding first, on both sides, and
				// the two must end each event on the same frame (counted;
				// one screen a seed keeps the sweep's time).
				if !paired && bindingsAnswerTogether(s) {
					paired = true
					both := inBothOrders(sr)
					both[1].several, both[1].reordered = &moves.reversed, &moves.reordered
					runs = append(runs, both...)
				}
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

// withForms gives every screen of a random document a form first in its
// focus order, so that the sessions find it with the keyboard, and a
// component holding a small form placed twice (the second copy in an
// overlay), with event bindings on each copy's completion and abort and a
// key that starts the first copy again: the sweep fills forms in, sees
// their checks fail, completes and aborts them, on screens and through
// instances, while their moves between fields (replies) are held.
func withForms(g *randomDoc, d *doc.Document) {
	r := g.r
	field := func(kind string) *doc.Node {
		n := g.part(kind)
		// Checks that a burst of typing can pass, so that forms complete.
		delete(n.Props, "minLength")
		delete(n.Props, "maxLength")
		delete(n.Props, "minSelected")
		if kind == "formconfirm" && r.IntN(2) == 0 {
			delete(n.Props, "mustAccept")
		}
		return n
	}
	form := func() *doc.Node {
		f := &doc.Node{ID: g.id(), Kind: "form", Props: map[string]any{"abortKey": []string{"esc", "esc", "ctrl+c", "none"}[r.IntN(4)]}}
		for i := range 1 + r.IntN(2) {
			grp := &doc.Node{ID: g.id(), Kind: "formgroup", Props: map[string]any{"title": g.text(2, 1)}}
			if i == 0 {
				// A required input first: enter on it empty fails its check.
				in := field("forminput")
				in.Props["required"] = true
				grp.Children = append(grp.Children, in)
			}
			for range 1 + r.IntN(3) {
				grp.Children = append(grp.Children, field(fieldKinds[r.IntN(len(fieldKinds))]))
			}
			f.Children = append(f.Children, grp)
		}
		if r.IntN(3) == 0 {
			f.Props["layout"] = []string{"stack", "columns", "grid"}[r.IntN(3)]
		}
		return f
	}
	inner := form()
	comp := &doc.Component{ID: g.id(), Name: "Form card", Root: &doc.Node{ID: g.id(), Kind: "container", Children: []*doc.Node{inner}}}
	d.Components = append(d.Components, comp)
	acts := []string{doc.ActionNone, doc.ActionScreen, doc.ActionBack, doc.ActionFocusNext, doc.ActionOverlay, doc.ActionWidget}
	for _, s := range d.Screens {
		if s.Root.Kind != "container" {
			continue
		}
		f := form()
		i1, i2, ov := g.id(), g.id(), g.id()
		s.Root.Children = append([]*doc.Node{f}, s.Root.Children...)
		s.Root.Children = append(s.Root.Children, &doc.Node{ID: i1, Kind: "instance", Props: map[string]any{"component": comp.ID}})
		s.Overlays = append(s.Overlays, &doc.Node{ID: ov, Kind: "container", Props: map[string]any{"hidden": r.IntN(2) == 0},
			Children: []*doc.Node{{ID: i2, Kind: "instance", Props: map[string]any{"component": comp.ID}}}})
		for _, ev := range []doc.Event{{Path: f.ID, Name: "completed"}, {Path: f.ID, Name: "aborted"}, {Path: i1 + "/" + inner.ID, Name: "completed"}, {Path: i2 + "/" + inner.ID, Name: "aborted"}} {
			b := &doc.Binding{ID: g.id(), Name: "On " + ev.Name, Event: &doc.Event{Path: ev.Path, Name: ev.Name}, Action: acts[r.IntN(len(acts))]}
			switch b.Action {
			case doc.ActionScreen:
				b.Target = d.Screens[r.IntN(len(d.Screens))].ID
			case doc.ActionOverlay:
				b.Target = ov
			case doc.ActionWidget:
				b.Target, b.Verb = []string{f.ID, i1 + "/" + inner.ID}[r.IntN(2)], "reset"
			}
			s.Keys = append(s.Keys, b)
		}
		if !bindsKey(s.Keys, "ctrl+r") && !bindsKey(d.Keys, "ctrl+r") {
			s.Keys = append(s.Keys, &doc.Binding{ID: g.id(), Name: "Again", Keys: []string{"ctrl+r"}, Action: doc.ActionWidget, Target: f.ID, Verb: "reset"})
		}
		// The form has the keyboard at start.
		s.Focus = append([]string{f.ID}, s.Focus...)
	}
}

// withMotion gives every screen of a random document springs the sessions
// reach: a sidebar whose width a key folds away and back (pressed again in
// flight, it turns round), a title that slides in each time the screen
// shows, a panel overlay that appears from off screen and closes itself
// once a key sent it away and it came to rest, and a component with a
// bouncy spring placed twice, one copy in the panel. Their "came to rest"
// events run actions at random, the screen changing among them.
func withMotion(g *randomDoc, d *doc.Document) {
	r := g.m()
	chip := &doc.Component{ID: g.id(), Name: "Spring card", Root: &doc.Node{ID: g.id(), Kind: "text", Props: map[string]any{"text": "日本 card", "border": "rounded"},
		Motion: &doc.Motion{Prop: doc.MoveX, Frequency: 9, Damping: 0.35, From: intRef(-6)}}}
	d.Components = append(d.Components, chip)
	acts := []string{doc.ActionNone, doc.ActionScreen, doc.ActionBack, doc.ActionFocusNext, doc.ActionOverlay}
	for _, s := range d.Screens {
		if s.Root.Kind != "container" {
			continue
		}
		preset := SpringPresets[r.IntN(len(SpringPresets))]
		side := &doc.Node{ID: g.id(), Kind: "container", Props: map[string]any{"width": map[string]any{"mode": Fixed, "value": float64(4 + r.IntN(20))}, "background": "#24283b"},
			Motion:   &doc.Motion{Prop: doc.MoveWidth, Frequency: preset.Frequency, Damping: preset.Damping},
			Children: []*doc.Node{{ID: g.id(), Kind: "text", Props: map[string]any{"text": g.text(3, 2)}}}}
		title := &doc.Node{ID: g.id(), Kind: "text", Props: map[string]any{"text": "★ " + g.text(2, 1)},
			Motion: &doc.Motion{Prop: doc.MoveX, From: intRef(-4 - r.IntN(20)), Frequency: 12, Damping: 1}}
		card := &doc.Node{ID: g.id(), Kind: "instance", Props: map[string]any{"component": chip.ID}}
		// A spring at the slowest frequency, which f5 sends a few cells away
		// and its rest away brings back: it takes seconds, which the
		// sessions' long waits give it.
		slow := &doc.Node{ID: g.id(), Kind: "text", Props: map[string]any{"text": "≈ " + g.text(1, 1)},
			Motion: &doc.Motion{Prop: doc.MoveX, Frequency: MinFrequency, Damping: []float64{0.7, 1, 1}[r.IntN(3)]}}
		s.Root.Children = append([]*doc.Node{title, side, card, slow}, s.Root.Children...)
		panel := &doc.Node{ID: g.id(), Kind: "container", Props: map[string]any{"hidden": true, "anchor": []string{"right", "bottom", "top"}[r.IntN(3)], "border": "rounded"},
			Motion: &doc.Motion{Prop: []string{doc.MoveX, doc.MoveY}[r.IntN(2)], From: intRef(20 + r.IntN(40)), Frequency: 12, Damping: 1}}
		inner := &doc.Node{ID: g.id(), Kind: "instance", Props: map[string]any{"component": chip.ID}}
		panel.Children = []*doc.Node{{ID: g.id(), Kind: "text", Props: map[string]any{"text": g.text(2, 1)}}, inner}
		s.Overlays = append(s.Overlays, panel)
		away := 30 + r.IntN(40)
		keys := []*doc.Binding{
			{ID: g.id(), Name: "Fold", Keys: []string{"f6"}, Help: "fold", Action: doc.ActionAnimate, Target: side.ID, Verb: doc.AnimateToggle, Value: intRef(0)},
			{ID: g.id(), Name: "Panel", Keys: []string{"f7"}, Help: "panel", Action: doc.ActionOverlay, Target: panel.ID},
			{ID: g.id(), Name: "Panel away", Keys: []string{"f8"}, Action: doc.ActionAnimate, Target: panel.ID, Verb: doc.AnimateTo, Value: &away},
			{ID: g.id(), Name: "Panel gone", Event: &doc.Event{Path: panel.ID, Name: doc.EventRest, At: doc.RestAway}, Action: doc.ActionOverlay, Target: panel.ID},
			{ID: g.id(), Name: "Card away", Keys: []string{"f9"}, Action: doc.ActionAnimate, Target: card.ID + "/" + chip.Root.ID, Verb: doc.AnimateToggle, Value: intRef(12)},
			{ID: g.id(), Name: "Drift", Keys: []string{"f5"}, Action: doc.ActionAnimate, Target: slow.ID, Verb: doc.AnimateTo, Value: intRef(3 + r.IntN(3))},
			{ID: g.id(), Name: "Drifted", Event: &doc.Event{Path: slow.ID, Name: doc.EventRest, At: doc.RestAway}, Action: doc.ActionAnimate, Target: slow.ID, Verb: doc.AnimateBack},
			{ID: g.id(), Name: "Home again", Event: &doc.Event{Path: slow.ID, Name: doc.EventRest, At: doc.RestHome}, Action: doc.ActionNone},
		}
		for _, ev := range []doc.Event{{Path: side.ID, Name: doc.EventRest, At: doc.RestHome}, {Path: title.ID, Name: doc.EventRest}, {Path: inner.ID + "/" + chip.Root.ID, Name: doc.EventRest}} {
			b := &doc.Binding{ID: g.id(), Name: "On rest", Event: &doc.Event{Path: ev.Path, Name: ev.Name, At: ev.At}, Action: acts[r.IntN(len(acts))]}
			switch b.Action {
			case doc.ActionScreen:
				b.Target = d.Screens[r.IntN(len(d.Screens))].ID
			case doc.ActionOverlay:
				b.Target = panel.ID
			}
			keys = append(keys, b)
		}
		for _, b := range keys {
			if len(b.Keys) > 0 && (bindsKey(s.Keys, b.Keys[0]) || bindsKey(d.Keys, b.Keys[0])) {
				continue
			}
			s.Keys = append(s.Keys, b)
		}
	}
}

func intRef(n int) *int { return &n }

// withSeveralBindings gives about one event binding in three one or two
// more bindings on the same event, with other actions: an event's bindings
// run in document order, on both sides. Some of them reset a stopwatch or
// start a form again, whose messages answer at once, for runs played again
// with an event's bindings' messages last binding first (see inBothOrders);
// none leaves the screen or starts or stops a timer, which an event does
// by one binding only (see eventRace). It draws from r, its own, so that
// the rest of a seed's document stays as it was.
func withSeveralBindings(r *rand.Rand, d *doc.Document) {
	for _, s := range d.Screens {
		// The stopwatches and forms of the screen, not in a component.
		var resets []string
		var walk func(n *doc.Node)
		walk = func(n *doc.Node) {
			if n.Kind == "stopwatch" || n.Kind == "form" {
				resets = append(resets, n.ID)
			}
			if n.Kind != "instance" {
				for _, ch := range n.Children {
					walk(ch)
				}
			}
		}
		walk(s.Root)
		var more []*doc.Binding
		for _, b := range s.Keys {
			if b.Event == nil || r.IntN(3) != 0 {
				continue
			}
			for i := range 1 + r.IntN(2) {
				ev := *b.Event
				x := &doc.Binding{ID: fmt.Sprintf("%s_%d", b.ID, i+2), Name: fmt.Sprintf("%s %d", b.Name, i+2), Event: &ev, Action: doc.ActionNone}
				switch r.IntN(4) {
				case 1:
					x.Action = doc.ActionFocusNext
				case 2:
					x.Action = doc.ActionFocusPrev
				case 3:
					if len(s.Overlays) > 0 {
						x.Action, x.Target = doc.ActionOverlay, s.Overlays[r.IntN(len(s.Overlays))].ID
					}
				}
				if len(resets) > 0 && r.IntN(2) == 0 {
					x.Action, x.Target, x.Verb = doc.ActionWidget, resets[r.IntN(len(resets))], "reset"
				}
				more = append(more, x)
			}
		}
		s.Keys = append(s.Keys, more...)
	}
}

// ticksFast reports whether a screen holds, through its components too, a
// timer or a stopwatch that ticks more often than every 100 ms.
func ticksFast(d *doc.Document, s *doc.Screen) bool {
	fast := false
	var walk func(n *doc.Node)
	walk = func(n *doc.Node) {
		if (n.Kind == "timer" || n.Kind == "stopwatch") && (props{node: n, kind: Builtin.Kind(n.Kind)}).Int("interval") < 100 {
			fast = true
		}
		if n.Kind == "instance" {
			if c := d.Component(instanceRef(n)); c != nil {
				walk(c.Root)
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(s.Root)
	for _, o := range s.Overlays {
		walk(o)
	}
	return fast
}

// bindingsAnswerTogether reports whether an event of a screen has two
// bindings whose commands answer at once (see TestEventBindingsInAnyOrder):
// the order Bubble Tea delivers their messages in may matter there.
func bindingsAnswerTogether(s *doc.Screen) bool {
	n := map[doc.Event]int{}
	for _, b := range s.Keys {
		if b.Event == nil {
			continue
		}
		if leaves(b) != "" || b.Action == doc.ActionWidget && (startsOrStops(b) || b.Verb == "reset") {
			if n[*b.Event]++; n[*b.Event] == 2 {
				return true
			}
		}
	}
	return false
}
