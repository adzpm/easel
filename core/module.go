package core

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/mod/module"
)

// The package paths of $GOROOT/src (standard library, Go command, builtin),
// made by `go run ./cmd/exportdeps`. A module path equal to one of them
// makes every import of it ambiguous.
//
//go:embed exportdeps/std.txt
var stdPackages string

var stdSet = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range strings.Fields(stdPackages) {
		m[p] = true
	}
	return m
}()

// reservedModules are paths the go command refuses as a main module:
// "go" and "toolchain" name the toolchain; the others are package patterns
// or cannot be imported by `go test`; "C" is cgo's.
var reservedModules = map[string]bool{
	"go": true, "toolchain": true, "std": true, "all": true, "cmd": true, "tool": true, "main": true, "C": true,
}

// CheckModule reports why path cannot be the module path of an exported
// project, or nil when `go build`, `go vet` and `go test` accept it.
func CheckModule(path string) error {
	bad := func(why string) error {
		return fmt.Errorf("the Go module %q is not valid: %s", path, why)
	}
	if path == "" {
		return bad("it is empty")
	}
	if err := module.CheckImportPath(path); err != nil {
		return bad(strings.TrimPrefix(err.Error(), "malformed import path "+strconv.Quote(path)+": "))
	}
	for _, elem := range strings.Split(path, "/") {
		if strings.HasPrefix(elem, ".") {
			return bad("a path element starts with a dot")
		}
	}
	if reservedModules[path] {
		return bad("Go reserves that name")
	}
	if stdSet[path] {
		return bad("it is a package of the Go standard library")
	}
	for _, dep := range exportModules() {
		if path == dep || strings.HasPrefix(path, dep+"/") {
			return bad("it belongs to " + dep + ", which the export depends on")
		}
	}
	return nil
}

// exportModules lists the modules an export requires.
func exportModules() []string {
	var out []string
	for _, line := range strings.Split(goRequire, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) >= 2 && f[0] != "require" && f[0] != ")" {
			out = append(out, f[0])
		}
	}
	return out
}

// moduleFromName makes a module path from a design name that CheckModule
// accepts: "My app" gives my-app, "Go" gives go-app.
func moduleFromName(name string) string {
	m := kebab(name, "app")
	if CheckModule(m) == nil {
		return m
	}
	if CheckModule(m+"-app") == nil {
		return m + "-app"
	}
	return "app"
}
