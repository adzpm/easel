//go:build js && wasm

// Command wasm-glamour renders the Markdown blocks of parfait designs in the
// browser, with Glamour. It is the second WebAssembly binary of the editor:
// Glamour (with its syntax highlighter) is several times the size of the
// core, so the editor loads it only for a design that has a Markdown block.
// The core lays a block out from the content this renders (its frames list
// what they miss), with the same code the native tools use
// (core/markdown). It registers a global object, parfaitGlamour:
//
//	parfaitGlamour.render(requests) -> {key: content}
//
// where requests is a JSON array of the core's missing content, each
// {"key", "module", "args"}: the content of each is under its key.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"github.com/adzpm/parfait/core/markdown"
)

// version is set by the build.
var version = "dev"

type request struct {
	Key    string         `json:"key"`
	Module string         `json:"module"`
	Args   map[string]any `json:"args"`
}

func main() {
	api := map[string]any{
		"version": version,
		"render": js.FuncOf(func(_ js.Value, args []js.Value) (result any) {
			defer func() {
				if r := recover(); r != nil {
					result = encode(map[string]string{"error": fmt.Sprintf("the Markdown renderer crashed: %v", r)})
				}
			}()
			if len(args) != 1 || args[0].Type() != js.TypeString {
				return encode(map[string]string{"error": "expected one JSON string argument"})
			}
			var reqs []request
			if err := json.Unmarshal([]byte(args[0].String()), &reqs); err != nil {
				return encode(map[string]string{"error": err.Error()})
			}
			out := map[string]string{}
			for _, r := range reqs {
				if r.Module == markdown.Module {
					out[r.Key] = markdown.RenderArgs(r.Args)
				}
			}
			return encode(map[string]any{"content": out})
		}),
	}
	js.Global().Set("parfaitGlamour", js.ValueOf(api))
	if ready := js.Global().Get("parfaitGlamourReady"); ready.Type() == js.TypeFunction {
		ready.Invoke()
	}
	select {}
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"cannot encode the result"}`
	}
	return string(b)
}
