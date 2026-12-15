package core

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Markdown blocks, rendered by Glamour. Glamour is large (its syntax
// highlighter alone is most of it), so it lives in a second WebAssembly
// binary that the editor loads only for a design that has a Markdown block:
// the core lays a block out from content the host renders (Kind.Module,
// External), and the host fills what a frame misses. The native tools and
// tests render it with core/markdown directly (Renderer).
//
// In the export a Markdown block is a field of its model (markdown, in
// widgets.go): a renderer is built for the width the layout gives it and the
// text rendered again only when that width changes, never on every frame.
// Inside a viewport, the viewport is what keeps the rendered text: its
// content is laid out again only when its width changes, and the block is
// rendered then (renderMarkdown).

// markdownModule is the module of Markdown blocks (markdown.Module).
const markdownModule = "glamour"

// markdownWidth is the word wrap of a Markdown block that hugs its content:
// Glamour's own.
const markdownWidth = 80

// glamourStyles are Glamour's built-in styles. Its "auto" style depends on
// the terminal, so it is not offered: canvas, Play and export must agree.
var glamourStyles = []Option{
	{"dark", "Dark"}, {"light", "Light"}, {"dracula", "Dracula"}, {"tokyo-night", "Tokyo Night"},
	{"pink", "Pink"}, {"ascii", "ASCII"}, {"notty", "No colors"},
}

// mdState is a running Markdown block: the core keeps nothing, its content
// comes from the host.
type mdState struct{}

func registerGlamour(r *Registry) {
	type T = mdState
	w := &widgetOf[T]{
		// It gives no commands.
		selfAddressed: true,
		setupOps: func(p Props) []op[T] {
			return []op[T]{{code: markdownCall(p, "newMarkdown", ""), apply: func(*T) {}}}
		},
		typeFor: func(Props) string { return declTok("markdown") },
		always:  true,
		sizeOps: func(_ Props, width, height dim) []op[T] {
			w, h := strconv.Itoa(markdownWidth), "-1"
			if width.ok {
				w = width.code
			}
			if height.ok {
				h = height.code
			}
			return []op[T]{{code: "\x00.SetSize(" + w + ", " + h + ")", apply: func(*T) {}}}
		},
		view:    func(*Leaf) (string, func(*T) string) { return "\x00.View()", func(*T) string { return "" } },
		declsOf: func(p Props) []decl { return []decl{{key: "markdown", shared: true}, markdownSource(p)} },
	}
	r.Register(&Kind{
		Name: "markdown", Label: "Markdown", Category: "Content", Icon: "M↓", Palette: true, Word: "markdown", Module: markdownModule,
		Description: "Markdown rendered by Glamour, wrapped at the block's width. Put it in a viewport to scroll a long text.",
		Props: group([]PropSpec{
			{Name: "source", Label: "Markdown", Type: TypeText, Group: "Content", Default: "# Title\n\nSome *Markdown* text."},
			{Name: "style", Label: "Style", Type: TypeEnum, Group: "Content", Default: "dark", Options: glamourStyles,
				Help: "One of Glamour's styles. Its auto style is not offered: it depends on the terminal, so the canvas could not show it."},
			{Name: "emoji", Label: "Emoji", Type: TypeBool, Group: "Content", Default: false, Help: ":smile: becomes the emoji."},
			{Name: "preserveNewLines", Label: "Line breaks", Type: TypeBool, Group: "Content", Default: false,
				Help: "Keeps the line breaks inside a paragraph, where Markdown would join the lines."},
		}, []PropSpec{
			{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Fill}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "The text wraps at the block's width. Hug wraps at Glamour's own 80 cells."},
			{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Hug}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug fits the text. A long text belongs in a viewport, which scrolls it."},
		}, spacingProps, borderProps, colorProps, overlayProps),
		CreateIn: fillInColumn,
		External: markdownArgs,
		// Inside a viewport, the block is rendered with the viewport's
		// content, when its width changes.
		Emit: func(e *Emitter, l *Leaf) string {
			e.gen.useMarkdown()
			e.declare(l.Node, []decl{markdownSource(l.P)})
			code := strconv.Itoa(markdownWidth)
			if l.W != "" {
				code = l.W
			}
			return markdownCall(l.P, declTok("renderMarkdown"), code)
		},
		Widget: &Widget{Package: "charm.land/glamour/v2", Type: "markdown", impl: w},
	})
}

// markdownArgs are what a block is rendered from (markdown.Args), at an
// inner width, known or not.
func markdownArgs(p Props, width int, known bool) map[string]any {
	if !known {
		width = markdownWidth
	}
	args := map[string]any{"source": p.String("source"), "style": p.String("style"), "width": width}
	if p.Bool("emoji") {
		args["emoji"] = true
	}
	if p.Bool("preserveNewLines") {
		args["preserveNewLines"] = true
	}
	return args
}

// markdownCall is the Go of a call that renders a block: newMarkdown(source,
// options...), or renderMarkdown(source, width, options...).
func markdownCall(p Props, fn, width string) string {
	args := []string{declTok(markdownSourceKey(p))}
	if width != "" {
		args = append(args, width)
	}
	args = append(args, "glamour.WithStandardStyle("+strconv.Quote(p.String("style"))+")")
	if p.Bool("emoji") {
		args = append(args, "glamour.WithEmoji()")
	}
	if p.Bool("preserveNewLines") {
		args = append(args, "glamour.WithPreservedNewLines()")
	}
	if fn == "newMarkdown" {
		fn = declTok("markdown.new")
	}
	return fn + "(" + strings.Join(args, ", ") + ")"
}

func markdownSourceKey(p Props) string { return "markdown.source:" + p.node.ID }

// goText is the Go literal of a text: a raw string when it reads as is (no
// backquote, no carriage return, nothing a terminal would act on), a quoted
// one otherwise.
func goText(s string) string {
	raw := utf8.ValidString(s) && strings.Contains(s, "\n")
	for _, r := range s {
		if r == '`' || r == '\r' || r == utf8.RuneError || (r != '\n' && r != '\t' && !unicode.IsPrint(r)) {
			raw = false
		}
	}
	if raw {
		return "`" + s + "`"
	}
	return strconv.Quote(s)
}

// markdownSource declares the text of a block, as a package variable of its
// file.
func markdownSource(p Props) decl {
	src := p.String("source")
	return decl{key: markdownSourceKey(p), name: "Source", doc: "is the text of", code: func(string) string { return goText(src) }}
}

// useMarkdown declares, once, the Markdown block type, its constructor and
// renderMarkdown, in widgets.go.
func (g *generator) useMarkdown() {
	if _, done := g.declNames["markdown"]; done {
		return
	}
	md, newMD, render := g.globalName("markdownBlock"), g.globalName("newMarkdownBlock"), g.globalName("renderMarkdown")
	g.declNames["markdown"], g.declNames["markdown.new"], g.declNames["renderMarkdown"] = md, newMD, render
	g.shared = append(g.shared, sharedDecl{keys: []string{"markdown", "markdown.new"}, code: fmt.Sprintf(`// %[1]s is a Markdown block rendered by Glamour at the width the layout
// gives it: a renderer is built for that width, and the text is rendered
// again only when the width changes, never on every frame. A block of a
// set height shows its first lines; a viewport scrolls a long text.
type %[1]s struct {
	source  string
	options []glamour.TermRendererOption
	width   int
	height  int // -1: as tall as the text
	text    string
}

// %[2]s returns a Markdown block of source, rendered with the options once
// the layout gives it a width.
func %[2]s(source string, options ...glamour.TermRendererOption) %[1]s {
	return %[1]s{source: source, options: options, width: -1, height: -1}
}

// SetSize renders the block at a width, unless it is rendered at that width
// already, and keeps the height it shows (-1: all of it).
func (md *%[1]s) SetSize(width, height int) {
	md.height = height
	if width == md.width {
		return
	}
	md.width = width
	md.text = %[3]s(md.source, width, md.options...)
}

// View returns the block as rendered, its first lines when its height is
// set.
func (md %[1]s) View() string {
	if md.height < 0 {
		return md.text
	}
	lines := strings.SplitN(md.text, "\n", md.height+1)
	return strings.Join(lines[:min(md.height, len(lines))], "\n")
}
`, md, newMD, declTok("renderMarkdown"))})
	g.shared = append(g.shared, sharedDecl{keys: []string{"renderMarkdown"}, code: fmt.Sprintf(`// %[1]s renders source with Glamour, wrapped at width. What goes wrong
// (a style Glamour does not have, a text it cannot convert) shows in place
// of the text, so that the screen says so.
//
// Code blocks are coloured in true colour ("terminal16m"): Glamour's default,
// "terminal256", picks between equally near colours in a map's random order,
// so the same block could come out in other colours on the next run
// (alecthomas/chroma#1527, fixed in chroma v3 only). Bubble Tea brings the
// colours down to what the terminal has. An option of your own comes after
// it, and wins.
func %[1]s(source string, width int, options ...glamour.TermRendererOption) string {
	all := append([]glamour.TermRendererOption{glamour.WithChromaFormatter("terminal16m")}, options...)
	r, err := glamour.NewTermRenderer(append(all, glamour.WithWordWrap(width))...)
	if err != nil {
		return "markdown: " + err.Error()
	}
	out, err := r.Render(source)
	if err != nil {
		return "markdown: " + err.Error()
	}
	return out
}
`, render)})
}

// externalKey is the key of a node's external content: its module and the
// arguments it is rendered from, so that content rendered from other
// arguments (a text edited since) can never stand for it.
func externalKeyOf(module string, args map[string]any) string {
	b, err := json.Marshal(args) // maps are written with their keys sorted
	if err != nil {
		return module + ":?"
	}
	return module + ":" + string(b)
}
