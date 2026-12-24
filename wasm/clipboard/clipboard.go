// Package clipboard is the WebAssembly stand-in for
// github.com/atotto/clipboard: the parfait core runs in a browser tab and has
// no system clipboard, so every call fails with ErrUnsupported.
package clipboard

import "errors"

// ErrUnsupported is returned by every call.
var ErrUnsupported = errors.New("clipboard: not available in the parfait core")

// Unsupported is true: there is no clipboard.
var Unsupported = true

// ReadAll returns ErrUnsupported.
func ReadAll() (string, error) { return "", ErrUnsupported }

// WriteAll returns ErrUnsupported.
func WriteAll(string) error { return ErrUnsupported }
