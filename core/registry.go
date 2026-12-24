package core

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/adzpm/parfait/core/doc"
)

// Kind describes one component kind: its properties, how the core renders it
// and how the code generator writes it. Every kind the editor offers is a
// registered Kind; later stages add Bubbles, Huh, Glamour and Harmonica kinds
// the same way.
type Kind struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Icon        string `json:"icon"`

	// Module names the wasm binary that renders this kind. "" means the core
	// binary. A kind whose renderer lives in another, lazily loaded binary
	// (Glamour is the expected one) sets Module and leaves Content nil: the
	// core then asks the host for the rendered content through
	// RenderRequest.External and lays it out like any other block.
	Module string `json:"module,omitempty"`
	// External gives the arguments the host renders a node of a Module
	// kind from, at an inner width (known or not): the key of the content
	// is made of them, so content rendered from other arguments never
	// stands for it.
	External func(p Props, width int, known bool) map[string]any `json:"-"`

	// Container kinds lay out child nodes; others are leaves.
	Container bool `json:"container,omitempty"`

	// Owns marks a kind whose children are parts of its widget, not blocks
	// of the layout: a form's groups, a group's fields. The kind builds its
	// widget from them, and every walk of the layout (the fields of a model,
	// the focus order, sizes, events, backgrounds) stops at it.
	Owns bool `json:"owns,omitempty"`
	// Parents lists the kinds a node of this kind can sit in, for a kind
	// that is a part of another kind's widget (a field sits in a group). Such
	// a node is never a root, and a kind that Owns its children takes only
	// kinds that list it.
	Parents []string `json:"parents,omitempty"`
	// Template is what a node of the kind holds when it is added from the
	// palette: its children (a form starts with a group and a field).
	Template []Template `json:"template,omitempty"`

	// Palette reports whether the kind is offered in the palette.
	Palette bool `json:"palette"`

	Props []PropSpec `json:"props"`

	// Create holds the props a node of this kind starts with when it is
	// added from the palette (on top of the defaults).
	Create map[string]any `json:"create,omitempty"`
	// CreateIn adds props to Create when the node is added to a "row" or a
	// "column".
	CreateIn map[string]map[string]any `json:"createIn,omitempty"`

	// Word names an unnamed node in Go code: a list is "items", so its
	// variable is items, items2...
	Word string `json:"word"`
	// Variant names an unnamed node by the value of one of its enum props:
	// a container is a "Row" (row) or a "Column" (column) by its direction.
	Variant *Variant `json:"variant,omitempty"`
	// NameProp is the prop whose value names an unnamed node, when it is a
	// short label: the text of a text block. For a prop of type component,
	// the component's name.
	NameProp string `json:"nameProp,omitempty"`

	// Content renders the inner content of a leaf node, before its box style
	// (size, padding, border, margin, colors) is applied.
	Content func(c *RenderContext, l *Leaf) string `json:"-"`

	// Emit writes the Go expression of the same content: the counterpart of
	// Content in the generated code.
	Emit func(g *Emitter, l *Leaf) string `json:"-"`

	// Layout lays out the children of a container kind and wraps them. Nil
	// is the plain join (lipgloss.JoinHorizontal or JoinVertical).
	Layout *Layout `json:"-"`

	// Widget makes the kind stateful: each node is a Bubbles model kept in a
	// field of its screen (or component) model, which runs it.
	Widget *Widget `json:"widget,omitempty"`

	// Warn reports what is wrong with a node's props beyond each prop's own
	// type (a file picker's sample files). Such props are drafts: the
	// editor keeps what the user typed, the kind leaves out what is not
	// valid, and the warnings show on the node and under the field.
	Warn func(p Props) []PropWarning `json:"-"`

	props map[string]*PropSpec
}

// Template is a node a new node of a kind starts with (see Kind.Template).
type Template struct {
	Kind     string         `json:"kind"`
	Props    map[string]any `json:"props,omitempty"`
	Children []Template     `json:"children,omitempty"`
}

// Variant names nodes of a kind by the value of an enum prop.
type Variant struct {
	Prop   string            `json:"prop"`
	Labels map[string]string `json:"labels"` // value -> label in the editor
	Words  map[string]string `json:"words"`  // value -> word in Go code
}

// WordOf returns the word that names an unnamed node of the kind in Go.
func (k *Kind) WordOf(n *doc.Node) string {
	if v := k.Variant; v != nil {
		if w := v.Words[(props{node: n, kind: k}).String(v.Prop)]; w != "" {
			return w
		}
	}
	if k.Word != "" {
		return k.Word
	}
	return k.Name
}

// LabelOf returns how the editor names an unnamed node of the kind.
func (k *Kind) LabelOf(n *doc.Node) string {
	if v := k.Variant; v != nil {
		if l := v.Labels[(props{node: n, kind: k}).String(v.Prop)]; l != "" {
			return l
		}
	}
	return k.Label
}

// Prop returns the spec of a property, or nil.
func (k *Kind) Prop(name string) *PropSpec {
	return k.props[name]
}

// Registry holds every component kind.
type Registry struct {
	kinds map[string]*Kind
	order []string
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{kinds: map[string]*Kind{}}
}

// Register adds a kind. It panics on a duplicate name or a malformed spec,
// since kinds are registered at start-up by code.
func (r *Registry) Register(k *Kind) {
	if _, dup := r.kinds[k.Name]; dup {
		panic("parfait: kind registered twice: " + k.Name)
	}
	k.props = map[string]*PropSpec{}
	for i := range k.Props {
		p := &k.Props[i]
		if _, dup := k.props[p.Name]; dup {
			panic(fmt.Sprintf("parfait: kind %s has prop %s twice", k.Name, p.Name))
		}
		if err := validateProp(p, p.Default); err != nil && p.Type != TypeComponent {
			panic(fmt.Sprintf("parfait: kind %s: bad default: %v", k.Name, err))
		}
		k.props[p.Name] = p
	}
	for _, p := range k.Props {
		if p.When == nil {
			continue
		}
		other := k.props[p.When.Prop]
		if other == nil || other.Type != TypeEnum {
			panic(fmt.Sprintf("parfait: kind %s: prop %s depends on %q, not an enum prop of the kind", k.Name, p.Name, p.When.Prop))
		}
		for _, v := range p.When.Values {
			if !slices.ContainsFunc(other.Options, func(o Option) bool { return o.Value == v }) {
				panic(fmt.Sprintf("parfait: kind %s: prop %s depends on %s being %q, not one of its options", k.Name, p.Name, other.Name, v))
			}
		}
	}
	if !k.Container && !k.Owns && len(k.Parents) == 0 && k.Name != "instance" && k.Widget == nil && (k.Emit == nil || (k.Content == nil && k.Module == "")) {
		panic("parfait: leaf kind without a renderer or an emitter: " + k.Name)
	}
	if k.Widget != nil && k.Widget.impl == nil {
		panic("parfait: widget kind without an implementation: " + k.Name)
	}
	if k.Widget != nil {
		if t, ok := k.Widget.impl.(interface{ setType(string) }); ok {
			t.setType(k.Widget.Type)
		}
	}
	if k.Widget != nil {
		if c := k.Widget.impl.ownKeys(); c != nil {
			k.Widget.Keys = c.defaults
		}
		// A widget whose text depends on its parts (a form's fields) says so
		// itself.
		k.Widget.Text = k.Widget.Text || k.Widget.impl.textWhen() != nil
		k.Widget.Verbs = nil
		for _, v := range k.Widget.impl.verbs() {
			k.Widget.Verbs = append(k.Widget.Verbs, v.spec)
		}
		k.Widget.Events = nil
		for _, e := range k.Widget.impl.events() {
			if e.trigger == onKey && (len(e.spec.Keys) == 0 || !k.Widget.Focusable) {
				panic("parfait: a key event without keys, or of a widget that never has the keyboard: " + k.Name)
			}
			if e.trigger == onEdge && (e.state == nil || e.edge == nil || e.edgeCode == nil || e.stateCode == "") {
				panic("parfait: an edge event without its states: " + k.Name)
			}
			k.Widget.Events = append(k.Widget.Events, e.spec)
		}
	}
	if k.Layout != nil && (!k.Container || k.Widget == nil || k.Layout.Set == nil || k.Layout.Code == "" || k.Layout.Get == nil || k.Layout.GetCode == "") {
		panic("parfait: layout of a kind that is not a container widget, or half a layout: " + k.Name)
	}
	for _, p := range k.Props {
		if f := k.props[p.Follows]; p.Follows != "" && (p.Type != TypeList || f == nil || f.Type != TypeList || !hasField(f, "id")) {
			panic("parfait: a list follows a prop that is not a list with ids: " + k.Name + "." + p.Name)
		}
		if p.Type == TypeList && p.Item == "" {
			panic("parfait: a list prop without the name of its item: " + k.Name + "." + p.Name)
		}
	}
	if k.NameProp != "" && k.props[k.NameProp] == nil {
		panic("parfait: name prop that the kind does not have: " + k.Name)
	}
	if k.Module != "" && k.External == nil {
		panic("parfait: a kind of another module without its external arguments: " + k.Name)
	}
	if k.Owns && k.Container {
		panic("parfait: a kind lays out its children or owns them, not both: " + k.Name)
	}
	for _, p := range k.Parents {
		if pk := r.kinds[p]; pk == nil || !pk.Owns {
			panic("parfait: a part of a kind that is not registered first or does not own its children: " + k.Name)
		}
	}
	r.kinds[k.Name] = k
	r.order = append(r.order, k.Name)
}

// parentWords names the kinds a part can sit in: "a form".
func (r *Registry) parentWords(k *Kind) string {
	var out []string
	for _, p := range k.Parents {
		l := strings.ToLower(r.kinds[p].Label)
		if strings.ContainsRune("aeiou", rune(l[0])) {
			out = append(out, "an "+l)
		} else {
			out = append(out, "a "+l)
		}
	}
	return strings.Join(out, " or ")
}

// partWords names what a kind that owns its children holds: "a group".
func (r *Registry) partWords(k *Kind) string {
	var parts []string
	for _, pk := range r.Kinds() {
		if slices.Contains(pk.Parents, k.Name) {
			parts = append(parts, strings.ToLower(pk.Label))
		}
	}
	if len(parts) == 1 {
		return "a " + parts[0]
	}
	return "a field"
}

func hasField(spec *PropSpec, name string) bool {
	for _, f := range spec.Fields {
		if f.Name == name {
			return true
		}
	}
	return false
}

// owns reports whether a node's children are parts of its widget (see
// Kind.Owns): walks of the layout do not go into them.
func (r *Registry) owns(n *doc.Node) bool {
	k := r.kinds[n.Kind]
	return k != nil && k.Owns
}

// holdsParts reports whether a node's children belong to its widget: the
// parts it owns (a form's fields), or the content it lays out once (a
// viewport's blocks). Walks for the widgets of a model do not go into them.
func (k *Kind) holdsParts() bool { return k.Owns || k.Layout != nil }

// Kind returns a registered kind, or nil.
func (r *Registry) Kind(name string) *Kind {
	return r.kinds[name]
}

// Kinds returns every kind in registration order.
func (r *Registry) Kinds() []*Kind {
	out := make([]*Kind, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.kinds[n])
	}
	return out
}

// PropWarning is a problem with a prop the editor keeps as typed (see
// Kind.Warn).
type PropWarning struct {
	Prop    string
	Message string
}

// nodeLabel names a node in a message as the user knows it: by its name,
// or by its kind. Never by its ID, which the editor does not show.
func nodeLabel(k *Kind, n *doc.Node) string {
	if n.Name != "" {
		return fmt.Sprintf("the %s %q", strings.ToLower(k.Label), n.Name)
	}
	l := strings.ToLower(k.Label)
	if strings.ContainsRune("aeiou", rune(l[0])) {
		return "an " + l
	}
	return "a " + l
}

// Validate checks every node of a document against the registry: known
// kinds, known props with valid values, children only in containers.
func (r *Registry) Validate(d *doc.Document) error {
	if err := d.Check(); err != nil {
		return err
	}
	if d.Module != "" {
		if err := CheckModule(d.Module); err != nil {
			return err
		}
	}
	var errs []string
	check := func(where string, root *doc.Node) {
		doc.Walk(root, func(n *doc.Node) bool {
			k := r.Kind(n.Kind)
			if k == nil {
				errs = append(errs, fmt.Sprintf("%s: a block has unknown kind %q", where, n.Kind))
				return false
			}
			if len(n.Children) > 0 && !k.Container && !k.Owns {
				errs = append(errs, fmt.Sprintf("%s: %s cannot hold children", where, nodeLabel(k, n)))
			}
			if k.Owns && len(n.Children) == 0 {
				errs = append(errs, fmt.Sprintf("%s: %s needs %s", where, nodeLabel(k, n), r.partWords(k)))
			}
			for _, ch := range n.Children {
				ck := r.Kind(ch.Kind)
				if ck == nil {
					continue
				}
				switch {
				case k.Owns && !slices.Contains(ck.Parents, k.Name):
					errs = append(errs, fmt.Sprintf("%s: %s cannot hold %s", where, nodeLabel(k, n), nodeLabel(ck, ch)))
				case !k.Owns && len(ck.Parents) > 0:
					errs = append(errs, fmt.Sprintf("%s: %s can only be in %s", where, nodeLabel(ck, ch), r.parentWords(ck)))
				}
			}
			names := make([]string, 0, len(n.Props))
			for name := range n.Props {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				spec := k.Prop(name)
				if spec == nil {
					errs = append(errs, fmt.Sprintf("%s: %s has unknown prop %q", where, nodeLabel(k, n), name))
					continue
				}
				if err := validateProp(spec, n.Props[name]); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %s: %v", where, nodeLabel(k, n), err))
				}
			}
			for _, err := range checkFollows(k, n) {
				errs = append(errs, fmt.Sprintf("%s: %s: %v", where, nodeLabel(k, n), err))
			}
			if err := checkMotion(r, k, n); err != nil {
				errs = append(errs, fmt.Sprintf("%s: %s: %v", where, nodeLabel(k, n), err))
			}
			if n.Motion != nil && len(k.Parents) > 0 {
				errs = append(errs, fmt.Sprintf("%s: %s is a part of %s, which lays it out: it cannot move", where, nodeLabel(k, n), r.parentWords(k)))
			}
			return true
		})
	}
	root := func(where string, n *doc.Node) {
		if k := r.Kind(n.Kind); k != nil && len(k.Parents) > 0 {
			errs = append(errs, fmt.Sprintf("%s: %s can only be in %s", where, nodeLabel(k, n), r.parentWords(k)))
		}
		check(where, n)
	}
	for _, s := range d.Screens {
		root("screen "+s.Name, s.Root)
		for _, o := range s.Overlays {
			root("screen "+s.Name+" overlay", o)
		}
	}
	for _, c := range d.Components {
		root("component "+c.Name, c.Root)
	}
	errs = append(errs, r.checkKeys(d)...)
	errs = append(errs, r.checkContent(d)...)
	if len(errs) > 0 {
		return &ValidationError{Problems: errs}
	}
	return nil
}

// checkMotion checks the motion of a block: what moves, the spring and the
// values, in range.
func checkMotion(r *Registry, k *Kind, n *doc.Node) error {
	mo := n.Motion
	if mo == nil {
		return nil
	}
	switch mo.Prop {
	case doc.MoveX, doc.MoveY:
	case doc.MoveWidth, doc.MoveHeight:
		if !k.has(mo.Prop) {
			return fmt.Errorf("its %s cannot move: it has none of its own", mo.Prop)
		}
		if (props{node: n, kind: k}).Size(mo.Prop).Mode != Fixed {
			return fmt.Errorf("its %s moves, so it needs a fixed %s (the value it is designed with)", mo.Prop, mo.Prop)
		}
		if mo.Value != 0 {
			return fmt.Errorf("its %s moves from its fixed %s: the motion has no value of its own", mo.Prop, mo.Prop)
		}
	default:
		return fmt.Errorf("its motion moves %q, which is not x, y, width or height", mo.Prop)
	}
	if mo.Frequency < MinFrequency || mo.Frequency > MaxFrequency || mo.Frequency != mo.Frequency {
		return fmt.Errorf("its spring's frequency is %v: it takes %v to %v", mo.Frequency, MinFrequency, MaxFrequency)
	}
	if mo.Damping < MinDamping || mo.Damping > MaxDamping || mo.Damping != mo.Damping {
		return fmt.Errorf("its spring's damping is %v: it takes %v to %v", mo.Damping, MinDamping, MaxDamping)
	}
	if mo.Value < -MaxTerminal || mo.Value > MaxTerminal {
		return fmt.Errorf("its motion's value is out of range (%d to %d cells)", -MaxTerminal, MaxTerminal)
	}
	if mo.From != nil && (*mo.From < -MaxTerminal || *mo.From > MaxTerminal) {
		return fmt.Errorf("it appears from out of range (%d to %d cells)", -MaxTerminal, MaxTerminal)
	}
	return nil
}

// checkFollows checks the list props whose fields follow another list
// prop of the node (table rows and their columns).
func checkFollows(k *Kind, n *doc.Node) []error {
	var errs []error
	p := props{node: n, kind: k}
	for i := range k.Props {
		spec := &k.Props[i]
		if spec.Follows == "" {
			continue
		}
		followed := k.Prop(spec.Follows)
		fv, _ := p.raw(spec.Follows)
		fitems, _ := fv.([]any)
		if validateProp(followed, fv) == nil {
			if err := checkFollowed(followed, fitems); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		v, _ := p.raw(spec.Name)
		items, _ := v.([]any)
		if err := checkFollowing(spec, items, p.ids(spec.Follows)); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// Limits of key bindings.
const (
	MaxBindings    = 200 // per screen, and for the app
	MaxBindingKeys = 16  // keys of one binding
)

// checkKeys checks the keystrokes of the bindings: each is one Bubble Tea
// can send, and no key does two things on a screen, counting the app-wide
// bindings, which work on every screen. It checks the event bindings too:
// each names a widget of its screen and an event of that widget's kind,
// and the bindings of one event do not race (see eventRace).
func (r *Registry) checkKeys(d *doc.Document) []string {
	var errs []string
	scope := func(where string, used map[string]string, bs []*doc.Binding, s *doc.Screen) {
		if len(bs) > MaxBindings {
			errs = append(errs, fmt.Sprintf("%s has more than %d key bindings", where, MaxBindings))
			return
		}
		for i, b := range bs {
			if err := eventRace(bs[:i], b); err != "" {
				errs = append(errs, fmt.Sprintf("%s: %s", where, err))
			}
			if b.Action == doc.ActionWidget && s != nil {
				what := "the binding " + strconvQuote(b.Name)
				n, _ := resolveWidget(r, d, s, b.Target)
				switch {
				case n == nil:
					errs = append(errs, fmt.Sprintf("%s: %s is about a widget that is not on the screen", where, what))
				case r.Kind(n.Kind).Widget.verb(b.Verb) == nil:
					errs = append(errs, fmt.Sprintf("%s: %s: %s cannot %s", where, what, nodeLabel(r.Kind(n.Kind), n), b.Verb))
				default:
					if err := checkVerbValue(r.Kind(n.Kind).Widget.verb(b.Verb).spec, b.Value); err != nil {
						errs = append(errs, fmt.Sprintf("%s: %s: %v", where, what, err))
					}
				}
			}
			if b.Action == doc.ActionAnimate && s != nil {
				what := "the binding " + strconvQuote(b.Name)
				n, _ := resolveBlock(r, d, s, b.Target)
				switch {
				case n == nil:
					errs = append(errs, fmt.Sprintf("%s: %s moves a block that is not on the screen", where, what))
				case n.Motion == nil:
					errs = append(errs, fmt.Sprintf("%s: %s moves %s, which has no motion", where, what, nodeLabel(r.Kind(n.Kind), n)))
				case b.Value != nil && (*b.Value < -MaxTerminal || *b.Value > MaxTerminal):
					errs = append(errs, fmt.Sprintf("%s: %s moves to %d cells, out of range (%d to %d)", where, what, *b.Value, -MaxTerminal, MaxTerminal))
				}
			}
			if b.Event != nil && b.Event.Name == doc.EventRest {
				what := "the event binding " + strconvQuote(b.Name)
				n, _ := resolveBlock(r, d, s, b.Event.Path)
				switch {
				case n == nil:
					errs = append(errs, fmt.Sprintf("%s: %s is about a block that is not on the screen", where, what))
				case n.Motion == nil:
					errs = append(errs, fmt.Sprintf("%s: %s: %s has no motion to come to rest", where, what, nodeLabel(r.Kind(n.Kind), n)))
				}
				continue
			}
			if b.Event != nil {
				what := "the event binding " + strconvQuote(b.Name)
				n, _ := resolveWidget(r, d, s, b.Event.Path)
				switch {
				case n == nil:
					errs = append(errs, fmt.Sprintf("%s: %s is about a widget that is not on the screen", where, what))
				case r.Kind(n.Kind).Widget.event(b.Event.Name) == nil:
					errs = append(errs, fmt.Sprintf("%s: %s: a %s has no event %q", where, what, strings.ToLower(r.Kind(n.Kind).Label), b.Event.Name))
				}
				continue
			}
			what := "the key binding " + strconvQuote(b.Name)
			if len(b.Keys) > MaxBindingKeys {
				errs = append(errs, fmt.Sprintf("%s: %s has more than %d keys", where, what, MaxBindingKeys))
				continue
			}
			for _, k := range b.Keys {
				if _, err := ParseKey(k); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %s: %v", where, what, err))
					continue
				}
				if other, ok := used[k]; ok {
					errs = append(errs, fmt.Sprintf("%s: %s uses %s, which %s already uses", where, what, k, other))
					continue
				}
				used[k] = what
			}
		}
	}
	app := map[string]string{}
	scope("the app", app, d.Keys, nil)
	for _, s := range d.Screens {
		used := make(map[string]string, len(app))
		for k, v := range app {
			used[k] = v + " (on every screen)"
		}
		scope("screen "+s.Name, used, s.Keys, s)
		if len(s.Focus) > doc.MaxNodes {
			errs = append(errs, fmt.Sprintf("screen %s: the focus order is longer than the document", s.Name))
		}
	}
	return errs
}

func strconvQuote(s string) string { return fmt.Sprintf("%q", s) }

// checkVerbValue checks the value of a binding against what its verb takes.
func checkVerbValue(v VerbSpec, value *int) error {
	switch {
	case v.Value == nil && value != nil:
		return fmt.Errorf("%s takes no value", strings.ToLower(v.Label))
	case v.Value != nil && value == nil:
		return fmt.Errorf("%s needs a value", strings.ToLower(v.Label))
	case v.Value != nil && (*value < v.Value.Min || *value > v.Value.Max):
		return fmt.Errorf("%s takes %d to %d%s, not %d", strings.ToLower(v.Label), v.Value.Min, v.Value.Max, v.Value.Unit, *value)
	}
	return nil
}

// checkContent checks the children of container widgets (a viewport): they
// are the widget's initial content, drawn once, so they cannot hold
// widgets, directly or through components.
func (r *Registry) checkContent(d *doc.Document) []string {
	holds := map[string]bool{}
	// holdsWidgets reports whether the block holds widgets: a component's
	// any (it becomes a model, which content cannot hold), the content's
	// own blocks but those the content can render itself (Markdown, which
	// it renders when it is laid out).
	var holdsWidgets func(n *doc.Node, inComponent bool) bool
	holdsWidgets = func(n *doc.Node, inComponent bool) bool {
		if n.Kind == "instance" {
			id := instanceRef(n)
			if v, ok := holds[id]; ok {
				return v
			}
			holds[id] = false // no cycles here: Check ran first
			c := d.Component(id)
			v := c != nil && holdsWidgets(c.Root, true)
			holds[id] = v
			return v
		}
		if k := r.Kind(n.Kind); k != nil && k.Widget != nil && (inComponent || k.Emit == nil) {
			return true
		}
		if inComponent && n.Motion != nil {
			// A spring makes the component a model, which content cannot hold.
			return true
		}
		for _, ch := range n.Children {
			if holdsWidgets(ch, inComponent) {
				return true
			}
		}
		return false
	}
	var errs []string
	check := func(where string, root *doc.Node) {
		doc.Walk(root, func(n *doc.Node) bool {
			k := r.Kind(n.Kind)
			if k == nil || k.Layout == nil {
				return true
			}
			for _, ch := range n.Children {
				if holdsWidgets(ch, false) {
					errs = append(errs, fmt.Sprintf("%s: %s scrolls the blocks it starts with, which cannot hold widgets", where, nodeLabel(k, n)))
					break
				}
			}
			for _, ch := range n.Children {
				moves := false
				doc.Walk(ch, func(c *doc.Node) bool {
					moves = moves || c.Motion != nil
					return !moves
				})
				if moves {
					errs = append(errs, fmt.Sprintf("%s: %s lays out the blocks it starts with once for its width: they cannot move (give the %s itself motion)", where, nodeLabel(k, n), strings.ToLower(k.Label)))
					break
				}
			}
			return false
		})
	}
	for _, s := range d.Screens {
		check("screen "+s.Name, s.Root)
		for _, o := range s.Overlays {
			check("screen "+s.Name+" overlay", o)
		}
	}
	for _, c := range d.Components {
		check("component "+c.Name, c.Root)
	}
	return errs
}

// ValidationError lists every problem found in a document.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	if len(e.Problems) == 1 {
		return e.Problems[0]
	}
	return fmt.Sprintf("%s (and %d more problems)", e.Problems[0], len(e.Problems)-1)
}

// Builtin is the registry with every kind of this build.
var Builtin = func() *Registry {
	r := NewRegistry()
	registerLipgloss(r)
	registerBubbles(r)
	registerHuh(r)
	registerGlamour(r)
	registerInstance(r)
	return r
}()

// leaves says how a binding leaves its screen ("" when it does not): show
// another screen, go back or quit.
func leaves(b *doc.Binding) string {
	switch b.Action {
	case doc.ActionScreen:
		return "shows another screen"
	case doc.ActionBack:
		return "goes back"
	case doc.ActionQuit:
		return "quits"
	}
	return ""
}

// startsOrStops reports whether a binding starts, stops or toggles a timer
// or a stopwatch: its command tells the widget whether it runs.
func startsOrStops(b *doc.Binding) bool {
	return b.Action == doc.ActionWidget && (b.Verb == "start" || b.Verb == "stop" || b.Verb == "toggle")
}

// eventRace tells why b cannot join the bindings before it on its event,
// "" when it can. The bindings of an event return their commands in one
// tea.Batch, whose commands Bubble Tea runs each in a goroutine of its
// own: their messages come in any order. So an event leaves its screen by
// one binding at most (two would show one screen or the other by chance,
// or draw another screen before quitting), and starts, stops or toggles a
// timer or a stopwatch by one binding at most (it would run or not by
// chance). Every other command that answers at once gives the same end in
// any order (see TestEventWithSeveralBindings). The editor asks the same
// before it adds a binding.
func eventRace(before []*doc.Binding, b *doc.Binding) string {
	if b.Event == nil {
		return ""
	}
	for _, o := range before {
		if o.Event == nil || !fireTogether(*o.Event, *b.Event) {
			continue
		}
		same := "on the same event"
		if *o.Event != *b.Event {
			same = "on a came-to-rest of the same block, which fires with it,"
		}
		if leaves(b) != "" && leaves(o) != "" {
			return fmt.Sprintf("the event binding %s %s, and %s %s %s: an event may leave its screen by one binding only, since Bubble Tea runs their commands in any order", strconvQuote(b.Name), leaves(b), strconvQuote(o.Name), same, leaves(o))
		}
		if startsOrStops(b) && startsOrStops(o) && b.Target == o.Target {
			return fmt.Sprintf("the event binding %s and %s %s both start or stop one widget: an event may do that by one binding only, since Bubble Tea runs their commands in any order", strconvQuote(b.Name), strconvQuote(o.Name), same)
		}
	}
	return ""
}

// fireTogether reports whether two events can fire in one message, their
// bindings' commands then going out in one batch: the same event, or a
// block's came-to-rest anywhere and its came-to-rest at home or away (at
// home and away never fire together).
func fireTogether(a, b doc.Event) bool {
	if a.Path != b.Path || a.Name != b.Name {
		return false
	}
	return a.At == b.At || a.Name == doc.EventRest && (a.At == "" || b.At == "")
}
