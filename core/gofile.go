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
	// Lip Gloss's static list and table are imported as lglist and lgtable
	// in a file that imports both, and as list and table otherwise (see
	// unalias).
	"list":       "charm.land/bubbles/v2/list",
	"table":      "charm.land/bubbles/v2/table",
	"paginator":  "charm.land/bubbles/v2/paginator",
	"timer":      "charm.land/bubbles/v2/timer",
	"stopwatch":  "charm.land/bubbles/v2/stopwatch",
	"filepicker": "charm.land/bubbles/v2/filepicker",
	"huh":        "charm.land/huh/v2",
	"glamour":    "charm.land/glamour/v2",
	"errors":     "errors",
	"slices":     "slices",
	"harmonica":  "github.com/charmbracelet/harmonica",
	"ansi":       "github.com/charmbracelet/x/ansi",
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

// packageRefs returns the names of the packages code refers to: the X of
// every selector x.Y where x is a package name. Generated locals,
// parameters and package-level names never take a package's name (see
// reserved and globalShaped), so such an x is the package.
// It also returns the offsets in code of the package names of the
// selectors.
func packageRefs(code string) (map[string]bool, map[string][]int, error) {
	const head = "package main\n\n"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", head+code, parser.SkipObjectResolution)
	if err != nil {
		return nil, nil, err
	}
	used := map[string]bool{}
	at := map[string][]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && packages[id.Name] != "" {
				used[id.Name] = true
				at[id.Name] = append(at[id.Name], fset.Position(id.Pos()).Offset-len(head))
			}
		}
		return true
	})
	return used, at, nil
}

// lipglossAliases are the names Lip Gloss's list and table take next to
// Bubbles' list and table. A file that does not import the Bubbles one
// imports Lip Gloss's under its own name.
var lipglossAliases = map[string]string{"lglist": "list", "lgtable": "table"}

// unalias renames lglist and lgtable to list and table in code that does
// not use the Bubbles list and table, and returns the import path of each
// name it uses.
func unalias(code string) (string, map[string]string, error) {
	used, at, err := packageRefs(code)
	if err != nil {
		return "", nil, err
	}
	paths := map[string]string{}
	for n := range used {
		paths[n] = packages[n]
	}
	var offs []int
	rename := map[int]string{}
	for alias, name := range lipglossAliases {
		if !used[alias] || used[name] {
			continue
		}
		for _, o := range at[alias] {
			offs = append(offs, o)
			rename[o] = alias
		}
		delete(paths, alias)
		paths[name] = packages[alias]
	}
	if len(offs) == 0 {
		return code, paths, nil
	}
	sort.Ints(offs)
	var b strings.Builder
	last := 0
	for _, o := range offs {
		alias := rename[o]
		b.WriteString(code[last:o])
		b.WriteString(lipglossAliases[alias])
		last = o + len(alias)
	}
	b.WriteString(code[last:])
	return b.String(), paths, nil
}

// goFile assembles a generated Go file: the header, the imports its code
// uses, the code, formatted by gofmt.
func goFile(design, code string) (string, error) {
	code, used, err := unalias(code)
	if err != nil {
		return "", fmt.Errorf("parfait generated invalid Go (please report it): %w\n%s", err, code)
	}
	var std, other []string
	for name, p := range used {
		if strings.Contains(strings.Split(p, "/")[0], ".") {
			other = append(other, name)
		} else {
			std = append(std, name)
		}
	}
	byPath := func(v []string) {
		sort.Slice(v, func(i, j int) bool { return used[v[i]] < used[v[j]] })
	}
	byPath(std)
	byPath(other)
	var b strings.Builder
	fmt.Fprintf(&b, fileHeader, design)
	b.WriteString("package main\n\n")
	if len(used) > 0 {
		b.WriteString("import (\n")
		for _, n := range std {
			b.WriteString("\t" + strconv.Quote(used[n]) + "\n")
		}
		if len(std) > 0 && len(other) > 0 {
			b.WriteString("\n")
		}
		for _, n := range other {
			p := used[n]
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
		return "", fmt.Errorf("parfait generated invalid Go (please report it): %w\n%s", err, b.String())
	}
	return string(src), nil
}
