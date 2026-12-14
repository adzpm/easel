package core

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/adzpm/easel/core/doc"
)

// invariantSizes are the terminal sizes every screen is checked at.
var invariantSizes = [][2]int{{80, 24}, {120, 40}, {44, 14}, {20, 6}, {7, 3}, {1, 1}, {203, 61}}

func loadSamples(t *testing.T) map[string]*doc.Document {
	t.Helper()
	return loadDocs(t, "testdata/samples/*.json")
}

func loadDocs(t *testing.T, pattern string) map[string]*doc.Document {
	t.Helper()
	files, err := filepath.Glob(pattern)
	if err != nil || len(files) == 0 {
		t.Fatalf("no samples: %v", err)
	}
	out := map[string]*doc.Document{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := doc.Parse(b)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".json")] = d
	}
	return out
}

// TestSamplesCoverEveryKind keeps the samples honest: every registered
// kind, size mode, border and alignment appears in at least one sample.
func TestSamplesCoverEveryKind(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range loadSamples(t) {
		visit := func(n *doc.Node) bool {
			seen["kind:"+n.Kind] = true
			k := Builtin.Kind(n.Kind)
			p := props{node: n, kind: k}
			for _, axis := range []string{"width", "height"} {
				if k.has(axis) {
					seen["size:"+p.Size(axis).Mode] = true
				}
			}
			if k.has("border") {
				seen["border:"+p.String("border")] = true
			}
			if k.Container {
				seen["direction:"+p.String("direction")] = true
			}
			return true
		}
		for _, s := range d.Screens {
			doc.Walk(s.Root, visit)
			for _, o := range s.Overlays {
				seen["overlay"] = true
				doc.Walk(o, visit)
			}
		}
		for _, c := range d.Components {
			doc.Walk(c.Root, visit)
		}
	}
	want := []string{"overlay", "size:hug", "size:fixed", "size:fill", "direction:row", "direction:column"}
	for _, k := range Builtin.Kinds() {
		want = append(want, "kind:"+k.Name)
	}
	for _, o := range borderOptions {
		want = append(want, "border:"+o.Value)
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("no sample uses %s", w)
		}
	}
}

// TestInvariant is the core promise of easel: for every sample document and
// a large random one, the generated Go project is gofmt-clean, passes go vet,
// builds, and each screen's View() returns, byte for byte, what the core
// renders for the canvas at the same terminal size.
func TestInvariant(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	docs := loadSamples(t)
	// Documents written to break the generator: names that clash with
	// generated identifiers, hostile text, odd roots and sizes.
	for name, d := range loadDocs(t, "testdata/adversarial/*.json") {
		docs["adversarial/"+name] = d
	}
	g := &randomDoc{r: rand.New(rand.NewPCG(1, 2)), reg: Builtin}
	docs["random"] = g.doc(60)
	g2 := &randomDoc{r: rand.New(rand.NewPCG(7, 8)), reg: Builtin}
	docs["random-names"] = g2.doc(40)
	for name, d := range docs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkInvariant(t, d)
		})
	}
}

func checkInvariant(t *testing.T, d *doc.Document) {
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range ex.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var cases strings.Builder
	for _, s := range ex.Screens {
		for _, size := range invariantSizes {
			r, err := Render(Builtin, d, RenderRequest{Screen: s.ID, Width: size[0], Height: size[1]})
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(&cases, "\t{%q, func() tea.Model { return %s() }, %d, %d, %s},\n", s.Name, s.New, size[0], size[1], strconv.Quote(r.View))
		}
	}
	harness := `package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

var easelCases = []struct {
	name  string
	model func() tea.Model
	w, h  int
	want  string
}{
` + cases.String() + `}

func TestEaselInvariant(t *testing.T) {
	for _, c := range easelCases {
		m, _ := c.model().Update(tea.WindowSizeMsg{Width: c.w, Height: c.h})
		if got := m.View().Content; got != c.want {
			t.Errorf("%s at %dx%d differs from the canvas:\ngot  %q\nwant %q", c.name, c.w, c.h, got, c.want)
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "easel_invariant_test.go"), []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly", "GOTOOLCHAIN=local")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return string(out)
	}
	if out := run("gofmt", "-l", "."); strings.TrimSpace(out) != "" {
		t.Errorf("generated code is not gofmt-clean: %s", out)
	}
	run("go", "vet", "./...")
	run("go", "build", "-o", os.DevNull, ".")
	run("go", "test", "-count=1", ".")
}
