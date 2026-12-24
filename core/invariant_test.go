package core

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/motion"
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
			if mo := n.Motion; mo != nil {
				seen["motion:"+mo.Prop] = true
				if mo.From != nil {
					seen["motion appears"] = true
				}
			}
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
				if o.Motion != nil {
					seen["motion overlay"] = true
				}
				doc.Walk(o, visit)
			}
			for _, b := range s.Keys {
				if b.Action == doc.ActionAnimate {
					seen["animate:"+b.Verb] = true
				}
				if b.Event != nil && b.Event.Name == doc.EventRest {
					seen["rest at:"+b.Event.At] = true
					seen["event action:"+b.Action] = true
					continue
				}
				if b.Action == doc.ActionWidget {
					n, _ := resolveWidget(Builtin, d, s, b.Target)
					seen["verb:"+n.Kind+"."+b.Verb] = true
				}
				if b.Event == nil {
					seen["screen action:"+b.Action] = true
					continue
				}
				n, _ := resolveWidget(Builtin, d, s, b.Event.Path)
				seen["event:"+n.Kind+"."+b.Event.Name] = true
				seen["event action:"+b.Action] = true
			}
			if len(s.Focus) > 0 {
				seen["focus order"] = true
			}
		}
		for _, c := range d.Components {
			doc.Walk(c.Root, visit)
			doc.Walk(c.Root, func(n *doc.Node) bool {
				if n.Motion != nil {
					seen["motion in component"] = true
				}
				return true
			})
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
		if k.Widget != nil {
			for _, ev := range k.Widget.Events {
				want = append(want, "event:"+k.Name+"."+ev.Name)
			}
			for _, v := range k.Widget.Verbs {
				want = append(want, "verb:"+k.Name+"."+v.Name)
			}
		}
		for _, p := range k.Props {
			want = append(want, "prop:"+k.Name+"."+p.Name)
		}
	}
	for _, o := range borderOptions {
		want = append(want, "border:"+o.Value)
	}
	for _, a := range doc.Actions {
		if a != doc.ActionOverlay && a != doc.ActionWidget && a != doc.ActionAnimate {
			want = append(want, "app action:"+a)
		}
		want = append(want, "screen action:"+a, "event action:"+a)
	}
	want = append(want, "motion appears", "motion overlay", "motion in component")
	for _, p := range []string{doc.MoveX, doc.MoveY, doc.MoveWidth, doc.MoveHeight} {
		want = append(want, "motion:"+p)
	}
	for _, v := range doc.AnimateVerbs {
		want = append(want, "animate:"+v)
	}
	for _, at := range []string{"", doc.RestHome, doc.RestAway} {
		want = append(want, "rest at:"+at)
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

// TestInvariant is the core promise of parfait: for every sample document and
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
		// The random documents' sessions in a few cases, to spread them.
		names, cases := runCases(name, append(sizeRuns(d), runs[name]...), 20)
		for i, c := range cases {
			shardRun(t, names[i], func(t *testing.T) {
				t.Parallel()
				checkRuns(t, d, c)
			})
		}
	}
}

// run is a scripted session: the app starts on a screen and gets events
// one by one; after each, the generated program's View must equal the
// core's rendering of the same state.
type run struct {
	name   string
	start  string
	events []Event
	// hold, when set, tells for each reply a widget's command gives (see
	// routed) how many inputs pass before it arrives: Bubble Tea runs
	// commands in goroutines, so a reply can come after the keys that
	// follow it. Other messages that answer at once arrive in order.
	hold func() int
	// stats, when set, counts the replies the run's widgets gave and those
	// held past an input, so that a sweep can tell it really tested them.
	stats *replyStats
	// forms, when set, counts what the run's forms went through.
	forms *formStats
	// nodraw, when set, tells for each message whether the core skips its
	// frame (see deliver).
	nodraw func() bool
	// motion, when set, counts what the run's springs went through.
	motion *motionStats
	// longWaits are the places of the events that are the sweep's rare
	// long waits (see TestInvariantSeeds).
	longWaits map[int]bool
	// reverse delivers the messages of the bindings of an event that runs
	// several last binding first, on both sides (see inBothOrders), and
	// order, when set, collects the frame after each event, to compare
	// with the run's twin in the other order; reordered, when set, counts
	// the messages it delivered before one that came earlier in order, and
	// several the events that ran several bindings.
	reverse            bool
	order              *orderCheck
	reordered, several *atomic.Int64
}

// drawSome skips a frame in four, at random.
func drawSome(seed uint64) func() bool {
	r := rand.New(rand.NewPCG(seed, seed^0x51ed27))
	return func() bool { return r.IntN(4) == 0 }
}

// formStats counts what forms went through: forms completed and aborted,
// checks that failed (an error shown), and fields that took the focus.
type formStats struct{ completed, aborted, errors, visits atomic.Int64 }

// watchForms returns a function that, called after each message, counts
// in st what the app's forms went through since the last call.
func watchForms(app *App, st *formStats) func() {
	type seen struct {
		state  huh.FormState
		field  huh.Field
		errors bool
	}
	last := map[*huh.Form]seen{}
	return func() {
		if st == nil {
			return
		}
		var walk func(m *modelState)
		walk = func(m *modelState) {
			for _, n := range m.order {
				if p, ok := m.parts[n.ID]; ok {
					walk(p)
					continue
				}
				if n.Kind != "form" {
					continue
				}
				f := valueOf[formState](m.widgets[n.ID]).form
				now := seen{state: f.State, field: f.GetFocusedField(), errors: len(f.Errors()) > 0}
				was, ok := last[f]
				if !ok {
					was = seen{field: now.field}
				}
				if now.state != was.state {
					switch now.state {
					case huh.StateCompleted:
						st.completed.Add(1)
					case huh.StateAborted:
						st.aborted.Add(1)
					}
				}
				if now.errors && !was.errors {
					st.errors.Add(1)
				}
				if now.field != was.field {
					st.visits.Add(1)
				}
				last[f] = now
			}
		}
		for _, s := range app.screens {
			walk(s.model)
		}
	}
}

// replyStats counts replies, for runs that share it.
type replyStats struct{ replies, held atomic.Int64 }

// holdAll holds every reply past n inputs.
func holdAll(n int) func() int { return func() int { return n } }

// holdSome holds replies past up to three inputs, at random.
func holdSome(seed uint64) func() int {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	return func() int { return r.IntN(4) }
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
	checkRunsLint(t, reg, d, runs, true)
}

// checkRunsLint is checkRunsWith that runs golangci-lint on the export only
// when lint is set: the seed sweep lints one seed in eight by default, to
// keep it fast.
func checkRunsLint(t *testing.T, reg *Registry, d *doc.Document, runs []run, lint bool) {
	done := stepTimer(t, "generate")
	ex, err := Generate(reg, d)
	done()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if keep := os.Getenv("PARFAIT_KEEP"); keep != "" {
		// PARFAIT_KEEP=<dir> keeps the generated project there, to read it.
		dir = filepath.Join(keep, strings.ReplaceAll(t.Name(), "/", "_"))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range ex.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The sample files of the file pickers, which the core reads from disk
	// here and the program in the directory it runs in.
	files := analyze(reg, d).samples()
	samples := t.TempDir()
	if err := files.write(samples); err != nil {
		t.Fatal(err)
	}
	done = stepTimer(t, "sessions in the core")
	sessions, msgs, made := simulate(t, reg, d, ex, runs, samples)
	for _, r := range runs {
		if r.reverse && r.order != nil {
			compareOrders(t, r.name, r.events, r.order.frames[0], r.order.frames[1])
		}
	}
	sessionsJSON, err := json.Marshal(sessions)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "testdata", "parfait_sessions.json"), sessionsJSON, 0o644); err != nil {
		t.Fatal(err)
	}
	var counts []string
	for _, n := range made {
		counts = append(counts, strconv.Itoa(n))
	}
	shape := strings.Join(counts, ", ")
	var msgCode strings.Builder
	for _, c := range msgs {
		fmt.Fprintf(&msgCode, "\tfunc(a app) tea.Msg { return %s },\n", c)
	}
	var screenCode strings.Builder
	for _, sc := range ex.Screens {
		fmt.Fprintf(&screenCode, "\t%q: %s,\n", sc.Const, sc.Const)
	}
	done()
	var fileList strings.Builder
	for _, f := range files.sampleList() {
		fmt.Fprintf(&fileList, "\t{%q, %d},\n", f.path, f.size)
	}
	// The program's own commands answer at once.
	ownKinds := ""
	if ex.decls["showScreen"] != "" {
		ownKinds += "\n\tif ptr == reflect.ValueOf(showScreen(0)).Pointer() {\n\t\treturn \"\", 1\n\t}"
	}
	if ex.decls["goBack"] != "" {
		ownKinds += "\n\tif ptr == reflect.ValueOf(goBack).Pointer() {\n\t\treturn \"\", 1\n\t}"
	}
	if ex.decls["started"] != "" {
		ownKinds += "\n\tif ptr == reflect.ValueOf(started).Pointer() {\n\t\treturn \"\", 1\n\t}"
	}
	// A routed command (replyTo) answers at once when the command it wraps
	// does: a method value holds its receiver after its code pointer.
	routedKind := ""
	if routed := ex.decls["routed"]; routed != "" {
		routedKind = `
	if ptr == reflect.ValueOf(` + routed + `{}.run).Pointer() {
		r := (*struct {
			fn uintptr
			r  ` + routed + `
		})(*(*unsafe.Pointer)(unsafe.Pointer(&cmd))).r
		return parfait_kind(r.cmd)
	}`
	}
	var kinds strings.Builder
	for _, c := range commandKinds {
		fmt.Fprintf(&kinds, "\t{%q, %d},\n", c.name, c.kind)
	}
	clock := ""
	if usesGlamour(ex) {
		clock = `
// Glamour's code highlighter keeps a clock for its regexp timeouts in a
// goroutine of its own: start it here, outside the fake clock's bubble, and
// keep it running, or it would outlive the test inside the bubble.
func init() {
	r := regexp2.MustCompile("x", 0)
	r.MatchTimeout = time.Duration(1 << 62)
	_, _ = r.MatchString("x")
}
`
	}
	harness := clock + `type parfait_step struct {
	msg    func(a app) tea.Msg // the message of an event; nil for one a command gave
	time   time.Duration       // when it comes, since the program started
	typ    string              // the type of the message a command gave
	at     int                 // its place among those the program still has
	held   int                 // 1 + the place of the held command it comes from, in the order the program held them; 0 for none
	ready  []int               // the places of the held commands due by then (with held)
	want   string              // the view once the message is handled
	mouse  bool                // the view turns the mouse on (the screen shown scrolls)
	nodraw bool                // the core did not draw this frame: View runs, unchecked
	quit   bool                // the core quit on this message
	crash  bool                // a widget panics on this message, in the core too
}

// parfait_update runs Update and reports a panic.
func parfait_update(m tea.Model, msg tea.Msg) (_ tea.Model, _ tea.Cmd, crashed bool) {
	defer func() {
		if recover() != nil {
			crashed = true
		}
	}()
	m, cmd := m.Update(msg)
	return m, cmd, false
}

// parfait_msgs make the messages of the sessions' events, each once.
var parfait_msgs = []func(a app) tea.Msg{
` + msgCode.String() + `}

// parfait_screens are the screens by the name of their constant.
var parfait_screens = map[string]screenID{
` + screenCode.String() + `}

type parfait_run struct {
	name  string
	start screenID
	first string // the frame before any message
	steps []parfait_step
}

// parfait_shape is how many steps each run has, as the test was generated.
var parfait_shape = []int{` + shape + `}

// parfait_runs are the sessions the core played, read from
// testdata/parfait_sessions.json: as data, the test compiles to little,
// which the build cache keeps for every export. A message and a frame are
// 1 + their place in parfait_msgs and frames, 0 for none.
var parfait_runs = func() []parfait_run {
	data, err := os.ReadFile("testdata/parfait_sessions.json")
	if err != nil {
		panic(err)
	}
	var in struct {
		Frames []string
		Runs   []struct {
			Name, Start string
			First       int
			Steps       []struct {
				Msg, Want, At, Held          int
				Time                         time.Duration
				Typ                          string
				Ready                        []int
				Mouse, Nodraw, Quit, Crash bool
			}
		}
	}
	// Every field of the file is one this test reads, and it holds the
	// runs and steps this test was generated with: a file this test cannot
	// read whole fails it instead of passing with nothing compared.
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		panic(fmt.Sprintf("testdata/parfait_sessions.json: %v", err))
	}
	if len(in.Runs) == 0 || len(in.Runs) != len(parfait_shape) {
		panic(fmt.Sprintf("testdata/parfait_sessions.json holds %d runs, the test was generated with %d", len(in.Runs), len(parfait_shape)))
	}
	for i, r := range in.Runs {
		if len(r.Steps) != parfait_shape[i] {
			panic(fmt.Sprintf("testdata/parfait_sessions.json: run %q holds %d steps, the test was generated with %d", r.Name, len(r.Steps), parfait_shape[i]))
		}
	}
	var out []parfait_run
	for _, r := range in.Runs {
		run := parfait_run{name: r.Name, start: parfait_screens[r.Start], first: in.Frames[r.First]}
		for _, s := range r.Steps {
			st := parfait_step{time: s.Time, typ: s.Typ, at: s.At, held: s.Held, ready: s.Ready, mouse: s.Mouse, nodraw: s.Nodraw, quit: s.Quit, crash: s.Crash}
			if s.Msg > 0 {
				st.msg = parfait_msgs[s.Msg-1]
			}
			if s.Want > 0 {
				st.want = in.Frames[s.Want-1]
			}
			run.steps = append(run.steps, st)
		}
		out = append(out, run)
	}
	return out
}()

// parfait_files are the sample files of the file pickers: directories end
// with a slash.
var parfait_files = []struct {
	path string
	size int64
}{
` + fileList.String() + `}

// parfait_commands classify commands by the name of their function, as the
// parfait core does: 1 answers at once, 2 waits for time and is left out (a
// cursor blink), 3 reads the environment, 4 reads a directory, 5 hands the
// terminal to another program (which no export may do), 6 waits for time
// with tea.Tick and is held.
var parfait_commands = []struct {
	name string
	kind int
}{
` + kinds.String() + `}

func parfait_kind(cmd tea.Cmd) (string, int) {
	ptr := reflect.ValueOf(cmd).Pointer()` + ownKinds + routedKind + `
	name := runtime.FuncForPC(ptr).Name()
	for _, c := range parfait_commands {
		if name == c.name || (c.name[len(c.name)-1] == '.' || c.name[len(c.name)-1] == '[') && len(name) > len(c.name) && name[:len(c.name)] == c.name {
			return name, c.kind
		}
	}
	return name, 0
}

// parfait_program is a program run as Bubble Tea runs it, on the fake clock.
type parfait_program struct {
	t *testing.T
	// held are the commands that wait for time, each running in a goroutine
	// of its own since it was given, as Bubble Tea runs commands: the
	// message it gives arrives on its channel once its timer fires.
	held      []chan tea.Msg
	delivered []bool
}

// expand runs the commands that answer at once, flattening batches and
// sequences, and appends their messages to out, as the parfait core's
// executor does; it starts those that wait for time with tea.Tick, and
// leaves out a cursor blink and those that read the environment.
func (p *parfait_program) expand(cmd tea.Cmd, out []tea.Msg) []tea.Msg {
	if cmd == nil {
		return out
	}
	name, kind := parfait_kind(cmd)
	switch kind {
	case 1, 4:
	case 2, 3:
		return out
	case 6:
		ch := make(chan tea.Msg, 1)
		go func() { ch <- cmd() }()
		p.held = append(p.held, ch)
		p.delivered = append(p.delivered, false)
		return out
	case 5:
		p.t.Fatalf("the program hands the terminal to another program (%s): its callback's message would reach every widget, and parfait cannot show it", name)
	default:
		p.t.Fatalf("the program returned a command parfait does not know: %s", name)
	}
	msg := cmd()
	if msg == nil {
		return out
	}
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
		for i := range v.Len() {
			c, _ := v.Index(i).Interface().(tea.Cmd)
			out = p.expand(c, out)
		}
		return out
	}
	return append(out, msg)
}

// due lists the held commands whose message arrived and was not handled
// yet: their timers fired.
func (p *parfait_program) due() []int {
	synctest.Wait()
	var out []int
	for i, ch := range p.held {
		if !p.delivered[i] && len(ch) > 0 {
			out = append(out, i)
		}
	}
	return out
}

// TestParfaitBehaviour replays scripted sessions: after every message, View
// must equal what the parfait core drew for the same state; the messages the
// program's commands give must be those the core handled, in the same
// order; the commands that wait for time must come due exactly when the
// core's did; and the program must quit exactly when the core did. Time is
// a fake clock that moves only when the core's did.
func TestParfaitBehaviour(t *testing.T) {
	// The program runs in a directory of its own, which holds the sample
	// files of its file pickers.
	{
		dir := t.TempDir()
		for _, f := range parfait_files {
			p := dir + "/" + f.path
			if f.path[len(f.path)-1] == '/' {
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Chmod(p, 0o755); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if err := os.MkdirAll(path.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(p, f.size); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(p, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		// Not t.Chdir: the runs below are parallel subtests.
		wd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir(dir); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chdir(wd) })
	}
	// The runs play side by side, each on a fake clock of its own.
	for _, r := range parfait_runs {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
			p := &parfait_program{t: t}
			began := time.Now()
			until := func(d time.Duration) {
				if lag := began.Add(d).Sub(time.Now()); lag > 0 {
					time.Sleep(lag)
				}
			}
			var m tea.Model = newApp(r.start)
			// Bubble Tea draws the first frame before any message, Init's
			// included: the model as made must draw what the core does.
			if got := m.View().Content; got != r.first {
				t.Errorf("%s: the first frame, before any message, differs from the core:\ngot  %q\nwant %q", r.name, got, r.first)
				return
			}
			queue := p.expand(m.Init(), nil)
			done := false
		steps:
			for i, s := range r.steps {
				var msg tea.Msg
				switch {
				case s.held > 0:
					// A command that waits for time comes due: not a moment
					// before the core's, and with those the core had due then.
					if began.Add(s.time - 1).After(time.Now()) {
						until(s.time - 1)
						if due := p.due(); len(due) > 0 {
							t.Errorf("%s: step %d: commands %v of the program came due before %v, when the core's did", r.name, i+1, due, s.time)
							break steps
						}
					}
					until(s.time)
					if due := p.due(); fmt.Sprint(due) != fmt.Sprint(s.ready) {
						t.Errorf("%s: step %d: at %v the program's commands %v were due, the core's %v", r.name, i+1, s.time, due, s.ready)
						break steps
					}
					h := s.held - 1
					msg = <-p.held[h]
					p.delivered[h] = true
					if got := fmt.Sprintf("%T", msg); got != s.typ {
						t.Errorf("%s: step %d: the program's held command gave a %s, the core's a %s", r.name, i+1, got, s.typ)
						break steps
					}
				case s.msg != nil:
					until(s.time)
					if due := p.due(); len(due) > 0 {
						t.Errorf("%s: step %d: commands %v of the program came due before %v, the core's later", r.name, i+1, due, s.time)
						break steps
					}
					msg = s.msg(m.(app))
				default:
					if s.at >= len(queue) {
						t.Errorf("%s: step %d: the core handled a %s that the program's commands did not give", r.name, i+1, s.typ)
						break steps
					}
					msg = queue[s.at]
					queue = append(queue[:s.at:s.at], queue[s.at+1:]...)
					if got := fmt.Sprintf("%T", msg); got != s.typ {
						t.Errorf("%s: step %d: the program's commands gave a %s, the core's a %s", r.name, i+1, got, s.typ)
						break steps
					}
				}
				if _, quit := msg.(tea.QuitMsg); quit || s.quit {
					if quit != s.quit {
						t.Errorf("%s: step %d: the program quit: %t, the core: %t", r.name, i+1, quit, s.quit)
					}
					// The program stops here: what its commands still had to
					// give never arrives.
					queue = nil
					done = true
					break steps
				}
				var cmd tea.Cmd
				var crashed bool
				m, cmd, crashed = parfait_update(m, msg)
				if crashed != s.crash {
					t.Errorf("%s: step %d: the program panicked: %t, the core: %t", r.name, i+1, crashed, s.crash)
					break
				}
				if crashed {
					queue = nil
					done = true
					break
				}
				queue = p.expand(cmd, queue)
				v := m.View()
				if got := v.Content; !s.nodraw && got != s.want {
					t.Errorf("%s: step %d differs from the core:\ngot  %q\nwant %q", r.name, i+1, got, s.want)
					break
				}
				if got := v.MouseMode != tea.MouseModeNone; got != s.mouse {
					t.Errorf("%s: step %d: the program has the mouse: %t, the core: %t", r.name, i+1, got, s.mouse)
					break
				}
				done = i == len(r.steps)-1
			}
			if done && len(queue) > 0 {
				t.Errorf("%s: after the last step the program still has a %T to handle; the core had none", r.name, queue[0])
			}
			// The program has stopped: its commands that wait for time end
			// as their timers fire, and nothing handles what they give.
			for i, ch := range p.held {
				if !p.delivered[i] {
					<-ch
				}
			}
			})
		})
	}
}
`
	formatted, err := format.Source([]byte(harnessFile(t, harness)))
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "parfait_invariant_test.go"), formatted, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) string {
		defer stepTimer(t, name+" "+args[0])()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = exportEnv(t, "GOWORK=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local")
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
	// go test builds the program with its tests: it fails as go build
	// would, and a go build of its own took a seed's time for nothing.
	run("go", "test", "-count=1", ".")
	checkExportTools(t, ex, lint)
}

// checkExportTools checks what a developer may run on an export: go mod
// tidy changes nothing (go.mod and go.sum list what it imports), and
// golangci-lint with its default linters reports nothing. PARFAIT_LINT=1
// (set in CI) makes a missing golangci-lint an error.
func checkExportTools(t *testing.T, ex *Export, lint bool) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range ex.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tool := func(name string, args ...string) {
		defer stepTimer(t, name+" "+args[0])()
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = exportEnv(t, "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
	}
	tool("go", "mod", "tidy", "-diff")
	checkCommentNames(t, ex)
	// Reply addresses are constants on both sides: a string literal in a
	// wrap or a takeReply case could drift from the other side.
	if ex.decls["routed"] != "" {
		for _, f := range ex.Files {
			if !strings.HasSuffix(f.Path, ".go") || strings.HasSuffix(f.Path, "_test.go") {
				continue
			}
			literal := replyCaseLiteral(f.Content)
			for _, wrap := range []string{"replyTo", "replyFrom", "replyThrough"} {
				if name := ex.decls[wrap]; name != "" && strings.Contains(f.Content, name+`("`) {
					literal = true
				}
			}
			if literal {
				t.Errorf("%s: a reply address is a string literal, not a constant", f.Path)
			}
		}
	}
	if !lint {
		return
	}
	if _, err := exec.LookPath("golangci-lint"); err != nil {
		if os.Getenv("PARFAIT_LINT") != "" {
			t.Fatal("golangci-lint is not installed")
		}
		return
	}
	tool("golangci-lint", "run", "--no-config", "--allow-parallel-runners", "./...")
}

// usesGlamour reports whether an export imports Glamour.
func usesGlamour(ex *Export) bool {
	for _, f := range ex.Files {
		if strings.Contains(f.Content, `"charm.land/glamour/v2"`) {
			return true
		}
	}
	return false
}

// harnessPackages are the packages the generated test can use, by name.
var harnessPackages = map[string]string{
	"bytes": "bytes", "fmt": "fmt", "json": "encoding/json", "os": "os", "path": "path", "reflect": "reflect", "runtime": "runtime", "testing": "testing",
	"synctest": "testing/synctest", "time": "time", "unsafe": "unsafe", "tea": "charm.land/bubbletea/v2", "regexp2": "github.com/dlclark/regexp2",
	"spinner": "charm.land/bubbles/v2/spinner", "timer": "charm.land/bubbles/v2/timer", "stopwatch": "charm.land/bubbles/v2/stopwatch",
}

// harnessFile adds to the generated test the imports its finished code
// uses, read from its syntax as the export's files are: a package is
// imported when a selector names it, never because its name appears in a
// string or a field.
func harnessFile(t *testing.T, code string) string {
	f, err := parser.ParseFile(token.NewFileSet(), "", "package main\n\n"+code, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && harnessPackages[id.Name] != "" {
				used[id.Name] = true
			}
		}
		return true
	})
	var paths []string
	for name := range used {
		p := harnessPackages[name]
		if !strings.HasSuffix(p, "/"+name) && p != name && !strings.HasSuffix(p, "/"+name+"/v2") {
			p = name + " " + strconv.Quote(p)
		} else {
			p = strconv.Quote(p)
		}
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return "package main\n\nimport (\n\t" + strings.Join(paths, "\n\t") + "\n)\n\n" + code
}

// typeName is the type of a message as the generated program writes it
// (fmt's %T): the core's own messages stand for the program's.
func typeName(app *App, ex *Export, msg tea.Msg) string {
	switch m := msg.(type) {
	case replyMsg:
		return "main." + ex.decls["reply"]
	case readRequest:
		if app.files.answer(m).(pickerDirMsg).err != nil {
			return "filepicker.errorMsg"
		}
		return "filepicker.readDirMsg"
	case showScreenMsg:
		return "main.showScreenMsg"
	case backMsg:
		return "main.backMsg"
	case frameMsg:
		return "main.frameMsg"
	case startedMsg:
		return "main.startedMsg"
	}
	return fmt.Sprintf("%T", msg)
}

// simulate runs every session on the core's runtime, on a fake clock, and
// writes the steps of the generated test: after the app starts and after
// each event's message, every message the commands lead to, with the frame
// after each; when time passes, every held command that comes due, at its
// time. It returns the steps.
func simulate(t *testing.T, reg *Registry, d *doc.Document, ex *Export, runs []run, samples string) (*sessionData, []string, []int) {
	// The sessions as data: the generated test reads them from a file
	// (testdata/parfait_sessions.json) instead of holding them in its code,
	// which the build cache would keep for every export. Frames and the
	// Go of messages are kept once each.
	out := &sessionData{Runs: make([]sessionRun, len(runs))}
	// How many steps each run made, counted as they are made: the shape the
	// generated test checks the file against.
	made := make([]int, len(runs))
	// The runs play side by side, each on a fake clock of its own: what
	// they share is kept under mu.
	var mu sync.Mutex
	frameAt := map[string]int{}
	frame := func(v string) int {
		mu.Lock()
		defer mu.Unlock()
		i, ok := frameAt[v]
		if !ok {
			out.Frames = append(out.Frames, v)
			i = len(out.Frames)
			frameAt[v] = i
		}
		return i
	}
	var msgs []string
	msgAt := map[string]int{}
	msgOf := func(code string) int {
		mu.Lock()
		defer mu.Unlock()
		i, ok := msgAt[code]
		if !ok {
			msgs = append(msgs, code)
			i = len(msgs)
			msgAt[code] = i
		}
		return i
	}
	consts := map[string]string{}
	for _, s := range ex.Screens {
		consts[s.ID] = s.Const
	}
	play := func(t *testing.T, ri int, r run) {
		{
			app, err := NewApp(reg, d, r.start, WithFiles(samples))
			if err != nil {
				t.Fatal(err)
			}
			app.a.reverse = r.reverse
			began := time.Now()
			// Bubble Tea draws a first frame before the program handles
			// any message, its Init's included.
			first, err := app.Render(nil)
			if err != nil {
				t.Fatal(err)
			}
			out.Runs[ri] = sessionRun{Name: r.name, Start: consts[r.start], First: frame(first.View) - 1}
			steps := &out.Runs[ri].Steps
			stopped := false
			ending := false
			watch := watchForms(app, r.forms)
			// inWait is set while one of the sweep's long waits passes.
			inWait := false
			mwatch := watchMotion(app, r.motion, &inWait)
			// The messages the commands gave, in the order they were given:
			// wait is how many more inputs pass before a held reply arrives.
			type pending struct {
				msg  tea.Msg
				wait int
			}
			var queue []pending
			add := func(cmd tea.Cmd) {
				for _, m := range app.expand(cmd, nil) {
					p := pending{msg: m}
					if _, reply := untag(m).(replyMsg); reply && r.hold != nil && !ending {
						p.wait = r.hold()
					}
					if _, reply := untag(m).(replyMsg); reply && r.stats != nil {
						r.stats.replies.Add(1)
						if p.wait > 0 {
							r.stats.held.Add(1)
						}
					}
					queue = append(queue, p)
				}
			}
			// The fake clock follows the app's: what reads the time (a
			// stopwatch) reads the same on both sides.
			align := func() {
				if lag := time.Until(began.Add(app.Now())); lag > 0 {
					time.Sleep(lag)
				}
			}
			// deliver handles one message and writes its step: code is the Go
			// of an event's message, "" for one a command gave, which is the
			// one at place at among those the program still has; held is the
			// place of a held command that came due among those the program
			// held (-1 for none), and ready those held that are due by then.
			last := first.View // the frame last drawn
			deliver := func(msg tea.Msg, code string, at, held int, ready []int) {
				st := sessionStep{Typ: typeName(app, ex, msg), At: at, Time: app.Now()}
				if code != "" {
					st.Typ, st.At = "", 0
					st.Msg = msgOf(code)
				}
				if held >= 0 {
					st.At, st.Held, st.Ready = 0, held+1, ready
				}
				made[ri]++
				defer func() { *steps = append(*steps, st) }()
				if _, quit := msg.(tea.QuitMsg); quit {
					app.Send(msg)
					st.Quit = true
					stopped = true
					return
				}
				if r.motion != nil && st.Typ == "timer.TimeoutMsg" {
					r.motion.timeouts.Add(1)
					if inWait {
						r.motion.waitTimeouts.Add(1)
					}
				}
				severalBefore := app.a.several
				cmd := app.Send(msg)
				watch()
				mwatch()
				if r.motion != nil {
					r.motion.several.Add(int64(app.a.several - severalBefore))
				}
				if r.several != nil {
					r.several.Add(int64(app.a.several - severalBefore))
				}
				if app.Crash != "" {
					st.Crash = true
					stopped = true
					return
				}
				if len(app.Unknown) > 0 {
					t.Fatalf("%s: the core met commands it does not know: %v", r.name, app.Unknown)
				}
				st.Mouse = app.Mouse()
				if r.nodraw != nil && r.nodraw() {
					// A frame the terminal never drew (Bubble Tea draws at most
					// one per tick, whatever came in between): the core does not
					// draw it, the program does without comparing. What View
					// changes in the widgets (Huh's) must not show later.
					st.Nodraw = true
					add(cmd)
					return
				}
				res, err := app.Render(nil)
				if err != nil {
					t.Fatal(err)
				}
				st.Want = frame(res.View)
				last = res.View
				add(cmd)
			}
			// settled keeps the frame once an event's messages are all
			// handled, for a run compared with its twin in the other order.
			settled := func() {
				if r.order == nil {
					return
				}
				f := last
				if app.Quit {
					f = "quit"
				} else if app.Crash != "" {
					f = "crash: " + app.Crash
				}
				side := 0
				if r.reverse {
					side = 1
				}
				r.order.frames[side] = append(r.order.frames[side], f)
			}
			// drain delivers the messages that are due, in order.
			drain := func() {
				for n := 0; !stopped; n++ {
					if n > maxFollowUps {
						t.Fatalf("%s: the commands never stop answering", r.name)
					}
					at := -1
					for i, p := range queue {
						if p.wait == 0 {
							at = i
							break
						}
					}
					if at < 0 {
						return
					}
					// In a run that reverses them, the messages of an
					// event's bindings go last binding first (see pick).
					msgs := make([]tea.Msg, len(queue))
					for j, p := range queue {
						msgs[j] = p.msg
					}
					if next := pick(msgs, at, func(j int) bool { return queue[j].wait == 0 }); next != at {
						if r.reordered != nil {
							r.reordered.Add(1)
						}
						at = next
					}
					msg := untag(queue[at].msg)
					queue = append(queue[:at:at], queue[at+1:]...)
					deliver(msg, "", at, -1, nil)
				}
			}
			// pass lets an input pass: held replies come nearer.
			pass := func() {
				for j := range queue {
					if queue[j].wait > 0 {
						queue[j].wait--
					}
				}
			}
			// advance lets time pass on the app's clock: the held commands
			// that come due on the way run, in order, each at its time.
			advance := func(by time.Duration) {
				end := app.Now() + by
				for n := 0; !stopped; n++ {
					h := app.nextHeld()
					if h == nil || h.due > end {
						break
					}
					if n > maxAdvanced {
						t.Fatalf("%s: time never stops bringing commands", r.name)
					}
					var ready []int
					for _, x := range app.held {
						if x.due <= h.due {
							ready = append(ready, x.seq)
						}
					}
					sort.Ints(ready)
					seq := h.seq
					app.now = h.due
					align()
					msg, _ := app.DeliverNext()
					pass()
					if r.motion != nil {
						r.motion.frames.Add(1)
					}
					deliver(msg, "", 0, seq, ready)
					drain()
				}
				if !stopped {
					app.now = end
				}
			}
			add(app.Init())
			drain()
			for i, ev := range r.events {
				if stopped {
					break
				}
				if ev.Type == "time" || ev.Type == "tick" {
					if _, err := app.Msgs(ev); err != nil {
						t.Fatalf("%s: %v", r.name, err)
					}
					inWait = r.longWaits[i]
					advance(app.Wait(ev))
					inWait = false
					settled()
					continue
				}
				msgs, err := app.Msgs(ev)
				if err != nil {
					t.Fatalf("%s: %v", r.name, err)
				}
				codes, err := eventCodes(ev)
				if err != nil {
					t.Fatalf("%s: %v", r.name, err)
				}
				align()
				for i, msg := range msgs {
					if stopped {
						break
					}
					pass()
					deliver(msg, codes[i], 0, -1, nil)
					drain()
				}
				settled()
			}
			// At the end, what is still held arrives, and what it leads to
			// (a form's move to the next field gives the move to the next
			// group) is not held any more: no input comes after it. Commands
			// that wait for time stay held: the program stops before them.
			ending = true
			for j := range queue {
				queue[j].wait = 0
			}
			drain()
		}
	}
	t.Run("sessions", func(t *testing.T) {
		for ri, r := range runs {
			t.Run(r.name, func(t *testing.T) {
				t.Parallel()
				synctest.Test(t, func(t *testing.T) { play(t, ri, r) })
			})
		}
	})
	return out, msgs, made
}

// sessionData are the sessions the core played, for the generated test
// (see parfait_runs there).
type sessionData struct {
	Frames []string
	Runs   []sessionRun
}

type sessionRun struct {
	Name, Start string
	First       int // the frame before any message (a place in Frames)
	Steps       []sessionStep
}

type sessionStep struct {
	Msg   int           `json:",omitempty"` // 1 + the place of the event's message in parfait_msgs
	Want  int           `json:",omitempty"` // 1 + the place of the frame in Frames
	At    int           `json:",omitempty"`
	Held  int           `json:",omitempty"`
	Time  time.Duration `json:",omitempty"`
	Typ   string        `json:",omitempty"`
	Ready []int         `json:",omitempty"`
	Mouse bool          `json:",omitempty"`

	Nodraw, Quit, Crash bool `json:",omitempty"`
}

// TestHarnessImportsFromSyntax: the generated test imports a package when
// its code uses it, not when a field or a string has its name (a stopwatch
// field named spinner).
func TestHarnessImportsFromSyntax(t *testing.T) {
	got := harnessFile(t, "var _ = func(a struct{ spinner struct{ ID func() int } }) any { return \"spinner.TickMsg\" + time.Second.String() }")
	if strings.Contains(got, "bubbles/v2/spinner") || !strings.Contains(got, `"time"`) {
		t.Fatalf("imports:\n%s", got)
	}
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

// commentCode matches what a generated comment names in Go: a call
// ("resize()", "showScreen(mainScreen)"), a selector ("tea.Quit",
// "m.focusNext") or a lowerCamel name ("goBack", "takesKey"). Text in
// double quotes is the user's (a binding's or a block's name) unless it is
// code: "return m, ...".
var (
	commentCall     = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\(`)
	commentSelector = regexp.MustCompile(`\b([a-z][A-Za-z0-9_]*)\.([A-Za-z_][A-Za-z0-9_]*)`)
	commentCamel    = regexp.MustCompile(`\b([a-z]+[A-Z][A-Za-z0-9]*)\b`)
	commentQuoted   = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	commentURL      = regexp.MustCompile(`https?://\S+`)
)

// checkCommentNames checks that every name a generated comment refers to
// is in the export: a comment must not point at a helper the export left
// out.
func checkCommentNames(t *testing.T, ex *Export) {
	t.Helper()
	fset := token.NewFileSet()
	names := map[string]bool{}
	var files []*ast.File
	for _, f := range ex.Files {
		if !strings.HasSuffix(f.Path, ".go") || strings.HasSuffix(f.Path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Path, f.Content, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				names[id.Name] = true
			}
			return true
		})
		for _, im := range file.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			names[path.Base(p)] = true
			if im.Name != nil {
				names[im.Name.Name] = true
			}
		}
	}
	for _, file := range files {
		for _, cg := range file.Comments {
			for _, c := range cg.List {
				text := commentQuoted.ReplaceAllStringFunc(commentURL.ReplaceAllString(c.Text, ""), func(q string) string {
					if strings.HasPrefix(q, "\"return ") {
						return q
					}
					return ""
				})
				if strings.HasPrefix(text, "//nolint") || strings.HasPrefix(text, "//go:") {
					continue
				}
				var refs []string
				for _, m := range commentCall.FindAllStringSubmatch(text, -1) {
					refs = append(refs, m[1])
				}
				for _, m := range commentSelector.FindAllStringSubmatch(text, -1) {
					refs = append(refs, m[1])
				}
				for _, m := range commentCamel.FindAllStringSubmatch(text, -1) {
					refs = append(refs, m[1])
				}
				for _, r := range refs {
					if !names[r] && !goBuiltins[r] {
						t.Errorf("%s: a comment names %s, which the export does not have: %s", fset.Position(c.Pos()), r, c.Text)
					}
				}
			}
		}
	}
}

// goBuiltins are the predeclared names a comment may use.
var goBuiltins = map[string]bool{"len": true, "cap": true, "append": true, "make": true, "new": true, "min": true, "max": true, "nil": true, "true": true, "false": true, "panic": true}

// replyCaseLiteral reports whether a takeReply method of the file has a
// case on a string literal.
func replyCaseLiteral(code string) bool {
	i := strings.Index(code, ") takeReply(")
	if i < 0 {
		return false
	}
	body := code[i:]
	if j := strings.Index(body, "\n}\n"); j >= 0 {
		body = body[:j]
	}
	return strings.Contains(body, "case \"")
}

// motionStats counts what springs and frames went through in runs that
// share it: held commands delivered, motions started and retargeted in
// flight, motions that came to rest and "came to rest" events fired.
type motionStats struct {
	frames, started, retargeted, rested, events atomic.Int64
	// Springs of the slowest settings (frequency 3 or less) started and
	// come to rest inside a session, and timers that timed out.
	slowStarted, slowRested, timeouts atomic.Int64
	// What happens inside the sweep's rare long waits: timers that time
	// out, springs that come to rest.
	waitTimeouts, waitRests atomic.Int64
	// several counts the events that ran more than one binding, reversed
	// those of them in runs played again last binding first (see
	// inBothOrders), and reordered the messages such a run delivered before
	// one that came earlier in order.
	several, reversed, reordered atomic.Int64
}

// springSeen is what a watch last saw of a spring.
type springSeen struct {
	moving bool
	target float64
}

// watchMotion returns a function that, called after each message, counts
// in st what the app's springs went through since the last call: a spring
// that starts moving, one given another target while it moves, one that
// came to rest, and the "came to rest" event bindings that fired with it.
func watchMotion(app *App, st *motionStats, inWait *bool) func() {
	seen := map[*motion.Motion]springSeen{}
	return func() {
		if st == nil {
			return
		}
		for _, s := range app.screens {
			for _, mv := range s.movers() {
				now := springSeen{moving: mv.spring.Moving(), target: mv.spring.Target()}
				was, ok := seen[mv.spring]
				if !ok {
					was = springSeen{target: now.target}
				}
				switch {
				case now.moving && !was.moving:
					st.started.Add(1)
					if mv.node.Motion.Frequency <= 3 {
						st.slowStarted.Add(1)
					}
				case now.moving && now.target != was.target:
					st.retargeted.Add(1)
				case !now.moving && was.moving:
					st.rested.Add(1)
					if inWait != nil && *inWait {
						st.waitRests.Add(1)
					}
					if mv.node.Motion.Frequency <= 3 {
						st.slowRested.Add(1)
					}
					for _, e := range s.events {
						if e.ev.trigger != onRest || e.b.b.Event.Path != mv.path {
							continue
						}
						at, home := e.b.b.Event.At, mv.spring.AtHome()
						if at == "" || at == doc.RestHome && home || at == doc.RestAway && !home {
							st.events.Add(1)
						}
					}
				}
				seen[mv.spring] = now
			}
		}
	}
}
