package core

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adzpm/easel/core/doc"
	"github.com/charmbracelet/x/ansi"
)

// Bubble Tea runs the commands of a batch each in a goroutine of its own,
// so their messages come in any order; the core's executor and the
// generated test run them in order. A run that reverses them (reversedRun)
// is played on both sides with each batch's commands last to first, and
// the core's frame once each event's messages are all handled must be the
// one of the run in order: what the program ends on does not depend on the
// order Bubble Tea delivers a batch in. The commands that answer at once,
// which are what a batch's order changes, are those of show a screen, back
// and quit, a timer's or a stopwatch's start, stop and toggle, a
// stopwatch's reset and a form's Start again (see TestEventWithSeveralBindings).

// reversedRun is r with each batch's commands run last to first, on both
// sides, and its frames compared with r's in checkRunsLint.
func reversedRun(r run) run {
	return run{name: r.name + " reversed", start: r.start, events: r.events, reverse: true}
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

// checkOrder requires a run played with each batch's commands last to
// first to end each event on the frame it ends on in order.
func checkOrder(t *testing.T, reg *Registry, d *doc.Document, r run) {
	t.Helper()
	inOrder, _ := settle(t, reg, d, r, false)
	reversed, _ := settle(t, reg, d, r, true)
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
			t.Errorf("%s: after event %d (%v) the frame depends on the order of a batch's messages:\n%s", r.name, i+1, r.events[i], strings.Join(diff, "\n"))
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
