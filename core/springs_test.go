package core

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"testing/synctest"

	"github.com/adzpm/parfait/core/doc"
)

// The numbers of springs, between the browser and the program. The canvas
// and Play run the core compiled to WebAssembly; an exported program runs
// natively, where Go may fuse a multiply and an add into one instruction
// (arm64 does) and computes math.Exp with other instructions: a spring's
// positions can differ in their last bits. A block is drawn at
// math.Round(position) cells, and a spring comes to rest (its position
// set to its target exactly) within a quarter of a cell and slow enough:
// the drawn cells differ only if a position comes within the difference of
// a half cell, or of the rest's bounds.
//
// TestWriteSpringCorpus writes, when PARFAIT_SPRING_CORPUS names a file, a
// design of many springs (every frequency and damping the editor allows,
// in steps, moving across up to a thousand cells, bouncy ones below zero)
// and progress bars, a session that moves them frame by frame, and the
// frames the native core draws: web/scripts/springs-native.mjs plays the
// same session on the real core wasm under Node and compares every frame
// (in CI). The invariant runs both sides natively and cannot see this.
func TestWriteSpringCorpus(t *testing.T) {
	path := os.Getenv("PARFAIT_SPRING_CORPUS")
	if path == "" {
		t.Skip("PARFAIT_SPRING_CORPUS is not set")
	}
	d, events := springCorpus()
	var frames []string
	synctest.Test(t, func(t *testing.T) {
		app, err := NewApp(Builtin, d, "s")
		if err != nil {
			t.Fatal(err)
		}
		app.Start()
		for _, ev := range events {
			if err := app.Apply(ev); err != nil {
				t.Fatal(err)
			}
			r, err := app.Render(nil)
			if err != nil {
				t.Fatal(err)
			}
			frames = append(frames, r.View)
		}
	})
	b, err := json.Marshal(map[string]any{"doc": d, "events": events, "frames": frames})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d springs, %d events, %d frames", springCount(d), len(events), len(frames))
}

func springCount(d *doc.Document) int {
	n := 0
	eachNode(d, func(x *doc.Node) {
		if x.Motion != nil {
			n++
		}
	})
	return n
}

// springCorpus is the design and the session of TestWriteSpringCorpus: a
// grid of springs over the ranges of frequency and damping, in rows of
// eight, each moving a block's offset across a distance of its own, some
// a width; progress bars with their verbs; and keys that send each group
// away and back while it moves.
func springCorpus() (*doc.Document, []Event) {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "Springs"}
	root := &doc.Node{ID: "root", Kind: "container", Props: map[string]any{"width": map[string]any{"mode": Fill}, "height": map[string]any{"mode": Fill}}}
	s := &doc.Screen{ID: "s", Name: "Springs", Root: root}
	d.Screens = []*doc.Screen{s}
	keys := []string{"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12"}
	distances := []int{1, 3, 7, 24, 80, 250, 1000, -5, -40, -300}
	freqs := []float64{MinFrequency, 3.3, 5, 7.7, 9, 12, 18, 27.5, 40, MaxFrequency}
	damps := []float64{MinDamping, 0.27, 0.35, 0.5, 0.7, 0.9, 0.999, 1, 1.001, 1.3, MaxDamping}
	i := 0
	for _, f := range freqs {
		row := &doc.Node{ID: fmt.Sprintf("row%d", i), Kind: "container", Props: map[string]any{"direction": "row", "width": map[string]any{"mode": Fill}}}
		for _, z := range damps {
			dist := distances[i%len(distances)]
			from := -dist
			n := &doc.Node{ID: fmt.Sprintf("b%d", i), Kind: "text", Props: map[string]any{"text": "▍█"},
				Motion: &doc.Motion{Prop: doc.MoveX, From: &from, Frequency: f, Damping: z}}
			if i%3 == 0 {
				// A width: a block of eight cells at rest.
				zero := 0
				n.Props = map[string]any{"text": "▍█████████", "width": map[string]any{"mode": Fixed, "value": 8.0}}
				n.Motion = &doc.Motion{Prop: doc.MoveWidth, From: &zero, Frequency: f, Damping: z}
			}
			row.Children = append(row.Children, n)
			i++
		}
		root.Children = append(root.Children, row)
	}
	for j, k := range keys {
		// Each key sends a spring away, or back, in flight.
		v := 3 + 11*j
		s.Keys = append(s.Keys, &doc.Binding{ID: fmt.Sprintf("k%d", j), Name: fmt.Sprintf("Move %d", j), Keys: []string{k}, Action: doc.ActionAnimate,
			Target: fmt.Sprintf("b%d", (j*37+5)%i), Verb: doc.AnimateToggle, Value: &v})
	}
	// Progress bars, set and moved by keys.
	for j, verb := range []string{"set", "increase", "decrease"} {
		id := fmt.Sprintf("bar%d", j)
		root.Children = append(root.Children, &doc.Node{ID: id, Kind: "progress", Props: map[string]any{"percent": float64(13 + 29*j), "width": map[string]any{"mode": Fixed, "value": float64(30 + 17*j)}}})
		v := []int{87, 23, 41}[j]
		s.Keys = append(s.Keys, &doc.Binding{ID: "kb" + verb, Name: "Bar " + verb, Keys: []string{[]string{"a", "b", "c"}[j]}, Action: doc.ActionWidget, Target: id, Verb: verb, Value: &v})
	}
	var events []Event
	events = append(events, Event{Type: "resize", Width: 200, Height: 60})
	frame := func(n int) {
		for range n {
			events = append(events, Event{Type: "time", Ms: 17})
		}
	}
	frame(40)
	for j, k := range keys {
		events = append(events, Event{Type: "key", Key: k}, Event{Type: "key", Key: []string{"a", "b", "c"}[j%3]})
		frame(7 + j%5)
	}
	frame(120)
	for _, k := range keys[:6] {
		events = append(events, Event{Type: "key", Key: k})
		frame(3)
	}
	frame(600)
	return d, events
}
