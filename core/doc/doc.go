// Package doc defines the parfait document: a project of screens and reusable
// components, each a tree of nodes. The JSON form is described by
// schema/document.schema.json at the repository root.
package doc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Format is the value of the "format" field of every parfait document.
const Format = "parfait"

// formerFormat is what "format" said while parfait was called easel. Such a
// document is read as it is, and saved with Format.
const formerFormat = "easel"

// Version is the document version this build writes. Parse reads every
// earlier version too and migrates it (see Migrate).
//
//   - 1: stage 1, layout only; exported apps quit on q and ctrl+c.
//   - 2: key bindings (app-wide and per screen), the focus order of each
//     screen and the Bubbles widgets. Quitting became a binding.
//   - 3: event bindings (a list item chosen, a timer running out...), the
//     rest of Bubbles, and containers that fill their background across
//     gaps and around shorter children. Version 2 documents keep their
//     content; they draw without the holes their backgrounds had.
//   - 4: forms (Huh) and Markdown blocks (Glamour). Version 3 documents
//     keep their content as they are. From version 4 on, a document with a
//     field this parfait does not know is refused, not read without it: an
//     parfait that adds a field writes a newer version, so an older parfait
//     says to update instead of dropping what it cannot see.
//   - 5: motion (Harmonica): a block's spring (Node.Motion), the "animate"
//     action, the "came to rest" event (Event.At) and verbs that carry a
//     value (Binding.Value: animate to 24 cells, set a progress bar to 80%).
//     Version 4 documents keep their content as they are.
const Version = 5

// strictFrom is the first version whose documents may hold no field this
// parfait does not know.
const strictFrom = 4

// Document is a parfait project.
type Document struct {
	Format     string       `json:"format"`
	Version    int          `json:"version"`
	Name       string       `json:"name"`
	Module     string       `json:"module,omitempty"`
	Screens    []*Screen    `json:"screens"`
	Components []*Component `json:"components,omitempty"`
	// Keys are the key bindings that work on every screen.
	Keys []*Binding `json:"keys,omitempty"`
}

// Screen is one screen of the application. Root is laid out in the terminal;
// Overlays are drawn on top of it with Lip Gloss layers, each placed by its
// anchor and offset props.
type Screen struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Root     *Node   `json:"root"`
	Overlays []*Node `json:"overlays,omitempty"`
	// Keys are the key bindings of this screen.
	Keys []*Binding `json:"keys,omitempty"`
	// Focus orders the widgets that take the keyboard, by focus path (see
	// FocusPath). Paths that lead nowhere are ignored, and focusable widgets
	// it does not list come after the listed ones, in document order.
	Focus []string `json:"focus,omitempty"`
}

// Binding is a key binding (keys that run an action) or, on a screen, an
// event binding: an event of one of its widgets that runs an action.
type Binding struct {
	ID string `json:"id"`
	// Name names the binding in the Go code (a field of the key map, the
	// handler method) and is what the help shows when Help is empty.
	Name string `json:"name,omitempty"`
	// Keys are keystrokes as Bubble Tea writes them: "q", "ctrl+c", "enter",
	// "shift+tab", "space". An event binding has none.
	Keys []string `json:"keys,omitempty"`
	// Event is set on an event binding: the widget and its event.
	Event *Event `json:"event,omitempty"`
	// Help is the description the help widget shows next to the first key.
	// A binding without one is left out of the help.
	Help   string `json:"help,omitempty"`
	Action string `json:"action"`
	// Target is the screen ID of ActionScreen, the overlay root ID of
	// ActionOverlay and the widget path of ActionWidget (as Event.Path).
	Target string `json:"target,omitempty"`
	// Verb is what ActionWidget tells the widget to do, one its kind
	// declares ("toggle", "restart"), and what ActionAnimate does with the
	// block's spring (AnimateTo, AnimateBack, AnimateToggle).
	Verb string `json:"verb,omitempty"`
	// Value is the number a verb takes: the cells ActionAnimate moves the
	// block to (AnimateTo, AnimateToggle), the percent a progress bar is set
	// to or moves by.
	Value *int `json:"value,omitempty"`
}

// What ActionAnimate does with the spring of its Target block.
const (
	AnimateTo     = "to"     // move to Value
	AnimateBack   = "back"   // move back to the designed value
	AnimateToggle = "toggle" // move to Value, or back when it is going there
)

// AnimateVerbs lists the verbs of ActionAnimate.
var AnimateVerbs = []string{AnimateTo, AnimateBack, AnimateToggle}

// Event names an event of a widget: the path of the widget (as FocusPath
// writes it: the instances that lead to it, then its ID) and the name of
// the event, one its kind declares ("chosen", "timeout", "selected").
type Event struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// At narrows the "came to rest" event of a block with motion (Name
	// EventRest; Path its path): RestHome, at its designed value; RestAway,
	// anywhere else; "" wherever it comes to rest.
	At string `json:"at,omitempty"`
}

// EventRest is the event of a block with motion that fires when its spring
// comes to rest.
const EventRest = "rest"

// Where a "came to rest" event fires (Event.At).
const (
	RestHome = "home" // at the block's designed value
	RestAway = "away" // anywhere else
)

// Binding actions.
const (
	ActionNone      = "none"      // nothing built in: a handler method for your own code
	ActionScreen    = "screen"    // show the Target screen
	ActionBack      = "back"      // show the previous screen
	ActionQuit      = "quit"      // quit the program
	ActionFocusNext = "focusNext" // give the keyboard to the next widget
	ActionFocusPrev = "focusPrev" // give the keyboard to the previous widget
	ActionOverlay   = "overlay"   // show or hide the Target overlay
	ActionWidget    = "widget"    // tell the Target widget to do Verb (start a timer)
	ActionAnimate   = "animate"   // move the spring of the Target block (Verb, Value)
)

// Actions lists every binding action.
var Actions = []string{ActionNone, ActionScreen, ActionBack, ActionQuit, ActionFocusNext, ActionFocusPrev, ActionOverlay, ActionWidget, ActionAnimate}

// FocusPath is the focus path of a widget: the IDs of the instances that
// lead to it, then its own, joined by "/". A widget placed directly on the
// screen has its node ID as path.
func FocusPath(instances []string, id string) string {
	return strings.Join(append(append([]string(nil), instances...), id), "/")
}

// Component is a reusable piece of UI the user made. Instances of it are
// nodes of kind "instance" whose "component" prop holds the component ID.
type Component struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Root *Node  `json:"root"`
}

// Node is one element of a screen or component tree. Props hold only the
// values that differ from the defaults of the node's kind.
type Node struct {
	ID       string         `json:"id"`
	Kind     string         `json:"kind"`
	Name     string         `json:"name,omitempty"`
	Props    map[string]any `json:"props,omitempty"`
	Children []*Node        `json:"children,omitempty"`
	// Motion, when set, gives the block a spring that moves one of its
	// numbers (see Motion).
	Motion *Motion `json:"motion,omitempty"`
}

// Motion is a spring (github.com/charmbracelet/harmonica) that moves one
// number of a block, in cells: its offset from where the layout puts it, or
// its width or height. The block is designed at rest; the "animate" action
// moves it, and the "came to rest" event follows it.
type Motion struct {
	// Prop is what moves: MoveX or MoveY (the offset), MoveWidth or
	// MoveHeight (the block's fixed size, which is its designed value).
	Prop string `json:"prop"`
	// Value is the designed offset of MoveX and MoveY, in cells.
	Value int `json:"value,omitempty"`
	// From, when set, is where the block appears from each time its screen
	// or overlay is shown: it moves from there to its designed value.
	From *int `json:"from,omitempty"`
	// Frequency and Damping are the spring's angular frequency (how fast)
	// and damping ratio (how bouncy: below 1 it overshoots), as
	// harmonica.NewSpring takes them.
	Frequency float64 `json:"frequency"`
	Damping   float64 `json:"damping"`
}

// What a Motion moves.
const (
	MoveX      = "x"
	MoveY      = "y"
	MoveWidth  = "width"
	MoveHeight = "height"
)

// Parse decodes a document, migrates it to the current version and checks
// it.
func Parse(data []byte) (*Document, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("document is not valid JSON: %w", err)
	}
	var d Document
	dec := json.NewDecoder(bytes.NewReader(data))
	if head.Version >= strictFrom {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&d); err != nil {
		if name, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
			return nil, fmt.Errorf("document has a field this parfait does not know, %s: it may come from a newer parfait; update parfait to open it", name)
		}
		return nil, fmt.Errorf("document is not valid JSON: %w", err)
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("document is not valid JSON: more follows the document")
	}
	if err := d.Migrate(); err != nil {
		return nil, err
	}
	if err := d.Check(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Migrate brings a document of an earlier version to the current one, in
// place. A document of the current version is left as it is.
func (d *Document) Migrate() error {
	if d.Format == formerFormat {
		d.Format = Format
	}
	if d.Format != Format {
		return fmt.Errorf("not a parfait document (format %q)", d.Format)
	}
	if d.Version < 1 {
		return fmt.Errorf("document version %d is not valid", d.Version)
	}
	if d.Version > Version {
		return fmt.Errorf("document version %d is newer than this parfait (version %d): update parfait to open it", d.Version, Version)
	}
	switch {
	case d.Version < strictFrom:
		// Read as it was: what it did not know is dropped.
		d.laterFields(true)
	case d.Version < 5:
		if name := d.laterFields(false); name != "" {
			return fmt.Errorf("document version %d has a field it cannot have, %q: it may come from a newer parfait that wrote the wrong version", d.Version, name)
		}
	}
	if d.Version == 1 {
		// Stage 1 exports quit on q and ctrl+c: keep that, as a binding.
		ids := d.ids()
		id := "k_quit"
		for i := 2; ids[id]; i++ {
			id = "k_quit" + strconv.Itoa(i)
		}
		d.Keys = append([]*Binding{{ID: id, Name: "Quit", Keys: []string{"q", "ctrl+c"}, Help: "quit", Action: ActionQuit}}, d.Keys...)
		d.Version = 2
	}
	if d.Version == 2 {
		// Nothing to rewrite: version 3 only adds. Containers with a
		// background now fill it across their gaps and around shorter
		// children, which version 2 left as holes.
		d.Version = 3
	}
	if d.Version == 3 {
		// Version 4 adds forms and Markdown, and refuses fields it does not
		// know from now on. Forms existed before version 4 only in builds
		// that were never released, with props version 4 no longer has: a
		// file picker field's checks (Huh cannot hold them) and a text
		// field's external editor (its text reaches every form). They go.
		dropped := map[string][]string{"formfilepicker": {"required", "ownCheck"}, "formtext": {"editor"}}
		d.walkAll(func(n *Node) {
			for _, name := range dropped[n.Kind] {
				delete(n.Props, name)
			}
		})
		d.Version = 4
	}
	if d.Version == 4 {
		// Version 5 adds motion and only adds.
		d.Version = 5
	}
	return nil
}

// laterFields reports the first field of version 5 a document of an earlier
// version holds ("" for none), and drops them all when drop is set: a
// document before version 4 dropped what it did not know, as it is read.
func (d *Document) laterFields(drop bool) string {
	found := ""
	note := func(name string) {
		if found == "" {
			found = name
		}
	}
	d.walkAll(func(n *Node) {
		if n.Motion != nil {
			note("motion")
			if drop {
				n.Motion = nil
			}
		}
	})
	bindings := append([]*Binding(nil), d.Keys...)
	for _, s := range d.Screens {
		if s != nil {
			bindings = append(bindings, s.Keys...)
		}
	}
	for _, b := range bindings {
		if b == nil {
			continue
		}
		if b.Value != nil {
			note("value")
			if drop {
				b.Value = nil
			}
		}
		if b.Event != nil && b.Event.At != "" {
			note("at")
			if drop {
				b.Event.At = ""
			}
		}
	}
	return found
}

// walkAll calls fn for every node of the document: its screens, their
// overlays and its components.
func (d *Document) walkAll(fn func(n *Node)) {
	visit := func(n *Node) bool {
		if n != nil {
			fn(n)
		}
		return true
	}
	for _, s := range d.Screens {
		if s == nil {
			continue
		}
		Walk(s.Root, visit)
		for _, o := range s.Overlays {
			Walk(o, visit)
		}
	}
	for _, c := range d.Components {
		if c != nil {
			Walk(c.Root, visit)
		}
	}
}

// ids returns every ID the document uses, without checking them.
func (d *Document) ids() map[string]bool {
	ids := map[string]bool{}
	visit := func(n *Node) bool {
		if n != nil {
			ids[n.ID] = true
		}
		return true
	}
	for _, s := range d.Screens {
		if s == nil {
			continue
		}
		ids[s.ID] = true
		Walk(s.Root, visit)
		for _, o := range s.Overlays {
			Walk(o, visit)
		}
		for _, b := range s.Keys {
			if b != nil {
				ids[b.ID] = true
			}
		}
	}
	for _, c := range d.Components {
		if c == nil {
			continue
		}
		ids[c.ID] = true
		Walk(c.Root, visit)
	}
	for _, b := range d.Keys {
		if b != nil {
			ids[b.ID] = true
		}
	}
	return ids
}

var idPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

// Check verifies the structural rules that the JSON Schema cannot express:
// unique IDs, known component references and no component that contains
// itself. Kind-specific prop checks live in the core registry.
func (d *Document) Check() error {
	if d.Format != Format {
		return fmt.Errorf("not a parfait document (format %q)", d.Format)
	}
	if d.Version != Version {
		if d.Version > Version {
			return fmt.Errorf("document version %d is newer than this parfait (version %d): update parfait to open it", d.Version, Version)
		}
		return fmt.Errorf("document version %d needs migrating to version %d", d.Version, Version)
	}
	if len(d.Screens) == 0 {
		return errors.New("a document needs at least one screen")
	}
	ids := map[string]bool{}
	use := func(id, what string) error {
		if !idPattern.MatchString(id) {
			return fmt.Errorf("%s has an invalid id %q", what, id)
		}
		if ids[id] {
			return fmt.Errorf("id %q is used twice", id)
		}
		ids[id] = true
		return nil
	}
	comps := map[string]*Component{}
	for _, c := range d.Components {
		if c == nil || c.Root == nil {
			return errors.New("a component has no root node")
		}
		if err := use(c.ID, "component "+c.Name); err != nil {
			return err
		}
		comps[c.ID] = c
	}
	var checkNode func(n *Node) error
	checkNode = func(n *Node) error {
		if n == nil {
			return errors.New("a node is null")
		}
		if err := use(n.ID, "node "+n.Name); err != nil {
			return err
		}
		if n.Kind == "" {
			return fmt.Errorf("a block %shas no kind", nameOrNothing(n.Name))
		}
		if n.Kind == "instance" {
			ref, _ := n.Props["component"].(string)
			if _, ok := comps[ref]; !ok {
				return fmt.Errorf("a copy %sis of a component the document does not have", nameOrNothing(n.Name))
			}
		}
		for _, c := range n.Children {
			if err := checkNode(c); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range d.Screens {
		if s == nil || s.Root == nil {
			return errors.New("a screen has no root node")
		}
		if err := use(s.ID, "screen "+s.Name); err != nil {
			return err
		}
		if err := checkNode(s.Root); err != nil {
			return err
		}
		for _, o := range s.Overlays {
			if err := checkNode(o); err != nil {
				return err
			}
		}
	}
	for _, c := range d.Components {
		if err := checkNode(c.Root); err != nil {
			return err
		}
	}
	if err := d.checkBindings(use); err != nil {
		return err
	}
	if path := d.componentCycle(); path != nil {
		return fmt.Errorf("component %q contains itself (%s)", path[0], strings.Join(path, " → "))
	}
	return d.checkSize()
}

// checkBindings checks the key bindings: unique IDs, known actions and
// targets. Keystrokes are checked by the core, which knows Bubble Tea's key
// names.
func (d *Document) checkBindings(use func(id, what string) error) error {
	screens := map[string]bool{}
	for _, s := range d.Screens {
		screens[s.ID] = true
	}
	check := func(b *Binding, s *Screen) error {
		if b == nil {
			return errors.New("a key binding is null")
		}
		if err := use(b.ID, "key binding "+b.Name); err != nil {
			return err
		}
		what := "the key binding " + strconv.Quote(b.Name)
		if b.Event != nil {
			what = "the event binding " + strconv.Quote(b.Name)
			if s == nil {
				return fmt.Errorf("%s works on every screen, but events belong to the widgets of a screen", what)
			}
			if len(b.Keys) > 0 {
				return fmt.Errorf("%s has keys: an event binding runs on its event", what)
			}
			if b.Event.Path == "" || b.Event.Name == "" {
				return fmt.Errorf("%s names no widget or no event", what)
			}
		} else if len(b.Keys) == 0 {
			return fmt.Errorf("%s has no keys", what)
		}
		if b.Verb != "" && b.Action != ActionWidget && b.Action != ActionAnimate {
			return fmt.Errorf("%s has a verb its action does not take", what)
		}
		if b.Value != nil && b.Action != ActionWidget && b.Action != ActionAnimate {
			return fmt.Errorf("%s has a value its action does not take", what)
		}
		if b.Event != nil && b.Event.At != "" && (b.Event.Name != EventRest || (b.Event.At != RestHome && b.Event.At != RestAway)) {
			return fmt.Errorf("%s has a place of rest its event does not take", what)
		}
		switch b.Action {
		case ActionNone, ActionBack, ActionQuit, ActionFocusNext, ActionFocusPrev:
			if b.Target != "" {
				return fmt.Errorf("%s has a target its action does not take", what)
			}
		case ActionWidget:
			if s == nil {
				return fmt.Errorf("%s works on every screen, but widgets belong to a screen", what)
			}
			if b.Target == "" || b.Verb == "" {
				return fmt.Errorf("%s names no widget or nothing for it to do", what)
			}
		case ActionAnimate:
			if s == nil {
				return fmt.Errorf("%s works on every screen, but the blocks it moves belong to a screen", what)
			}
			if b.Target == "" {
				return fmt.Errorf("%s names no block to move", what)
			}
			switch b.Verb {
			case AnimateTo, AnimateToggle:
				if b.Value == nil {
					return fmt.Errorf("%s says no value to move the block to", what)
				}
			case AnimateBack:
				if b.Value != nil {
					return fmt.Errorf("%s moves the block back to its designed value and takes no value", what)
				}
			default:
				return fmt.Errorf("%s has an unknown way to move %q", what, b.Verb)
			}
		case ActionScreen:
			if !screens[b.Target] {
				return fmt.Errorf("%s shows a screen that does not exist (%q)", what, b.Target)
			}
		case ActionOverlay:
			if s == nil {
				return fmt.Errorf("%s works on every screen, so it cannot show or hide an overlay", what)
			}
			found := false
			for _, o := range s.Overlays {
				found = found || o.ID == b.Target
			}
			if !found {
				return fmt.Errorf("%s shows or hides an overlay that is not on the screen %q", what, s.Name)
			}
		default:
			return fmt.Errorf("%s has an unknown action %q", what, b.Action)
		}
		return nil
	}
	for _, b := range d.Keys {
		if err := check(b, nil); err != nil {
			return err
		}
	}
	for _, s := range d.Screens {
		for _, b := range s.Keys {
			if err := check(b, s); err != nil {
				return err
			}
		}
	}
	return nil
}

// Limits keep a hostile or broken document from freezing the editor: the
// core renders on the browser's main thread.
const (
	MaxDepth = 64     // nesting of nodes, instances included
	MaxNodes = 20000  // nodes in the document
	MaxDrawn = 100000 // nodes drawn for one screen, with every instance expanded
)

// componentCycle returns the names along a chain of components that leads
// back to its start, or nil. Components are told apart by ID: two may share
// a name.
func (d *Document) componentCycle() []string {
	const (
		unseen = iota
		open
		done
	)
	state := map[string]int{}
	var stack []*Component
	var visit func(c *Component) []string
	visit = func(c *Component) []string {
		switch state[c.ID] {
		case open:
			var names []string
			for i := len(stack) - 1; i >= 0; i-- {
				names = append([]string{stack[i].Name}, names...)
				if stack[i].ID == c.ID {
					break
				}
			}
			return append(names, c.Name)
		case done:
			return nil
		}
		state[c.ID] = open
		stack = append(stack, c)
		var found []string
		Walk(c.Root, func(n *Node) bool {
			if found == nil && n.Kind == "instance" {
				if ref := d.Component(instanceRef(n)); ref != nil {
					found = visit(ref)
				}
			}
			return found == nil
		})
		stack = stack[:len(stack)-1]
		state[c.ID] = done
		return found
	}
	for _, c := range d.Components {
		if p := visit(c); p != nil {
			return p
		}
	}
	return nil
}

func instanceRef(n *Node) string {
	s, _ := n.Props["component"].(string)
	return s
}

// checkSize enforces MaxDepth, MaxNodes and MaxDrawn. It runs after the
// cycle check, so instance expansion terminates.
func (d *Document) checkSize() error {
	type measure struct{ depth, drawn int }
	memo := map[string]measure{}
	var size func(n *Node) measure
	size = func(n *Node) measure {
		m := measure{depth: 1, drawn: 1}
		if n.Kind == "instance" {
			if c := d.Component(instanceRef(n)); c != nil {
				cm, ok := memo[c.ID]
				if !ok {
					cm = size(c.Root)
					memo[c.ID] = cm
				}
				m.depth += cm.depth
				m.drawn = min(MaxDrawn+1, m.drawn+cm.drawn)
			}
		}
		for _, ch := range n.Children {
			cm := size(ch)
			m.depth = max(m.depth, cm.depth+1)
			m.drawn = min(MaxDrawn+1, m.drawn+cm.drawn)
		}
		return m
	}
	nodes := 0
	count := func(n *Node) bool { nodes++; return true }
	check := func(where string, roots ...*Node) error {
		drawn := 0
		for _, r := range roots {
			Walk(r, count)
			m := size(r)
			if m.depth > MaxDepth {
				return fmt.Errorf("%s nests %d levels deep, more than the %d parfait handles", where, m.depth, MaxDepth)
			}
			drawn += m.drawn
		}
		if drawn > MaxDrawn {
			return fmt.Errorf("%s draws more than %d blocks once its components are expanded", where, MaxDrawn)
		}
		return nil
	}
	for _, s := range d.Screens {
		if err := check("screen "+strconv.Quote(s.Name), append([]*Node{s.Root}, s.Overlays...)...); err != nil {
			return err
		}
	}
	for _, c := range d.Components {
		if err := check("component "+strconv.Quote(c.Name), c.Root); err != nil {
			return err
		}
	}
	if nodes > MaxNodes {
		return fmt.Errorf("the document has %d blocks, more than the %d parfait handles", nodes, MaxNodes)
	}
	return nil
}

// Screen returns the screen with the given ID, or nil.
func (d *Document) Screen(id string) *Screen {
	for _, s := range d.Screens {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// Component returns the component with the given ID, or nil.
func (d *Document) Component(id string) *Component {
	for _, c := range d.Components {
		if c.ID == id {
			return c
		}
	}
	return nil
}

// Walk calls fn for n and its descendants, depth first. Returning false
// skips the children of that node.
func Walk(n *Node, fn func(*Node) bool) {
	if n == nil || !fn(n) {
		return
	}
	for _, c := range n.Children {
		Walk(c, fn)
	}
}

// nameOrNothing is a quoted name and a space, or "" for a block without a
// name: messages name blocks as the user knows them, never by ID.
func nameOrNothing(name string) string {
	if name == "" {
		return ""
	}
	return fmt.Sprintf("%q ", name)
}
