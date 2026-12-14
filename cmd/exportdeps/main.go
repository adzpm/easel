// Command exportdeps rebuilds core/exportdeps: the require blocks and go.sum
// that every exported project ships with, so `go run .` works without
// `go mod tidy`. Run it from the repository root after changing the charm
// module versions in go.mod.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// imports are every package generated code can import.
var imports = []string{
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
	versions, err := moduleVersions("charm.land/bubbletea/v2", "charm.land/lipgloss/v2")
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
	return os.WriteFile("core/exportdeps/go.sum.txt", sum, 0o644)
}

// moduleVersions returns module@version for the given modules as the
// repository's go.mod selects them.
func moduleVersions(mods ...string) ([]string, error) {
	var out []string
	for _, m := range mods {
		b, err := exec.Command("go", "list", "-m", "-f", "{{.Path}}@{{.Version}}", m).Output()
		if err != nil {
			return nil, fmt.Errorf("go list -m %s: %w", m, err)
		}
		out = append(out, strings.TrimSpace(string(b)))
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
