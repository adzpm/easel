// Command exportdeps rebuilds core/exportdeps: the require blocks and go.sum
// that every exported project ships with (and the standard library package
// list module paths are checked against), so `go run .` works without
// `go mod tidy`. Run it from the repository root after changing the charm
// module versions in go.mod.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"github.com/adzpm/parfait/core"
)

// imports are every package generated code can import, read from the
// generator's own list, so that a new widget package cannot be missed.
var imports = core.ExportPackages()

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "exportdeps:", err)
		os.Exit(1)
	}
}

func run() error {
	versions, err := moduleVersions("charm.land/bubbles/v2", "charm.land/bubbletea/v2", "charm.land/lipgloss/v2", "charm.land/huh/v2", "charm.land/glamour/v2",
		// Glamour's HTML sanitizer needs golang.org/x/net: exports take the
		// version this repository has, with its security fixes, not the
		// older one Glamour asks for.
		"golang.org/x/net")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "parfait-exportdeps")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	var src strings.Builder
	src.WriteString("package main\n\nimport (\n")
	for _, p := range imports {
		fmt.Fprintf(&src, "\t_ %q\n", p)
	}
	src.WriteString(")\n\nfunc main() {}\n")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module deps\n\ngo 1.26.0\n"), 0o644); err != nil {
		return err
	}
	for _, mv := range versions {
		if err := goCmd(dir, "get", mv); err != nil {
			return err
		}
	}
	if err := goCmd(dir, "mod", "tidy"); err != nil {
		return err
	}
	if err := matchRepository(dir); err != nil {
		return err
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return err
	}
	sum, err := os.ReadFile(filepath.Join(dir, "go.sum"))
	if err != nil {
		return err
	}
	i := bytes.Index(mod, []byte("require"))
	if i < 0 {
		return fmt.Errorf("no require block in\n%s", mod)
	}
	if err := os.WriteFile("core/exportdeps/require.txt", mod[i:], 0o644); err != nil {
		return err
	}
	if err := packageDeps(dir, mod[i:], sum); err != nil {
		return err
	}
	std, err := goSourcePackages()
	if err != nil {
		return err
	}
	if err := os.WriteFile("core/exportdeps/std.txt", []byte(strings.Join(std, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile("core/exportdeps/go.sum.txt", sum, 0o644)
}

// packageDeps writes core/exportdeps/packages.txt: for each package an
// export can import, the modules and the go.sum lines `go mod tidy` keeps
// for a project that imports only that package and Bubble Tea (from the full require
// list, so versions stay those of the full graph). An export takes the
// union for the packages it imports: its go.mod and go.sum are what tidy
// would write, which the invariant checks with go mod tidy -diff.
func packageDeps(dir string, require, sum []byte) error {
	sumLines := strings.Split(strings.TrimSpace(string(sum)), "\n")
	index := map[string]int{}
	for i, l := range sumLines {
		index[l] = i
	}
	var out strings.Builder
	out.WriteString("# variant\tpackage\tmodules (by place in the modules line)\tgo.sum lines (0-based)\n")
	moduleIndex := map[string]int{}
	var moduleTable []string
	// Each package with Bubble Tea, which every export imports (main.go),
	// and again with Lip Gloss, a Bubbles package, or both: their modules
	// select newer versions that need fewer modules, so a set of packages
	// needs less than the sum of each alone. Within a variant, what tidy
	// keeps for a set of packages is what it keeps for each of them.
	for _, variant := range []struct {
		name  string
		extra []string
	}{
		{"plain", nil},
		{"bubbles", []string{"charm.land/bubbles/v2/key"}},
		{"lipgloss", []string{"charm.land/lipgloss/v2"}},
		{"bubbles+lipgloss", []string{"charm.land/bubbles/v2/key", "charm.land/lipgloss/v2"}},
	} {
		for _, p := range imports {
			src := fmt.Sprintf("package main\n\nimport (\n\t_ %q\n\t_ \"charm.land/bubbletea/v2\"\n", p)
			for _, x := range variant.extra {
				if x != p {
					src += fmt.Sprintf("\t_ %q\n", x)
				}
			}
			src += ")\n\nfunc main() {}\n"
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), append([]byte("module deps\n\ngo 1.26.0\n\n"), require...), 0o644); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
				return err
			}
			if err := goCmd(dir, "mod", "tidy"); err != nil {
				return err
			}
			mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
			if err != nil {
				return err
			}
			var mods []string
			inBlock := false
			for _, line := range strings.Split(string(mod), "\n") {
				f := strings.Fields(line)
				switch {
				case len(f) > 0 && f[0] == "require" && len(f) >= 3:
					mods = append(mods, f[1]+"@"+f[2])
				case len(f) > 0 && f[0] == "require":
					inBlock = true
				case inBlock && len(f) > 0 && f[0] == ")":
					inBlock = false
				case inBlock && len(f) >= 2:
					mods = append(mods, f[0]+"@"+f[1])
				}
			}
			got, err := os.ReadFile(filepath.Join(dir, "go.sum"))
			if err != nil {
				return err
			}
			var lines []string
			for _, l := range strings.Split(strings.TrimSpace(string(got)), "\n") {
				i, ok := index[l]
				if !ok {
					return fmt.Errorf("%s: go.sum line %q is not in the full go.sum", p, l)
				}
				lines = append(lines, fmt.Sprint(i))
			}
			// Modules by their place in the table written first (each is
			// written once: the core embeds this file).
			var ids []string
			for _, m := range mods {
				if _, ok := moduleIndex[m]; !ok {
					moduleIndex[m] = len(moduleTable)
					moduleTable = append(moduleTable, m)
				}
				ids = append(ids, fmt.Sprint(moduleIndex[m]))
			}
			fmt.Fprintf(&out, "%s\t%s\t%s\t%s\n", variant.name, p, strings.Join(ids, " "), strings.Join(lines, " "))
		}
	}
	// The packages that build with Lip Gloss: a project importing one of
	// them takes a Lip Gloss variant, as if it imported Lip Gloss itself.
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), append([]byte("module deps\n\ngo 1.26.0\n\n"), require...), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), sum, 0o644); err != nil {
		return err
	}
	for _, p := range imports {
		cmd := exec.Command("go", "list", "-mod=mod", "-deps", p)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		deps, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("go list -deps %s: %w", p, err)
		}
		if p != "charm.land/lipgloss/v2" && slices.Contains(strings.Fields(string(deps)), "charm.land/lipgloss/v2") {
			fmt.Fprintf(&out, "uses\t%s\tcharm.land/lipgloss/v2\n", p)
		}
	}
	return os.WriteFile("core/exportdeps/packages.txt", []byte("modules\t"+strings.Join(moduleTable, " ")+"\n"+out.String()), 0o644)
}

// currentRequire returns the version core/exportdeps/require.txt requires
// of a module.
func currentRequire(mod string) (string, error) {
	b, err := os.ReadFile("core/exportdeps/require.txt")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == mod {
			return f[1], nil
		}
	}
	return "", fmt.Errorf("%s is not required", mod)
}

// goSourcePackages lists every directory of $GOROOT/src that holds Go
// files: the standard library and the Go command, builtin included (which
// `go list std` leaves out but a module path must not shadow either).
func goSourcePackages() ([]string, error) {
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOROOT: %w", err)
	}
	src := filepath.Join(strings.TrimSpace(string(out)), "src")
	seen := map[string]bool{}
	var pkgs []string
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_")) {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, err := filepath.Rel(src, filepath.Dir(p))
		if err != nil || rel == "." || seen[rel] {
			return err
		}
		seen[rel] = true
		pkgs = append(pkgs, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(pkgs)
	return pkgs, err
}

// matchRepository raises every module the export in dir requires to the
// version the repository selects, when that is newer, and tidies again,
// until none is left behind: the canvas renders with the repository's
// modules (TestExportDepsMatchCore), so an export builds with the same, not
// with the older ones its charm modules ask for.
func matchRepository(dir string) error {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Path}} {{.Version}}", "all").Output()
	if err != nil {
		return fmt.Errorf("go list -m all: %w", err)
	}
	repo := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			repo[f[0]] = f[1]
		}
	}
	for {
		b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			return err
		}
		f, err := modfile.ParseLax("go.mod", b, nil)
		if err != nil {
			return err
		}
		var raise []string
		for _, r := range f.Require {
			if v, ok := repo[r.Mod.Path]; ok && semver.Compare(v, r.Mod.Version) > 0 {
				raise = append(raise, r.Mod.Path+"@"+v)
			}
		}
		if len(raise) == 0 {
			return nil
		}
		if err := goCmd(dir, append([]string{"get"}, raise...)...); err != nil {
			return err
		}
		if err := goCmd(dir, "mod", "tidy"); err != nil {
			return err
		}
	}
}

// moduleVersions returns module@version for the given modules as the
// repository's go.mod selects them.
func moduleVersions(mods ...string) ([]string, error) {
	var out []string
	for _, m := range mods {
		b, err := exec.Command("go", "list", "-m", "-f", "{{.Path}}@{{.Version}}", m).Output()
		if err == nil {
			out = append(out, strings.TrimSpace(string(b)))
			continue
		}
		// Not a dependency of the core (Bubble Tea): keep the version the
		// export already requires.
		v, ferr := currentRequire(m)
		if ferr != nil {
			return nil, fmt.Errorf("go list -m %s: %w", m, err)
		}
		out = append(out, m+"@"+v)
	}
	return out, nil
}

func goCmd(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
