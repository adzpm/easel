//go:build js && wasm

// Command wasm is the easel core for the browser. It registers a global
// object, easelCore, whose functions take and return JSON strings:
//
//	easelCore.registry()        -> [Kind]
//	easelCore.validate(doc)     -> {ok} | {error, problems}
//	easelCore.render(request)   -> RenderResult | {error}
//	easelCore.generate(doc)     -> Export | {error}
//	easelCore.checkModule(path) -> "" | why the Go module path is invalid
//	easelCore.migrate(doc)      -> Document in the current version | {error}
//	easelCore.playStart(req)    -> Frame | {error}
//	easelCore.playSend(req)     -> Frame | {error}
//	easelCore.playStop(id)
//
// A render request is {"doc": Document, "screen" | "component": id,
// "width": n, "height": n, "external": {...}, "show": [overlay ids]}.
//
// Play mode runs a design in the core: playStart takes {"doc", "screen",
// "width", "height"} and returns the first frame with a session ID;
// playSend takes {"session", "events": [Event]} and returns the frame after
// them. The document stays as it is.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"

	"github.com/adzpm/easel/core"
	"github.com/adzpm/easel/core/doc"
)

// version is set by the build.
var version = "dev"

func main() {
	api := map[string]any{
		"version":   version,
		"registry":  js.FuncOf(func(js.Value, []js.Value) any { return encode(core.Builtin.Kinds(), nil) }),
		"validate":  jsonFunc(validate),
		"render":    jsonFunc(render),
		"generate":  jsonFunc(generate),
		"migrate":   jsonFunc(migrate),
		"playStart": jsonFunc(playStart),
		"playSend":  jsonFunc(playSend),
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
	js.Global().Set("easelCore", js.ValueOf(api))
	if ready := js.Global().Get("easelCoreReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}

// jsonFunc wraps a function of one JSON string argument.
func jsonFunc(fn func([]byte) (any, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (result any) {
		defer func() {
			if r := recover(); r != nil {
				result = encode(nil, fmt.Errorf("easel core crashed: %v", r))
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
	Crash    string             `json:"crash,omitempty"`
	Spinners []core.SpinnerInfo `json:"spinners"`
}

func frameOf(id int, app *core.App) (any, error) {
	r, err := app.Render()
	if err != nil {
		return nil, err
	}
	return frame{Session: id, Result: r, Screen: app.Screen(), Focus: app.Focus(), FocusLabel: app.FocusLabel(), Quit: app.Quit, Crash: app.Crash, Spinners: app.Spinners()}, nil
}

func playStart(b []byte) (any, error) {
	var in struct {
		Doc    json.RawMessage `json:"doc"`
		Screen string          `json:"screen"`
		Width  int             `json:"width"`
		Height int             `json:"height"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	d, err := parseDoc(in.Doc)
	if err != nil {
		return nil, err
	}
	app, err := core.NewApp(core.Builtin, d, in.Screen)
	if err != nil {
		return nil, err
	}
	msg, err := app.Msg(core.Event{Type: "resize", Width: in.Width, Height: in.Height})
	if err != nil {
		return nil, err
	}
	app.Run(msg)
	lastSession++
	sessions[lastSession] = app
	return frameOf(lastSession, app)
}

func playSend(b []byte) (any, error) {
	var in struct {
		Session int          `json:"session"`
		Events  []core.Event `json:"events"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	app := sessions[in.Session]
	if app == nil {
		return nil, errors.New("the Play session has ended")
	}
	for _, e := range in.Events {
		msg, err := app.Msg(e)
		if err != nil {
			continue // a key the design cannot receive
		}
		app.Run(msg)
	}
	return frameOf(in.Session, app)
}
