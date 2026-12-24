// Package markdown renders the Markdown blocks of parfait designs with Glamour.
// It is the one place the core's Markdown is rendered: the native tools and
// tests use it directly, and the second WebAssembly binary
// (cmd/wasm-glamour), which the editor loads only for a design that has a
// Markdown block, runs the same code in the browser. The main core never
// imports it, so the first load of the editor does not grow with Glamour.
package markdown

import (
	"encoding/json"

	"charm.land/glamour/v2"
)

// Module is the name of the module that renders Markdown: the core asks for
// the content of kinds of this module through its external content.
const Module = "glamour"

// Args are what a Markdown block is rendered from: the same values the
// exported program gives Glamour.
type Args struct {
	Source string `json:"source"`
	// Style is one of Glamour's built-in styles (never the auto style, which
	// depends on the terminal: canvas, Play and export must agree).
	Style string `json:"style"`
	// Width is the word wrap.
	Width            int  `json:"width"`
	Emoji            bool `json:"emoji,omitempty"`
	PreserveNewLines bool `json:"preserveNewLines,omitempty"`
}

// Render renders a block as the exported program's renderMarkdown does:
// Glamour's output, or what went wrong in its place.
func Render(a Args) string {
	// True colour for code blocks, as the generated renderMarkdown has (see
	// there): Glamour's default formatter picks between equally near colours
	// in a map's random order, so the canvas, Play and the exported program
	// could each colour one block differently.
	opts := []glamour.TermRendererOption{glamour.WithChromaFormatter("terminal16m"), glamour.WithStandardStyle(a.Style)}
	if a.Emoji {
		opts = append(opts, glamour.WithEmoji())
	}
	if a.PreserveNewLines {
		opts = append(opts, glamour.WithPreservedNewLines())
	}
	r, err := glamour.NewTermRenderer(append(opts, glamour.WithWordWrap(a.Width))...)
	if err != nil {
		return "markdown: " + err.Error()
	}
	out, err := r.Render(a.Source)
	if err != nil {
		return "markdown: " + err.Error()
	}
	return out
}

// RenderArgs renders a block from the arguments the core asks for (its
// ExternalRequest.Args, or their JSON from the editor).
func RenderArgs(args map[string]any) string {
	b, err := json.Marshal(args)
	if err != nil {
		return "markdown: " + err.Error()
	}
	var a Args
	if err := json.Unmarshal(b, &a); err != nil {
		return "markdown: " + err.Error()
	}
	return Render(a)
}
