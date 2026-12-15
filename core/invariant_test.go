package core

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/easel/core/doc"
)

// invariantSizes are the terminal sizes every screen is checked at.
var invariantSizes = [][2]int{{80, 24}, {120, 40}, {44, 14}, {20, 6}, {7, 3}, {1, 1}, {203, 61}}

func loadSamples(t *testing.T) map[string]*doc.Document {
	t.Helper()
	return loadDocs(t, "testdata/samples/*.json")
}

func loadDocs(t *testing.T, pattern string) map[string]*doc.Document {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	out := map[string]*doc.Document{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := doc.Parse(b)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = d
	}
	return out
}

// TestSamplesCoverEveryKind keeps the samples honest: every registered
// kind and every one of its props, every size mode, border and direction,
// every binding action at both levels and every kind of model appear in at
// least one sample, which the invariant then exports and runs.
func TestSamplesCoverEveryKind(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range loadSamples(t) {
		a := analyze(Builtin, d)
		visit := func(n *doc.Node) bool {
			seen["kind:"+n.Kind] = true
			k := Builtin.Kind(n.Kind)
			p := props{node: n, kind: k}
			for name := range n.Props {
				seen["prop:"+n.Kind+"."+name] = true
			}
			for _, axis := range []string{"width", "height"} {
				if k.has(axis) {
					seen["size:"+p.Size(axis).Mode] = true
				}
			}
			if k.has("border") {
				seen["border:"+p.String("border")] = true
			}
			if k.has("direction") {
				seen["direction:"+p.String("direction")] = true
			}
			return true
		}
		for _, b := range d.Keys {
			seen["app action:"+b.Action] = true
		}
		for _, s := range d.Screens {
			doc.Walk(s.Root, visit)
			for _, o := range s.Overlays {
				seen["overlay"] = true
				doc.Walk(o, visit)
			}
			for _, b := range s.Keys {
				seen["screen action:"+b.Action] = true
			}
			if len(s.Focus) > 0 {
				seen["focus order"] = true
			}
		}
		for _, c := range d.Components {
			doc.Walk(c.Root, visit)
			stateful, sized := a.compState(c.ID)
			seen[fmt.Sprintf("component stateful:%t sized:%t", stateful, sized)] = true
			if stateful {
				init, update := compMessages(a, c.Root)
				seen[fmt.Sprintf("component init:%t update:%t", init, update)] = true
			}
		}
	}
	want := []string{"overlay", "size:hug", "size:fixed", "size:fill", "direction:row", "direction:column", "focus order",
		"component stateful:false sized:false", "component stateful:true sized:false", "component stateful:true sized:true",
		// A component model has Init when a widget starts something, and
		// Update when one takes messages; widgets that start something
		// always take messages.
		"component init:true update:true", "component init:false update:true", "component init:false update:false"}
	for _, k := range Builtin.Kinds() {
		want = append(want, "kind:"+k.Name)
		for _, p := range k.Props {
			want = append(want, "prop:"+k.Name+"."+p.Name)
		}
	}
	for _, o := range borderOptions {
		want = append(want, "border:"+o.Value)
	}
	for _, a := range doc.Actions {
		if a != doc.ActionOverlay {
			want = append(want, "app action:"+a)
		}
		want = append(want, "screen action:"+a)
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("no sample uses %s", w)
		}
	}
}

// compMessages reports whether a component's model has Init and Update.
func compMessages(a *analysis, root *doc.Node) (init, update bool) {
	for _, n := range a.widgetNodes(root) {
		if n.Kind == "instance" {
			i, u := compMessages(a, a.doc.Component(instanceRef(n)).Root)
			init, update = init || i, update || u
			continue
		}
		k := a.reg.Kind(n.Kind)
		init = init || k.Widget.impl.initCmd(props{node: n, kind: k}) != ""
		update = update || k.Widget.impl.updates()
	}
	return init, update
}

// TestInvariant is the core promise of easel: for every sample document and
// a large random one, the generated Go project is gofmt-clean, passes go vet,
// builds, and each screen's View() returns, byte for byte, what the core
// renders for the canvas at the same terminal size.
func TestInvariant(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	docs := loadSamples(t)
	// Documents written to break the generator: names that clash with
	// generated identifiers, hostile text, odd roots and sizes.
	for name, d := range loadDocs(t, "testdata/adversarial/*.json") {
		docs["adversarial/"+name] = d
	}
	runs := map[string][]run{}
	g := &randomDoc{r: rand.New(rand.NewPCG(1, 2)), reg: Builtin}
	docs["random"] = g.doc(60)
	runs["random"] = g.randomRuns(docs["random"], 12)
	g2 := &randomDoc{r: rand.New(rand.NewPCG(7, 8)), reg: Builtin}
	docs["random-names"] = g2.doc(40)
	runs["random-names"] = g2.randomRuns(docs["random-names"], 12)
	for name, d := range docs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkInvariant(t, d, runs[name]...)
		})
	}
}

// run is a scripted session: the app starts on a screen and gets events
// one by one; after each, the generated program's View must equal the
// core's rendering of the same state.
type run struct {
	name   string
	start  string
	events []Event
}

// sizeRuns resizes each screen through every invariant size: the stage 1
// guarantee that the canvas is what the program shows.
func sizeRuns(d *doc.Document) []run {
	var out []run
	for _, s := range d.Screens {
		r := run{name: s.Name + " sizes", start: s.ID}
		for _, size := range invariantSizes {
			r.events = append(r.events, Event{Type: "resize", Width: size[0], Height: size[1]})
		}
		out = append(out, r)
	}
	return out
}

func checkInvariant(t *testing.T, d *doc.Document, extra ...run) {
	checkRuns(t, d, append(sizeRuns(d), extra...))
}

// checkRuns generates the project, checks gofmt, vet and build, and runs a
// test inside it that replays every run against the frames the core drew.
func checkRuns(t *testing.T, d *doc.Document, runs []run) {
	checkRunsWith(t, Builtin, d, runs)
}

// checkRunsWith is checkRuns with another registry, for tests of the
// harness itself.
func checkRunsWith(t *testing.T, reg *Registry, d *doc.Document, runs []run) {
	ex, err := Generate(reg, d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range ex.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	consts := map[string]string{}
	for _, s := range ex.Screens {
		consts[s.ID] = s.Const
	}
	var cases strings.Builder
	ticks := false
	// nextCode is the Go of a message a step's command must give.
	nextCode := func(m tea.Msg) string {
		switch m := m.(type) {
		case showScreenMsg:
			return "showScreenMsg{screen: " + consts[m.screen] + "}"
		case backMsg:
			return "backMsg{}"
		case tea.QuitMsg:
			return "tea.QuitMsg{}"
		}
		t.Fatalf("unexpected follow-up message %T", m)
		return ""
	}
	for _, r := range runs {
		app, err := NewApp(reg, d, r.start)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&cases, "\t{%q, %s, []easel_step{\n", r.name, consts[r.start])
		for _, ev := range r.events {
			msg, err := app.Msg(ev)
			if err != nil {
				t.Fatalf("%s: %v", r.name, err)
			}
			code, err := eventCode(reg, ev, ex)
			if err != nil {
				t.Fatalf("%s: %v", r.name, err)
			}
			ticks = ticks || ev.Type == "tick"
			next := app.Send(msg)
			if app.Crash != "" {
				// A widget panicked: the program must panic at this step too.
				fmt.Fprintf(&cases, "\t\t{msg: func(a app) tea.Msg { return %s }, crash: true},\n", code)
				break
			}
			res, err := app.Render()
			if err != nil {
				t.Fatal(err)
			}
			if next == nil {
				fmt.Fprintf(&cases, "\t\t{msg: func(a app) tea.Msg { return %s }, want: %s},\n", code, strconv.Quote(res.View))
				continue
			}
			// The step's command shows a screen, goes back or quits: the
			// program gets that message next.
			after := ""
			if _, quit := next.(tea.QuitMsg); !quit {
				app.Send(next)
				res2, err := app.Render()
				if err != nil {
					t.Fatal(err)
				}
				after = res2.View
			}
			fmt.Fprintf(&cases, "\t\t{msg: func(a app) tea.Msg { return %s }, want: %s, next: %s, after: %s},\n", code, strconv.Quote(res.View), nextCode(next), strconv.Quote(after))
			if app.Quit || next == (tea.QuitMsg{}) {
				break
			}
		}
		cases.WriteString("\t}},\n")
	}
	imports := "\t\"reflect\"\n\t\"testing\"\n\t\"time\"\n\n\ttea \"charm.land/bubbletea/v2\"\n"
	if ticks {
		for _, k := range tickKinds(reg) {
			imports += "\t" + strconv.Quote(k.Widget.Package) + "\n"
		}
	}
	harness := `package main

import (
` + imports + `)

type easel_step struct {
	msg   func(a app) tea.Msg
	want  string
	next  tea.Msg // the message the step's command gives, if it moves on
	after string  // the view once next is handled
	crash bool    // a widget panics on this step, in the core too
}

// easel_update runs Update and reports a panic.
func easel_update(m tea.Model, msg tea.Msg) (_ tea.Model, _ tea.Cmd, crashed bool) {
	defer func() {
		if recover() != nil {
			crashed = true
		}
	}()
	m, cmd := m.Update(msg)
	return m, cmd, false
}

var easel_runs = []struct {
	name  string
	start screenID
	steps []easel_step
}{
` + cases.String() + `}

// easel_quits reports whether a command quits right away: it runs it, and
// the commands of a batch or a sequence, waiting a moment for each.
// Commands that wait for a timer (spinner ticks, cursor blinks) are left
// to run.
func easel_quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	select {
	case msg := <-done:
		if _, ok := msg.(tea.QuitMsg); ok {
			return true
		}
		if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice {
			for i := range v.Len() {
				if c, ok := v.Index(i).Interface().(tea.Cmd); ok && easel_quits(c) {
					return true
				}
			}
		}
		return false
	case <-time.After(10 * time.Millisecond):
		return false
	}
}

// TestEaselBehaviour replays scripted sessions: after every message, View
// must equal what the easel core drew for the same state, and the program
// must quit exactly when the core did.
func TestEaselBehaviour(t *testing.T) {
	for _, r := range easel_runs {
		var m tea.Model = newApp(r.start)
	steps:
		for i, s := range r.steps {
			var cmd tea.Cmd
			var crashed bool
			m, cmd, crashed = easel_update(m, s.msg(m.(app)))
			if crashed != s.crash {
				t.Errorf("%s: step %d: the program panicked: %t, the core: %t", r.name, i+1, crashed, s.crash)
				break
			}
			if crashed {
				break
			}
			if s.next == nil {
				if easel_quits(cmd) {
					t.Errorf("%s: step %d quit, the core did not", r.name, i+1)
					break
				}
			} else if cmd == nil || cmd() != s.next {
				t.Errorf("%s: step %d should give %#v", r.name, i+1, s.next)
				break
			}
			if got := m.View().Content; got != s.want {
				t.Errorf("%s: step %d differs from the core:\ngot  %q\nwant %q", r.name, i+1, got, s.want)
				break
			}
			switch s.next.(type) {
			case nil:
			case tea.QuitMsg:
				break steps
			default:
				m, _ = m.Update(s.next)
				if got := m.View().Content; got != s.after {
					t.Errorf("%s: after step %d differs from the core:\ngot  %q\nwant %q", r.name, i+1, got, s.after)
					break steps
				}
			}
		}
	}
}
`
	formatted, err := format.Source([]byte(harness))
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "easel_invariant_test.go"), formatted, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	if out := run("gofmt", "-l", "."); strings.TrimSpace(out) != "" {
		t.Errorf("generated code is not gofmt-clean: %s", out)
	}
	run("go", "vet", "./...")
	run("go", "build", "-o", os.DevNull, ".")
	run("go", "test", "-count=1", ".")
}

// declaredNames returns every identifier an export declares at package
// level, every struct field and every method.
func declaredNames(t *testing.T, ex *Export) []string {
	t.Helper()
	out := globalNames(t, ex)
	fset := token.NewFileSet()
	for _, f := range ex.Files {
		if !strings.HasSuffix(f.Path, ".go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Path, f.Content, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n.Recv != nil {
					out = append(out, n.Name.Name)
				}
			case *ast.Field:
				for _, id := range n.Names {
					out = append(out, id.Name)
				}
			}
			return true
		})
	}
	sort.Strings(out)
	return out
}

// globalNames returns every package-level identifier an export declares.
func globalNames(t *testing.T, ex *Export) []string {
	t.Helper()
	var out []string
	fset := token.NewFileSet()
	for _, f := range ex.Files {
		if !strings.HasSuffix(f.Path, ".go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Path, f.Content, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					out = append(out, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							out = append(out, n.Name)
						}
					case *ast.TypeSpec:
						out = append(out, s.Name.Name)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// TestInvariantWithGeneratedNames names blocks after the package-level
// names the generator writes for the same document, numbered ones
// included, so that no block name can make a local variable shadow them.
func TestInvariantWithGeneratedNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	g := &randomDoc{r: rand.New(rand.NewPCG(11, 12)), reg: Builtin}
	d := g.doc(30)
	// Collide on purpose, so the generator numbers its globals: a block
	// "Header" in the component "Home" has the style homeHeaderStyle, and so
	// would the root of a screen "Home Header", which gets homeHeaderStyle2.
	j := 0
	for _, c := range d.Components {
		header := &doc.Node{ID: c.ID + "h", Kind: "text", Name: "Header", Props: map[string]any{"bold": true}}
		c.Root = &doc.Node{ID: c.ID + "r", Kind: "container", Props: map[string]any{"gap": 1.0}, Children: []*doc.Node{header, c.Root}}
		for range 2 {
			d.Screens[j].Name = c.Name + " Header"
			j++
		}
	}
	r := rand.New(rand.NewPCG(13, 14))
	// One round: renaming changes the names that are generated next.
	for round := range 1 {
		ex, err := Generate(Builtin, d)
		if err != nil {
			t.Fatal(err)
		}
		names := declaredNames(t, ex)
		// Key bindings and screens take the names too: bindings become key
		// map fields and handler methods, screens app fields.
		for _, b := range d.Keys {
			if r.IntN(2) == 0 {
				b.Name = names[r.IntN(len(names))]
			}
		}
		for _, s := range d.Screens {
			for _, b := range s.Keys {
				if r.IntN(2) == 0 {
					b.Name = names[r.IntN(len(names))]
				}
			}
			if r.IntN(5) == 0 {
				s.Name = names[r.IntN(len(names))]
			}
		}
		numbered := 0
		for _, n := range names {
			if c := n[len(n)-1]; c >= '0' && c <= '9' {
				numbered++
			}
		}
		if round == 0 && numbered == 0 {
			t.Fatal("no numbered package-level names to collide with")
		}
		// The dangerous names are the styles a function uses after it
		// declares a child's variable, such as the container's own style.
		// Name the first child after it; the container itself keeps its
		// name this round, so its style keeps that name too.
		renamed := map[*doc.Node]bool{}
		var rename func(n *doc.Node)
		rename = func(n *doc.Node) {
			if len(n.Children) > 0 && !renamed[n] && n.Children[0].Name != "Header" {
				if st := ex.styleOf[n.ID]; st != "" && r.IntN(4) > 0 {
					ch := n.Children[0]
					if ch.Kind == "text" && r.IntN(2) == 0 {
						ch.Name = ""
						ch.Props["text"] = st
					} else {
						ch.Name = st
					}
					renamed[ch] = true
				}
			}
			for _, ch := range n.Children[min(1, len(n.Children)):] {
				if !renamed[ch] && ch.Name != "Header" && r.IntN(4) == 0 {
					ch.Name = names[r.IntN(len(names))]
					renamed[ch] = true
				}
			}
			for _, ch := range n.Children {
				rename(ch)
			}
		}
		for _, s := range d.Screens {
			rename(s.Root)
			for _, o := range s.Overlays {
				rename(o)
			}
		}
		for _, c := range d.Components {
			rename(c.Root)
		}
	}
	checkInvariant(t, d, g.randomRuns(d, 8)...)
}
