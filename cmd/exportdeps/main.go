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
	"sort"
	"strings"
)

// imports are every package generated code can import.
var imports = []string{
	"charm.land/bubbles/v2/help",
	"charm.land/bubbles/v2/key",
	"charm.land/bubbles/v2/progress",
	"charm.land/bubbles/v2/spinner",
	"charm.land/bubbles/v2/textarea",
	"charm.land/bubbles/v2/textinput",
	"charm.land/bubbles/v2/viewport",
	"charm.land/bubbletea/v2",
	"charm.land/lipgloss/v2",
	"charm.land/lipgloss/v2/list",
	"charm.land/lipgloss/v2/table",
	"charm.land/lipgloss/v2/tree",
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "exportdeps:", err)
		os.Exit(1)
	}
}

func run() error {
	versions, err := moduleVersions("charm.land/bubbles/v2", "charm.land/bubbletea/v2", "charm.land/lipgloss/v2")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "easel-exportdeps")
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
	std, err := goSourcePackages()
	if err != nil {
		return err
	}
	if err := os.WriteFile("core/exportdeps/std.txt", []byte(strings.Join(std, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile("core/exportdeps/go.sum.txt", sum, 0o644)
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
