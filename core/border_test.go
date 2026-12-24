package core

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/parfait/core/doc"
)

// borderCases are blocks of every kind with a border and a size a spring
// moves, on both axes, holding content taller and wider than they are or
// shorter, bordered and padded, with keys that fold the block to 0 (f2)
// and open it to 14 (f3) and back (from the review of stage 4: at exactly
// its border and padding a block drew its top border without the bottom
// one, and lists, tables, file pickers and text areas lost their right
// border on most frames of a width spring). small gives a designed size
// below the border and padding, which draws as designed at rest.
func borderCases(t *testing.T) map[string]*doc.Document {
	tall := "one\ntwo words here that wrap around at a narrow width\nthree\tTAB\n四五六七八九十一二三四五\nfive\nsix\nseven"
	out := map[string]*doc.Document{}
	for _, k := range Builtin.Kinds() {
		if len(k.Parents) > 0 || !k.has("border") {
			continue
		}
		for _, axis := range []string{doc.MoveHeight, doc.MoveWidth} {
			if !k.has(axis) {
				continue
			}
			for _, variant := range []string{"tall", "short", "small"} {
				props := map[string]any{}
				for p, v := range k.Create {
					props[p] = v
				}
				props["border"] = "normal"
				if k.has("padding") {
					props["padding"] = []any{1.0, 1.0, 0.0, 2.0}
				}
				if k.has("text") {
					props["text"] = tall
					if variant == "short" {
						props["text"] = "hi"
					}
				}
				props[axis] = map[string]any{"mode": "fixed", "value": 9.0}
				if axis == doc.MoveHeight && k.has(doc.MoveWidth) {
					// Narrow: its text wraps into more lines than it has.
					props[doc.MoveWidth] = map[string]any{"mode": "fixed", "value": 16.0}
				}
				if variant == "small" {
					props[axis] = map[string]any{"mode": "fixed", "value": 2.0}
				}
				var kids []*doc.Node
				if k.Container {
					n := 8
					if variant == "short" {
						n = 1
					}
					for i := range n {
						kids = append(kids, &doc.Node{ID: fmt.Sprintf("c%d", i), Kind: "text", Props: map[string]any{"text": fmt.Sprintf("line %d of the block, long enough to wrap", i)}})
					}
				} else {
					kids = (&randomDoc{r: rand.New(rand.NewPCG(1, 2)), reg: Builtin}).parts(k)
				}
				block := &doc.Node{ID: "b", Kind: k.Name, Props: props, Children: kids, Motion: &doc.Motion{Prop: axis, Frequency: 9, Damping: 0.35}}
				d := &doc.Document{Format: "parfait", Version: doc.Version, Name: "t", Screens: []*doc.Screen{{ID: "s", Name: "S",
					Root: &doc.Node{ID: "r", Kind: "container", Props: map[string]any{"width": map[string]any{"mode": "fill"}, "height": map[string]any{"mode": "fill"}}, Children: []*doc.Node{block}},
					Keys: []*doc.Binding{
						{ID: "k1", Name: "Fold", Keys: []string{"f2"}, Action: doc.ActionAnimate, Target: "b", Verb: doc.AnimateToggle, Value: intRef(0)},
						{ID: "k2", Name: "Big", Keys: []string{"f3"}, Action: doc.ActionAnimate, Target: "b", Verb: doc.AnimateToggle, Value: intRef(14)},
					}}}}
				js, err := json.Marshal(d)
				if err != nil {
					t.Fatal(err)
				}
				dd, err := doc.Parse(js)
				if err != nil {
					t.Fatalf("%s %s %s: %v", k.Name, axis, variant, err)
				}
				out[fmt.Sprintf("%s/%s/%s", k.Name, axis, variant)] = dd
			}
		}
	}
	if len(out) < 40 {
		t.Fatalf("only %d cases", len(out))
	}
	return out
}

// TestSizeSpringKeepsItsBorder: in the core, a block a size spring moves
// draws its four corners on every frame it draws, folded to 0 and opened
// and back. The export draws what the core does (TestSizeSpringBorderExport).
func TestSizeSpringKeepsItsBorder(t *testing.T) {
	for name, d := range borderCases(t) {
		if strings.HasSuffix(name, "/small") {
			// Designed narrower than its border and padding, a block draws
			// as Lip Gloss draws it (wider than its width): the export test
			// below holds it to the core.
			continue
		}
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				app, err := NewApp(Builtin, d, "s")
				if err != nil {
					t.Fatal(err)
				}
				app.Start()
				_ = app.Apply(Event{Type: "resize", Width: 60, Height: 40})
				bad := 0
				check := func(when string) {
					res, err := app.Render(nil)
					if err != nil {
						t.Fatal(err)
					}
					lines := strings.Split(ansi.Strip(res.View), "\n")
					for _, b := range res.Boxes {
						if b.ID != "b" || b.W < 2 || b.H < 2 {
							continue
						}
						row := func(y int) []rune {
							if y < 0 || y >= len(lines) {
								return nil
							}
							return []rune(lines[y])
						}
						at := func(r []rune, x int) rune {
							if x < 0 || x >= len(r) {
								return ' '
							}
							return r[x]
						}
						top, bot := row(b.Y), row(b.Y+b.H-1)
						if at(top, b.X) != '┌' || at(top, b.X+b.W-1) != '┐' || at(bot, b.X) != '└' || at(bot, b.X+b.W-1) != '┘' {
							if bad < 2 {
								t.Errorf("%s: box %dx%d at %d,%d lost a corner:\n%s", when, b.W, b.H, b.X, b.Y, strings.Join(lines[b.Y:min(len(lines), b.Y+b.H+1)], "\n"))
							}
							bad++
						}
					}
				}
				check("at rest")
				for _, key := range []string{"f2", "f2", "f3", "f3"} {
					_ = app.Apply(Event{Type: "key", Key: key})
					for i := range 90 {
						_ = app.Apply(Event{Type: "time", Ms: 17})
						check(fmt.Sprintf("%s frame %d", key, i))
					}
				}
				if bad > 0 {
					t.Errorf("%d frames lost a corner", bad)
				}
			})
		})
	}
}

// TestSizeSpringBorderExport: the same blocks folded and opened in the
// export draw what the core draws, frame by frame, the designed size below
// the border and padding included (motion.Hidden at the designed value).
func TestSizeSpringBorderExport(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	// One document, a screen a case.
	d := &doc.Document{Format: "parfait", Version: doc.Version, Name: "t"}
	var runs []run
	cases := borderCases(t)
	i := 0
	for _, name := range sortedKeys(cases) {
		if strings.HasSuffix(name, "/short") {
			continue
		}
		s := cases[name].Screens[0]
		i++
		id := fmt.Sprintf("s%d", i)
		prefix := fmt.Sprintf("x%d", i)
		doc.Walk(s.Root, func(n *doc.Node) bool { n.ID = prefix + n.ID; return true })
		for _, b := range s.Keys {
			b.ID, b.Target = prefix+b.ID, prefix+b.Target
		}
		s.ID, s.Name = id, name
		d.Screens = append(d.Screens, s)
		runs = append(runs, run{name: name, start: id, events: seq(resize(60, 40), keys("f2"), wait(1200), keys("f2"), wait(1200), keys("f3"), wait(400))})
	}
	js, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	d = mustDoc(t, string(js))
	names, chunks := runCases("cases", runs, 12)
	for i, c := range chunks {
		shardRun(t, names[i], func(t *testing.T) {
			t.Parallel()
			checkRuns(t, d, c)
		})
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
