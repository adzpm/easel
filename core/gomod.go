package core

import (
	_ "embed"
	"fmt"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
)

// The modules of exported projects, made by `go run ./cmd/exportdeps`:
// the require blocks and go.sum of a module that imports every package the
// generator can emit, and for each package the modules and go.sum lines
// `go mod tidy` keeps for a module that imports only it. An export lists
// what the packages it imports need, so `go run .` works without
// `go mod tidy`, and `go mod tidy` changes nothing.
// TestExportDepsMatchCore checks that the core renders with these
// versions.
var (
	//go:embed exportdeps/require.txt
	goRequire string
	//go:embed exportdeps/go.sum.txt
	goSum string
	//go:embed exportdeps/packages.txt
	goPackages string
)

// ExportGoVersion is the go directive of exported projects.
const ExportGoVersion = "1.26.0"

// packageDeps is what one importable package needs.
type packageDeps struct {
	modules []string
	sums    []int
}

var (
	// depsOf holds, by variant ("plain", or "bubbles" for a project that
	// imports a Bubbles package), what each package needs.
	depsOf      = map[string]map[string]packageDeps{"plain": {}, "bubbles": {}, "lipgloss": {}, "bubbles+lipgloss": {}}
	moduleLines = map[string]string{} // module -> "path version"
	// withLipgloss holds the packages that build with Lip Gloss.
	withLipgloss = map[string]bool{}
	sumLines     []string
)

func init() {
	sumLines = strings.Split(strings.TrimSpace(goSum), "\n")
	var table []string // module@version, by place
	for _, line := range strings.Split(goPackages, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) == 2 && parts[0] == "modules" {
			table = strings.Fields(parts[1])
			continue
		}
		if len(parts) == 3 && parts[0] == "uses" && parts[2] == "charm.land/lipgloss/v2" {
			withLipgloss[parts[1]] = true
			continue
		}
		if len(parts) != 4 || depsOf[parts[0]] == nil {
			continue // not this format: cmd/exportdeps rewrites it
		}
		var d packageDeps
		for _, id := range strings.Fields(parts[2]) {
			n, err := strconv.Atoi(id)
			if err != nil || n < 0 || n >= len(table) {
				continue
			}
			m, v, _ := strings.Cut(table[n], "@")
			d.modules = append(d.modules, m)
			moduleLines[m] = m + " " + v
		}
		for _, s := range strings.Fields(parts[3]) {
			n, _ := strconv.Atoi(s)
			d.sums = append(d.sums, n)
		}
		depsOf[parts[0]][parts[1]] = d
	}
}

// importsOf returns the non-standard packages Go files import.
func importsOf(files []File) []string {
	seen := map[string]bool{}
	for _, f := range files {
		if !strings.HasSuffix(f.Path, ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f.Path, f.Content, parser.ImportsOnly)
		if err != nil {
			panic(fmt.Sprintf("parfait: a generated file does not parse: %v", err))
		}
		for _, im := range file.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			if _, ok := depsOf["plain"][p]; ok {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// moduleOf returns the module of the modules list that provides a package.
func moduleOf(pkg string, modules []string) string {
	best := ""
	for _, m := range modules {
		if (pkg == m || strings.HasPrefix(pkg, m+"/")) && len(m) > len(best) {
			best = m
		}
	}
	return best
}

// goModFiles writes go.mod and go.sum for a project importing pkgs, as
// `go mod tidy` would: the modules of the imported packages directly, the
// others indirect.
func goModFiles(module string, pkgs []string) (gomod, gosum string) {
	bubbles, lipgloss := false, false
	for _, p := range pkgs {
		bubbles = bubbles || strings.HasPrefix(p, "charm.land/bubbles/")
		// Lip Gloss in the build, imported or not, is what selects the
		// versions that drop modules.
		lipgloss = lipgloss || p == "charm.land/lipgloss/v2" || withLipgloss[p]
	}
	variant := map[[2]bool]string{{false, false}: "plain", {true, false}: "bubbles", {false, true}: "lipgloss", {true, true}: "bubbles+lipgloss"}[[2]bool{bubbles, lipgloss}]
	mods := map[string]bool{}
	sums := map[int]bool{}
	for _, p := range pkgs {
		for _, m := range depsOf[variant][p].modules {
			mods[m] = true
		}
		for _, s := range depsOf[variant][p].sums {
			sums[s] = true
		}
	}
	all := make([]string, 0, len(mods))
	for m := range mods {
		all = append(all, m)
	}
	direct := map[string]bool{}
	for _, p := range pkgs {
		direct[moduleOf(p, all)] = true
	}
	var d, ind []string
	for m := range mods {
		if direct[m] {
			d = append(d, moduleLines[m])
		} else {
			ind = append(ind, moduleLines[m]+" // indirect")
		}
	}
	sort.Strings(d)
	sort.Strings(ind)
	var b strings.Builder
	b.WriteString("module " + module + "\n\ngo " + ExportGoVersion + "\n")
	for _, block := range [][]string{d, ind} {
		switch len(block) {
		case 0:
		case 1:
			b.WriteString("\nrequire " + block[0] + "\n")
		default:
			b.WriteString("\nrequire (\n\t" + strings.Join(block, "\n\t") + "\n)\n")
		}
	}
	idx := make([]int, 0, len(sums))
	for i := range sums {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var s strings.Builder
	for _, i := range idx {
		s.WriteString(sumLines[i] + "\n")
	}
	return b.String(), s.String()
}
