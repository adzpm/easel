package core

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/adzpm/parfait/core/doc"
)

var updateProps = flag.Bool("update-props", false, "rewrite testdata/samples/props.json")

// propValue is a value of a prop that differs from its default, so that a
// sample sets it.
func propValue(k *Kind, p PropSpec) any {
	switch p.Type {
	case TypeSize:
		if def, _ := sizeOf(p.Default); def.Mode == Fixed {
			return map[string]any{"mode": Fill}
		}
		if p.Name == "height" {
			return map[string]any{"mode": Fixed, "value": 5.0}
		}
		return map[string]any{"mode": Fixed, "value": 26.0}
	case TypeInt:
		n, _ := toInt(p.Default)
		if p.Max != nil && n+3 > *p.Max {
			return float64(*p.Max - 1)
		}
		return float64(n + 3)
	case TypeBool:
		b, _ := p.Default.(bool)
		return !b
	case TypeEnum:
		for _, o := range p.Options {
			if o.Value != p.Default {
				return o.Value
			}
		}
	case TypeColor:
		return "#e0af68"
	case TypeSides:
		return []any{0.0, 1.0, 0.0, 1.0}
	case TypeEdges:
		return []any{true, false, true, true}
	case TypeList:
		if p.Follows != "" {
			// Rows: a cell for each column of propValue's columns.
			return []any{
				map[string]any{"c1": "Ada", "c2": "1815"},
				map[string]any{"c1": "Grace", "c2": "1906"},
				map[string]any{"c1": "Alan", "c2": "1912"},
			}
		}
		var items []any
		for i, word := range []string{"first", "second", "third"} {
			item := map[string]any{}
			for _, f := range p.Fields {
				switch {
				case f.Name == "id":
					item["id"] = fmt.Sprintf("c%d", i+1)
				case f.Type == TypeInt:
					item[f.Name] = float64(8 + i)
				case f.Type == TypeBool:
					item[f.Name] = i == 1
				default:
					item[f.Name] = word + " " + f.Name
				}
			}
			items = append(items, item)
		}
		return items
	case TypeText:
		switch p.Name {
		case "files":
			return "docs/\n  guide.md 2048\n  .hidden 3\nsrc/\n  main.go 1300\n  util.go 15\nREADME.md 4100\n.env 12"
		case "items":
			return "One\n  Nested\nTwo"
		case "rows":
			return "Key | Value\nA | 1\nB | 2"
		}
		return "Line one\nline two"
	case TypeString:
		switch p.Name {
		case "prompt":
			return "› "
		case "separator":
			return " · "
		case "directory":
			return "work/files"
		case "allowedTypes":
			return ".go .md"
		case "title", "itemName", "itemsName":
			return "Sample " + p.Name
		}
		return "Sample " + p.Name
	case TypeComponent:
		return "c_part"
	}
	panic(fmt.Sprintf("no sample value for %s.%s", k.Name, p.Name))
}

// propsSample builds a document with a screen per kind that sets every one
// of the kind's props, including the overlay props on an overlay of the
// kind that a binding shows and hides.
func propsSample() *doc.Document {
	motionTurn = 0
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "Every prop"}
	d.Components = []*doc.Component{{ID: "c_part", Name: "Part", Root: &doc.Node{ID: "n_part", Kind: "text", Props: map[string]any{"text": "part"}}}}
	d.Keys = []*doc.Binding{{ID: "k_quit", Name: "Quit", Keys: []string{"ctrl+c"}, Help: "quit", Action: doc.ActionQuit}}
	for _, k := range Builtin.Kinds() {
		set := &doc.Node{ID: "n_" + k.Name + "_set", Kind: k.Name, Name: k.Label + " set", Props: map[string]any{}}
		over := &doc.Node{ID: "n_" + k.Name + "_over", Kind: k.Name, Name: k.Label + " overlay", Props: map[string]any{}}
		for _, p := range k.Props {
			if p.Scope == "overlay" {
				over.Props[p.Name] = propValue(k, p)
				continue
			}
			set.Props[p.Name] = propValue(k, p)
		}
		if k.Name == "instance" {
			over.Props["component"] = "c_part"
		}
		if k.Container {
			set.Children = []*doc.Node{{ID: "n_" + k.Name + "_child", Kind: "text", Props: map[string]any{"text": "child of the " + k.Label}}}
			over.Children = []*doc.Node{{ID: "n_" + k.Name + "_ochild", Kind: "text", Props: map[string]any{"text": "overlay child"}}}
		}
		plain := &doc.Node{ID: "n_" + k.Name + "_plain", Kind: k.Name}
		if k.Name == "instance" {
			plain.Props = map[string]any{"component": "c_part"}
		}
		// The parts of a widget (a form's groups and fields) sit in their
		// owners; a kind that owns parts gets those of its template.
		for _, n := range []*doc.Node{set, over, plain} {
			withTemplate(Builtin, n)
		}
		var keys []*doc.Binding
		if len(k.Parents) == 0 {
			// Motion: the block set moves one of its numbers (its width, its
			// height or its offset, kind after kind), the overlay slides in
			// from the left as it shows.
			set.Motion = sampleMotion(k, set, motionTurn)
			motionTurn++
			from := -10
			over.Motion = &doc.Motion{Prop: doc.MoveX, From: &from, Frequency: SpringPresets[0].Frequency, Damping: SpringPresets[0].Damping}
			to := 3
			if set.Motion.Prop == doc.MoveWidth || set.Motion.Prop == doc.MoveHeight {
				to = 1
			}
			keys = append(keys,
				&doc.Binding{ID: "k_" + k.Name + "_move", Name: "Move", Keys: []string{"f2"}, Help: "move", Action: doc.ActionAnimate, Target: set.ID, Verb: doc.AnimateToggle, Value: &to},
				&doc.Binding{ID: "k_" + k.Name + "_home", Name: "Move back", Keys: []string{"f3"}, Action: doc.ActionAnimate, Target: set.ID, Verb: doc.AnimateBack},
				&doc.Binding{ID: "e_" + k.Name + "_rest", Name: "Moved", Event: &doc.Event{Path: set.ID, Name: doc.EventRest, At: doc.RestAway}, Action: doc.ActionNone},
				&doc.Binding{ID: "e_" + k.Name + "_in", Name: "Slid in", Event: &doc.Event{Path: over.ID, Name: doc.EventRest}, Action: doc.ActionNone})
		}
		set, over, plain = inOwner(Builtin, set), inOwner(Builtin, over), inOwner(Builtin, plain)
		keys = append([]*doc.Binding{{ID: "k_" + k.Name + "_show", Name: "Show overlay", Keys: []string{"ctrl+o"}, Help: "overlay", Action: doc.ActionOverlay, Target: over.ID}}, keys...)
		d.Screens = append(d.Screens, &doc.Screen{
			ID:   "s_" + k.Name,
			Name: k.Label + " props",
			Root: &doc.Node{ID: "n_" + k.Name + "_root", Kind: "container",
				Props:    map[string]any{"width": map[string]any{"mode": Fill}, "height": map[string]any{"mode": Fill}, "gap": 1.0},
				Children: []*doc.Node{plain, set}},
			Overlays: []*doc.Node{over},
			Keys:     keys,
		})
	}
	return d
}

// sampleMotion is the motion of the props sample's block of a kind: its
// width, its height or its offset by turns, and a spring of the presets by
// turns, some appearing from somewhere.
func sampleMotion(k *Kind, n *doc.Node, turn int) *doc.Motion {
	preset := SpringPresets[turn%len(SpringPresets)]
	mo := &doc.Motion{Frequency: preset.Frequency, Damping: preset.Damping}
	fixed := func(axis string) bool {
		v, ok := n.Props[axis]
		if !ok {
			return k.has(axis) && (props{node: n, kind: k}).Size(axis).Mode == Fixed
		}
		s, _ := sizeOf(v)
		return s.Mode == Fixed
	}
	order := []string{doc.MoveWidth, doc.MoveHeight, doc.MoveX, doc.MoveY}
	for i := range order {
		axis := order[(turn+i)%len(order)]
		if axis == doc.MoveX || axis == doc.MoveY || fixed(axis) {
			mo.Prop = axis
			break
		}
	}
	if mo.Prop == doc.MoveX || mo.Prop == doc.MoveY {
		mo.Value = turn%3 - 1
	}
	if turn%2 == 0 {
		from := 2
		mo.From = &from
	}
	return mo
}

// motionTurn counts the blocks the props sample gives motion to.
var motionTurn int

// withTemplate gives a node of a kind that owns its parts the children of
// its kind's template, as the editor does when it adds one.
func withTemplate(reg *Registry, n *doc.Node) {
	k := reg.Kind(n.Kind)
	if !k.Owns || len(n.Children) > 0 {
		return
	}
	var build func(id string, ts []Template) []*doc.Node
	build = func(id string, ts []Template) []*doc.Node {
		var out []*doc.Node
		for i, t := range ts {
			c := &doc.Node{ID: fmt.Sprintf("%s_t%d", id, i), Kind: t.Kind, Props: map[string]any{}}
			for k, v := range t.Props {
				c.Props[k] = v
			}
			c.Children = build(c.ID, t.Children)
			if len(c.Children) == 0 {
				c.Children = build(c.ID, reg.Kind(t.Kind).Template)
			}
			out = append(out, c)
		}
		return out
	}
	n.Children = build(n.ID, k.Template)
}

// inOwner puts a part (a field, a group) in the owners it needs, each made
// from its template, and returns the outermost.
func inOwner(reg *Registry, n *doc.Node) *doc.Node {
	k := reg.Kind(n.Kind)
	for len(k.Parents) > 0 {
		owner := &doc.Node{ID: n.ID + "_in", Kind: k.Parents[0], Children: []*doc.Node{n}}
		n, k = owner, reg.Kind(owner.Kind)
	}
	return n
}

func TestPropsSampleIsCurrent(t *testing.T) {
	want, err := json.MarshalIndent(propsSample(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	const path = "testdata/samples/props.json"
	if *updateProps {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatal("testdata/samples/props.json is out of date: run go test ./core -run TestPropsSampleIsCurrent -update-props")
	}
}

// TestBehaviourProps opens and closes each overlay of the props sample,
// types into it and ticks its spinners.
func TestBehaviourProps(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := propsSample()
	var runs []run
	for _, s := range d.Screens {
		runs = append(runs, run{name: s.Name + " overlay", start: s.ID, events: seq(
			resize(90, 30), keys("ctrl+o"), typed("hi"), []Event{{Type: "tick"}}, keys("tab", "down"), wait(100), keys("f2"), wait(40), keys("ctrl+o"), typed("x"),
			wait(300), keys("f3", "ctrl+o"), wait(2000))})
	}
	// In a few cases, to spread the sessions.
	names, cases := runCases("screens", runs, 8)
	for i, c := range cases {
		shardRun(t, names[i], func(t *testing.T) {
			t.Parallel()
			checkRuns(t, d, c)
		})
	}
}
