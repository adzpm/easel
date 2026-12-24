package core

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/stopwatch"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/adzpm/parfait/core/doc"
)

func wheel(dirs ...string) []Event {
	out := make([]Event, len(dirs))
	for i, d := range dirs {
		out[i] = Event{Type: "wheel", Dir: d}
	}
	return out
}

// ticks lets time pass up to the next held command, n times: the next
// tick of a spinner, a timer or a stopwatch, the next frame of a spring.
func ticks(n int) []Event {
	out := make([]Event, n)
	for i := range out {
		out[i] = Event{Type: "tick"}
	}
	return out
}

// wait lets ms milliseconds pass.
func wait(ms int) []Event { return []Event{{Type: "time", Ms: ms}} }

// widgetRuns drive the widgets sample: a list filtered and chosen, a
// table, a paginator, a timer running out, a stopwatch, a file picker
// moving through the sample files, and lists in components.
var widgetRuns = []run{
	{name: "filter and choose", start: "s_browse", events: seq(
		resize(100, 30), keys("tab"), keys("/"), typed("rq"), keys("backspace"), typed("a"), keys("enter", "down", "enter"),
		keys("esc", "tab", "tab", "/"), typed("zz"), keys("esc", "end", "enter"))},
	{name: "table and pages", start: "s_browse", events: seq(
		resize(100, 30), keys("down", "down", "enter", "j", "G", "g", "tab", "tab"), keys("right", "right", "l", "left", "pgdown"),
		keys("tab", "shift+tab", "up", "enter"))},
	{name: "the mouse wheel", start: "s_browse", events: seq(
		resize(100, 30), wheel("down", "down", "up"), keys("tab"), wheel("down", "down", "down", "up"), keys("tab"), wheel("down"),
		keys("f2"), wheel("up"))},
	{name: "timer and stopwatch", start: "s_browse", events: seq(
		resize(100, 30), ticks(3), ticks(2), keys("down"), ticks(2),
		keys("ctrl+o"), ticks(1), ticks(2), []Event{{Type: "tick"}})},
	{name: "files", start: "s_browse", events: seq(
		resize(80, 24), keys("f2"), keys("down", "enter", "j", "enter", "h", "G", "enter", "k", "enter"),
		keys("g", "enter", "l", "enter", "esc", "backspace"), ticks(4), keys("ctrl+b"))},
	{name: "lists in components", start: "s_detail", events: seq(
		resize(70, 26), keys("down", "enter", "down", "enter", "/", "enter", "q"))},
	{name: "small terminals", start: "s_browse", events: seq(
		resize(1, 1), keys("tab", "/"), typed("p"), resize(30, 8), keys("enter", "enter"), resize(12, 5), keys("f2", "down", "enter"))},
}

// TestBehaviourWidgets holds the widgets sample to the invariant through
// scripted sessions.
func TestBehaviourWidgets(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	checkInvariant(t, loadSamples(t)["widgets"], widgetRuns...)
}

// TestWidgetSessionsMean checks what the widget sessions do, in the core:
// the filter takes typed text, enter chooses an item and runs its binding,
// the timer runs out and shows the overlay, the stopwatch counts.
func TestWidgetSessionsMean(t *testing.T) {
	d := loadSamples(t)["widgets"]
	list := func(app *App, screen, id string) *list.Model {
		return valueOf[list.Model](app.byID[screen].model.widgets[id])
	}
	// q types into the filter instead of quitting.
	app := play(t, d, "s_browse", seq(resize(100, 30), keys("tab", "/"), typed("pq")))
	if app.Quit || list(app, "s_browse", "n_recipes").FilterValue() != "pq" {
		t.Fatalf("typing a filter: quit %t, filter %q", app.Quit, list(app, "s_browse", "n_recipes").FilterValue())
	}
	// Enter accepts the filter, then chooses the item: the Detail screen.
	app = play(t, d, "s_browse", seq(resize(100, 30), keys("tab", "/"), typed("ram"), keys("enter")))
	if app.Screen() != "s_browse" || list(app, "s_browse", "n_recipes").FilterState() != 2 {
		t.Fatalf("enter while filtering: screen %s, state %v", app.Screen(), list(app, "s_browse", "n_recipes").FilterState())
	}
	app = play(t, d, "s_browse", seq(resize(100, 30), keys("tab", "/"), typed("ram"), keys("enter", "enter")))
	if app.Screen() != "s_detail" {
		t.Fatalf("choosing an item: screen %s", app.Screen())
	}
	// The table keeps its keys and chooses a row; the wheel moves it.
	app = play(t, d, "s_browse", seq(resize(100, 30), keys("down", "down")))
	if c := valueOf[table.Model](app.byID["s_browse"].model.widgets["n_scores"]).Cursor(); c != 2 {
		t.Fatalf("table cursor %d", c)
	}
	app = play(t, d, "s_browse", seq(resize(100, 30), wheel("down", "down", "down", "up")))
	if c := valueOf[table.Model](app.byID["s_browse"].model.widgets["n_scores"]).Cursor(); c != 2 {
		t.Fatalf("table cursor after the wheel: %d", c)
	}
	// Three seconds run the timer out: the overlay shows.
	app = play(t, d, "s_browse", seq(resize(100, 30), wait(3000)))
	if !valueOf[timer.Model](app.byID["s_browse"].model.widgets["n_count"]).Timedout() || app.byID["s_browse"].hidden["n_upbox"] {
		t.Fatal("the timer did not run out and show the overlay")
	}
	// The file picker lists the sample files, enters a directory and
	// selects a file.
	app = play(t, d, "s_files", seq(resize(80, 24), keys("down", "enter")))
	r, _ := app.Render(nil)
	if v := ansi.Strip(r.View); !strings.Contains(v, "main.go") || !strings.Contains(v, "util.go") || strings.Contains(v, "README.md") {
		t.Fatalf("after entering src:\n%s", v)
	}
	// An event of a list in a component runs the screen's binding.
	app = play(t, d, "s_detail", seq(resize(70, 26), keys("tab", "enter")))
	if app.Focus() != "n_more/n_mlist" {
		t.Fatalf("the second list's event: focus %q", app.Focus())
	}
}

// TestStopwatchOnAFakeClock: the tests run the core on a fake clock that a
// stopwatch's tick moves by its interval, so it shows the time its ticks
// stand for.
func TestStopwatchOnAFakeClock(t *testing.T) {
	d := loadSamples(t)["widgets"]
	synctest.Test(t, func(t *testing.T) {
		app, err := NewApp(Builtin, d, "s_browse")
		if err != nil {
			t.Fatal(err)
		}
		app.Start()
		began := time.Now()
		app.Advance(2500 * time.Millisecond)
		if got := valueOf[stopwatch.Model](app.byID["s_browse"].model.widgets["n_watch"]).View(); got != "2.5s" {
			t.Fatalf("after 2.5 s: %q (the fake clock moved %v)", got, time.Since(began))
		}
	})
}

// TestFilePickerReadsLikeBubbles: what the core gives a file picker for a
// directory (sorted, hidden files left out, the rows it shows widened) is
// what the picker's own readDir and Update make of the same files on disk.
func TestFilePickerReadsLikeBubbles(t *testing.T) {
	d := loadSamples(t)["props"]
	root := t.TempDir()
	if err := WriteSamples(Builtin, d, root); err != nil {
		t.Fatal(err)
	}
	samples := analyze(Builtin, d).samples()
	for _, hidden := range []bool{false, true} {
		for _, dir := range []string{"work/files", "work/files/docs", "work/files/src", "work", "missing"} {
			// The real picker, in the sample directory.
			real := filepicker.New()
			real.CurrentDirectory = filepath.Join(root, dir)
			real.ShowHidden = hidden
			real.AutoHeight = false
			real.SetHeight(4)
			real, _ = real.Update(real.Init()())
			// The core's: the same files read by the core, set as Update
			// would.
			core := filepicker.New()
			core.CurrentDirectory = filepath.Join(root, dir)
			core.ShowHidden = hidden
			core.AutoHeight = false
			core.SetHeight(4)
			if m := (diskFS{root: "/"}).answer(readRequest{model: &core, dir: core.CurrentDirectory, hidden: hidden}).(pickerDirMsg); m.err == nil {
				setPickerFiles(&core, m.entries)
			}
			// The browser's: the sample files in memory (virtualFS), as the
			// canvas and Play read them.
			virt := filepicker.New()
			virt.CurrentDirectory = dir
			virt.ShowHidden = hidden
			virt.AutoHeight = false
			virt.SetHeight(4)
			if m, ok := samples.answer(readRequest{model: &virt, dir: dir, hidden: hidden}).(pickerDirMsg); ok && m.err == nil {
				setPickerFiles(&virt, m.entries)
			}
			for _, k := range []string{"", "j", "j", "G", "k"} {
				if k != "" {
					msg, _ := ParseKey(k)
					real, _ = real.Update(msg)
					core, _ = core.Update(msg)
					virt, _ = virt.Update(msg)
				}
				if real.View() != core.View() {
					t.Fatalf("%s (hidden %t) after %q:\nreal %q\ncore %q", dir, hidden, k, real.View(), core.View())
				}
				// A directory measures what the file system says (4096 bytes
				// on most Linux file systems, 64 and more on macOS); the
				// samples say 4096.
				if got, want := dirSizes.ReplaceAllString(virt.View(), "$1 <dir>"), dirSizes.ReplaceAllString(real.View(), "$1 <dir>"); got != want {
					t.Fatalf("%s (hidden %t) after %q, in memory and on disk:\ndisk   %q\nmemory %q", dir, hidden, k, want, got)
				}
			}
		}
	}
	// The sample files in the browser are the same files: names, kinds,
	// modes and sizes (directories measure what the file system says,
	// 4096 bytes on most Linux file systems).
	for dir, entries := range samples {
		disk, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			t.Fatal(err)
		}
		if len(disk) != len(entries) {
			t.Fatalf("%s: %d files on disk, %d samples", dir, len(disk), len(entries))
		}
		got := map[string]os.DirEntry{}
		for _, e := range disk {
			got[e.Name()] = e
		}
		for _, e := range entries {
			de, ok := got[e.name]
			if !ok {
				t.Fatalf("%s: %s is not on disk", dir, e.name)
			}
			info, _ := de.Info()
			want, _ := sampleDirEntry{e}.Info()
			if info.Mode() != want.Mode() || (!e.dir && info.Size() != want.Size()) {
				t.Errorf("%s/%s: disk %v %d, sample %v %d", dir, e.name, info.Mode(), info.Size(), want.Mode(), want.Size())
			}
		}
	}
}

// TestSampleFilesAreChecked: the sample files and the directory of a file
// picker are names any file system holds. The text is a draft: what is not
// valid is left out, line by line, and said; the rest stays.
func TestSampleFilesAreChecked(t *testing.T) {
	for _, c := range []struct {
		text, problem string
		kept          []string
	}{
		{"a/b\nc.txt", "Line 1: the sample file name \"a/b\" holds a slash", []string{"c.txt"}},
		{"..", "Line 1: \"..\" cannot name", nil},
		{"A.txt\na.txt", "Line 2: two sample files are named \"a.txt\"", []string{"A.txt"}},
		{"x.txt\n  y.txt", "Line 2: the sample file \"x.txt\" holds files", []string{"x.txt"}},
		{"big 99999999999999", "larger than", nil},
		{"tab\tname", "control character", nil},
		{"src/\n  m/\n    deep.go\n  ok.go", "", []string{"src/", "src/m/", "src/m/deep.go", "src/ok.go"}},
		{"src/\n  a/b\n    under.go\n  ok.go", "Line 2:", []string{"src/", "src/ok.go"}},
	} {
		nodes, problems := parseSamples(c.text)
		var kept []string
		var walk func(prefix string, ns []*sampleNode)
		walk = func(prefix string, ns []*sampleNode) {
			for _, n := range ns {
				name := prefix + n.entry.name
				if n.entry.dir {
					name += "/"
				}
				kept = append(kept, name)
				walk(name, n.children)
			}
		}
		walk("", nodes)
		if c.problem == "" && len(problems) > 0 || c.problem != "" && (len(problems) != 1 || !strings.Contains(problems[0], c.problem)) {
			t.Errorf("%q: problems %q, want one with %q", c.text, problems, c.problem)
		}
		if !slices.Equal(kept, c.kept) {
			t.Errorf("%q: kept %q, want %q", c.text, kept, c.kept)
		}
	}
	for dir, ok := range map[string]bool{".": true, "docs": true, "a/b": true, "../x": false, "/etc": false, `a\b`: false} {
		if (checkPickerDir(dir) == nil) != ok {
			t.Errorf("directory %q: %v", dir, checkPickerDir(dir))
		}
	}
}

// TestDraftsAreNeverRefused: a document whose picker has sample files and a
// directory that are not valid loads, renders with a warning under each
// field, and exports a program that starts in the directory it runs in.
func TestDraftsAreNeverRefused(t *testing.T) {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "drafts", Screens: []*doc.Screen{{
		ID: "s", Name: "Main", Root: &doc.Node{ID: "root", Kind: "container", Children: []*doc.Node{
			{ID: "p", Kind: "filepicker", Name: "Files", Props: map[string]any{"directory": "../up", "files": "src/m\nok.txt 12"}},
		}},
	}}}
	if err := Builtin.Validate(d); err != nil {
		t.Fatalf("a draft is refused: %v", err)
	}
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 40, Height: 12})
	if err != nil {
		t.Fatal(err)
	}
	props := map[string]bool{}
	for _, w := range r.Warnings {
		if w.ID == "p" {
			props[w.Prop] = true
		}
	}
	if !props["directory"] || !props["files"] {
		t.Errorf("warnings %+v: want one under the directory and one under the sample files", r.Warnings)
	}
	if !strings.Contains(r.View, "ok.txt") || strings.Contains(r.View, "src") {
		t.Errorf("the canvas shows what is not valid, or leaves out what is:\n%s", r.View)
	}
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ex.Files {
		if strings.Contains(f.Content, "../up") {
			t.Errorf("%s exports the directory that is not valid", f.Path)
		}
	}
	checkRuns(t, d, []run{{name: "drafts", start: "s", events: []Event{{Type: "key", Key: "down"}, {Type: "key", Key: "enter"}}}})
}

// TestCommandsAreKnown: every command the widgets of the samples and random
// documents return is one the executor knows.
func TestCommandsAreKnown(t *testing.T) {
	docs := loadSamples(t)
	for name, d := range docs {
		for _, s := range d.Screens {
			app := play(t, d, s.ID, seq(resize(60, 20), keys("tab", "/", "a", "enter", "down", "enter", "ctrl+v", "esc"), []Event{{Type: "tick"}}))
			if len(app.Unknown) > 0 {
				t.Errorf("%s, %s: unknown commands %v", name, s.Name, app.Unknown)
			}
		}
	}
	if classify(tea.Tick(time.Second, func(time.Time) tea.Msg { return nil })) != cmdTick {
		t.Error("tea.Tick is not a command the executor holds")
	}
}

// TestPlayAsksForExternalContent: Play draws content another module
// renders (Markdown, by Glamour in the second binary) the way render does:
// a frame lists what it misses, and the next frame with the content draws
// it.
func TestPlayAsksForExternalContent(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":3,"name":"t","screens":[
		{"id":"s","name":"S","root":{"id":"r","kind":"container","children":[{"id":"m","kind":"markdown","props":{"width":{"mode":"hug"}}}]}}]}`)
	app, err := NewApp(Builtin, d, "s", WithRenderer(AskHost))
	if err != nil {
		t.Fatal(err)
	}
	app.Start()
	app.Run(tea.WindowSizeMsg{Width: 20, Height: 4})
	r, err := app.Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 1 || r.Missing[0].Module != "glamour" {
		t.Fatalf("missing %+v", r.Missing)
	}
	r, err = app.Render(map[string]string{r.Missing[0].Key: "HELLO"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 0 || !strings.Contains(r.View, "HELLO") {
		t.Fatalf("with the content: missing %+v, view %q", r.Missing, r.View)
	}
}

// TestEventBindingsAreChecked: an event binding names a widget of its
// screen and an event of its kind, once; app bindings have no events.
func TestEventBindingsAreChecked(t *testing.T) {
	base := `{"format":"parfait","version":3,"name":"t","screens":[{"id":"s","name":"S","keys":[%s],
		"root":{"id":"r","kind":"container","children":[{"id":"l","kind":"itemlist"},{"id":"x","kind":"text"}]}}]}`
	for keys, want := range map[string]string{
		`{"id":"b","event":{"path":"l","name":"chosen"},"action":"quit"}`:                                                                      "",
		`{"id":"b","event":{"path":"nope","name":"chosen"},"action":"quit"}`:                                                                   "not on the screen",
		`{"id":"b","event":{"path":"l","name":"timeout"},"action":"quit"}`:                                                                     "no event",
		`{"id":"b","event":{"path":"x","name":"chosen"},"action":"quit"}`:                                                                      "not on the screen",
		`{"id":"b","event":{"path":"l","name":"chosen"},"action":"quit"},{"id":"c","event":{"path":"l","name":"chosen"},"action":"focusNext"}`: "", // an event may have several bindings
		`{"id":"b","event":{"path":"l","name":"chosen"},"action":"quit"},{"id":"c","event":{"path":"l","name":"chosen"},"action":"back"}`:      "may leave its screen by one binding only",
		`{"id":"b","keys":["enter"],"event":{"path":"l","name":"chosen"},"action":"quit"}`:                                                     "has keys",
	} {
		d, err := doc.Parse([]byte(strings.Replace(base, "%s", keys, 1)))
		if err == nil {
			err = Builtin.Validate(d)
		}
		if (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %v", keys, err)
		}
	}
}

// TestRepliesGoBackToTheirWidget: a list's filter matches arrive after the
// keys that follow them (Bubble Tea runs the filter in a goroutine), and
// still go to the list that asked, not to the one that has the keyboard
// now, nor to a list on the screen shown since. Two lists of the second
// screen and of the first hold applied filters, so a reply that went to
// them would show.
func TestRepliesGoBackToTheirWidget(t *testing.T) {
	d := loadDocs(t, "testdata/twolists.json")["twolists"]
	// Filter B and C (k, z) and apply; filter A (c); the replies come two
	// inputs late.
	filterBC := seq(resize(64, 18), keys("tab", "/", "k", "enter"), keys("f2", "/", "z", "enter", "f3"), keys("tab"))
	runs := []run{
		{name: "a reply after the keyboard moved", start: "s_main", hold: holdAll(2),
			events: seq(filterBC, keys("/", "c", "enter", "tab", "enter", "down", "tab", "enter", "esc"))},
		{name: "a reply after the screen changed", start: "s_main", hold: holdAll(2),
			events: seq(filterBC, keys("/", "c", "enter", "f2", "down", "enter", "f3", "enter", "tab", "enter"))},
		{name: "replies one input late, typing on", start: "s_main", hold: holdAll(1),
			events: seq(resize(64, 18), keys("/"), typed("bwo"), keys("backspace", "tab", "/"), typed("a"), keys("enter", "tab", "enter"))},
	}
	if !testing.Short() {
		checkRuns(t, d, runs)
	}
	// A component holding a list, placed twice, one copy in an overlay: a
	// reply goes to its copy through the instance that holds it, whatever has
	// the keyboard, or is shown, when it arrives.
	cards := loadDocs(t, "testdata/cardlists.json")["cardlists"]
	cardRuns := []run{
		{name: "copies of a component, the keyboard moved", start: "s_main", hold: holdAll(2),
			events: seq(resize(70, 16), keys("/", "k", "enter", "tab", "/", "z", "enter", "tab", "enter", "tab", "enter"))},
		{name: "copies of a component, the overlay hidden", start: "s_main", hold: holdAll(2),
			events: seq(resize(70, 16), keys("tab", "/", "c", "ctrl+o", "enter", "ctrl+o", "enter", "/", "a", "enter", "enter"))},
		{name: "copies of a component, typing on", start: "s_main", hold: holdAll(1),
			events: seq(resize(70, 16), keys("/"), typed("wor"), keys("backspace", "tab", "/"), typed("zw"), keys("enter", "tab", "enter"))},
	}
	if !testing.Short() {
		checkRuns(t, cards, cardRuns)
	}
	// What it means, in the core: the first copy keeps its own filter.
	capp := play(t, cards, "s_main", seq(resize(70, 16), keys("/", "k", "enter", "tab", "/", "z", "enter")))
	inner := func(inst string) *list.Model {
		return valueOf[list.Model](capp.byID["s_main"].model.parts[inst].widgets["n_inner"])
	}
	for inst, want := range map[string]string{"n_one": "kword", "n_two": "zword"} {
		vis := inner(inst).VisibleItems()
		if len(vis) != 1 || !strings.HasSuffix(vis[0].FilterValue(), want) {
			t.Errorf("%s shows %d items, want only the %s one", inst, len(vis), want)
		}
	}
	// What it means, in the core: A filters (only the "c" items), B keeps
	// its own filter.
	app := play(t, d, "s_main", seq(filterBC, keys("/", "c", "enter", "tab")))
	list := func(id string) *list.Model {
		return valueOf[list.Model](app.byID["s_main"].model.widgets[id])
	}
	for _, it := range list("n_b").VisibleItems() {
		if !strings.HasPrefix(it.FilterValue(), "BANANA") {
			t.Fatalf("B shows %q", it.FilterValue())
		}
	}
}

// dirSizes matches the size of a directory in a file picker's view.
var dirSizes = regexp.MustCompile(`(d[rwx-]{9}(?:\x1b\[[0-9;]*m)*)(?:\s|\x1b\[[0-9;]*m)*[0-9.]+[kMGT]?B`)

// TestNavigationHelpersForYourHandlers: in an app of two screens where every
// binding is "your code", the commands that move between screens stay in
// the export (for the handlers), marked for the linter, and the handlers'
// comments point at them; golangci-lint still reports nothing.
func TestNavigationHelpersForYourHandlers(t *testing.T) {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "Only your code", Screens: []*doc.Screen{
		{ID: "one", Name: "One", Root: &doc.Node{ID: "r1", Kind: "text", Props: map[string]any{"text": "one"}},
			Keys: []*doc.Binding{{ID: "k1", Name: "Go on", Keys: []string{"enter"}, Action: doc.ActionNone}}},
		{ID: "two", Name: "Two", Root: &doc.Node{ID: "r2", Kind: "text", Props: map[string]any{"text": "two"}}},
	}}
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, f := range ex.Files {
		all += f.Content
	}
	for _, want := range []string{"func showScreen(", "func goBack(", "//nolint:unused // for your handlers", "Return showScreen(", "goBack or tea.Quit"} {
		if !strings.Contains(all, want) {
			t.Errorf("the export has no %q", want)
		}
	}
	checkRuns(t, d, []run{{name: "keys", start: "one", events: keys("enter")}})
}

// TestSampleConflictsAreSaid: two pickers whose sample files disagree (a
// directory of one is a file of the other, a file has two sizes): the
// later one is told what it loses, under its sample files.
func TestSampleConflictsAreSaid(t *testing.T) {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "conflicts", Screens: []*doc.Screen{{
		ID: "s", Name: "Main", Root: &doc.Node{ID: "root", Kind: "container", Children: []*doc.Node{
			{ID: "p1", Kind: "filepicker", Props: map[string]any{"files": "docs/\n  a.md 10\nnotes.txt 5"}},
			{ID: "p2", Kind: "filepicker", Props: map[string]any{"files": "docs 3\nnotes.txt 7\nok.txt 1"}},
			{ID: "p3", Kind: "filepicker", Props: map[string]any{"directory": "notes.txt/sub", "files": "x.txt 1"}},
		}},
	}}}
	r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: 80, Height: 40})
	if err != nil {
		t.Fatal(err)
	}
	said := map[string][]string{}
	for _, w := range r.Warnings {
		said[w.ID] = append(said[w.ID], w.Prop+": "+w.Message)
	}
	if len(said["p1"]) != 0 {
		t.Errorf("the first picker loses nothing: %q", said["p1"])
	}
	for id, want := range map[string][]string{
		"p2": {"files: docs is a directory", "files: notes.txt has another size"},
		"p3": {"files: notes.txt is a file in a file picker before this one: this picker's directory"},
	} {
		for _, w := range want {
			if !slices.ContainsFunc(said[id], func(s string) bool { return strings.HasPrefix(s, w) }) {
				t.Errorf("%s: no warning %q in %q", id, w, said[id])
			}
		}
	}
}

// TestWarningWords: the directory's warning names the directory; a size
// reads in GiB; a timer whose interval does not divide its time is told it
// ends below zero.
func TestWarningWords(t *testing.T) {
	if err := checkPickerDir("docs/a\x01b"); err == nil || !strings.Contains(err.Error(), "directory name") || strings.Contains(err.Error(), "sample file") {
		t.Errorf("directory: %v", err)
	}
	if _, problems := parseSamples("big 9999999999"); len(problems) != 1 || !strings.Contains(problems[0], "1 GiB") {
		t.Errorf("size: %q", problems)
	}
	for interval, warned := range map[float64]bool{16: true, 250: false, 1000: false, 70: true} {
		k := Builtin.Kind("timer")
		ws := k.Warn(props{node: &doc.Node{Kind: "timer", Props: map[string]any{"timeout": 3.0, "interval": interval}}, kind: k})
		if (len(ws) > 0) != warned || warned && (ws[0].Prop != "interval" || !strings.Contains(ws[0].Message, "below zero")) {
			t.Errorf("interval %v ms: %+v", interval, ws)
		}
	}
}

// TestPickerFullListingKeepsItsHeight: a file picker whose files fill its
// height keeps its height (Bubbles v2.2.2 ends such a listing with an empty
// line more; see pickerView), in the core and in the program.
func TestPickerFullListingKeepsItsHeight(t *testing.T) {
	d := mustDoc(t, `{"format":"parfait","version":3,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","props":{"width":{"mode":"fill"},"height":{"mode":"fill"}},"children":[
		{"id":"p","kind":"filepicker","props":{"files":"a/\nb/\n.env 2700000\nc.md\nd e.txt\ngo.mod 2300000\nmain.go\nnotes.txt","showHidden":true,"padding":[2,1,0,1],"width":{"mode":"fill"}}},
		{"id":"t","kind":"text","props":{"text":"below"}}]}}]}`)
	for _, size := range [][2]int{{80, 24}, {40, 30}} {
		r, err := Render(Builtin, d, RenderRequest{Screen: "s", Width: size[0], Height: size[1]})
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range r.Boxes {
			if b.ID == "p" && b.H != pickerHeight {
				t.Errorf("at %v the picker with eight files in eight rows is %d high, not %d", size, b.H, pickerHeight)
			}
		}
	}
	checkInvariant(t, d, run{name: "down", start: "s", events: seq(resize(80, 24), keys("down", "down", "end", "up"))})
}
