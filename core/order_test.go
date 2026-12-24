package core

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adzpm/parfait/core/doc"
	"github.com/charmbracelet/x/ansi"
)

// Bubble Tea runs the commands of an event's bindings, one batch, each in
// a goroutine of its own, so their messages come in any order; the core's
// executor and the generated test run them in order. A run played with
// those messages last binding first (inBothOrders), on both sides, must
// end each event on the frame its twin in order ends on: what the program
// ends on does not depend on the order Bubble Tea delivers them in. The
// commands that answer at once, which are what the order changes, are
// those of show a screen, back and quit, a timer's or a stopwatch's start,
// stop and toggle, a stopwatch's reset and a form's Start again (see
// TestEventBindingsInAnyOrder).

// orderCheck holds the frames after each event of a run played in order
// (frames[0]) and of its twin played last binding first (frames[1]).
type orderCheck struct{ frames [2][]string }

// inBothOrders is r twice, without held replies or skipped frames: in
// order, and with the messages of an event's bindings delivered last
// binding first, on both sides; checkRunsLint requires them to end each
// event on the same frame.
func inBothOrders(r run) []run {
	oc := &orderCheck{}
	return []run{
		{name: r.name + " in order", start: r.start, events: r.events, order: oc},
		{name: r.name + " reversed", start: r.start, events: r.events, reverse: true, order: oc},
	}
}

// settle plays a run's events in the core, each batch's commands in order
// or last to first, and returns the frame after each event once the
// messages it led to are all handled, "quit" once the program quits (it
// draws nothing more: it leaves the alternate screen), and how many of its
// events ran several bindings.
func settle(t *testing.T, reg *Registry, d *doc.Document, r run, reverse bool) (frames []string, several int) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		app, err := NewApp(reg, d, r.start)
		if err != nil {
			t.Fatal(err)
		}
		app.a.reverse = reverse
		app.Start()
		for _, ev := range r.events {
			before := app.a.several
			if err := app.Apply(ev); err != nil {
				t.Fatal(err)
			}
			if app.a.several > before {
				several++
			}
			switch {
			case app.Quit:
				frames = append(frames, "quit")
			case app.Crash != "":
				frames = append(frames, "crash: "+app.Crash)
			default:
				res, err := app.Render(nil)
				if err != nil {
					t.Fatal(err)
				}
				frames = append(frames, res.View)
			}
			if app.Quit || app.Crash != "" {
				return
			}
		}
	})
	return frames, several
}

// checkOrder requires a run played in the core with the messages of an
// event's bindings last binding first to end each event on the frame it
// ends on in order (in a test that does not build the export).
func checkOrder(t *testing.T, reg *Registry, d *doc.Document, r run) {
	t.Helper()
	inOrder, _ := settle(t, reg, d, r, false)
	reversed, _ := settle(t, reg, d, r, true)
	compareOrders(t, r.name, r.events, inOrder, reversed)
}

// compareOrders requires the frames after each event of a run in order and
// last binding first to be the same.
func compareOrders(t *testing.T, name string, events []Event, inOrder, reversed []string) {
	t.Helper()
	for i := range max(len(inOrder), len(reversed)) {
		var a, b string
		if i < len(inOrder) {
			a = inOrder[i]
		}
		if i < len(reversed) {
			b = reversed[i]
		}
		if a != b {
			al, bl := strings.Split(ansi.Strip(a), "\n"), strings.Split(ansi.Strip(b), "\n")
			var diff []string
			for j := range max(len(al), len(bl)) {
				if j >= len(al) || j >= len(bl) || al[j] != bl[j] {
					diff = append(diff, fmt.Sprintf("line %d:\n  in order      %q\n  last to first %q", j+1, at(al, j), at(bl, j)))
				}
			}
			t.Errorf("%s: after event %d (%v) the frame depends on the order of the messages of an event's bindings:\n%s", name, i+1, events[i], strings.Join(diff, "\n"))
			return
		}
	}
}

// at is the line j of lines, "" past its end.
func at(lines []string, j int) string {
	if j < len(lines) {
		return lines[j]
	}
	return ""
}
