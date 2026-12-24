package core

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/motion"
)

// Motion at run time. A block with motion has a spring (motion.Motion) in
// the model of its screen or component. A screen runs one loop of frames
// while one of its springs moves: a binding's "animate" starts it, the
// screen shown starts it again for what appears or was left in flight, and
// each frame moves every spring of the screen once and asks for the next
// while one still moves. The generated screen does the same, with the same
// springs (motion.go).
//
//   - Only the screen shown moves: the app passes frames to it alone. A
//     spring in flight when its screen is left stays where it was; it goes
//     on when the screen is shown again.
//   - A spring in an overlay moves only while the overlay is shown: one
//     hidden in flight stays where it was.
//   - A block that appears from somewhere starts there each time its screen
//     or its overlay is shown.

// Frame timing: Harmonica's springs move by 1/60 s a frame.
const motionFrame = time.Second / motion.FrameRate

// frameMsg is the next frame of a screen's springs; loop tells the screen's
// current loop from one it left (see animate).
type frameMsg struct {
	screen string
	loop   int
}

// startedMsg tells the app that the program started: the screen shown is
// shown for the first time (see shown).
type startedMsg struct{}

// Spring presets and ranges: the angular frequency (how fast) and the
// damping ratio (how bouncy) of a spring. Outside them a spring would take
// longer than half a minute to come to rest from across the largest
// terminal.
const (
	MinFrequency = 2.0
	MaxFrequency = 50.0
	MinDamping   = 0.2
	MaxDamping   = 2.0
)

// SpringPreset is a named spring the editor offers.
type SpringPreset struct {
	Name      string  `json:"name"`
	Label     string  `json:"label"`
	Frequency float64 `json:"frequency"`
	Damping   float64 `json:"damping"`
}

// SpringPresets are the springs the editor offers by name.
var SpringPresets = []SpringPreset{
	{Name: "gentle", Label: "Gentle", Frequency: 5, Damping: 1},
	{Name: "snappy", Label: "Snappy", Frequency: 12, Damping: 1},
	{Name: "bouncy", Label: "Bouncy", Frequency: 9, Damping: 0.35},
}

// motionNodes lists the blocks of a tree that have motion and belong to
// its model: not those of the components placed in it (an instance's own
// motion is the model's), nor the parts of a widget.
func (a *analysis) motionNodes(roots ...*doc.Node) []*doc.Node {
	var out []*doc.Node
	for _, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if n.Motion != nil {
				out = append(out, n)
			}
			if n.Kind == "instance" {
				return false
			}
			k := a.reg.Kind(n.Kind)
			return k == nil || !k.holdsParts()
		})
	}
	return out
}

// motionHome is the designed value of a block's motion: its offset, or its
// fixed width or height.
func motionHome(reg *Registry, n *doc.Node) int {
	mo := n.Motion
	switch mo.Prop {
	case doc.MoveWidth, doc.MoveHeight:
		k := reg.Kind(n.Kind)
		if k == nil || !k.has(mo.Prop) {
			return 0
		}
		return (props{node: n, kind: k}).Size(mo.Prop).Value
	}
	return mo.Value
}

// newMotion is the spring of a block at rest at its designed value.
func newMotion(reg *Registry, n *doc.Node) motion.Motion {
	return motion.New(float64(motionHome(reg, n)), n.Motion.Frequency, n.Motion.Damping)
}

// mover is a spring of a screen: the block, the path to it through the
// components placed on the screen, and the overlay it is in.
type mover struct {
	path    string
	node    *doc.Node
	spring  *motion.Motion
	overlay string // the root ID of the overlay it is in, or ""
}

// movers lists the springs of a screen, through its components, in
// document order: the order a frame moves them in.
func (s *screenState) movers() []mover {
	var out []mover
	var walk func(m *modelState, roots []*doc.Node, insts []string, overlay string)
	walk = func(m *modelState, roots []*doc.Node, insts []string, overlay string) {
		for _, r := range roots {
			ov := overlay
			if overlay == "" && len(insts) == 0 && r != s.screen.Root {
				ov = r.ID
			}
			doc.Walk(r, func(n *doc.Node) bool {
				if mo := m.motions[n.ID]; mo != nil {
					out = append(out, mover{path: doc.FocusPath(insts, n.ID), node: n, spring: mo, overlay: ov})
				}
				if n.Kind == "instance" {
					if p := m.parts[n.ID]; p != nil {
						walk(p, []*doc.Node{s.a.doc.Component(instanceRef(n)).Root}, append(append([]string(nil), insts...), n.ID), ov)
					}
					return false
				}
				k := s.a.reg.Kind(n.Kind)
				return k == nil || !k.holdsParts()
			})
		}
	}
	walk(s.model, append([]*doc.Node{s.screen.Root}, s.screen.Overlays...), nil, "")
	return out
}

// moves reports whether a spring of the screen moves where it can: not in
// a hidden overlay.
func (s *screenState) moves() bool {
	for _, mv := range s.movers() {
		if mv.spring.Moving() && !s.hidden[mv.overlay] {
			return true
		}
	}
	return false
}

// nextFrame asks for the screen's next frame, on the loop it runs.
func (s *screenState) nextFrame() tea.Cmd {
	return holdFor(motionFrame, frameMsg{screen: s.screen.ID, loop: s.loop})
}

// animate starts the screen's loop of frames, unless it runs: the
// generated screen's animate.
func (s *screenState) animate() tea.Cmd {
	if s.framing {
		return nil
	}
	s.framing = true
	s.loop++
	return s.nextFrame()
}

// frame moves every spring of the screen by a frame (but those of hidden
// overlays), asks for the next while one still moves, and runs the event
// bindings of those that came to rest: the generated screen's frame.
func (s *screenState) frame(msg frameMsg) tea.Cmd {
	if msg.screen != s.screen.ID || msg.loop != s.loop || !s.framing {
		return nil
	}
	movers := s.movers()
	rested := map[string]bool{}
	for _, mv := range movers {
		if !s.hidden[mv.overlay] && mv.spring.Step() {
			rested[mv.path] = true
		}
	}
	var cmds []tea.Cmd
	if s.moves() {
		cmds = append(cmds, s.nextFrame())
	} else {
		s.framing = false
	}
	// An event may have several bindings: each event (a spring come to
	// rest, where) runs its bindings in document order, the events in the
	// order of their first binding, as the generated frame checks them.
	var order []doc.Event
	seen := map[doc.Event]bool{}
	for _, e := range s.events {
		if e.ev.trigger == onRest && !seen[*e.b.b.Event] {
			seen[*e.b.b.Event] = true
			order = append(order, *e.b.b.Event)
		}
	}
	for _, ev := range order {
		if !rested[ev.Path] {
			continue
		}
		home := s.springAt(ev.Path).AtHome()
		if ev.At == doc.RestHome && !home || ev.At == doc.RestAway && home {
			continue
		}
		var own []tea.Cmd
		for _, e := range s.events {
			if e.ev.trigger == onRest && *e.b.b.Event == ev {
				own = append(own, s.run(e.b.b))
			}
		}
		if len(own) > 1 {
			s.a.several++
		}
		cmds = append(cmds, s.bindings(own)...)
	}
	return tea.Batch(cmds...)
}

// springAt is the spring of the block at a path of the screen.
func (s *screenState) springAt(path string) *motion.Motion {
	ids := splitPath(path)
	m := s.model
	for _, id := range ids[:len(ids)-1] {
		if m = m.parts[id]; m == nil {
			return nil
		}
	}
	return m.motions[ids[len(ids)-1]]
}

// shown runs when the screen is shown, the program starting included: the
// blocks that appear from somewhere start there, what was left in flight
// goes on, and the widgets that animate themselves (a progress bar) start
// their frames again. The generated screen's shown.
func (s *screenState) shown() tea.Cmd {
	s.appearAll()
	// A loop left running when the screen was left lost its frames: a new
	// one replaces it.
	s.framing = false
	var cmds []tea.Cmd
	if s.moves() {
		cmds = append(cmds, s.animate())
	}
	cmds = append(cmds, s.model.resume(s.a, s.screen.ID, nil))
	return tea.Batch(cmds...)
}

// appearAll puts the blocks that appear from somewhere, on the screen and
// in its overlays shown, where they appear from: as the screen is made (the
// program's first frame, drawn before any message, draws them there) and
// each time it shows. It mirrors the generated appear.
func (s *screenState) appearAll() {
	for _, mv := range s.movers() {
		if mv.node.Motion.From != nil && !s.hidden[mv.overlay] {
			mv.spring.Appear(float64(*mv.node.Motion.From))
		}
	}
}

// overlayMoves reports whether an overlay holds blocks with motion.
func (s *screenState) overlayMoves(overlay string) bool {
	if !s.animates {
		return false
	}
	for _, mv := range s.movers() {
		if mv.overlay == overlay {
			return true
		}
	}
	return false
}

// appear runs when an overlay of the screen is shown: its blocks that
// appear from somewhere start there.
func (s *screenState) appear(overlay string) tea.Cmd {
	for _, mv := range s.movers() {
		if mv.overlay == overlay && mv.node.Motion.From != nil {
			mv.spring.Appear(float64(*mv.node.Motion.From))
		}
	}
	if s.moves() {
		return s.animate()
	}
	return nil
}

// resume starts the frames again of the widgets of a model that animate
// themselves and still move (a progress bar).
func (m *modelState) resume(a *analysis, screen string, insts []string) tea.Cmd {
	var cmds []tea.Cmd
	for _, n := range m.order {
		if p, ok := m.parts[n.ID]; ok {
			cmds = append(cmds, p.resume(a, screen, append(append([]string(nil), insts...), n.ID)))
			continue
		}
		k := a.reg.Kind(n.Kind)
		mv := k.Widget.impl.moving()
		if mv == nil {
			continue
		}
		w := m.widgets[n.ID]
		if mv.moving(w) {
			cmds = append(cmds, route(k, screen, doc.FocusPath(insts, n.ID), w, mv.resumeCmd(w)))
		}
	}
	return tea.Batch(cmds...)
}

// animateBlock runs an "animate" binding on the screen: the block's spring
// takes its new target, and the screen's frames run.
func (s *screenState) animateBlock(b *doc.Binding) tea.Cmd {
	sp := s.springAt(b.Target)
	if sp == nil {
		return nil
	}
	switch b.Verb {
	case doc.AnimateTo:
		sp.To(float64(*b.Value))
	case doc.AnimateBack:
		sp.Back()
	case doc.AnimateToggle:
		sp.Toggle(float64(*b.Value))
	}
	return s.animate()
}

// restEvent is the "came to rest" event of a block with motion.
var restEvent = &eventImpl{
	spec:    EventSpec{Name: doc.EventRest, Label: "Came to rest", Help: "Its spring came to rest: where it was going, or at its designed value or away from it (At). Sent to where it already is, it does not move and this does not fire."},
	trigger: onRest,
}

// animates reports whether a tree has springs or widgets that animate
// themselves (a progress bar), directly or in components: its screen then
// has shown, which the app calls as it shows it.
func (a *analysis) animates(roots ...*doc.Node) bool {
	found := false
	for _, r := range roots {
		doc.Walk(r, func(n *doc.Node) bool {
			if found {
				return false
			}
			if n.Motion != nil {
				found = true
				return false
			}
			if n.Kind == "instance" {
				if c := a.doc.Component(instanceRef(n)); c != nil {
					found = a.animates(c.Root)
				}
				return false
			}
			k := a.reg.Kind(n.Kind)
			if k == nil {
				return false
			}
			if k.Widget != nil && k.Widget.impl.moving() != nil {
				found = true
				return false
			}
			return !k.holdsParts()
		})
	}
	return found
}

// resolveBlock finds the block a path leads to on a screen (as
// doc.FocusPath writes it), with the instances on the way: any block, not
// only a widget. nil when it leads nowhere.
func resolveBlock(reg *Registry, d *doc.Document, s *doc.Screen, path string) (*doc.Node, []*doc.Node) {
	ids := splitPath(path)
	roots := append([]*doc.Node{s.Root}, s.Overlays...)
	var insts []*doc.Node
	for i, id := range ids {
		var found *doc.Node
		for _, r := range roots {
			doc.Walk(r, func(n *doc.Node) bool {
				if n.ID == id {
					found = n
				}
				if found != nil || n.Kind == "instance" {
					return false
				}
				k := reg.Kind(n.Kind)
				return k == nil || !k.holdsParts()
			})
		}
		if found == nil {
			return nil, nil
		}
		if i == len(ids)-1 {
			return found, insts
		}
		if found.Kind != "instance" {
			return nil, nil
		}
		c := d.Component(instanceRef(found))
		if c == nil {
			return nil, nil
		}
		insts = append(insts, found)
		roots = []*doc.Node{c.Root}
	}
	return nil, nil
}

// Springs is what the editor offers for springs: the presets and the
// ranges of frequency and damping.
type Springs struct {
	Presets      []SpringPreset `json:"presets"`
	MinFrequency float64        `json:"minFrequency"`
	MaxFrequency float64        `json:"maxFrequency"`
	MinDamping   float64        `json:"minDamping"`
	MaxDamping   float64        `json:"maxDamping"`
}

// SpringInfo is what the editor offers for springs.
func SpringInfo() Springs {
	return Springs{Presets: SpringPresets, MinFrequency: MinFrequency, MaxFrequency: MaxFrequency, MinDamping: MinDamping, MaxDamping: MaxDamping}
}

// MaxReplay bounds the frames of a replay (30 s).
const MaxReplay = 30 * motion.FrameRate

// SpringPath is where a spring of the given settings puts a block frame by
// frame, in cells, as it moves from from to to: the frames the editor
// replays on the canvas, the first one after a frame, the last one at
// rest.
func SpringPath(from, to int, frequency, damping float64) []int {
	frequency = min(MaxFrequency, max(MinFrequency, frequency))
	damping = min(MaxDamping, max(MinDamping, damping))
	m := motion.New(float64(to), frequency, damping)
	m.Appear(float64(from))
	var out []int
	for len(out) < MaxReplay && m.Moving() {
		m.Step()
		out = append(out, m.Cells())
	}
	return out
}
