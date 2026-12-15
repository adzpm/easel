package core

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestExportDepsMatchCore makes sure the canvas renders with the same
// module versions the exported project builds with: a different Lip Gloss or
// x/ansi could print different bytes.
func TestExportDepsMatchCore(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{.Version}}", "all").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	core := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			core[f[0]] = f[1]
		}
	}
	checked := 0
	for _, line := range strings.Split(goRequire, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 2 || f[0] == "require" || f[0] == ")" {
			continue
		}
		v, ok := core[f[0]]
		if !ok || strings.HasPrefix(f[0], "golang.org/x/") {
			// Only the export uses it (Bubble Tea), or it does not take part
			// in rendering (x/sync, x/sys, x/text are tied to test tools).
			continue
		}
		checked++
		if v != f[1] {
			t.Errorf("%s: core renders with %s, exports require %s (run go run ./cmd/exportdeps)", f[0], v, f[1])
		}
	}
	if checked < 5 {
		t.Errorf("only %d shared modules checked", checked)
	}
}

// TestGoModIsTidy writes go.mod and go.sum for sets of packages an export
// can import, drawn at random (with Bubble Tea, which every export
// imports), and checks that go mod tidy changes nothing: the exports' files
// are computed from what tidy keeps for each package alone, and this checks
// that the sum holds for sets as well. EASEL_TIDY_SETS sets how many.
func TestGoModIsTidy(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go mod tidy")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	n, _ := strconv.Atoi(os.Getenv("EASEL_TIDY_SETS"))
	if n == 0 {
		n = 64
	}
	all := ExportPackages()
	r := rand.New(rand.NewPCG(7, uint64(n)))
	for i := range n {
		set := map[string]bool{"charm.land/bubbletea/v2": true}
		// Small sets and large ones: one package in three, or two in three.
		p := 1 + i%2
		for _, pkg := range all {
			if r.IntN(3) < p {
				set[pkg] = true
			}
		}
		pkgs := make([]string, 0, len(set))
		for pkg := range set {
			pkgs = append(pkgs, pkg)
		}
		sort.Strings(pkgs)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			src := "package main\n\nimport (\n"
			for _, pkg := range pkgs {
				src += fmt.Sprintf("\t_ %q\n", pkg)
			}
			src += ")\n\nfunc main() {}\n"
			gomod, gosum := goModFiles("t", pkgs)
			for name, content := range map[string]string{"main.go": src, "go.mod": gomod, "go.sum": gosum} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("go", "mod", "tidy", "-diff")
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=local")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("%v: go mod tidy -diff: %v\n%s", pkgs, err, out)
			}
		})
	}
}
