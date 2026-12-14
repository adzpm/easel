package core

import (
	"os/exec"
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
