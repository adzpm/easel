package core

import (
	"strings"
	"testing"
)

// TestSelfAnsweringChainsSettle: designs whose event bindings answer
// themselves with no time passing and no input. A form with nothing to
// fill in completes as it shows; "Start again" on its own completion (or a
// second such form's, each starting the other again, or several bindings
// of one completion starting it again) would start it again
// for ever: the exported program spun at 135% CPU, and Play stopped after
// 1000 messages. Neither side starts such a form again from an event (see
// startsAgain), so both settle, and the program matches the core frame by
// frame, keys included (a key still starts it again).
func TestSelfAnsweringChainsSettle(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go project")
	}
	notes := func(id string) string {
		return `{"id":"` + id + `","kind":"form","props":{},"children":[{"id":"` + id + `g","kind":"formgroup","children":[
			{"id":"` + id + `1","kind":"formnote","props":{"title":"Welcome"}},{"id":"` + id + `2","kind":"formnote","props":{"title":"More","next":true}}]}]}`
	}
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","keys":[{"id":"k_quit","name":"Quit","keys":["ctrl+c"],"action":"quit"}],"screens":[
		{"id":"own","name":"Own","root":{"id":"r1","kind":"container","children":[`+notes("f")+`]},
		 "keys":[{"id":"e1","name":"Again","event":{"path":"f","name":"completed"},"action":"widget","target":"f","verb":"reset"},
		         {"id":"k1","name":"Key again","keys":["f2"],"action":"widget","target":"f","verb":"reset"}]},
		{"id":"twice","name":"Twice","root":{"id":"r3","kind":"container","children":[`+notes("c")+`]},
		 "keys":[{"id":"e4","name":"Again","event":{"path":"c","name":"completed"},"action":"widget","target":"c","verb":"reset"},
		         {"id":"e5","name":"Again too","event":{"path":"c","name":"completed"},"action":"widget","target":"c","verb":"reset"},
		         {"id":"e6","name":"And next","event":{"path":"c","name":"completed"},"action":"focusNext"}]},
		{"id":"each","name":"Each other","root":{"id":"r2","kind":"container","children":[`+notes("a")+`,`+notes("b")+`]},
		 "keys":[{"id":"e2","name":"A done","event":{"path":"a","name":"completed"},"action":"widget","target":"b","verb":"reset"},
		         {"id":"e3","name":"B done","event":{"path":"b","name":"completed"},"action":"widget","target":"a","verb":"reset"}]}]}`)
	// The core settles: a chain the executor had to cut off would be
	// truncated.
	for _, s := range []string{"own", "twice", "each"} {
		app, err := NewApp(Builtin, d, s)
		if err != nil {
			t.Fatal(err)
		}
		app.follow(app.Init())
		app.Run(tea_resize([2]int{80, 24}))
		if app.Truncated {
			t.Fatalf("%s: the chain of events never stopped", s)
		}
	}
	// The editor says so on the bindings whose Start again does nothing.
	for screen, ids := range map[string][]string{"own": {"e1"}, "twice": {"e4", "e5"}, "each": {"e2", "e3"}} {
		r, err := Render(Builtin, d, RenderRequest{Screen: screen, Width: 80, Height: 24})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			warned := false
			for _, w := range r.Warnings {
				warned = warned || w.ID == id && strings.Contains(w.Message, "nothing to fill in")
			}
			if !warned {
				t.Errorf("%s: no warning on the binding %s: %v", screen, id, r.Warnings)
			}
		}
		for _, w := range r.Warnings {
			if w.ID == "k1" {
				t.Errorf("a key binding is warned: %v", w)
			}
		}
	}
	checkInvariant(t, d,
		run{name: "own keys", start: "own", events: seq(resize(60, 20), keys("enter", "enter", "f2", "enter"), wait(100), keys("f2"))},
		run{name: "twice", start: "twice", events: seq(resize(60, 20), keys("enter", "enter"), wait(100))},
		run{name: "each keys", start: "each", events: seq(resize(60, 20), keys("tab", "enter", "enter"), wait(100))})
}
