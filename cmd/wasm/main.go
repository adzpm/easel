//go:build js && wasm

// Command wasm is the easel core for the browser. It registers a global
// object, easelCore, whose functions take and return JSON strings:
//
//	easelCore.registry()        -> [Kind]
//	easelCore.validate(doc)     -> {ok} | {error, problems}
//	easelCore.render(request)   -> RenderResult | {error}
//	easelCore.generate(doc)     -> Export | {error}
//	easelCore.checkModule(path) -> "" | why the Go module path is invalid
//
// A render request is {"doc": Document, "screen" | "component": id,
// "width": n, "height": n, "external": {...}}.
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
		"version":  version,
		"registry": js.FuncOf(func(js.Value, []js.Value) any { return encode(core.Builtin.Kinds(), nil) }),
		"validate": jsonFunc(validate),
		"render":   jsonFunc(render),
		"generate": jsonFunc(generate),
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
