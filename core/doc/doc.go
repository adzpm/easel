// Package doc defines the easel document: a project of screens and reusable
// components, each a tree of nodes. The JSON form is described by
// schema/document.schema.json at the repository root.
package doc

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/mod/module"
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
	if err := CheckModule(d.Module); err != nil {
		return err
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
	if path := d.componentCycle(); path != nil {
		return fmt.Errorf("component %q contains itself (%s)", path[0], strings.Join(path, " → "))
	}
	return d.checkSize()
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
				return fmt.Errorf("%s nests %d levels deep, more than the %d easel handles", where, m.depth, MaxDepth)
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
		return fmt.Errorf("the document has %d blocks, more than the %d easel handles", nodes, MaxNodes)
	}
	return nil
}

// CheckModule reports whether path can be the module path of an exported
// project ("" means: derive it from the document name).
func CheckModule(path string) error {
	if path == "" {
		return nil
	}
	for _, elem := range strings.Split(path, "/") {
		if strings.HasPrefix(elem, ".") {
			return fmt.Errorf("the Go module %q is not valid: a path element starts with a dot", path)
		}
	}
	if err := module.CheckImportPath(path); err != nil {
		return fmt.Errorf("the Go module %q is not valid: %s", path, strings.TrimPrefix(err.Error(), "malformed import path "+strconv.Quote(path)+": "))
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
