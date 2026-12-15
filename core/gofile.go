package core

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// packages are the packages generated code can use, by the name it uses
// them under. A generated file imports exactly those its code refers to:
// imports are read from the finished code, never registered by the code's
// writers, so no writer can leave one unused or forget one.
var packages = map[string]string{
	"flag":      "flag",
	"fmt":       "fmt",
	"math":      "math",
	"reflect":   "reflect",
	"os":        "os",
	"strings":   "strings",
	"tea":       "charm.land/bubbletea/v2",
	"lipgloss":  "charm.land/lipgloss/v2",
	"time":      "time",
	"lglist":    "charm.land/lipgloss/v2/list",
	"lgtable":   "charm.land/lipgloss/v2/table",
	"tree":      "charm.land/lipgloss/v2/tree",
	"key":       "charm.land/bubbles/v2/key",
	"help":      "charm.land/bubbles/v2/help",
	"progress":  "charm.land/bubbles/v2/progress",
	"spinner":   "charm.land/bubbles/v2/spinner",
	"textarea":  "charm.land/bubbles/v2/textarea",
	"textinput": "charm.land/bubbles/v2/textinput",
	"viewport":  "charm.land/bubbles/v2/viewport",
	// Bubbles' list and table take the plain names: they are the widgets;
	// Lip Gloss's static list and table are imported as lglist and
	// lgtable.
	"list":       "charm.land/bubbles/v2/list",
	"table":      "charm.land/bubbles/v2/table",
	"paginator":  "charm.land/bubbles/v2/paginator",
	"timer":      "charm.land/bubbles/v2/timer",
	"stopwatch":  "charm.land/bubbles/v2/stopwatch",
	"filepicker": "charm.land/bubbles/v2/filepicker",
}

// ExportPackages lists the import paths generated code can use, outside the
// standard library: cmd/exportdeps pins their modules for every export.
func ExportPackages() []string {
	var out []string
	for _, p := range packages {
		if strings.Contains(strings.Split(p, "/")[0], ".") {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// usedPackages returns the names of the packages code refers to: the X of
// every selector x.Y where x is a package name. Generated locals,
// parameters and package-level names never take a package's name (see
// reserved and globalShaped), so such an x is the package.
func usedPackages(code string) (map[string]bool, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", "package main\n\n"+code, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && packages[id.Name] != "" {
				used[id.Name] = true
			}
		}
		return true
	})
	return used, nil
}

// goFile assembles a generated Go file: the header, the imports its code
// uses, the code, formatted by gofmt.
func goFile(design, code string) (string, error) {
	used, err := usedPackages(code)
	if err != nil {
		return "", fmt.Errorf("easel generated invalid Go (please report it): %w\n%s", err, code)
	}
	var std, other []string
	for name := range used {
		p := packages[name]
		if strings.Contains(strings.Split(p, "/")[0], ".") {
			other = append(other, name)
		} else {
			std = append(std, name)
		}
	}
	byPath := func(v []string) {
		sort.Slice(v, func(i, j int) bool { return packages[v[i]] < packages[v[j]] })
	}
	byPath(std)
	byPath(other)
	var b strings.Builder
	fmt.Fprintf(&b, fileHeader, design)
	b.WriteString("package main\n\n")
	if len(used) > 0 {
		b.WriteString("import (\n")
		for _, n := range std {
			b.WriteString("\t" + strconv.Quote(packages[n]) + "\n")
		}
		if len(std) > 0 && len(other) > 0 {
			b.WriteString("\n")
		}
		for _, n := range other {
			p := packages[n]
			if p[strings.LastIndex(p, "/")+1:] != n && !strings.HasSuffix(p, "/"+n+"/v2") {
				b.WriteString("\t" + n + " " + strconv.Quote(p) + "\n")
			} else {
				b.WriteString("\t" + strconv.Quote(p) + "\n")
			}
		}
		b.WriteString(")\n\n")
	}
	b.WriteString(code)
	src, err := format.Source([]byte(b.String()))
	if err != nil {
		return "", fmt.Errorf("easel generated invalid Go (please report it): %w\n%s", err, b.String())
	}
	return string(src), nil
}
