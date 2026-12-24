//go:build js && wasm

// Command wasm is the parfait core for the browser. It registers a global
// object, parfaitCore, whose functions take and return JSON strings:
//
//	parfaitCore.registry()        -> [Kind]
//	parfaitCore.validate(doc)     -> {ok} | {error, problems}
//	parfaitCore.render(request)   -> RenderResult | {error}
//	parfaitCore.load(doc)         -> {version} | {error, problems}
//	parfaitCore.renderLoaded(req) -> RenderResult | {error}
//	parfaitCore.generate(doc)     -> Export | {error}
//	parfaitCore.checkModule(path) -> "" | why the Go module path is invalid
//	parfaitCore.migrate(doc)      -> Document in the current version | {error}
//	parfaitCore.playStart(req)    -> Frame | {error}
//	parfaitCore.playSend(req)     -> Frame | {error}
//	parfaitCore.playStop(id)
//	parfaitCore.springs()         -> {presets, minFrequency, maxFrequency, minDamping, maxDamping}
//	parfaitCore.springPath(req)   -> [cells per frame] | {error}
//
// A render request is {"doc": Document, "screen" | "component": id,
// "width": n, "height": n, "external": {...}, "show": [overlay ids]}.
//
// The editor loads the document it edits once per edit: load validates it
// and keeps it, and renderLoaded renders the kept one (a render request
// without "doc"), so a large design is not decoded and checked again for
// every render.
//
// Play mode runs a design in the core: playStart takes {"doc", "screen",
// "width", "height", "external"} and returns the first frame with a session
// ID; playSend takes {"session", "events": [Event], "external"} and returns
// the frame after them. Time passes only when the host says so, with an
// event {"type": "time", "ms": n}; a frame says when something next waits
// for it ("next"). A frame's result lists the external content it
// misses, as render does: send it again with the content (and no events).
// The document stays as it is.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"
	"time"

	"github.com/adzpm/parfait/core"
	"github.com/adzpm/parfait/core/doc"
)

// version is set by the build.
var version = "dev"

func main() {
	api := map[string]any{
		"version":      version,
		"registry":     js.FuncOf(func(js.Value, []js.Value) any { return encode(core.Builtin.Kinds(), nil) }),
		"validate":     jsonFunc(validate),
		"render":       jsonFunc(render),
		"load":         jsonFunc(load),
		"renderLoaded": jsonFunc(renderLoaded),
		"generate":     jsonFunc(generate),
		"migrate":      jsonFunc(migrate),
		"playStart":    jsonFunc(playStart),
		"playSend":     jsonFunc(playSend),
		"springs":      js.FuncOf(func(js.Value, []js.Value) any { return encode(core.SpringInfo(), nil) }),
		"springPath":   jsonFunc(springPath),
		"playStop": js.FuncOf(func(_ js.Value, args []js.Value) any {
			if len(args) == 1 && args[0].Type() == js.TypeNumber {
				delete(sessions, args[0].Int())
			}
			return nil
		}),
		// checkModule(path) returns "" or why path cannot be a Go module.
		"checkModule": js.FuncOf(func(_ js.Value, args []js.Value) any {
			if len(args) != 1 || args[0].Type() != js.TypeString {
				return "expected one string"
			}
			if err := core.CheckModule(args[0].String()); err != nil {
				return err.Error()
			}
			return ""
		}),
	}
	js.Global().Set("parfaitCore", js.ValueOf(api))
	if ready := js.Global().Get("parfaitCoreReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}

// jsonFunc wraps a function of one JSON string argument.
func jsonFunc(fn func([]byte) (any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (result any) {
		defer func() {
			if r := recover(); r != nil {
				result = encode(nil, fmt.Errorf("parfait core crashed: %v", r))
			}
		}()
		if len(args) != 1 || args[0].Type() != js.TypeString {
			return encode(nil, errors.New("expected one JSON string argument"))
		}
		v, err := fn([]byte(args[0].String()))
		return encode(v, err)
	})
}

func encode(v any, err error) string {
	if err != nil {
		out := map[string]any{"error": err.Error()}
		var ve *core.ValidationError
		if errors.As(err, &ve) {
			out["problems"] = ve.Problems
		}
		v = out
	}
	b, merr := json.Marshal(v)
	if merr != nil {
		return `{"error":"cannot encode the result"}`
	}
	return string(b)
}

func parseDoc(raw json.RawMessage) (*doc.Document, error) {
	if len(raw) == 0 {
		return nil, errors.New("missing document")
	}
	return doc.Parse(raw)
}

func validate(b []byte) (any, error) {
	d, err := parseDoc(b)
	if err != nil {
		return nil, err
	}
	if err := core.Builtin.Validate(d); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

type renderInput struct {
	Doc json.RawMessage `json:"doc"`
	core.RenderRequest
}

func render(b []byte) (any, error) {
	var in renderInput
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	d, err := parseDoc(in.Doc)
	if err != nil {
		return nil, err
	}
	return core.Render(core.Builtin, d, in.RenderRequest)
}

// loaded is the document the editor loaded, and its version.
var (
	loaded        *doc.Document
	loadedVersion int
)

func load(b []byte) (any, error) {
	d, err := parseDoc(b)
	if err != nil {
		return nil, err
	}
	if err := core.Builtin.Validate(d); err != nil {
		return nil, err
	}
	loaded = d
	loadedVersion++
	return map[string]int{"version": loadedVersion}, nil
}

func renderLoaded(b []byte) (any, error) {
	var req core.RenderRequest
	if err := json.Unmarshal(b, &req); err != nil {
		return nil, err
	}
	if loaded == nil {
		return nil, errors.New("no document is loaded")
	}
	return core.RenderValid(core.Builtin, loaded, req)
}

func generate(b []byte) (any, error) {
	d, err := parseDoc(b)
	if err != nil {
		return nil, err
	}
	return core.Generate(core.Builtin, d)
}

func migrate(b []byte) (any, error) {
	d, err := parseDoc(b)
	if err != nil {
		return nil, err
	}
	if err := core.Builtin.Validate(d); err != nil {
		return nil, err
	}
	core.Normalize(core.Builtin, d)
	return d, nil
}

// sessions are the running Play sessions.
var (
	sessions    = map[int]*core.App{}
	lastSession int
)

// frame is what Play mode shows after each step.
type frame struct {
	Session int                `json:"session"`
	Result  *core.RenderResult `json:"result"`
	Screen  string             `json:"screen"`
	Focus   string             `json:"focus"`
	// FocusLabel names the widget that has the keyboard.
	FocusLabel string `json:"focusLabel"`
	Quit       bool   `json:"quit"`
	// Crash says why the program would crash at this point, or "".
	Crash string `json:"crash,omitempty"`
	// Unknown lists the commands the core does not know, and Truncated says
	// that a chain of commands answering each other was cut: Play stops,
	// since the canvas may no longer be what the program shows.
	Unknown   []string `json:"unknown,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
	// Next is when the next command the program holds is due (a spinner's
	// next frame, a spring's), in milliseconds from now on the app's clock,
	// or -1 when none is: the host lets time pass ({"type": "time"}) only
	// while something waits for it, so an idle screen costs nothing.
	Next float64 `json:"next"`
}

func frameOf(id int, app *core.App, external map[string]string) (any, error) {
	r, err := app.Render(external)
	if err != nil {
		return nil, err
	}
	next := -1.0
	if due, ok := app.NextDue(); ok {
		next = max(0, float64(due-app.Now())/float64(time.Millisecond))
	}
	return frame{Session: id, Result: r, Screen: app.Screen(), Focus: app.Focus(), FocusLabel: app.FocusLabel(), Quit: app.Quit, Crash: app.Crash, Unknown: app.Unknown, Truncated: app.Truncated, Next: next}, nil
}

func playStart(b []byte) (any, error) {
	var in struct {
		Doc    json.RawMessage `json:"doc"`
		Screen string          `json:"screen"`
		Width  int             `json:"width"`
		Height int             `json:"height"`
		// External is content rendered by another module, as for render.
		External map[string]string `json:"external"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	d, err := parseDoc(in.Doc)
	if err != nil {
		return nil, err
	}
	// The runtime's clock follows the app's (see web/src/lib/core.ts): a
	// command made at a time of the app's clock waits from that time.
	clock := core.OnClock(func(now time.Duration) {
		if f := js.Global().Get("parfaitPlayClock"); f.Type() == js.TypeFunction {
			f.Invoke(float64(now.Nanoseconds()))
		}
	})
	app, err := core.NewApp(core.Builtin, d, in.Screen, core.InBackground(), clock)
	if err != nil {
		return nil, err
	}
	msgs, err := app.Msgs(core.Event{Type: "resize", Width: in.Width, Height: in.Height})
	if err != nil {
		return nil, err
	}
	app.Start()
	for _, msg := range msgs {
		app.Run(msg)
	}
	lastSession++
	sessions[lastSession] = app
	return frameOf(lastSession, app, in.External)
}

func playSend(b []byte) (any, error) {
	var in struct {
		Session  int               `json:"session"`
		Events   []core.Event      `json:"events"`
		External map[string]string `json:"external"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	app := sessions[in.Session]
	if app == nil {
		return nil, errors.New("the Play session has ended")
	}
	for _, e := range in.Events {
		// An event the design cannot receive (a key no terminal sends) does
		// nothing.
		_ = app.Apply(e)
	}
	return frameOf(in.Session, app, in.External)
}

// springPath gives the cells of a spring's replay: {"from", "to",
// "frequency", "damping"}.
func springPath(b []byte) (any, error) {
	var in struct {
		From      int     `json:"from"`
		To        int     `json:"to"`
		Frequency float64 `json:"frequency"`
		Damping   float64 `json:"damping"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	if in.From < -core.MaxTerminal || in.From > core.MaxTerminal || in.To < -core.MaxTerminal || in.To > core.MaxTerminal {
		return nil, errors.New("a replay moves within the terminal's range")
	}
	return core.SpringPath(in.From, in.To, in.Frequency, in.Damping), nil
}
