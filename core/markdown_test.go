package core

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dlclark/regexp2"

	"github.com/adzpm/parfait/core/doc"
	"github.com/adzpm/parfait/core/markdown"
)

// The tests render Markdown natively, with the real Glamour, as the
// exported program does (TestAskingTheHostDrawsLikeRenderingInPlace checks
// the browser's round trip against this).
func init() {
	defaultRenderer = nativeMarkdown
	endlessRegexpClock()
}

// endlessRegexpClock starts the clock regexp2 (Glamour's code highlighter)
// keeps for its timeouts, outside any synctest bubble, and keeps it running:
// a clock goroutine started inside a bubble would outlive the bubble's
// test (synctest calls that a deadlock). The generated tests do the same
// (see the harness).
func endlessRegexpClock() {
	r := regexp2.MustCompile("x", 0)
	r.MatchTimeout = time.Duration(1 << 62)
	_, _ = r.MatchString("x")
}

// nativeMarkdown renders a Markdown block's request with core/markdown.
func nativeMarkdown(r ExternalRequest) (string, bool) {
	if r.Module != markdown.Module {
		return "", false
	}
	return markdown.RenderArgs(r.Args), true
}

// browserRender renders what a frame misses the way the editor does in the
// browser, natively: the requests go as JSON to what cmd/wasm-glamour runs
// (core/markdown), and the content comes back by key.
func browserRender(t *testing.T, missing []ExternalRequest, into map[string]string) {
	t.Helper()
	b, err := json.Marshal(missing)
	if err != nil {
		t.Fatal(err)
	}
	var reqs []struct {
		Key    string         `json:"key"`
		Module string         `json:"module"`
		Args   map[string]any `json:"args"`
	}
	if err := json.Unmarshal(b, &reqs); err != nil {
		t.Fatal(err)
	}
	for _, r := range reqs {
		if r.Module == markdown.Module {
			into[r.Key] = markdown.RenderArgs(r.Args)
		}
	}
}

// TestAskingTheHostDrawsLikeRenderingInPlace: the core's path for the
// browser (a frame lists the Markdown it misses, the host renders it, and the
// core draws again with the content by key) draws what rendering in place
// draws: every screen of the samples at three sizes, and Play sessions of the
// forms sample, Markdown in a viewport scrolled. The host here renders with
// core/markdown natively, as the second binary does in the browser; that the
// real glamour.wasm renders what native Glamour renders is checked in CI
// (TestWriteMarkdownCorpus and web/scripts/glamour-native.mjs).
func TestAskingTheHostDrawsLikeRenderingInPlace(t *testing.T) {
	for name, d := range loadSamples(t) {
		for _, s := range d.Screens {
			for _, size := range [][2]int{{80, 24}, {120, 40}, {44, 14}} {
				native, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1], Renderer: nativeMarkdown})
				if err != nil {
					t.Fatal(err)
				}
				ext := map[string]string{}
				var r *RenderResult
				for range 3 {
					r, err = Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1], Renderer: AskHost, External: ext})
					if err != nil {
						t.Fatal(err)
					}
					if len(r.Missing) == 0 {
						break
					}
					browserRender(t, r.Missing, ext)
				}
				if len(r.Missing) > 0 || r.View != native.View {
					t.Errorf("%s, screen %s at %v: the browser's path draws\n%s\nthe native one\n%s", name, s.Name, size, ansi.Strip(r.View), ansi.Strip(native.View))
				}
			}
		}
	}
	d := loadSamples(t)["forms"]
	sessions := map[string][]Event{
		"why scrolled": seq(resize(90, 26), keys("shift+tab", "down", "down", "pgdown", "up"), resize(70, 20), keys("down")),
		"welcome":      formsComplete,
	}
	for name, evs := range sessions {
		native, err := NewApp(Builtin, d, "s_signup", WithRenderer(nativeMarkdown))
		if err != nil {
			t.Fatal(err)
		}
		browser, err := NewApp(Builtin, d, "s_signup", WithRenderer(AskHost))
		if err != nil {
			t.Fatal(err)
		}
		native.Start()
		browser.Start()
		asked := 0
		for i, e := range evs {
			for _, app := range []*App{native, browser} {
				msgs, err := app.Msgs(e)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range msgs {
					app.Run(m)
				}
			}
			want, err := native.Render(nil)
			if err != nil {
				t.Fatal(err)
			}
			// The editor gives the running design what its frame missed
			// (playSend with no events), until it misses nothing.
			got, err := browser.Render(nil)
			for n := 0; err == nil && len(got.Missing) > 0 && n < 3; n++ {
				asked++
				ext := map[string]string{}
				browserRender(t, got.Missing, ext)
				got, err = browser.Render(ext)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.View != want.View {
				t.Fatalf("%s, step %d: the browser's path draws\n%s\nthe native one\n%s", name, i+1, ansi.Strip(got.View), ansi.Strip(want.View))
			}
		}
		if asked == 0 {
			t.Errorf("%s: the browser's path never missed Markdown: the session did not test it", name)
		}
	}
}

// TestViewportContentTakesMarkdown: a viewport's content can hold a
// Markdown block, which the content renders when it is laid out, but not a
// component holding one, which would become a model the content cannot
// hold.
func TestViewportContentTakesMarkdown(t *testing.T) {
	base := `{"format":"parfait","version":3,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","children":[
		{"id":"v","kind":"viewport","children":[%s]}]}}],
		"components":[{"id":"c","name":"C","root":{"id":"m","kind":"markdown"}}]}`
	for content, ok := range map[string]bool{
		`{"id":"m2","kind":"markdown"}`:                                            true,
		`{"id":"i","kind":"instance","props":{"component":"c"}}`:                   false,
		`{"id":"k","kind":"container","children":[{"id":"m3","kind":"markdown"}]}`: true,
	} {
		d := mustDoc(t, strings.Replace(base, "%s", content, 1))
		if err := Builtin.Validate(d); (err == nil) != ok {
			t.Errorf("%s: %v", content, err)
		}
	}
}

// markdownCorpus is Markdown in every style at two widths: code blocks with
// comments in several languages (the colours of code are where renderers
// can differ), the samples' blocks, and the bits random documents use.
func markdownCorpus(t *testing.T) []markdown.Args {
	t.Helper()
	code := []string{
		"```go\nfunc main() {\n\t// say hello\n\tx := 1 + 2 // sum\n\tif x > 0 {\n\t\tfmt.Println(\"hello\", x)\n\t}\n}\n```",
		"```python\ndef f(x):\n    # a comment\n    return x ** 2  # square\n```",
		"```rust\nfn main() {\n    // comment\n    println!(\"{}\", 1u8);\n}\n```",
		"```js\n// comment\nconst a = /re+/g; let b = `t${a}`;\n```",
		"```sh\n# list\necho \"$HOME\" | grep -v x # done\n```",
		"```json\n{\"a\": 1, \"b\": [true, null], \"c\": \"s\"}\n```",
		"```yaml\n# config\na: 1\nb: [x, y]\n```",
		"```sql\n-- rows\nSELECT a, count(*) FROM t WHERE b > 2 GROUP BY a;\n```",
		"```c\n/* block */\nint main(void) { return 0; } // end\n```",
		"```diff\n- old\n+ new\n```",
		"```\nno language\n```",
	}
	var sources []string
	sources = append(sources, code...)
	sources = append(sources, markdownSamples...)
	for _, d := range loadSamples(t) {
		for _, s := range d.Screens {
			doc.Walk(s.Root, func(n *doc.Node) bool {
				if n.Kind == "markdown" {
					if src, ok := n.Props["source"].(string); ok {
						sources = append(sources, src)
					}
				}
				return true
			})
		}
	}
	var out []markdown.Args
	for _, src := range sources {
		for _, style := range glamourStyles {
			for _, width := range []int{60, 24} {
				out = append(out, markdown.Args{Source: src, Style: style.Value, Width: width})
			}
		}
	}
	return out
}

// TestMarkdownRendersAlike: each block of the corpus renders to one result
// however many times it is rendered, each time with a renderer of its own,
// as the canvas, Play and the exported program each make theirs. (Glamour's
// default code formatter picks between equally near colours in a map's
// random order; see renderMarkdown.)
func TestMarkdownRendersAlike(t *testing.T) {
	for _, a := range markdownCorpus(t) {
		first := markdown.Render(a)
		for range 12 {
			if got := markdown.Render(a); got != first {
				t.Fatalf("%s at %d: two renders differ:\n%q\n%q", a.Style, a.Width, first, got)
			}
		}
	}
}

// TestWriteMarkdownCorpus writes, when PARFAIT_MARKDOWN_CORPUS names a file,
// the corpus as the core asks the second binary for it, with what native
// Glamour renders: web/scripts/glamour-native.mjs runs the real glamour.wasm
// on it and compares (in CI).
func TestWriteMarkdownCorpus(t *testing.T) {
	path := os.Getenv("PARFAIT_MARKDOWN_CORPUS")
	if path == "" {
		t.Skip("PARFAIT_MARKDOWN_CORPUS is not set")
	}
	type entry struct {
		Key    string         `json:"key"`
		Module string         `json:"module"`
		Args   map[string]any `json:"args"`
		Want   string         `json:"want"`
	}
	var out []entry
	for i, a := range markdownCorpus(t) {
		b, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		var args map[string]any
		if err := json.Unmarshal(b, &args); err != nil {
			t.Fatal(err)
		}
		out = append(out, entry{Key: strconv.Itoa(i), Module: markdown.Module, Args: args, Want: markdown.RenderArgs(args)})
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
