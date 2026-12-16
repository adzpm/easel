package core

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/adzpm/easel/core/doc"
)

// randomDoc builds a document of random screens that uses every kind and
// every property with random values. The invariant test renders it at many
// sizes and compares with the generated code.
type randomDoc struct {
	r *rand.Rand
	// mr draws what is about motion (springs, the bindings that move them,
	// their events, the values of verbs), apart from r: a seed draws the
	// same document as before motion existed, springs added.
	mr    *rand.Rand
	reg   *Registry
	next  int
	comps []*doc.Component
	// borders forces a normal border on every box (for the box test).
	borders bool
}

var randomWords = strings.Fields("ada grace alan linus ken rob dennis barbara edsger tony niklaus inbox sent draft ✉ ★ 日本 café done")

var randomColors = []string{"", "", "#ff5f87", "#7aa2f7", "#1a1b26", "#e0af68", "#9ece6a", "#fff", "8", "12", "203", "0"}

func (g *randomDoc) id() string {
	g.next++
	return fmt.Sprintf("n%d", g.next)
}

func (g *randomDoc) text(maxWords, maxLines int) string {
	var lines []string
	for range 1 + g.r.IntN(maxLines) {
		var ws []string
		for range 1 + g.r.IntN(maxWords) {
			ws = append(ws, randomWords[g.r.IntN(len(randomWords))])
		}
		lines = append(lines, strings.Join(ws, " "))
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) outline() string {
	var lines []string
	depth := 0
	for range 1 + g.r.IntN(5) {
		lines = append(lines, strings.Repeat("  ", depth)+g.text(2, 1))
		depth = max(0, depth+g.r.IntN(3)-1)
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) rows() string {
	cols := 1 + g.r.IntN(3)
	var lines []string
	for range 1 + g.r.IntN(4) {
		var cells []string
		for range cols {
			cells = append(cells, g.text(2, 1))
		}
		lines = append(lines, strings.Join(cells, " | "))
	}
	return strings.Join(lines, "\n")
}

// sampleFiles makes a random tree of sample files for a file picker.
func (g *randomDoc) sampleFiles() string {
	names := []string{"docs/", "src/", "README.md", "go.mod", ".env", "notes.txt", "main.go", "日本.md", "a b.txt", "Empty/"}
	var lines []string
	used := map[string]bool{}
	for range g.r.IntN(7) {
		name := names[g.r.IntN(len(names))]
		if used[name] {
			continue
		}
		used[name] = true
		if strings.HasSuffix(name, "/") {
			lines = append(lines, name)
			for j := range g.r.IntN(3) {
				lines = append(lines, fmt.Sprintf("  f%d.go %d", j, g.r.IntN(5000)))
			}
			continue
		}
		if g.r.IntN(2) == 0 {
			name += fmt.Sprintf(" %d", g.r.IntN(3000000))
		}
		lines = append(lines, name)
	}
	return strings.Join(lines, "\n")
}

func (g *randomDoc) value(k *Kind, spec PropSpec, n *doc.Node) any {
	r := g.r
	if spec.Type == TypeList {
		var items []any
		if spec.Follows != "" {
			// Cells for the node's columns, some left out.
			cols, _ := n.Props[spec.Follows].([]any)
			for range r.IntN(5) {
				row := map[string]any{}
				for _, c := range cols {
					if r.IntN(5) > 0 {
						row[c.(map[string]any)["id"].(string)] = g.text(2, 1)
					}
				}
				items = append(items, row)
			}
		} else {
			for i := range r.IntN(5) {
				item := map[string]any{}
				for _, f := range spec.Fields {
					switch {
					case f.Name == "id":
						item["id"] = fmt.Sprintf("c%d", i)
					case f.Type == TypeInt:
						item[f.Name] = float64(1 + r.IntN(14))
					case f.Type == TypeBool:
						item[f.Name] = r.IntN(3) == 0
					case f.Name == "value" && r.IntN(3) > 0:
						item[f.Name] = fmt.Sprintf("v%d", i)
					case r.IntN(4) > 0:
						item[f.Name] = g.text(2, 1)
					}
				}
				items = append(items, item)
			}
		}
		if items == nil {
			items = []any{}
		}
		return items
	}
	switch spec.Name {
	case "text":
		return g.text(4, 3)
	case "items":
		return g.outline()
	case "files":
		return g.sampleFiles()
	case "directory":
		return []string{".", ".", "docs", "a/b"}[r.IntN(4)]
	case "allowedTypes":
		return []string{"", ".go", ".md .txt"}[r.IntN(3)]
	case "timeout":
		return float64(1 + r.IntN(4))
	case "interval":
		return []float64{10, 100, 1000, 1500}[r.IntN(4)]
	case "pages", "page":
		return float64(1 + r.IntN(6))
	case "rows":
		if spec.Type == TypeText {
			return g.rows()
		}
	case "root":
		return g.text(2, 1)
	case "percent":
		return float64(r.IntN(101))
	case "charLimit":
		return float64(r.IntN(3) * r.IntN(12))
	case "prompt", "separator":
		return []string{"", "> ", "┃ ", "› ", "Name: ", "日本 ", " • "}[r.IntN(7)]
	case "value":
		switch spec.Type {
		case TypeText:
			return g.text(3, 3)
		case TypeString:
			return g.text(2, 1)
		}
	case "offsetX", "offsetY":
		return float64(r.IntN(9) - 4)
	case "gap":
		return float64(r.IntN(3))
	case "source":
		return g.markdown()
	case "minLength", "maxLength", "minSelected", "limit", "lines", "height":
		if spec.Type == TypeInt {
			n := r.IntN(3) * r.IntN(5)
			if spec.Min != nil {
				n = max(n, *spec.Min)
			}
			return float64(n)
		}
	}
	switch spec.Type {
	case TypeString:
		return g.text(2, 1)
	case TypeText:
		return g.text(3, 2)
	case TypeInt:
		n := r.IntN(4)
		if spec.Min != nil {
			n = max(n, *spec.Min)
		}
		if spec.Max != nil {
			n = min(n, *spec.Max)
		}
		return float64(n)
	case TypeBool:
		return r.IntN(2) == 0
	case TypeEnum:
		return spec.Options[r.IntN(len(spec.Options))].Value
	case TypeColor:
		return randomColors[r.IntN(len(randomColors))]
	case TypeSides:
		return []any{float64(r.IntN(3)), float64(r.IntN(3)), float64(r.IntN(2)), float64(r.IntN(3))}
	case TypeEdges:
		return []any{r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0, r.IntN(4) > 0}
	case TypeSize:
		switch r.IntN(3) {
		case 0:
			return map[string]any{"mode": Hug}
		case 1:
			return map[string]any{"mode": Fixed, "value": float64(r.IntN(30))}
		}
		return map[string]any{"mode": Fill}
	}
	return nil
}

func (g *randomDoc) node(depth int, overlay bool) *doc.Node {
	return g.nodeIn(depth, overlay, false)
}

// plainComps are the components that hold no widgets: a viewport's
// content can place them.
func (g *randomDoc) plainComps() []*doc.Component {
	var out []*doc.Component
	for _, c := range g.comps {
		if !holdsWidget(g.reg, g.comps, c.Root) {
			out = append(out, c)
		}
	}
	return out
}

func holdsWidget(reg *Registry, comps []*doc.Component, n *doc.Node) bool {
	found := false
	doc.Walk(n, func(x *doc.Node) bool {
		if x.Kind == "instance" {
			for _, c := range comps {
				if c.ID == x.Props["component"] && holdsWidget(reg, comps, c.Root) {
					found = true
				}
			}
			return false
		}
		found = found || reg.Kind(x.Kind).Widget != nil || x.Motion != nil
		return !found
	})
	return found
}

// nodeIn makes a random node; content is set inside a container widget
// (a viewport), whose blocks cannot hold widgets.
func (g *randomDoc) nodeIn(depth int, overlay, content bool) *doc.Node {
	kinds := []string{"container", "container", "text", "text", "spacer", "divider", "list", "tree", "table",
		"textinput", "textinput", "textarea", "spinner", "progress", "viewport", "help",
		"itemlist", "datatable", "paginator", "timer", "stopwatch", "filepicker", "form", "markdown"}
	comps := g.comps
	if content {
		kinds = []string{"container", "text", "text", "spacer", "divider", "list", "tree", "table", "markdown"}
		comps = g.plainComps()
	}
	if len(comps) > 0 {
		kinds = append(kinds, "instance")
	}
	name := kinds[g.r.IntN(len(kinds))]
	if depth == 0 {
		name = "container"
	}
	if depth > 3 && kindOf(name).Container {
		name = "text"
	}
	kd := g.reg.Kind(name)
	n := &doc.Node{ID: g.id(), Kind: name, Props: map[string]any{}}
	if g.r.IntN(3) == 0 {
		n.Name = g.name()
	}
	if name == "instance" {
		n.Props["component"] = comps[g.r.IntN(len(comps))].ID
		return n
	}
	for _, spec := range kd.Props {
		if spec.Scope == "overlay" && !overlay {
			continue
		}
		if g.r.IntN(5) < 2 {
			n.Props[spec.Name] = g.value(kd, spec, n)
		}
	}
	if g.borders && kd.has("border") {
		n.Props["border"] = "normal"
		n.Props["borderSides"] = []any{true, true, true, true}
		delete(n.Props, "padding")
	}
	if kd.Container {
		for range g.r.IntN(5) {
			n.Children = append(n.Children, g.nodeIn(depth+1, false, content || kd.Layout != nil))
		}
	}
	if kd.Owns {
		n.Children = g.parts(kd)
	}
	if !content && g.m().IntN(5) == 0 {
		g.move(n, kd)
	}
	return n
}

// m is the generator of what is about motion (see mr): one of its own,
// when the document's maker gave none.
func (g *randomDoc) m() *rand.Rand {
	if g.mr == nil {
		g.mr = rand.New(rand.NewPCG(0x6d6f74696f6e, uint64(g.next)))
	}
	return g.mr
}

// move gives a block random motion: an offset, or its width or height,
// made fixed; a spring at random in its range, its edges included; a value
// to appear from, at times far off.
func (g *randomDoc) move(n *doc.Node, k *Kind) {
	r := g.m()
	axes := []string{doc.MoveX, doc.MoveY}
	for _, axis := range []string{doc.MoveWidth, doc.MoveHeight} {
		if k != nil && k.has(axis) && (props{node: n, kind: k}).Size(axis).Mode == Fixed {
			axes = append(axes, axis, axis)
		}
	}
	mo := &doc.Motion{Prop: axes[r.IntN(len(axes))]}
	cells := func() int {
		switch r.IntN(8) {
		case 0:
			return []int{-MaxTerminal, MaxTerminal, 0, -1}[r.IntN(4)]
		case 1, 2:
			return -r.IntN(30)
		}
		return r.IntN(40)
	}
	if mo.Prop == doc.MoveX || mo.Prop == doc.MoveY {
		if r.IntN(2) == 0 {
			mo.Value = cells()
		}
	}
	presets := [][2]float64{{MinFrequency, MinDamping}, {MaxFrequency, MaxDamping}, {MinFrequency, MaxDamping}, {MaxFrequency, MinDamping}}
	for _, p := range SpringPresets {
		presets = append(presets, [2]float64{p.Frequency, p.Damping})
	}
	if r.IntN(3) == 0 {
		mo.Frequency = MinFrequency + r.Float64()*(MaxFrequency-MinFrequency)
		mo.Damping = MinDamping + r.Float64()*(MaxDamping-MinDamping)
	} else {
		p := presets[r.IntN(len(presets))]
		mo.Frequency, mo.Damping = p[0], p[1]
	}
	if r.IntN(2) == 0 {
		v := cells()
		mo.From = &v
	}
	n.Motion = mo
}

// fieldKinds are the kinds of a form's fields.
var fieldKinds = []string{"forminput", "forminput", "formtext", "formselect", "formselect", "formmultiselect", "formconfirm", "formnote", "formfilepicker"}

// parts makes the parts of a kind that owns them: a form's groups, a
// group's fields, with random props.
func (g *randomDoc) parts(k *Kind) []*doc.Node {
	var out []*doc.Node
	switch k.Name {
	case "form":
		for range 1 + g.r.IntN(3) {
			out = append(out, g.part("formgroup"))
		}
	case "formgroup":
		for range 1 + g.r.IntN(3) {
			out = append(out, g.part(fieldKinds[g.r.IntN(len(fieldKinds))]))
		}
	}
	return out
}

func (g *randomDoc) part(kind string) *doc.Node {
	kd := g.reg.Kind(kind)
	n := &doc.Node{ID: g.id(), Kind: kind, Props: map[string]any{}}
	if g.r.IntN(3) == 0 {
		n.Name = g.name()
	}
	for _, spec := range kd.Props {
		if g.r.IntN(5) < 2 {
			n.Props[spec.Name] = g.value(kd, spec, n)
		}
	}
	if (kind == "formselect" || kind == "formmultiselect") && g.r.IntN(4) > 0 {
		var opts []any
		for i := range 1 + g.r.IntN(5) {
			opts = append(opts, map[string]any{"label": g.text(2, 1), "value": fmt.Sprintf("o%d", i), "selected": g.r.IntN(4) == 0})
		}
		n.Props["options"] = opts
	}
	n.Children = g.parts(kd)
	return n
}

// markdownSamples are bits of Markdown for random blocks: headings, lists,
// code, tables, links, emoji, and text a terminal would act on.
var markdownSamples = []string{
	"# Title", "## Sub *title*", "Some **bold** and _italic_ text.", "- one\n- two\n  - nested", "1. first\n2. second",
	"> a quote", "```go\nfmt.Println(\"hi\")\n```", "```go\n// a comment\nx := 1 // and another\n```", "```python\n# a comment\nprint(1)  # and another\n```", "`code`", "| a | b |\n|---|---|\n| 1 | 2 |", "[link](https://charm.land)",
	":smile: :rocket:", "---", "日本語のテキスト", "line\nbreak", "\x1b[31mred\x1b[0m", "tab\there", "", "a very long line of words that wraps at the width of the block and goes on",
}

func (g *randomDoc) markdown() string {
	var parts []string
	for range 1 + g.r.IntN(4) {
		parts = append(parts, markdownSamples[g.r.IntN(len(markdownSamples))])
	}
	return strings.Join(parts, "\n\n")
}

func kindOf(name string) *Kind { return Builtin.Kind(name) }

// trickyNames are names that collide with what the generator writes:
// package-level names, locals, imports, keywords, initialisms.
var trickyNames = []string{
	"main", "app", "screens", "base", "width", "height", "w", "h", "m", "rest", "stretch",
	"lipgloss", "tea", "list", "table", "tree", "strings", "func", "type", "string", "int8",
	"View", "Init", "Update", "Card", "Card view", "render card", "Home", "Home Style", "home style",
	"new Home Model", "Home Model", "Screen 1", "Screen 1 Style", "Part 0", "render Part 0", "part0 Style",
	"ASCII table", "url", "Id", "42 things", "_", "日本", "column", "Column View",
	"focus", "focus next", "set focus", "typing", "layout", "update all", "update focused", "key press", "show", "back",
	"current", "history", "show Terms", "t", "s", "key", "help", "spinner", "textinput", "input", "cmd", "msg", "k", "a",
	"Busy", "Busy Spinner", "new Busy Spinner", "Short Help", "app Keys", "screen ID", "screen Flags",
	"form", "keys", "values", "Values", "Form", "validate Email", "new Signup Form", "form Keeps", "form Drops",
	"markdown", "markdown Block", "new Markdown Block", "render Markdown", "Source", "Intro Source", "reply", "huh", "glamour",
}

func (g *randomDoc) name() string {
	if g.r.IntN(2) == 0 {
		return trickyNames[g.r.IntN(len(trickyNames))]
	}
	return g.text(2, 1)
}

func (g *randomDoc) doc(screens int) *doc.Document {
	d := &doc.Document{Format: doc.Format, Version: doc.Version, Name: "Random"}
	compNames := []string{"Part 0", "Card", "Home", "Card", "Main"}
	for i := range 5 {
		// Later components can nest earlier ones, several levels deep.
		c := &doc.Component{ID: fmt.Sprintf("c%d", i), Name: compNames[i], Root: g.node(1, false)}
		g.comps = append(g.comps, c)
		d.Components = append(d.Components, c)
	}
	screenNames := []string{"Main", "Components", "Home", "App", "main!", "Card"}
	for i := range screens {
		name := fmt.Sprintf("Screen %d", i)
		if i < len(screenNames) {
			name = screenNames[i]
		}
		root := 0
		if !g.borders && g.r.IntN(8) == 0 {
			root = 1 // any kind, not only a container
		}
		s := &doc.Screen{ID: fmt.Sprintf("s%d", i), Name: name, Root: g.node(root, false)}
		if !g.borders && g.r.IntN(3) == 0 {
			for range 1 + g.r.IntN(2) {
				s.Overlays = append(s.Overlays, g.node(1, true))
			}
		}
		d.Screens = append(d.Screens, s)
	}
	g.bindings(d)
	noEndlessRestart(d)
	return d
}

// noEndlessRestart makes the "completed" event binding of a form whose
// fields are all notes do nothing when it would start that form again:
// such a form completes as it starts (Huh moves past a group of notes),
// so starting it again on "completed" loops for ever, in the program as in
// the core, which stops after maxFollowUps messages. Nothing else of the
// document changes, and no number is drawn.
func noEndlessRestart(d *doc.Document) {
	notesOnly := map[string]bool{}
	var walk func(n *doc.Node)
	walk = func(n *doc.Node) {
		if n.Kind == "form" {
			only := true
			for _, grp := range n.Children {
				for _, f := range grp.Children {
					only = only && f.Kind == "formnote"
				}
			}
			notesOnly[n.ID] = only
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, s := range d.Screens {
		walk(s.Root)
		for _, o := range s.Overlays {
			walk(o)
		}
	}
	for _, c := range d.Components {
		walk(c.Root)
	}
	for _, s := range d.Screens {
		for _, b := range s.Keys {
			if b.Event == nil || b.Event.Name != "completed" || b.Action != doc.ActionWidget || b.Target != b.Event.Path {
				continue
			}
			parts := strings.Split(b.Event.Path, "/")
			if notesOnly[parts[len(parts)-1]] {
				b.Action, b.Target, b.Verb, b.Value = doc.ActionNone, "", "", nil
			}
		}
	}
}

// keyPool are keystrokes for random bindings.
var keyPool = strings.Fields("q ctrl+c tab shift+tab esc enter ctrl+n ctrl+p f1 x ? up down pgdown ctrl+s space alt+x a ctrl+t f5 ctrl+o")

// bindingNames are names for random bindings: they become key map fields
// and handler methods.
var bindingNames = []string{"Quit", "Next", "Back", "", "Update", "View", "Init", "setFocus", "focus next", "typing", "keyPress",
	"Short help", "Full help", "show", "back", "update all", "layout", "width", "height", "focus", "current", "history",
	"Help", "func", "日本", "42", "Submit", "Submit", "m", "app", "keys", "Keys", "Key Map", "Screen"}

// bindings gives the document random key bindings and focus orders.
func (g *randomDoc) bindings(d *doc.Document) {
	r := g.r
	pool := append([]string(nil), keyPool...)
	r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
	take := func(from *[]string) []string {
		n := 1 + r.IntN(2)
		if n > len(*from) {
			n = len(*from)
		}
		out := append([]string(nil), (*from)[:n]...)
		*from = (*from)[n:]
		return out
	}
	newBinding := func(keys []string, actions []string, s *doc.Screen) *doc.Binding {
		b := &doc.Binding{ID: g.id(), Name: bindingNames[r.IntN(len(bindingNames))], Keys: keys, Action: actions[r.IntN(len(actions))]}
		if r.IntN(3) > 0 {
			b.Help = g.text(2, 1)
		}
		switch b.Action {
		case doc.ActionScreen:
			b.Target = d.Screens[r.IntN(len(d.Screens))].ID
		case doc.ActionOverlay:
			b.Target = s.Overlays[r.IntN(len(s.Overlays))].ID
		case doc.ActionWidget:
			var ws []eventWidget
			for _, w := range eventWidgets(analyze(g.reg, d), s) {
				if len(w.kind.Widget.Verbs) > 0 {
					ws = append(ws, w)
				}
			}
			w := ws[r.IntN(len(ws))]
			v := w.kind.Widget.Verbs[r.IntN(len(w.kind.Widget.Verbs))]
			b.Target, b.Verb = w.path, v.Name
			if v.Value != nil {
				n := v.Value.Min + g.m().IntN(v.Value.Max-v.Value.Min+1)
				b.Value = &n
			}
		}
		// Some bindings move a spring instead, when the screen has one.
		if s != nil && len(b.Keys) > 0 && g.m().IntN(4) == 0 {
			if ms := motionBlocks(analyze(g.reg, d), s); len(ms) > 0 {
				mr := g.m()
				b.Action, b.Target, b.Verb, b.Value = doc.ActionAnimate, ms[mr.IntN(len(ms))], doc.AnimateVerbs[mr.IntN(len(doc.AnimateVerbs))], nil
				if b.Verb != doc.AnimateBack {
					n := []int{0, 1, 5, 12, 24, 40, -8, -30, MaxTerminal, -MaxTerminal}[mr.IntN(10)]
					b.Value = &n
				}
			}
		}
		return b
	}
	appPool := pool[:8]
	appActions := []string{doc.ActionNone, doc.ActionScreen, doc.ActionBack, doc.ActionQuit, doc.ActionFocusNext, doc.ActionFocusPrev}
	for len(appPool) > 0 && r.IntN(4) > 0 {
		d.Keys = append(d.Keys, newBinding(take(&appPool), appActions, nil))
	}
	rest := pool[8:]
	a := analyze(g.reg, d)
	for _, s := range d.Screens {
		free := append([]string(nil), rest...)
		actions := append([]string(nil), appActions...)
		if len(s.Overlays) > 0 {
			actions = append(actions, doc.ActionOverlay, doc.ActionOverlay)
		}
		for _, w := range eventWidgets(a, s) {
			if len(w.kind.Widget.Verbs) > 0 {
				actions = append(actions, doc.ActionWidget, doc.ActionWidget, doc.ActionWidget)
				break
			}
		}
		for len(free) > 0 && r.IntN(3) > 0 {
			s.Keys = append(s.Keys, newBinding(take(&free), actions, s))
		}
		// Event bindings on the screen's widgets with events, mixed in.
		for _, w := range eventWidgets(a, s) {
			for _, ev := range w.kind.Widget.Events {
				if r.IntN(3) == 0 {
					continue
				}
				b := newBinding(nil, actions, s)
				b.Keys = nil
				b.Event = &doc.Event{Path: w.path, Name: ev.Name}
				at := r.IntN(len(s.Keys) + 1)
				s.Keys = append(s.Keys[:at], append([]*doc.Binding{b}, s.Keys[at:]...)...)
			}
		}
		// "Came to rest" on the blocks with motion: anywhere, at home, away.
		for _, path := range motionBlocks(a, s) {
			for _, where := range []string{"", doc.RestHome, doc.RestAway} {
				if g.m().IntN(3) > 0 {
					continue
				}
				b := g.restBinding(d, s, actions)
				b.Event = &doc.Event{Path: path, Name: doc.EventRest, At: where}
				at := g.m().IntN(len(s.Keys) + 1)
				s.Keys = append(s.Keys[:at], append([]*doc.Binding{b}, s.Keys[at:]...)...)
			}
		}
		stops := a.focusOrder(s)
		r.Shuffle(len(stops), func(i, j int) { stops[i], stops[j] = stops[j], stops[i] })
		for _, st := range stops[:r.IntN(len(stops)+1)] {
			s.Focus = append(s.Focus, st.path)
		}
		if r.IntN(4) == 0 {
			s.Focus = append(s.Focus, "nowhere", g.id()+"/"+g.id())
		}
	}
}

// eventWidget is a widget of a screen whose kind has events or verbs.
type eventWidget struct {
	path string
	kind *Kind
}

// eventWidgets lists the widgets of a screen whose kind has events or
// verbs, through the components placed on it.
func eventWidgets(a *analysis, s *doc.Screen) []eventWidget {
	var out []eventWidget
	var walk func(n *doc.Node, insts []string)
	walk = func(n *doc.Node, insts []string) {
		if n.Kind == "instance" {
			if c := a.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]string(nil), insts...), n.ID))
			}
			return
		}
		k := a.reg.Kind(n.Kind)
		if k.Widget != nil && len(k.Widget.Events)+len(k.Widget.Verbs) > 0 {
			out = append(out, eventWidget{path: doc.FocusPath(insts, n.ID), kind: k})
		}
		if k.holdsParts() {
			return
		}
		for _, ch := range n.Children {
			walk(ch, insts)
		}
	}
	walk(s.Root, nil)
	for _, o := range s.Overlays {
		walk(o, nil)
	}
	return out
}

// restBinding is a random binding for a "came to rest" event, drawn apart
// from the rest of the document (see mr).
func (g *randomDoc) restBinding(d *doc.Document, s *doc.Screen, actions []string) *doc.Binding {
	saved := g.r
	g.r = g.m()
	defer func() { g.r = saved }()
	b := &doc.Binding{ID: g.id(), Name: bindingNames[g.r.IntN(len(bindingNames))], Action: actions[g.r.IntN(len(actions))]}
	switch b.Action {
	case doc.ActionScreen:
		b.Target = d.Screens[g.r.IntN(len(d.Screens))].ID
	case doc.ActionOverlay:
		b.Target = s.Overlays[g.r.IntN(len(s.Overlays))].ID
	case doc.ActionWidget:
		var ws []eventWidget
		for _, w := range eventWidgets(analyze(g.reg, d), s) {
			if len(w.kind.Widget.Verbs) > 0 {
				ws = append(ws, w)
			}
		}
		w := ws[g.r.IntN(len(ws))]
		v := w.kind.Widget.Verbs[g.r.IntN(len(w.kind.Widget.Verbs))]
		b.Target, b.Verb = w.path, v.Name
		if v.Value != nil {
			n := v.Value.Min + g.r.IntN(v.Value.Max-v.Value.Min+1)
			b.Value = &n
		}
	}
	if ms := motionBlocks(analyze(g.reg, d), s); len(ms) > 0 && g.r.IntN(3) == 0 {
		b.Action, b.Target, b.Verb = doc.ActionAnimate, ms[g.r.IntN(len(ms))], doc.AnimateVerbs[g.r.IntN(len(doc.AnimateVerbs))]
		b.Value = nil
		if b.Verb != doc.AnimateBack {
			n := []int{0, 3, 12, -6, 40}[g.r.IntN(5)]
			b.Value = &n
		}
	}
	return b
}

// motionBlocks lists the paths of the blocks of a screen that have motion,
// through the components placed on it.
func motionBlocks(a *analysis, s *doc.Screen) []string {
	var out []string
	var walk func(n *doc.Node, insts []string)
	walk = func(n *doc.Node, insts []string) {
		if n.Motion != nil {
			out = append(out, doc.FocusPath(insts, n.ID))
		}
		if n.Kind == "instance" {
			if c := a.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]string(nil), insts...), n.ID))
			}
			return
		}
		if k := a.reg.Kind(n.Kind); k.holdsParts() {
			return
		}
		for _, ch := range n.Children {
			walk(ch, insts)
		}
	}
	walk(s.Root, nil)
	for _, o := range s.Overlays {
		walk(o, nil)
	}
	return out
}

// eventPool are keys a random session presses besides the bindings.
var eventPool = strings.Fields("a b z A é 日 1 space backspace left right up down enter enter tab home end delete pgdown pgup ctrl+a ctrl+e ctrl+k ctrl+w alt+b / / esc j k l h g G ?")

// events returns a random session on a screen: keys, bindings, text,
// pastes, resizes and time passing.
func (g *randomDoc) events(d *doc.Document, s *doc.Screen, n int) []Event {
	r := g.r
	var bound []string
	for _, b := range d.Keys {
		bound = append(bound, b.Keys...)
	}
	for _, sc := range d.Screens {
		for _, b := range sc.Keys {
			bound = append(bound, b.Keys...)
		}
	}
	app, err := NewApp(g.reg, d, s.ID)
	if err != nil {
		panic(err)
	}
	// A screen whose focus order holds a list gets filter bursts, so that
	// lists are really filtered and their replies (held at random by the
	// run's hold schedule) reach the invariant.
	lists, forms := false, false
	for _, st := range app.a.focusOrder(s) {
		lists = lists || st.kind.Name == "itemlist"
		forms = forms || st.kind.Name == "form"
	}
	sizes := [][2]int{{80, 24}, {44, 14}, {120, 40}, {7, 3}, {1, 1}, {30, 9}}
	out := []Event{{Type: "resize", Width: 80, Height: 24}}
	for range n {
		x := r.IntN(20)
		if lists && r.IntN(4) == 0 {
			x = 20
		}
		if forms && r.IntN(2) == 0 {
			x = 21
		}
		switch {
		case x == 21:
			// A form being filled in: typed text, choices, enter and tab to
			// move on (or to see a check fail), and its abort keys.
			for range 2 + r.IntN(8) {
				k := formKeys[r.IntN(len(formKeys))]
				if k == "word" {
					for _, c := range []string{"h", "e", "l", "l", "o", "w"}[:1+r.IntN(6)] {
						out = append(out, Event{Type: "key", Key: c})
					}
					continue
				}
				out = append(out, Event{Type: "key", Key: k})
			}
		case x == 20:
			out = append(out, Event{Type: "key", Key: "/"})
			for range 1 + r.IntN(3) {
				out = append(out, Event{Type: "key", Key: string(rune('a' + r.IntN(26)))})
			}
			out = append(out, Event{Type: "key", Key: []string{"enter", "enter", "esc", "down"}[r.IntN(4)]})
			if len(bound) > 0 && r.IntN(2) == 0 {
				// Another binding (the focus moving on, often) while the
				// replies are still on their way.
				out = append(out, Event{Type: "key", Key: bound[r.IntN(len(bound))]})
			}
		case x < 7 && len(bound) > 0:
			out = append(out, Event{Type: "key", Key: bound[r.IntN(len(bound))]})
		case x < 14:
			out = append(out, Event{Type: "key", Key: eventPool[r.IntN(len(eventPool))]})
		case x < 15:
			out = append(out, Event{Type: "paste", Text: g.text(2, 2)})
			// Paste then Tab: a text input with suggestions must not
			// complete a stale one (a Bubbles bug the export works around).
			if r.IntN(2) == 0 {
				out = append(out, Event{Type: "key", Key: "tab"})
			}
		case x < 16 && r.IntN(2) == 0:
			out = append(out, Event{Type: "wheel", Dir: []string{"up", "down"}[r.IntN(2)]})
		case x < 17:
			size := sizes[r.IntN(len(sizes))]
			out = append(out, Event{Type: "resize", Width: size[0], Height: size[1]})
		case x < 18:
			// Time up to the next thing that waits for it: a tick, a frame.
			out = append(out, Event{Type: "tick"})
		default:
			// Time passing: a frame or two of a spring, or more.
			out = append(out, Event{Type: "time", Ms: []int{5, 17, 34, 100, 250, 600}[r.IntN(6)]})
		}
	}
	return out
}

// formKeys are the keys of a random form burst ("word" types a few
// letters).
var formKeys = strings.Fields("word word word enter enter enter enter tab tab shift+tab down down up x space y n left right / esc ctrl+c backspace ctrl+u home")

// randomRuns returns a random session for each screen.
func (g *randomDoc) randomRuns(d *doc.Document, n int) []run {
	var out []run
	for _, s := range d.Screens {
		out = append(out, run{name: s.Name + " random", start: s.ID, events: g.events(d, s, n), hold: holdSome(uint64(g.next))})
	}
	return out
}
