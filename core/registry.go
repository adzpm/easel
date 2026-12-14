package core

import (
	"fmt"
	"sort"

	"github.com/adzpm/easel/core/doc"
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

	// Container kinds lay out child nodes; others are leaves.
	Container bool `json:"container,omitempty"`

	// Palette reports whether the kind is offered in the palette.
	Palette bool `json:"palette"`

	Props []PropSpec `json:"props"`

	// Create holds the props a node of this kind starts with when it is
	// added from the palette (on top of the defaults).
	Create map[string]any `json:"create,omitempty"`

	// Content renders the inner content of a leaf node, before its box style
	// (size, padding, border, margin, colors) is applied.
	Content func(c *RenderContext, l *Leaf) string `json:"-"`

	// Emit writes the Go expression of the same content: the counterpart of
	// Content in the generated code.
	Emit func(g *Emitter, l *Leaf) string `json:"-"`

	props map[string]*PropSpec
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
		panic("easel: kind registered twice: " + k.Name)
	}
	k.props = map[string]*PropSpec{}
	for i := range k.Props {
		p := &k.Props[i]
		if _, dup := k.props[p.Name]; dup {
			panic(fmt.Sprintf("easel: kind %s has prop %s twice", k.Name, p.Name))
		}
		if err := validateProp(p, p.Default); err != nil && p.Type != TypeComponent {
			panic(fmt.Sprintf("easel: kind %s: bad default: %v", k.Name, err))
		}
		k.props[p.Name] = p
	}
	if !k.Container && k.Name != "instance" && (k.Emit == nil || (k.Content == nil && k.Module == "")) {
		panic("easel: leaf kind without a renderer or an emitter: " + k.Name)
	}
	r.kinds[k.Name] = k
	r.order = append(r.order, k.Name)
}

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
				errs = append(errs, fmt.Sprintf("%s: node %s has unknown kind %q", where, n.ID, n.Kind))
				return false
			}
			if len(n.Children) > 0 && !k.Container {
				errs = append(errs, fmt.Sprintf("%s: %s %s cannot hold children", where, k.Label, n.ID))
			}
			names := make([]string, 0, len(n.Props))
			for name := range n.Props {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				spec := k.Prop(name)
				if spec == nil {
					errs = append(errs, fmt.Sprintf("%s: %s %s has unknown prop %q", where, k.Label, n.ID, name))
					continue
				}
				if err := validateProp(spec, n.Props[name]); err != nil {
					errs = append(errs, fmt.Sprintf("%s: %s %s: %v", where, k.Label, n.ID, err))
				}
			}
			return true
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
	if len(errs) > 0 {
		return &ValidationError{Problems: errs}
	}
	return nil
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
	return r
}()
