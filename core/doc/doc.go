// Package doc defines the easel document: a project of screens and reusable
// components, each a tree of nodes. The JSON form is described by
// schema/document.schema.json at the repository root.
package doc

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Format is the value of the "format" field of every easel document.
const Format = "easel"

// Version is the document version this build reads and writes.
const Version = 1

// Document is an easel project.
type Document struct {
	Format     string       `json:"format"`
	Version    int          `json:"version"`
	Name       string       `json:"name"`
	Module     string       `json:"module,omitempty"`
	Screens    []*Screen    `json:"screens"`
	Components []*Component `json:"components,omitempty"`
}

// Screen is one screen of the application. Root is laid out in the terminal;
// Overlays are drawn on top of it with Lip Gloss layers, each placed by its
// anchor and offset props.
type Screen struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Root     *Node   `json:"root"`
	Overlays []*Node `json:"overlays,omitempty"`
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
}

// Parse decodes and checks a document.
func Parse(data []byte) (*Document, error) {
	var d Document
	if err := json.Unmarshal(data, &d); err != nil {
		return nil, fmt.Errorf("document is not valid JSON: %w", err)
	}
	if err := d.Check(); err != nil {
		return nil, err
	}
	return &d, nil
}

var idPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

// Check verifies the structural rules that the JSON Schema cannot express:
// unique IDs, known component references and no component that contains
// itself. Kind-specific prop checks live in the core registry.
func (d *Document) Check() error {
	if d.Format != Format {
		return fmt.Errorf("not an easel document (format %q)", d.Format)
	}
	if d.Version < 1 {
		return fmt.Errorf("document version %d is not valid", d.Version)
	}
	if d.Version > Version {
		return fmt.Errorf("document version %d is newer than this easel (version %d): update easel to open it", d.Version, Version)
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
			return fmt.Errorf("node %q has no kind", n.ID)
		}
		if n.Kind == "instance" {
			ref, _ := n.Props["component"].(string)
			if _, ok := comps[ref]; !ok {
				return fmt.Errorf("instance %q refers to unknown component %q", n.ID, ref)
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
	for _, c := range d.Components {
		if path := d.cycle(c.ID, nil); path != nil {
			return fmt.Errorf("component %q contains itself (%s)", c.Name, strings.Join(path, " → "))
		}
	}
	return nil
}

// cycle returns the chain of component names that leads back to id, or nil.
func (d *Document) cycle(id string, seen []string) []string {
	c := d.Component(id)
	if c == nil {
		return nil
	}
	for _, s := range seen {
		if s == c.Name {
			return append(seen, c.Name)
		}
	}
	seen = append(seen, c.Name)
	var found []string
	Walk(c.Root, func(n *Node) bool {
		if found != nil {
			return false
		}
		if n.Kind == "instance" {
			ref, _ := n.Props["component"].(string)
			if p := d.cycle(ref, append([]string(nil), seen...)); p != nil {
				found = p
			}
		}
		return true
	})
	return found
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
