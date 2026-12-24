package core

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/motion"
)

// launchRuns drive the six-module sample: the sidebar folding away and back
// (pressed again in flight), the deploy panel sliding in, its form filled,
// the panel sliding out and closing once it came to rest, the rollout bar
// moved by keys, and the screens changed while things move.
var launchRuns = []run{
	{name: "sidebar", start: "s_home", events: seq(resize(100, 30), wait(400), keys("f2"), wait(100), keys("f2"), wait(50), keys("f2"), wait(1500), keys("f3"), wait(1200))},
	{name: "deploy", start: "s_home", events: seq(resize(90, 26), wait(300), keys("ctrl+d"), wait(200), keys("right", "enter"), wait(30), keys("left", "enter"), wait(2000))},
	{name: "rollout", start: "s_home", events: seq(resize(80, 24), keys("+"), wait(40), keys("+", "+"), wait(500), keys("-"), wait(17), keys("ctrl+r"), ticks(20))},
	{name: "screens mid-flight", start: "s_home", events: seq(resize(80, 24), wait(50), keys("f1"), wait(100), keys("esc"), wait(30), keys("f2", "f1"), wait(300), keys("esc"), wait(1500))},
	{name: "overlay closed mid-flight", start: "s_home", events: seq(resize(70, 20), keys("ctrl+d"), wait(60), keys("ctrl+d"), wait(400), keys("ctrl+d"), wait(100), resize(40, 12), wait(800))},
	// A choice made while the panel slides in is kept; shipped, the panel
	// leaves and starts its form again; Esc sends it away too; each
	// opening shows a fresh form.
	{name: "deploy twice", start: "s_home", events: deployTwice},
}

// closedWhileLeaving ships, hides the panel while it slides out (a hidden
// overlay's spring stays where it is: it never comes to rest away), opens
// it again, sends it away with Esc and hides it in flight again, opens it
// a third time and sends it away with Esc.
var closedWhileLeaving = seq(resize(100, 30), keys("ctrl+d"), wait(1500), keys("enter", "left", "enter"), wait(100), keys("ctrl+d"), wait(300),
	keys("ctrl+d"), wait(1200), keys("esc"), wait(100), keys("ctrl+d"), wait(300), keys("ctrl+d"), wait(1200), keys("esc"), wait(2500))

// deployTwice opens the deploy panel, chooses production while it slides
// in, ships, opens it again, aborts it with Esc, and opens it a third time.
var deployTwice = seq(resize(100, 30), keys("ctrl+d"), wait(100), keys("right"), wait(1500),
	keys("enter", "left", "enter"), wait(2500), keys("ctrl+d"), wait(1500), keys("esc"), wait(2500), keys("ctrl+d"), wait(1500))

// TestBehaviourLaunch holds the six-module sample to the invariant through
// its springs and frames.
func TestBehaviourLaunch(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["launch"]
	var runs []run
	for _, r := range launchRuns {
		runs = append(runs, r)
		held := r
		held.name += ", replies held"
		held.hold = holdSome(uint64(len(r.name)))
		held.nodraw = drawSome(uint64(len(r.name)) + 9)
		runs = append(runs, held)
	}
	// The panel hidden while it slides out, in order only (the race
	// detector makes the launch sample's sessions slow).
	runs = append(runs, run{name: "closed while leaving", start: "s_home", events: closedWhileLeaving})
	checkInvariant(t, d, runs...)
}

// motionRuns drive the motion sample: a component placed twice (each copy
// its own spring), a drawer whose bouncy height goes below zero, a viewport
// whose width moves, a block shaken past its edge and back by its own
// event, a sheet that slides up, and on the other screen springs far off
// screen and a block thinner than its frame, with 1x1 terminals in flight.
var motionRuns = []run{
	{name: "chips", start: "s_main", events: seq(resize(70, 24), wait(200), keys("f2"), wait(120), keys("f2"), wait(40), keys("f2"), wait(2500))},
	{name: "drawer", start: "s_main", events: seq(resize(60, 22), keys("f3"), ticks(12), keys("f3"), wait(90), keys("f3"), wait(3000), keys("f3"), wait(3000))},
	{name: "pane and shake", start: "s_main", events: seq(resize(70, 24), keys("f4"), wait(300), keys("down", "f6"), wait(160), keys("f5", "f6"), wait(2500))},
	{name: "sheet", start: "s_main", events: seq(resize(60, 20), keys("f7"), wait(100), keys("f8"), wait(80), keys("f7"), wait(200), keys("f7"), wait(30), keys("f8"), wait(1500))},
	{name: "edges", start: "s_main", events: seq(resize(50, 16), wait(50), keys("f9"), wait(200), keys("f2", "f3"), wait(300), resize(1, 1), wait(100), resize(7, 3), keys("f2"), wait(500), keys("esc"), wait(100), keys("f9"), wait(6000))},
}

// TestBehaviourMotion holds the motion sample to the invariant.
func TestBehaviourMotion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["motion"]
	var runs []run
	for _, r := range motionRuns {
		runs = append(runs, r)
		held := r
		held.name += ", replies held"
		held.hold = holdSome(uint64(len(r.name)) + 3)
		held.nodraw = drawSome(uint64(len(r.name)) + 5)
		runs = append(runs, held)
	}
	checkInvariant(t, d, runs...)
}

// playOn runs a design on a fake clock and calls each step after its
// event, with the app.
func playOn(t *testing.T, d *doc.Document, start string, events []Event, each func(i int, app *App)) *App {
	t.Helper()
	var app *App
	synctest.Test(t, func(t *testing.T) {
		var err error
		app, err = NewApp(Builtin, d, start)
		if err != nil {
			t.Fatal(err)
		}
		app.Start()
		for i, ev := range events {
			if err := app.Apply(ev); err != nil {
				t.Fatal(err)
			}
			if each != nil {
				each(i, app)
			}
		}
	})
	return app
}

// boxOf finds the box of a node in a frame.
func boxOf(r *RenderResult, id string) (Box, bool) {
	for _, b := range r.Boxes {
		if b.ID == id {
			return b, true
		}
	}
	return Box{}, false
}

func render(t *testing.T, app *App) *RenderResult {
	t.Helper()
	r, err := app.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestSidebarOpensThroughEveryWidth: a sidebar whose width a spring moves
// from 0 to its designed 24 cells is drawn at widths in between, never
// narrower than the last frame (a spring that does not overshoot), and at
// rest exactly 24 wide, with its text laid out at that width; and its
// spring went through Harmonica's own positions for the same settings.
func TestSidebarOpensThroughEveryWidth(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"direction":"row","width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
		{"id":"side","kind":"container","props":{"width":{"mode":"fixed","value":24},"height":{"mode":"fill"},"border":"normal"},"motion":{"prop":"width","from":0,"frequency":12,"damping":1},
		 "children":[{"id":"txt","kind":"text","props":{"text":"a sidebar of words that wrap as it opens","width":{"mode":"fill"}}}]},
		{"id":"main","kind":"text","props":{"text":"main","width":{"mode":"fill"}}}]}}]}`)
	spring := harmonica.NewSpring(harmonica.FPS(60), 12, 1)
	pos, vel := 0.0, 0.0
	var widths []int
	app := playOn(t, d, "s", seq(resize(80, 12), ticks(120)), func(i int, app *App) {
		if i == 0 {
			return
		}
		mo := app.byID["s"].model.motions["side"]
		pos, vel = spring.Update(pos, vel, 24)
		if mo.Moving() && (mo.Cells() != int(math.Round(pos))) {
			t.Fatalf("frame %d: the spring is at %d cells, Harmonica's at %v", i, mo.Cells(), pos)
		}
		b, _ := boxOf(render(t, app), "side")
		widths = append(widths, b.W)
		if main, _ := boxOf(render(t, app), "main"); main.X != b.W {
			t.Fatalf("frame %d: the main text starts at %d, the sidebar is %d wide", i, main.X, b.W)
		}
	})
	distinct := map[int]bool{}
	for i, w := range widths {
		distinct[w] = true
		if i > 0 && w < widths[i-1] {
			t.Fatalf("the sidebar narrowed from %d to %d while it opened: %v", widths[i-1], w, widths)
		}
	}
	if widths[0] > 6 || widths[len(widths)-1] != 24 || len(distinct) < 10 {
		t.Fatalf("widths %v: want from near 0 through at least 10 widths to 24", widths)
	}
	if app.byID["s"].model.motions["side"].Moving() || app.byID["s"].framing {
		t.Fatal("the spring still moves after 2 s, or the frames still run")
	}
	r := render(t, app)
	if !strings.Contains(ansi.Strip(r.View), "a sidebar of words") || strings.Contains(ansi.Strip(r.View), "a sidebar of words that") {
		t.Fatalf("the text is not laid out at the sidebar's width:\n%s", ansi.Strip(r.View))
	}
}

// TestSpringsMoveAsHarmonica: a motion's positions are Harmonica's own for
// the same settings, bit for bit, frame by frame, until it comes to rest at
// its target exactly; then it stops.
func TestSpringsMoveAsHarmonica(t *testing.T) {
	for _, f := range []float64{MinFrequency, 5, 9, 12, 33.3, MaxFrequency} {
		for _, z := range []float64{MinDamping, 0.35, 0.7, 1, 1.5, MaxDamping} {
			for _, move := range [][2]float64{{0, 24}, {24, 0}, {-40, 3}, {1000, -1000}, {5, 5.0}} {
				m := motion.New(move[1], f, z)
				m.Appear(move[0])
				s := harmonica.NewSpring(harmonica.FPS(motion.FrameRate), f, z)
				pos, vel := move[0], 0.0
				for frame := 0; ; frame++ {
					if frame > 60*40 {
						t.Fatalf("f %v z %v %v: no rest after 40 s", f, z, move)
					}
					if !m.Moving() {
						break
					}
					rested := m.Step()
					pos, vel = s.Update(pos, vel, move[1])
					if rested {
						if m.Cells() != int(move[1]) || math.Abs(pos-move[1]) >= 0.25 {
							t.Fatalf("f %v z %v %v: came to rest at %d, Harmonica at %v", f, z, move, m.Cells(), pos)
						}
						break
					}
					if m.Cells() != int(math.Round(pos)) {
						t.Fatalf("f %v z %v %v frame %d: %d cells, Harmonica's %v", f, z, move, frame, m.Cells(), pos)
					}
				}
			}
		}
	}
}

// twoScreens is a design with a sidebar folding away, an overlay that
// slides in, and a second screen: what a screen left mid-flight does.
const twoScreens = `{"format":"parfait","version":5,"name":"t","screens":[
	{"id":"a","name":"A","root":{"id":"ra","kind":"container","props":{"direction":"row","width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
		{"id":"side","kind":"container","props":{"width":{"mode":"fixed","value":20},"height":{"mode":"fill"}},"motion":{"prop":"width","frequency":5,"damping":1},
		 "children":[{"id":"st","kind":"text","props":{"text":"side"}}]},
		{"id":"body","kind":"text","props":{"text":"body"}}]},
	 "overlays":[{"id":"panel","kind":"container","props":{"anchor":"right","hidden":true,"border":"rounded"},"motion":{"prop":"x","from":30,"frequency":5,"damping":1},
		"children":[{"id":"pt","kind":"text","props":{"text":"panel"}}]}],
	 "keys":[{"id":"k1","name":"Fold","keys":["f2"],"action":"animate","target":"side","verb":"toggle","value":0},
		{"id":"k2","name":"Panel","keys":["f3"],"action":"overlay","target":"panel"},
		{"id":"k3","name":"Other","keys":["f4"],"action":"screen","target":"b"},
		{"id":"e1","name":"Folded","event":{"path":"side","name":"rest","at":"away"},"action":"none"}]},
	{"id":"b","name":"B","root":{"id":"rb","kind":"text","props":{"text":"other"}},"keys":[{"id":"k4","name":"Back","keys":["esc"],"action":"back"}]}]}`

// TestLeftMidFlight: a spring in flight when its screen is left stays
// where it was, and no frame runs for it (an idle screen costs nothing);
// shown again, it goes on from there. A spring in an overlay hidden in
// flight stays too; shown again, the overlay's block appears from its
// start again.
func TestLeftMidFlight(t *testing.T) {
	d := mustDoc(t, twoScreens)
	var at [4]int
	var held [4]bool
	app := playOn(t, d, "a", seq(resize(60, 10), wait(100), keys("f2"), wait(150), keys("f4"), wait(1000), keys("esc"), wait(3000)), func(i int, app *App) {
		side := app.byID["a"].model.motions["side"]
		_, ok := app.NextDue()
		switch i {
		case 3: // in flight
			at[0], held[0] = side.Cells(), ok
		case 5: // a second on the other screen
			at[1], held[1] = side.Cells(), ok
		case 6: // shown again
			at[2], held[2] = side.Cells(), ok
		case 7: // at rest
			at[3], held[3] = side.Cells(), ok
		}
	})
	if at[0] <= 0 || at[0] >= 20 || !held[0] {
		t.Fatalf("in flight: %d cells, frames %t", at[0], held[0])
	}
	if at[1] != at[0] || held[1] {
		t.Fatalf("on the other screen the spring went from %d to %d cells, frames %t: it must stay where it was, with no frame", at[0], at[1], held[1])
	}
	if at[2] != at[0] || !held[2] {
		t.Fatalf("shown again: %d cells (left at %d), frames %t", at[2], at[0], held[2])
	}
	if at[3] != 0 || held[3] {
		t.Fatalf("at the end: %d cells, frames %t: want folded away, at rest", at[3], held[3])
	}
	_ = app

	var x [3]int
	playOn(t, d, "a", seq(resize(60, 10), keys("f3"), wait(120), keys("f3"), wait(500), keys("f3")), func(i int, app *App) {
		panel := app.byID["a"].model.motions["panel"]
		switch i {
		case 2:
			x[0] = panel.Cells()
		case 4:
			x[1] = panel.Cells()
			if _, ok := app.NextDue(); ok {
				t.Fatal("a frame runs while the overlay is hidden")
			}
		case 5:
			x[2] = panel.Cells()
		}
	})
	if x[0] <= 0 || x[0] >= 30 || x[1] != x[0] || x[2] != 30 {
		t.Fatalf("the panel's offsets: in flight %d, hidden half a second later %d, shown again %d: want it to stay while hidden and appear from 30 again", x[0], x[1], x[2])
	}
}

// TestToggleTurnsRoundInFlight: pressed again in flight, a toggle sends
// the spring back from where it is, at the speed it has: no jump.
func TestToggleTurnsRoundInFlight(t *testing.T) {
	d := mustDoc(t, twoScreens)
	var cells []int
	playOn(t, d, "a", seq(resize(60, 10), keys("f2"), ticks(10), keys("f2"), ticks(200)), func(i int, app *App) {
		cells = append(cells, app.byID["a"].model.motions["side"].Cells())
	})
	turned := cells[11]
	for i := 2; i < len(cells); i++ {
		if d := cells[i] - cells[i-1]; d > 3 || d < -3 {
			t.Fatalf("the spring jumped from %d to %d cells: %v", cells[i-1], cells[i], cells)
		}
	}
	if turned <= 0 || turned >= 20 || cells[len(cells)-1] != 20 {
		t.Fatalf("cells %v: want it to turn round in flight and come back to 20", cells)
	}
}

// TestCameToRestFiresOnce: the "came to rest" event fires once each time
// the spring comes to rest where its binding says, never while it moves:
// here it shows or hides the panel, which counts its firings.
func TestCameToRestFiresOnce(t *testing.T) {
	d := mustDoc(t, strings.Replace(twoScreens, `"action":"none"}]},`, `"action":"overlay","target":"panel"}]},`, 1))
	var st motionStats
	flips, shown := 0, false
	synctest.Test(t, func(t *testing.T) {
		app, err := NewApp(Builtin, d, "a")
		if err != nil {
			t.Fatal(err)
		}
		watch := watchMotion(app, &st, nil)
		app.Start()
		for _, ev := range seq(resize(60, 10), keys("f2"), wait(3000), keys("f2"), wait(3000), keys("f2"), wait(100), keys("f2"), wait(3000)) {
			if err := app.Apply(ev); err != nil {
				t.Fatal(err)
			}
			watch()
			if now := !app.byID["a"].hidden["panel"]; now != shown {
				flips++
				shown = now
			}
		}
	})
	// Folded away (fires), back home (does not: "away"), folded then
	// turned round in flight before it rested (does not).
	if flips != 1 || st.events.Load() != 1 || st.rested.Load() != 3 {
		t.Fatalf("the panel flipped %d times, %d came-to-rest events counted over %d rests: want 1, 1 over 3", flips, st.events.Load(), st.rested.Load())
	}
}

// TestListKeepsItsHeight: a list shorter than its title, its help and "No
// items." draws no taller than its height (Bubbles v2.2.2 draws them all;
// see listView), in the core and in the program: a spring sizing a list
// passes through such heights.
func TestListKeepsItsHeight(t *testing.T) {
	var lists []string
	for h := 1; h <= 6; h++ {
		lists = append(lists, fmt.Sprintf(`{"id":"l%d","kind":"itemlist","props":{"width":{"mode":"fixed","value":16},"height":{"mode":"fixed","value":%d}}}`, h, h))
	}
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"direction":"row","gap":1},"children":[`+strings.Join(lists, ",")+`]}}]}`)
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 120, Height: 20})
	if err != nil {
		t.Fatal(err)
	}
	for h := 1; h <= 6; h++ {
		if b, _ := boxOf(r, fmt.Sprintf("l%d", h)); b.H != h {
			t.Errorf("a list %d high is %d high", h, b.H)
		}
	}
	if testing.Short() {
		return
	}
	checkRuns(t, d, []run{{name: "lists", start: "s", events: seq(resize(120, 20), keys("down", "/"), typed("x"))}})
}

// TestMotionNames: blocks, bindings and a screen named after what the
// generator writes for motion (animate, frame, motion, newMotion,
// shiftBlock, cutToScreen, frameRate, nextFrame, frameMsg, started...) and
// springs at the edges of their values, moved and shown, compile, lint and
// hold the invariant.
func TestMotionNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadDocs(t, "testdata/adversarial/motion_names.json")["motion_names"]
	checkInvariant(t, d, run{name: "moves", start: "s_frame", events: seq(resize(60, 12), wait(100), keys("f2", "f3"), wait(40), keys("f4", "f5"), wait(300), keys("f3"), ticks(10), keys("f2", "f5", "f4"), wait(4000))})
}

// TestRestEventsOfEveryCombination: the came-to-rest events of a screen,
// for every combination of which copy of a component placed twice they
// are on (the first, the second, both), where (anywhere, home, away, home
// and away on one block), and an action that writes nothing (the keyboard
// moving on a screen where no widget takes it), with a spring of the
// screen itself beside them. Each screen is one combination; the exports
// compile, lint and hold the invariant, and each copy's event fires on
// its own copy's rest (the binding's overlay counts the firings). An
// emitter that read one copy's rest for the other, or declared a rest it
// did not read, fails here.
func TestRestEventsOfEveryCombination(t *testing.T) {
	type ev struct{ copy, at, action string }
	combos := [][]ev{
		{{"c1", "", "overlay"}},
		{{"c2", "away", "overlay"}},
		{{"c1", "", "overlay"}, {"c2", "", "focusNext"}},
		{{"c1", "home", "overlay"}, {"c1", "away", "none"}},
		{{"c1", "away", "focusNext"}, {"c2", "home", "overlay"}, {"c2", "away", "none"}},
		{{"c2", "", "focusNext"}},
		{{"self", "", "overlay"}, {"c2", "", "overlay"}},
	}
	var screens []string
	var runs []run
	for i, c := range combos {
		var bindings []string
		for j, e := range c {
			path := fmt.Sprintf("s%d_%s/n_box", i, e.copy)
			if e.copy == "self" {
				path = fmt.Sprintf("s%d_self", i)
			}
			at := ""
			if e.at != "" {
				at = fmt.Sprintf(`,"at":%q`, e.at)
			}
			target := ""
			if e.action == "overlay" {
				target = fmt.Sprintf(`,"target":"s%d_o"`, i)
			}
			bindings = append(bindings, fmt.Sprintf(`{"id":"s%d_e%d","name":"Rest %d","event":{"path":%q,"name":"rest"%s},"action":%q%s}`, i, j, j, path, at, e.action, target))
		}
		bindings = append(bindings,
			fmt.Sprintf(`{"id":"s%d_k1","name":"Away one","keys":["f2"],"action":"animate","target":"s%d_c1/n_box","verb":"toggle","value":7}`, i, i),
			fmt.Sprintf(`{"id":"s%d_k2","name":"Away two","keys":["f3"],"action":"animate","target":"s%d_c2/n_box","verb":"toggle","value":5}`, i, i),
			fmt.Sprintf(`{"id":"s%d_k3","name":"Self","keys":["f4"],"action":"animate","target":"s%d_self","verb":"toggle","value":3}`, i, i))
		screens = append(screens, fmt.Sprintf(`{"id":"s%[1]d","name":"S%[1]d","root":{"id":"s%[1]d_r","kind":"container","children":[
			{"id":"s%[1]d_c1","kind":"instance","props":{"component":"c_box"}},
			{"id":"s%[1]d_c2","kind":"instance","props":{"component":"c_box"}},
			{"id":"s%[1]d_self","kind":"text","props":{"text":"self"},"motion":{"prop":"x","frequency":12,"damping":1}}]},
			"overlays":[{"id":"s%[1]d_o","kind":"text","props":{"text":"fired","hidden":true}}],
			"keys":[%[2]s]}`, i, strings.Join(bindings, ",")))
		runs = append(runs, run{name: fmt.Sprintf("S%d rests", i), start: fmt.Sprintf("s%d", i), events: seq(resize(40, 8),
			keys("f2"), wait(1200), keys("f3"), wait(1200), keys("f2", "f3"), wait(1200), keys("f4"), wait(800), keys("f2"), wait(300), keys("f2"), wait(1200))})
	}
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","components":[{"id":"c_box","name":"Box","root":{"id":"n_box","kind":"text","props":{"text":"box"},"motion":{"prop":"x","frequency":12,"damping":1}}}],
		"screens":[`+strings.Join(screens, ",")+`]}`)
	// The core: each copy's event fires on its own copy's rest. On S0 only
	// the first copy has an event; its overlay flips with the first copy's
	// rests alone.
	flips := 0
	shown := false
	playOn(t, d, "s0", seq(resize(40, 8), keys("f3"), wait(1200), keys("f3"), wait(1200), keys("f2"), wait(1200)), func(i int, app *App) {
		if now := !app.byID["s0"].hidden["s0_o"]; now != shown {
			flips++
			shown = now
		}
	})
	if flips != 1 {
		t.Fatalf("the first copy's event fired %d times over two rests of the second copy and one of its own: want 1", flips)
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, runs...)
}

// TestSizesFoldedToNothing: a block whose width or height a spring moves,
// of every kind that has a size, in each place a block can be: a
// component's root, a block in a container, a screen's root and an
// overlay's root. Below its border and padding it draws nothing, in the
// core and in the export alike, and its widgets keep their size until it
// draws again (from seed 36466 of the sweep: the export drew a file picker,
// the root of a component, that its spring had folded to nothing, and a
// divider there crashed it). Each block appears from below nothing, then
// folds to nothing and back each time it comes to rest.
func TestSizesFoldedToNothing(t *testing.T) {
	// A form's groups and fields, as the sweep makes them.
	parts := &randomDoc{r: rand.New(rand.NewPCG(3, 4)), reg: Builtin}
	from := -3
	zero := 0
	d := &doc.Document{Format: "parfait", Version: doc.Version, Name: "t"}
	var runs []run
	for _, k := range Builtin.Kinds() {
		if len(k.Parents) > 0 || !k.has(doc.MoveWidth) || !k.has(doc.MoveHeight) {
			continue
		}
		var bindings []*doc.Binding
		// block makes a block of the kind whose spring moves axis; path is
		// its path on the screen, for the events that fold it and back.
		block := func(id, axis, path string) *doc.Node {
			props := map[string]any{}
			for p, v := range k.Create {
				props[p] = v
			}
			props["width"] = map[string]any{"mode": "fixed", "value": 14}
			props["height"] = map[string]any{"mode": "fixed", "value": 5}
			if k.has("border") {
				props["border"] = "rounded"
			}
			kids := parts.parts(k)
			if k.Container {
				kids = []*doc.Node{{ID: id + "_t", Kind: "text", Props: map[string]any{"text": "inside 日本 " + id}}}
			}
			if path == "" {
				path = id
			}
			bindings = append(bindings,
				&doc.Binding{ID: id + "_fold", Name: "Fold " + id, Event: &doc.Event{Path: path, Name: doc.EventRest, At: doc.RestHome}, Action: doc.ActionAnimate, Target: path, Verb: doc.AnimateTo, Value: &zero},
				&doc.Binding{ID: id + "_unfold", Name: "Unfold " + id, Event: &doc.Event{Path: path, Name: doc.EventRest, At: doc.RestAway}, Action: doc.ActionAnimate, Target: path, Verb: doc.AnimateBack})
			return &doc.Node{ID: id, Kind: k.Name, Props: props, Children: kids,
				Motion: &doc.Motion{Prop: axis, From: &from, Frequency: 12, Damping: 0.6}}
		}
		var row []*doc.Node
		for _, axis := range []string{doc.MoveWidth, doc.MoveHeight} {
			// A component's root, and a block in a container.
			id := k.Name + "_" + axis
			inst := "i_" + id
			d.Components = append(d.Components, &doc.Component{ID: "c_" + id, Name: id, Root: block("n_"+id, axis, inst+"/n_"+id)})
			row = append(row, &doc.Node{ID: inst, Kind: "instance", Props: map[string]any{"component": "c_" + id}}, block("b_"+id, axis, ""))
		}
		// An overlay's root.
		overlay := block("o_"+k.Name, doc.MoveWidth, "")
		overlay.Props["anchor"] = "bottom"
		d.Screens = append(d.Screens, &doc.Screen{ID: "s_" + k.Name, Name: k.Name,
			Root:     &doc.Node{ID: "r_" + k.Name, Kind: "container", Props: map[string]any{"direction": "row", "gap": 1}, Children: row},
			Overlays: []*doc.Node{overlay}, Keys: bindings})
		// A screen's root.
		bindings = nil
		root := block("root_"+k.Name, doc.MoveHeight, "")
		d.Screens = append(d.Screens, &doc.Screen{ID: "sr_" + k.Name, Name: k.Name + " root", Root: root, Keys: bindings})
		events := seq(resize(80, 14), wait(17), wait(400), wait(700), wait(34), wait(700), resize(20, 4), wait(700))
		runs = append(runs, run{name: k.Name, start: "s_" + k.Name, events: events}, run{name: k.Name + " root", start: "sr_" + k.Name, events: events})
	}
	if len(runs) < 16 {
		t.Fatalf("only %d kinds have a size a spring can move: the kinds changed", len(runs)/2)
	}
	js, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	d = mustDoc(t, string(js))
	if testing.Short() {
		return
	}
	// In a few cases, to spread the sessions.
	names, cases := runCases("kinds", append(sizeRuns(d), runs...), 16)
	for i, c := range cases {
		shardRun(t, names[i], func(t *testing.T) {
			t.Parallel()
			checkRuns(t, d, c)
		})
	}
}

// TestMotionAtRestDrawsTheDesign: a block of every kind that has a size,
// its size fixed below what its content takes (Lip Gloss draws it taller)
// or at the size it is drawn at (as the editor sets it when the spring is
// turned on), with a spring on that size: at rest it draws exactly as
// without the spring, its border included (from the review of stage 4: a
// height spring cut a bordered text of fixed height 4 holding 4 lines to
// its top border and 3 lines). A height below what the content takes says
// so on the block.
func TestMotionAtRestDrawsTheDesign(t *testing.T) {
	parts := &randomDoc{r: rand.New(rand.NewPCG(5, 6)), reg: Builtin}
	tall := "one\ntwo\nthree\nfour\nfive words on a line that is long"
	checked := 0
	for _, k := range Builtin.Kinds() {
		if len(k.Parents) > 0 || !k.has(doc.MoveWidth) || !k.has(doc.MoveHeight) {
			continue
		}
		for _, axis := range []string{doc.MoveWidth, doc.MoveHeight} {
			for _, small := range []bool{false, true} {
				props := map[string]any{}
				for p, v := range k.Create {
					props[p] = v
				}
				if k.has("border") {
					props["border"] = "rounded"
				}
				if k.has("padding") {
					props["padding"] = []any{1.0, 1.0, 0.0, 2.0}
				}
				if k.has("text") {
					props["text"] = tall
				}
				// A fixed size below what the content takes: Lip Gloss draws
				// the block taller (a least height).
				props[axis] = map[string]any{"mode": "fixed", "value": 4.0}
				kids := parts.parts(k)
				if k.Container {
					kids = nil
					for i := range 5 {
						kids = append(kids, &doc.Node{ID: fmt.Sprintf("c%d", i), Kind: "text", Props: map[string]any{"text": fmt.Sprintf("line %d of the block", i)}})
					}
				}
				block := &doc.Node{ID: "b", Kind: k.Name, Props: props, Children: kids}
				d := &doc.Document{Format: "parfait", Version: doc.Version, Name: "t", Screens: []*doc.Screen{{ID: "s", Name: "S",
					Root: &doc.Node{ID: "r", Kind: "container", Props: map[string]any{"width": map[string]any{"mode": "fill"}, "height": map[string]any{"mode": "fill"}}, Children: []*doc.Node{block}}}}}
				render := func() *RenderResult {
					t.Helper()
					js, err := json.Marshal(d)
					if err != nil {
						t.Fatal(err)
					}
					r, err := Render(Builtin, mustDoc(t, string(js)), RenderRequest{Screen: "s", Width: 100, Height: 40})
					if err != nil {
						t.Fatalf("%s %s: %v", k.Name, axis, err)
					}
					return r
				}
				design := render()
				drawn := 0
				for _, b := range design.Boxes {
					if b.ID == "b" {
						drawn = b.W
						if axis == doc.MoveHeight {
							drawn = b.H
						}
					}
				}
				if drawn < 2 {
					continue // nothing to move: it draws nothing at its size
				}
				if !small {
					// Its size where it is drawn, as the editor sets it when the
					// spring is turned on.
					props[axis] = map[string]any{"mode": "fixed", "value": float64(drawn)}
					design = render()
				}
				block.Motion = &doc.Motion{Prop: axis, Frequency: 12, Damping: 1}
				moving := render()
				warned := false
				for _, w := range moving.Warnings {
					warned = warned || w.ID == "b" && strings.Contains(w.Message, "only")
				}
				switch {
				case moving.View != design.View:
					t.Errorf("%s, %s spring at rest (small: %t, drawn at %d): the block draws\n%s\nwhere the design draws\n%s", k.Name, axis, small, drawn, moving.View, design.View)
				case small && axis == doc.MoveHeight && drawn > 4 && !warned:
					t.Errorf("%s, height spring at 4 where its content takes %d: no warning", k.Name, drawn)
				}
				checked++
			}
		}
	}
	if checked < 30 {
		t.Fatalf("only %d blocks checked", checked)
	}
}

// TestOwnSpringRecipe applies the recipe for a spring of your own (the
// docs/EXPORT.md's, and the comment on ownSprings) to the six-module sample's
// export, word for word: a field, a line in the constructor, the field
// listed in ownSprings. Once the designed springs have come to rest, the
// spring given a target and m.animate() reaches it, frame by frame, and the
// loop stops there (from the review of stage 4: the recipe left out
// moving, and such a spring moved one frame, or froze mid-flight when the
// designed ones came to rest).
func TestOwnSpringRecipe(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go project")
	}
	ex, err := Generate(Builtin, loadSamples(t)["launch"])
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range ex.Files {
		src := f.Content
		if f.Path == "home_screen.go" {
			for _, edit := range [][2]string{
				{"type homeModel struct {\n", "type homeModel struct {\n\tbadgeX motion\n"},
				{"\tm := homeModel{width: 80, height: 24}\n", "\tm := homeModel{width: 80, height: 24}\n\tm.badgeX = newMotion(0, 12, 1)\n"},
				{"func (m *homeModel) ownSprings() []*motion {\n\treturn nil\n}", "func (m *homeModel) ownSprings() []*motion {\n\treturn []*motion{&m.badgeX}\n}"},
			} {
				if !strings.Contains(src, edit[0]) {
					t.Fatalf("the recipe's place is gone from home_screen.go: %q", edit[0])
				}
				src = strings.Replace(src, edit[0], edit[1], 1)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	test := `package main

import (
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
)

// run runs the frames a command leads to until none is left.
func run(m homeModel, cmd tea.Cmd) homeModel {
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		cmd, queue = queue[0], queue[1:]
		if cmd == nil {
			continue
		}
		switch msg := cmd().(type) {
		case frameMsg:
			var next tea.Cmd
			m, next = m.frame(msg)
			queue = append(queue, next)
		case tea.BatchMsg:
			queue = append(queue, msg...)
		}
	}
	return m
}

func TestOwnSpring(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newHomeModel()
		m, cmd := m.shown()
		m = run(m, cmd)
		if m.titleX.moving() || m.sidebarWidth.moving() {
			t.Fatal("the designed springs still move")
		}
		m.badgeX.to(30)
		m = run(m, m.animate())
		if got := m.badgeX.cells(); got != 30 || m.badgeX.moving() {
			t.Fatalf("the spring of your own stopped at %d, moving %t: want 30, at rest", got, m.badgeX.moving())
		}
	})
}
`
	if err := os.WriteFile(filepath.Join(dir, "own_test.go"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "-count=1", "-run", "TestOwnSpring", ".")
	cmd.Dir = dir
	cmd.Env = exportEnv(t, "GOWORK=off", "GOFLAGS=-mod=mod", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// TestDeployPanelKeepsAChoice: in the six-module sample, a choice made
// while the deploy panel slides in is kept (the form starts again when the
// panel has left, not when it arrives); shipped, the panel leaves and the
// next opening shows a fresh form; Esc sends it away and closes it as
// shipping does; the third opening is fresh again.
func TestDeployPanelKeepsAChoice(t *testing.T) {
	d := loadSamples(t)["launch"]
	env := func(app *App) string {
		st := app.byID["s_home"]
		n, insts := resolveWidget(Builtin, d, st.screen, "n_form")
		f := valueOf[formState](st.model.widgetOn(insts, n))
		return fmt.Sprint(*f.values[0].(*string))
	}
	shown := func(app *App) bool { return !app.byID["s_home"].hidden["n_deploy"] }
	var seen []string
	steps := map[int]string{}
	for i, ev := range deployTwice {
		if ev.Type == "time" && ev.Ms >= 1500 {
			steps[i] = "rested"
		}
	}
	playOn(t, d, "s_home", deployTwice, func(i int, app *App) {
		if steps[i] != "" {
			seen = append(seen, fmt.Sprintf("%s/%t", env(app), shown(app)))
		}
	})
	// After the slide in with production chosen; shipped and gone; opened
	// again, fresh; aborted and gone; opened a third time, fresh.
	want := []string{"production/true", "staging/false", "staging/true", "staging/false", "staging/true"}
	if strings.Join(seen, " ") != strings.Join(want, " ") {
		t.Fatalf("form value / panel shown at each rest: %v, want %v", seen, want)
	}
}

// TestDeployPanelClosedWhileLeaving: in the six-module sample, the deploy
// panel hidden while it slides out, after Ship or after Esc, never comes to
// rest away, so the form never started again there: it starts again as it
// is completed or aborted. Each opening after shows the form, and Esc
// sends the panel away and closes it.
func TestDeployPanelClosedWhileLeaving(t *testing.T) {
	d := loadSamples(t)["launch"]
	var seen []string
	playOn(t, d, "s_home", closedWhileLeaving, func(i int, app *App) {
		if ev := closedWhileLeaving[i]; ev.Type != "time" || ev.Ms < 300 {
			return
		}
		res, err := app.Render(nil)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, fmt.Sprintf("shown %t, form %t", !app.byID["s_home"].hidden["n_deploy"], strings.Contains(ansi.Strip(res.View), "Ship it?")))
	})
	// Opened; hidden in flight; opened, with its form; hidden in flight
	// after Esc; opened, with its form; sent away by Esc and closed.
	want := []string{"shown true, form true", "shown false, form false", "shown true, form true", "shown false, form false", "shown true, form true", "shown false, form false"}
	if strings.Join(seen, "; ") != strings.Join(want, "; ") {
		t.Fatalf("at each rest:\n%s\nwant\n%s", strings.Join(seen, "; "), strings.Join(want, "; "))
	}
}
