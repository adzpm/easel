// This module stands in for github.com/atotto/clipboard in the WebAssembly
// build only (web/scripts/build-wasm.mjs adds the replace directive to a
// copy of go.mod). The real module has no js/wasm implementation; the core
// never reads or writes the system clipboard. Exported projects use the
// real module.
module github.com/atotto/clipboard

go 1.26.0
