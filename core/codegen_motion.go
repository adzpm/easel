package core

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/motion"
)

// This file writes motion: the springs of the blocks (fields of type motion
// in the models, motion.go copied from core/motion), each screen's loop of
// frames (animate, frame, moving, shown) and the app's frames and start.

// motionDecls are the declarations of core/motion an export can use, by
// their name there, with the name they ask for in the export: methods keep
// theirs, lowered.
var motionDecls = map[string]string{
	"FrameRate": "frameRate", "Motion": "motion", "New": "newMotion",
	"Cells": "cells", "Moving": "moving", "To": "to", "Back": "back", "Toggle": "toggle",
	"Appear": "appear", "AtHome": "atHome", "Step": "step", "Limit": "limit", "Hidden": "hidden",
	"Shift": "shiftBlock", "Cut": "cutToScreen", "cutLeft": "cutLeft", "FitHeight": "fitHeight", "FitWidth": "fitWidth",
}

// motionGlobal reports whether a declaration of core/motion is
// package-level (the others are methods).
func motionGlobal(name string) bool {
	switch name {
	case "FrameRate", "Motion", "New", "Shift", "Cut", "cutLeft", "FitHeight", "FitWidth":
		return true
	}
	return false
}

// useMotion marks declarations of core/motion as used and returns the
// export's name of the first: motion.go holds those used.
func (g *generator) useMotion(names ...string) string {
	if g.motionUsed == nil {
		g.motionUsed = map[string]string{}
	}
	for _, name := range names {
		if _, ok := g.motionUsed[name]; ok {
			continue
		}
		n := motionDecls[name]
		if motionGlobal(name) {
			n = g.globalName(n)
		}
		g.motionUsed[name] = n
		switch name {
		case "Motion":
			// What every motion needs: made, drawn, moved a frame, and a
			// target your code can give it.
			g.useMotion("New", "FrameRate", "Cells", "Moving", "Step", "To")
		case "Shift", "Cut":
			g.useMotion("cutLeft")
		}
	}
	return g.motionUsed[names[0]]
}

var motionWord = regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9]*\b`)

// motionFile writes motion.go: the declarations of core/motion the export
// uses, under their names there.
func (g *generator) motionFile() string {
	if len(g.motionUsed) == 0 {
		return ""
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "motion.go", motion.Source, parser.ParseComments)
	if err != nil {
		panic("parfait: core/motion does not parse: " + err.Error())
	}
	rename := func(src string) string {
		return motionWord.ReplaceAllStringFunc(src, func(w string) string {
			if n, ok := g.motionUsed[w]; ok {
				return n
			}
			return w
		})
	}
	var parts []string
	for _, d := range f.Decls {
		var name string
		switch d := d.(type) {
		case *ast.FuncDecl:
			name = d.Name.Name
		case *ast.GenDecl:
			switch s := d.Specs[0].(type) {
			case *ast.TypeSpec:
				name = s.Name.Name
			case *ast.ValueSpec:
				name = s.Names[0].Name
			default:
				continue // the imports
			}
		}
		if _, ok := g.motionUsed[name]; !ok {
			continue
		}
		var doc *ast.CommentGroup
		switch d := d.(type) {
		case *ast.FuncDecl:
			doc = d.Doc
		case *ast.GenDecl:
			doc = d.Doc
		}
		start := d.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		src := motion.Source[fset.Position(start).Offset:fset.Position(d.End()).Offset]
		if name == "To" && !g.motionToCalled {
			// No binding calls it: it is there for your code.
			i := strings.Index(src, "func ")
			src = src[:i] + "//nolint:unused // for your code\n" + src[i:]
		}
		parts = append(parts, rename(src))
	}
	return "// The springs that move blocks, made with Harmonica\n// (https://github.com/charmbracelet/harmonica), and the way a moved block\n// is drawn.\n\n" + strings.Join(parts, "\n\n")
}

// motionField is the suffix of a motion's field: what it moves.
func motionField(prop string) string {
	switch prop {
	case doc.MoveX:
		return "X"
	case doc.MoveY:
		return "Y"
	case doc.MoveWidth:
		return "Width"
	}
	return "Height"
}

// motionWhat says what a motion moves, for comments.
func motionWhat(prop string) string {
	switch prop {
	case doc.MoveX:
		return "the offset across"
	case doc.MoveY:
		return "the offset down"
	}
	return "the " + prop
}

// floatCode is the Go of a float64 constant.
func floatCode(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// motionCtor is the Go that makes the motion of a block, at rest at its
// designed value.
func (g *generator) motionCtor(n *doc.Node) string {
	mo := n.Motion
	return fmt.Sprintf("%s(%d, %s, %s)", g.useMotion("New"), motionHome(g.reg, n), floatCode(mo.Frequency), floatCode(mo.Damping))
}

// motionExpr is the Go expression of the motion of a block of a model, from
// the model m, through the components that hold it.
func motionExpr(mi *modelInfo, g *generator, insts []*doc.Node, n *doc.Node) string {
	path := "m"
	model := mi
	for _, in := range insts {
		path += "." + model.field[in]
		model = g.compModel[instanceRef(in)]
	}
	return path + "." + model.motion[n]
}

// smover is a spring of a screen for the generator: its block, the
// instances that lead to it, the overlay it is in, and its Go expression.
type smover struct {
	node    *doc.Node
	insts   []*doc.Node
	overlay *doc.Node
	expr    string
}

// screenMovers lists the springs of a screen, through its components, in
// document order (as the runtime's movers).
func (e *Emitter) screenMovers(s *doc.Screen) []smover {
	var out []smover
	var walk func(n *doc.Node, insts []*doc.Node, overlay *doc.Node)
	walk = func(n *doc.Node, insts []*doc.Node, overlay *doc.Node) {
		if n.Motion != nil {
			out = append(out, smover{node: n, insts: insts, overlay: overlay, expr: motionExpr(e.model, e.gen, insts, n)})
		}
		if n.Kind == "instance" {
			if c := e.gen.doc.Component(instanceRef(n)); c != nil {
				walk(c.Root, append(append([]*doc.Node(nil), insts...), n), overlay)
			}
			return
		}
		if k := e.gen.reg.Kind(n.Kind); k.holdsParts() {
			return
		}
		for _, ch := range n.Children {
			walk(ch, insts, overlay)
		}
	}
	walk(s.Root, nil, nil)
	for _, o := range s.Overlays {
		walk(o, nil, o)
	}
	return out
}

// appearLines are the statements that put the blocks of a screen that
// appear from somewhere where they appear from (see screenState.appear).
func (e *Emitter) appearLines(movers []smover) []string {
	var out []string
	for _, mv := range movers {
		if from := mv.node.Motion.From; from != nil {
			out = append(out, guarded(e.shownWhen(mv), mv.expr+"."+e.gen.useMotion("Appear")+"("+strconv.Itoa(*from)+")"))
		}
	}
	return out
}

// shownWhen is the condition under which a spring moves: always, or while
// its overlay is shown ("" for always).
func (e *Emitter) shownWhen(mv smover) string {
	if mv.overlay != nil {
		if f := e.model.show[mv.overlay]; f != "" {
			return "m." + f
		}
	}
	return ""
}

// guarded puts statements under a condition, or leaves them when it is "".
func guarded(cond string, stmts ...string) string {
	if cond == "" {
		return strings.Join(stmts, "\n")
	}
	return "if " + cond + " {\n" + strings.Join(stmts, "\n") + "\n}"
}

// movingCode is the Go of the screen's moving: whether a spring moves where
// it can.
func (e *Emitter) movingCode(movers []smover) string {
	var conds []string
	for _, mv := range movers {
		c := mv.expr + "." + e.gen.useMotion("Moving") + "()"
		if w := e.shownWhen(mv); w != "" {
			c = w + " && " + c
		}
		conds = append(conds, c)
	}
	return strings.Join(conds, " ||\n\t\t")
}

// restWhat says where a "came to rest" event fires.
func restWhat(at string) string {
	switch at {
	case doc.RestHome:
		return "came to rest at its designed value"
	case doc.RestAway:
		return "came to rest away from its designed value"
	}
	return "came to rest"
}

// animateStmts are the statements of an "animate" binding: the spring's new
// target, and the command that runs the frames.
func (e *Emitter) animateStmts(s *doc.Screen, b *doc.Binding) ([]string, string) {
	n, insts := resolveBlock(e.gen.reg, e.gen.doc, s, b.Target)
	expr := motionExpr(e.model, e.gen, insts, n)
	var st string
	switch b.Verb {
	case doc.AnimateTo:
		e.gen.motionToCalled = true
		st = expr + "." + e.gen.useMotion("To") + "(" + strconv.Itoa(*b.Value) + ")"
	case doc.AnimateBack:
		st = expr + "." + e.gen.useMotion("Back") + "()"
	default:
		st = expr + "." + e.gen.useMotion("Toggle") + "(" + strconv.Itoa(*b.Value) + ")"
	}
	return []string{st}, "m.animate()"
}

// motionMethods writes a screen's loop of frames: animate, frame, moving
// and shown. rest are the "came to rest" event bindings, in order, with
// the statements of their actions (which set next).
func (e *Emitter) motionMethods(b *strings.Builder, t string, movers []smover, rest []restCode, resume []string) {
	if len(movers) == 0 {
		// Only widgets that animate themselves (a progress bar).
		body := append([]string{"var cmds []tea.Cmd"}, resume...)
		body = append(body, "return m, tea.Batch(cmds...)")
		fmt.Fprintf(b, "// shown runs as the app shows the screen, the program starting included:\n// what was moving when the screen was left goes on.\nfunc (m %[1]s) shown() (%[1]s, tea.Cmd) {\n\t%[2]s\n}\n\n", t, strings.Join(body, "\n\t"))
		return
	}
	moving := e.movingCode(movers)
	fmt.Fprintf(b, "// animate starts the loop of frames that moves the springs of the screen,\n// unless it runs: call it once you give a spring a target, as in\n// m.%s.%s(10).\nfunc (m *%s) animate() tea.Cmd {\n\tif m.framing {\n\t\treturn nil\n\t}\n\tm.framing = true\n\tm.loop++\n\treturn nextFrame(%s, m.loop)\n}\n\n",
		strings.TrimPrefix(movers[0].expr, "m."), e.gen.useMotion("To"), t, e.screenConst)
	mtype := e.gen.useMotion("Motion")
	fmt.Fprintf(b, "// ownSprings are the springs of your own on the screen: the frames move\n// them with the designed ones while one of them moves. To add one, give\n// the model a field of type %[2]s, make it with %[3]s in the constructor\n// and list its address here; then give it a target with its %[4]s method,\n// return m.animate(), and read its %[5]s in the view.\nfunc (m *%[1]s) ownSprings() []*%[2]s {\n\treturn nil\n}\n\n",
		t, mtype, e.gen.useMotion("New"), e.gen.useMotion("To"), e.gen.useMotion("Cells"))
	fmt.Fprintf(b, "// moving reports whether a spring of the screen moves where it can (a\n// spring in a hidden overlay waits for it).\nfunc (m %s) moving() bool {\n\tfor _, s := range m.ownSprings() {\n\t\tif s.%s() {\n\t\t\treturn true\n\t\t}\n\t}\n\treturn %s\n}\n\n", t, e.gen.useMotion("Moving"), moving)

	// An event whose action does nothing here (the keyboard moved on a
	// screen where no widget takes it) gets no code.
	var acting []restCode
	for _, r := range rest {
		lines := strings.Split(r.stmts, "\n")
		if r.stmts != "" && !strings.HasPrefix(lines[len(lines)-1], "//") {
			acting = append(acting, r)
		}
	}
	rest = acting
	// A spring's "rested" variable is declared exactly when an event reads
	// it: both sides go by the spring's expression, which tells a block of
	// a component placed twice in one copy from the other.
	need := map[string]bool{}
	for _, r := range rest {
		need[r.expr] = true
	}
	var steps []string
	rested := map[string]string{}
	locals := map[string]bool{"m": true, "msg": true, "cmds": true, "next": true}
	for _, mv := range movers {
		step := mv.expr + "." + e.gen.useMotion("Step") + "()"
		if !need[mv.expr] {
			steps = append(steps, guarded(e.shownWhen(mv), step))
			continue
		}
		v := unique(localName(lowerCamel(strings.ReplaceAll(strings.TrimPrefix(mv.expr, "m."), ".", " "), "spring")+"Rested", "rested"), locals)
		rested[mv.expr] = v
		if w := e.shownWhen(mv); w != "" {
			steps = append(steps, v+" := "+w+" && "+step)
		} else {
			steps = append(steps, v+" := "+step)
		}
	}
	steps = append(steps, "for _, s := range m.ownSprings() {\n\t\ts."+e.gen.useMotion("Step")+"()\n\t}")
	// The bindings of one event (a spring come to rest, where) run under one
	// check, in document order.
	type restGroup struct {
		cond     string
		comments []string
		bodies   []string
	}
	var groups []*restGroup
	byCond := map[string]*restGroup{}
	for _, r := range rest {
		cond, ok := rested[r.expr]
		if !ok {
			panic("parfait: a came-to-rest event of a spring the screen does not step: " + r.expr)
		}
		switch r.at {
		case doc.RestHome:
			cond += " && " + r.expr + "." + e.gen.useMotion("AtHome") + "()"
		case doc.RestAway:
			cond += " && !" + r.expr + "." + e.gen.useMotion("AtHome") + "()"
		}
		// The action's command goes with the frame's: one that only sets
		// next appends it at once.
		var body string
		lines := strings.Split(r.stmts, "\n")
		last := lines[len(lines)-1]
		switch {
		case r.stmts == "" || strings.HasPrefix(last, "//"):
			body = r.stmts
		case strings.HasPrefix(last, "next = "):
			lines[len(lines)-1] = "cmds = append(cmds, " + strings.TrimPrefix(last, "next = ") + ")"
			body = strings.Join(lines, "\n")
		case strings.HasPrefix(last, "m, next = "):
			body = "var next tea.Cmd\n" + r.stmts + "\ncmds = append(cmds, next)"
		default:
			body = r.stmts
		}
		g := byCond[cond]
		if g == nil {
			g = &restGroup{cond: cond}
			byCond[cond] = g
			groups = append(groups, g)
		}
		g.comments = append(g.comments, "// "+r.comment)
		g.bodies = append(g.bodies, body)
	}
	var events []string
	for _, g := range groups {
		body := g.bodies[0]
		if len(g.bodies) > 1 {
			var blocks []string
			for _, bd := range g.bodies {
				blocks = append(blocks, ownScope(bd))
			}
			body = strings.Join(blocks, "\n")
		}
		events = append(events, strings.Join(g.comments, "\n\t")+"\n\tif "+g.cond+" {\n\t\t"+strings.ReplaceAll(body, "\n", "\n\t\t")+"\n\t}")
	}
	fmt.Fprintf(b, "// frame moves each spring of the screen by a frame and asks for the next\n// while one still moves; the event bindings of those that came to rest\n// follow. A frame of a loop the screen left is dropped.\nfunc (m %[1]s) frame(msg frameMsg) (%[1]s, tea.Cmd) {\n\tif msg.screen != %[2]s || msg.loop != m.loop || !m.framing {\n\t\treturn m, nil\n\t}\n\t%[3]s\n\tvar cmds []tea.Cmd\n\tif m.moving() {\n\t\tcmds = append(cmds, nextFrame(%[2]s, m.loop))\n\t} else {\n\t\tm.framing = false\n\t}\n",
		t, e.screenConst, strings.Join(steps, "\n\t"))
	for _, ev := range events {
		b.WriteString("\t" + ev + "\n")
	}
	b.WriteString("\treturn m, tea.Batch(cmds...)\n}\n\n")

	var body []string
	if appear := e.appearLines(movers); len(appear) > 0 {
		fmt.Fprintf(b, "// appear puts the blocks that appear from somewhere (on the screen and in\n// the overlays shown) where they appear from: as the screen is made, for\n// the first frame, and each time it shows.\nfunc (m *%s) appear() {\n\t%s\n}\n\n", t, strings.Join(appear, "\n\t"))
		body = append(body, "m.appear()")
	}
	body = append(body, "// A loop left running when the screen was left lost its frames: a new\n\t// one takes its place.\n\tm.framing = false", "var cmds []tea.Cmd", "if m.moving() {\n\t\tcmds = append(cmds, m.animate())\n\t}")
	body = append(body, resume...)
	body = append(body, "return m, tea.Batch(cmds...)")
	fmt.Fprintf(b, "// shown runs as the app shows the screen, the program starting included:\n// the blocks that appear from somewhere start there, and what was moving\n// when the screen was left goes on.\nfunc (m %[1]s) shown() (%[1]s, tea.Cmd) {\n\t%[2]s\n}\n\n", t, strings.Join(body, "\n\t"))
}

// restCode is a "came to rest" event binding of a screen, for frame.
type restCode struct {
	at      string
	expr    string
	comment string
	stmts   string // the action, which sets next
}

// resumeCode are the statements of shown that start again the frames of
// the widgets of a model that animate themselves and still move (a progress
// bar), through its components, in document order.
func (e *Emitter) resumeCode(mi *modelInfo, prefix string) []string {
	var out []string
	for _, n := range mi.nodes {
		expr := prefix + "." + mi.field[n]
		if n.Kind == "instance" {
			out = append(out, e.resumeCode(e.gen.compModel[instanceRef(n)], expr)...)
			continue
		}
		mv := e.gen.reg.Kind(n.Kind).Widget.impl.moving()
		if mv == nil {
			continue
		}
		out = append(out, "if "+fill(mv.code, expr, "")+" {\n\t\tcmds = append(cmds, "+fill(mv.resume, expr, "")+")\n\t}")
	}
	return out
}

// motionFields declares the springs of a model.
func (e *Emitter) motionFields(b *strings.Builder, mi *modelInfo) {
	if len(mi.moved) == 0 {
		return
	}
	b.WriteString("\n")
	for _, n := range mi.moved {
		fmt.Fprintf(b, "\t// %s moves %s of %s with a spring.\n\t%s %s\n", mi.motion[n], motionWhat(n.Motion.Prop), e.describe(n), mi.motion[n], e.gen.useMotion("Motion"))
	}
}

// e0springs reports whether a screen has springs, through its components.
func e0springs(g *generator, s *doc.Screen) bool {
	for _, r := range append([]*doc.Node{s.Root}, s.Overlays...) {
		if len(g.a.motionNodes(r)) > 0 {
			return true
		}
	}
	for _, n := range g.a.widgetNodes(append([]*doc.Node{s.Root}, s.Overlays...)...) {
		if n.Kind == "instance" && g.compSprings(instanceRef(n)) {
			return true
		}
	}
	return false
}

// compSprings reports whether a component has springs, through the
// components it places.
func (g *generator) compSprings(id string) bool {
	c := g.doc.Component(id)
	if c == nil {
		return false
	}
	if len(g.a.motionNodes(c.Root)) > 0 {
		return true
	}
	for _, n := range g.a.widgetNodes(c.Root) {
		if n.Kind == "instance" && g.compSprings(instanceRef(n)) {
			return true
		}
	}
	return false
}

// barsOn reports whether a screen has widgets that animate themselves (a
// progress bar), through its components.
func (g *generator) barsOn(s *doc.Screen) bool {
	var walk func(roots ...*doc.Node) bool
	walk = func(roots ...*doc.Node) bool {
		for _, n := range g.a.widgetNodes(roots...) {
			if n.Kind == "instance" {
				if c := g.doc.Component(instanceRef(n)); c != nil && walk(c.Root) {
					return true
				}
				continue
			}
			if g.reg.Kind(n.Kind).Widget.impl.moving() != nil {
				return true
			}
		}
		return false
	}
	return walk(append([]*doc.Node{s.Root}, s.Overlays...)...)
}

// batchOf is the Go of a batch of commands, or the command alone.
func batchOf(cmds []string) string {
	if len(cmds) == 1 {
		return cmds[0]
	}
	return "tea.Batch(" + strings.Join(cmds, ", ") + ")"
}
