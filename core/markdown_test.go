package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/dlclark/regexp2"

	"github.com/adzpm/easel/core/markdown"
)

// The tests render Markdown natively, with the real Glamour, as the
// exported program does (TestBrowserPathRendersLikeNative checks the
// browser's round trip against this).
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
// browser: the requests go to the second binary as JSON
// (cmd/wasm-glamour), which renders each with core/markdown, and the
// content comes back by key.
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

// TestBrowserPathRendersLikeNative: the browser's path (the core asking for
// the Markdown it misses, the second binary rendering it, the core drawing
// again with it) draws what the native path (the real Glamour called
// directly, as the invariant runs it) draws: every screen of the samples at
// three sizes, and Play sessions of the forms sample, Markdown in a
// viewport scrolled.
func TestBrowserPathRendersLikeNative(t *testing.T) {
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
	base := `{"format":"easel","version":3,"name":"t","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"container","children":[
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
