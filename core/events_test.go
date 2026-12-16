package core

import (
	"fmt"
	"strings"
	"testing"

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
	d := mustDoc(t, `{"format":"easel","version":5,"name":"t","keys":[{"id":"k_quit","name":"Quit","keys":["ctrl+c"],"action":"quit"}],"screens":[`+strings.Join(screens, ",")+`]}`)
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
