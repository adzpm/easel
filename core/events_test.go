package core

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/adzpm/parfait/core/doc"
	"github.com/charmbracelet/x/ansi"
)

// TestEventWithSeveralBindings: an event may carry several event bindings,
// which run in document order, on both sides, their commands together in
// that order. For every kind of event (a list's or a table's item chosen,
// a file selected, a timer's time up, a form completed or aborted, a block
// come to rest), the event sets a bar to 30% and then raises it by 10:
// 40% in the end, where the reverse order gives 30% and the first binding
// alone 30% too. The export draws what the core draws, frame by frame.
func TestEventWithSeveralBindings(t *testing.T) {
	type eventCase struct {
		id, widget, event, at string
		keys                  []Event
	}
	cases := []eventCase{
		{"list", `{"id":"Ww","kind":"itemlist","props":{"items":[{"title":"apple"},{"title":"pear"}],"height":{"mode":"fixed","value":6}}}`, "chosen", "", keys("enter")},
		{"table", `{"id":"Ww","kind":"datatable","props":{"columns":[{"id":"c1","title":"Name","width":8}],"rows":[{"c1":"ada"},{"c1":"alan"}],"height":{"mode":"fixed","value":5}}}`, "chosen", "", keys("enter")},
		{"picker", `{"id":"Ww","kind":"filepicker","props":{"files":"a.txt 10\nb.txt 20","height":{"mode":"fixed","value":4}}}`, "selected", "", seq(wait(10), keys("enter"))},
		{"timer", `{"id":"Ww","kind":"timer","props":{"timeout":1}}`, "timeout", "", wait(1500)},
		{"completed", `{"id":"Ww","kind":"form","children":[{"id":"Wg","kind":"formgroup","children":[{"id":"Wi","kind":"forminput","props":{"title":"Name"}}]}]}`, "completed", "", keys("a", "enter")},
		{"aborted", `{"id":"Ww","kind":"form","props":{"abortKey":"esc"},"children":[{"id":"Wg","kind":"formgroup","children":[{"id":"Wi","kind":"forminput","props":{"title":"Name"}}]}]}`, "aborted", "", keys("esc")},
		{"rest", `{"id":"Ww","kind":"text","props":{"text":"moving"},"motion":{"prop":"x","from":6,"frequency":12,"damping":1}}`, "rest", "home", wait(1500)},
	}
	var screens []string
	var runs []run
	for _, c := range cases {
		at := ""
		if c.at != "" {
			at = `,"at":"` + c.at + `"`
		}
		ev := `{"path":"` + c.id + `w","name":"` + c.event + `"` + at + `}`
		widget := strings.ReplaceAll(c.widget, `"id":"W`, `"id":"`+c.id)
		screens = append(screens, fmt.Sprintf(`{"id":"%[1]s","name":"%[1]s","root":{"id":"%[1]sr","kind":"container","children":[
			%[2]s,{"id":"%[1]sbar","kind":"progress","props":{"percent":0,"width":{"mode":"fixed","value":30}}}]},
			"keys":[{"id":"%[1]se1","name":"Set","event":%[3]s,"action":"widget","target":"%[1]sbar","verb":"set","value":30},
			        {"id":"%[1]se2","name":"Raise","event":%[3]s,"action":"widget","target":"%[1]sbar","verb":"increase","value":10}]}`, c.id, widget, ev))
		runs = append(runs, run{name: c.id, start: c.id, events: seq(resize(60, 16), c.keys, wait(1500))})
	}
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","keys":[{"id":"k_quit","name":"Quit","keys":["ctrl+c"],"action":"quit"}],"screens":[`+strings.Join(screens, ",")+`]}`)
	// In the core: 40% at the end of each, set then raised.
	for _, r := range runs {
		app := playOn(t, d, r.start, r.events, nil)
		res, err := app.Render(nil)
		if err != nil {
			t.Fatal(err)
		}
		if v := ansi.Strip(res.View); !strings.Contains(v, " 40%") {
			t.Errorf("%s: the bar does not end at 40%% (set to 30, then raised by 10):\n%s", r.name, v)
		}
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, runs...)
}

// TestEventBindingsInAnyOrder: Bubble Tea runs the commands of an event's
// bindings, which go out in one batch, in any order. For every pair of
// actions whose commands answer at once (show a screen, back, quit, a
// timer's and a stopwatch's start, stop and toggle, a stopwatch's reset,
// a form's Start again), on one event, the frame once their messages are
// all handled is the same in order and last to first, in the core and in
// the export (inBothOrders). The pairs that would race are refused: two
// bindings that leave the screen, two that start or stop one timer or
// stopwatch.
func TestEventBindingsInAnyOrder(t *testing.T) {
	type action struct{ name, js string }
	actions := []action{
		{"screen", `"action":"screen","target":"z"`},
		{"back", `"action":"back"`},
		{"quit", `"action":"quit"`},
		{"timer start", `"action":"widget","target":"Wtm","verb":"start"`},
		{"timer stop", `"action":"widget","target":"Wtm","verb":"stop"`},
		{"timer toggle", `"action":"widget","target":"Wtm","verb":"toggle"`},
		{"stopwatch start", `"action":"widget","target":"Wsw","verb":"start"`},
		{"stopwatch stop", `"action":"widget","target":"Wsw","verb":"stop"`},
		{"stopwatch toggle", `"action":"widget","target":"Wsw","verb":"toggle"`},
		{"stopwatch reset", `"action":"widget","target":"Wsw","verb":"reset"`},
		{"form start again", `"action":"widget","target":"Wf","verb":"reset"`},
	}
	races := func(a, b action) bool {
		leaving := func(x action) bool { return x.name == "screen" || x.name == "back" || x.name == "quit" }
		runs := func(x action) bool {
			return !strings.HasSuffix(x.name, "reset") && !strings.HasSuffix(x.name, "again") && !leaving(x)
		}
		return leaving(a) && leaving(b) || runs(a) && runs(b) && strings.Fields(a.name)[0] == strings.Fields(b.name)[0]
	}
	// A pair's screen holds the widgets its actions tell (every screen's
	// widgets take every message but keys: fewer make the runs quicker).
	widgets := map[string]string{
		"Wtm": `{"id":"Wtm","kind":"timer","props":{"timeout":2,"running":false}}`,
		"Wsw": `{"id":"Wsw","kind":"stopwatch","props":{"running":false}}`,
		"Wf":  `{"id":"Wf","kind":"form","children":[{"id":"Wg","kind":"formgroup","children":[{"id":"Wi","kind":"forminput","props":{"title":"Name"}},{"id":"Wc","kind":"formconfirm","props":{"title":"Sure"}}]}]}`,
	}
	screen := func(id string, a, b action) string {
		children := []string{`{"id":"Wl","kind":"itemlist","props":{"items":[{"title":"apple"},{"title":"pear"}],"height":{"mode":"fixed","value":4}}}`}
		for _, w := range []string{"Wtm", "Wsw", "Wf"} {
			if strings.Contains(a.js+b.js, `"`+w+`"`) {
				children = append(children, widgets[w])
			}
		}
		return strings.ReplaceAll(fmt.Sprintf(`{"id":"%[1]s","name":"%[1]s","root":{"id":"Wr","kind":"container","children":[%[4]s]},
			"keys":[{"id":"We1","name":"First","event":{"path":"Wl","name":"chosen"},%[2]s},
			        {"id":"We2","name":"Second","event":{"path":"Wl","name":"chosen"},%[3]s}]}`, id, a.js, b.js, strings.Join(children, ",")), `"W`, `"`+id)
	}
	validate := func(js string) error {
		d, err := doc.Parse([]byte(js))
		if err != nil {
			return err
		}
		return Builtin.Validate(d)
	}
	hub := `{"id":"z","name":"z","root":{"id":"zr","kind":"text","props":{"text":"hub"}},"keys":[%s]}`
	var screens, hubKeys []string
	var runs []run
	refused := 0
	both := "" // the screen of a timer's start and a stopwatch's
	for i, a := range actions {
		for _, b := range actions[i:] {
			id := fmt.Sprintf("p%d", len(screens))
			if races(a, b) {
				// Refused, with the reason, in either order.
				for _, pair := range [][2]action{{a, b}, {b, a}} {
					err := validate(`{"format":"parfait","version":5,"name":"t","screens":[` + strings.Replace(hub, "%s", "", 1) + `,` + screen(id, pair[0], pair[1]) + `]}`)
					if err == nil || !strings.Contains(err.Error(), "by one binding only, since Bubble Tea runs their commands in any order") {
						t.Errorf("%s and %s on one event: not refused for racing (%v)", pair[0].name, pair[1].name, err)
					}
				}
				refused++
				continue
			}
			screens = append(screens, screen(id, a, b))
			if a.name == "timer start" && b.name == "stopwatch start" {
				both = id
			}
			// The run starts on the hub and shows the pair's screen, so
			// that back has where to go.
			key := fmt.Sprintf("f%d", len(hubKeys)+1)
			switch n := len(hubKeys); {
			case n >= 38:
				key = string(rune('0' + n - 38))
			case n >= 12:
				key = string(rune('a' + n - 12))
			}
			hubKeys = append(hubKeys, fmt.Sprintf(`{"id":"zk%d","name":"To %s","keys":[%q],"action":"screen","target":%q}`, len(hubKeys), id, key, id))
			r := run{name: a.name + " and " + b.name, start: "z", events: seq(resize(60, 16), keys(key), wait(300), keys("enter"), wait(700), keys("enter"), wait(2500))}
			runs = append(runs, inBothOrders(r)...)
		}
	}
	if refused != 18 || len(screens) != 48 {
		t.Fatalf("%d pairs refused, %d checked", refused, len(screens))
	}
	d := mustDoc(t, `{"format":"parfait","version":5,"name":"t","screens":[`+fmt.Sprintf(hub, strings.Join(hubKeys, ","))+`,`+strings.Join(screens, ",")+`]}`)
	// The runs that reverse them really deliver the last binding's
	// messages first: a timer started, then a stopwatch, by enter.
	for _, reverse := range []bool{false, true} {
		var first string
		synctest.Test(t, func(t *testing.T) {
			app, err := NewApp(Builtin, d, both)
			if err != nil {
				t.Fatal(err)
			}
			app.a.reverse = reverse
			app.Start()
			enter, _ := ParseKey("enter")
			queue := app.expand(app.Send(enter), nil)
			if len(queue) == 0 {
				t.Fatal("enter gave no message")
			}
			first = fmt.Sprintf("%T", untag(queue[pick(queue, 0, nil)]))
		})
		if want := map[bool]string{false: "timer.StartStopMsg", true: "stopwatch.StartStopMsg"}[reverse]; first != want {
			t.Errorf("reverse %t: the first message after enter is a %s, not a %s", reverse, first, want)
		}
	}
	if testing.Short() {
		for _, r := range runs {
			if r.reverse {
				checkOrder(t, Builtin, d, r)
			}
		}
		return
	}
	checkInvariant(t, d, runs...)
}

// TestTwoScreensOnOneEventRefused: the review's design, whose block's
// "came to rest" shows screen B by one binding and screen C by the next,
// ended on B or on C by chance in the program (Bubble Tea runs a batch's
// commands in any order) and on C in Play. It is refused.
func TestTwoScreensOnOneEventRefused(t *testing.T) {
	data, err := os.ReadFile("testdata/invalid/events_twoscreens.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := doc.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	err = Builtin.Validate(d)
	if err == nil || !strings.Contains(err.Error(), `the event binding "To C" shows another screen, and "To B" on the same event shows another screen: an event may leave its screen by one binding only`) {
		t.Fatalf("not refused for leaving twice: %v", err)
	}
}

// TestOneLeavingBindingAmongThree: a block's "came to rest" starts a
// stopwatch, shows screen C and starts a form again, in that order. In
// order and last binding first, the program ends on C, as Play does; back
// on A, the block appears again and comes to rest, and C shows again.
func TestOneLeavingBindingAmongThree(t *testing.T) {
	data, err := os.ReadFile("testdata/oneleaving.json")
	if err != nil {
		t.Fatal(err)
	}
	d := mustDoc(t, string(data))
	r := run{name: "rest", start: "sa", events: seq(resize(40, 12), wait(1500), keys("b"), wait(1500))}
	for _, reverse := range []bool{false, true} {
		frames, several := settle(t, Builtin, d, r, reverse)
		if several != 2 || !strings.Contains(frames[1], "screen C") || !strings.Contains(frames[2], "screen A") || !strings.Contains(frames[3], "screen C") {
			t.Errorf("reverse %t: %d events ran several bindings; frames:\n%s", reverse, several, strings.Join(frames, "\n--\n"))
		}
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, inBothOrders(r)...)
}

// TestCameToRestFiresTogether: a block's came-to-rest anywhere fires on the
// same frame as its came-to-rest at home, or away, and their bindings'
// commands go out in one batch, so for the race check they are one event
// (fireTogether). Anywhere showing screen B next to at home showing C is
// refused (testdata/invalid/events_restanywhere.json), as are anywhere and
// away both starting or stopping one timer; at home and away never fire
// together, and may each leave the screen.
func TestCameToRestFiresTogether(t *testing.T) {
	data, err := os.ReadFile("testdata/invalid/events_restanywhere.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := doc.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	err = Builtin.Validate(d)
	if err == nil || !strings.Contains(err.Error(), `the event binding "Home to C" shows another screen, and "Anywhere to B" on a came-to-rest of the same block, which fires with it, shows another screen: an event may leave its screen by one binding only`) {
		t.Fatalf("not refused for leaving twice on one frame: %v", err)
	}
	type binding struct{ at, action string }
	cases := []struct {
		a, b binding
		want string // "" for accepted
	}{
		{binding{"home", `"action":"screen","target":"sb"`}, binding{"away", `"action":"back"`}, ""},
		{binding{"away", `"action":"quit"`}, binding{"", `"action":"back"`}, "may leave its screen by one binding only"},
		{binding{"away", `"action":"widget","target":"tm","verb":"start"`}, binding{"", `"action":"widget","target":"tm","verb":"stop"`}, "both start or stop one widget"},
		{binding{"home", `"action":"widget","target":"tm","verb":"start"`}, binding{"away", `"action":"widget","target":"tm","verb":"stop"`}, ""},
		{binding{"", `"action":"widget","target":"tm","verb":"start"`}, binding{"home", `"action":"screen","target":"sb"`}, ""},
	}
	bind := func(id string, b binding) string {
		at := ""
		if b.at != "" {
			at = `,"at":"` + b.at + `"`
		}
		return `{"id":"` + id + `","name":"` + id + `","event":{"path":"mv","name":"rest"` + at + `},` + b.action + `}`
	}
	for _, c := range cases {
		js := `{"format":"parfait","version":5,"name":"t","screens":[{"id":"sa","name":"A","root":{"id":"r","kind":"container","children":[
			{"id":"mv","kind":"text","props":{"text":"moving"},"motion":{"prop":"x","from":-5,"frequency":20,"damping":1}},
			{"id":"tm","kind":"timer","props":{"timeout":5}}]},"keys":[` + bind("e1", c.a) + `,` + bind("e2", c.b) + `]},
			{"id":"sb","name":"B","root":{"id":"rb","kind":"text","props":{"text":"B"}}}]}`
		d, err := doc.Parse([]byte(js))
		if err == nil {
			err = Builtin.Validate(d)
		}
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%v / %v: refused: %v", c.a, c.b, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%v / %v: want %q, got %v", c.a, c.b, c.want, err)
		}
	}
}

// TestCameToRestNeighbours: the accepted neighbour of the refused design,
// came-to-rest anywhere starting a stopwatch and at home showing screen C,
// ends on C in order and with the bindings' messages last binding first,
// in the core and in the export.
func TestCameToRestNeighbours(t *testing.T) {
	d := mustDoc(t, restNeighbours)
	r := run{name: "rest", start: "sa", events: seq(resize(40, 12), wait(1500))}
	for _, reverse := range []bool{false, true} {
		frames, several := settle(t, Builtin, d, r, reverse)
		if several != 0 || !strings.Contains(frames[1], "screen C") {
			t.Errorf("reverse %t: %d events ran several bindings; after the rest:\n%s", reverse, several, frames[1])
		}
	}
	if testing.Short() {
		return
	}
	checkInvariant(t, d, inBothOrders(r)...)
}

// restNeighbours: a block's came-to-rest anywhere starts a stopwatch, its
// came-to-rest at home shows screen C, on one frame.
const restNeighbours = `{"format":"parfait","version":5,"name":"Rest neighbours","keys":[{"id":"k_quit","name":"Quit","keys":["ctrl+c"],"action":"quit"}],"screens":[
	{"id":"sa","name":"A","root":{"id":"r_sa","kind":"container","children":[
		{"id":"t_sa","kind":"text","props":{"text":"screen A"}},
		{"id":"mv","kind":"text","props":{"text":"moving"},"motion":{"prop":"x","from":-5,"frequency":20,"damping":1}},
		{"id":"sw","kind":"stopwatch","props":{"running":false}}]},
	 "keys":[{"id":"e1","name":"Start","event":{"path":"mv","name":"rest"},"action":"widget","target":"sw","verb":"start"},
	         {"id":"e2","name":"To C","event":{"path":"mv","name":"rest","at":"home"},"action":"screen","target":"sc"}]},
	{"id":"sc","name":"C","root":{"id":"r_sc","kind":"text","props":{"text":"screen C"}}}]}`
