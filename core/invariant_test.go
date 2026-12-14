package core

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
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

// globalNames returns every package-level identifier an export declares.
func globalNames(t *testing.T, ex *Export) []string {
	t.Helper()
	var out []string
	fset := token.NewFileSet()
	for _, f := range ex.Files {
		if !strings.HasSuffix(f.Path, ".go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Path, f.Content, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					out = append(out, d.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, n := range s.Names {
							out = append(out, n.Name)
						}
					case *ast.TypeSpec:
						out = append(out, s.Name.Name)
					}
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// TestInvariantWithGeneratedNames names blocks after the package-level
// names the generator writes for the same document, numbered ones
// included, so that no block name can make a local variable shadow them.
func TestInvariantWithGeneratedNames(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	g := &randomDoc{r: rand.New(rand.NewPCG(11, 12)), reg: Builtin}
	d := g.doc(30)
	// Collide on purpose, so the generator numbers its globals: a block
	// "Header" in the component "Home" has the style homeHeaderStyle, and so
	// would the root of a screen "Home Header", which gets homeHeaderStyle2.
	j := 0
	for _, c := range d.Components {
		header := &doc.Node{ID: c.ID + "h", Kind: "text", Name: "Header", Props: map[string]any{"bold": true}}
		c.Root = &doc.Node{ID: c.ID + "r", Kind: "container", Props: map[string]any{"gap": 1.0}, Children: []*doc.Node{header, c.Root}}
		for range 2 {
			d.Screens[j].Name = c.Name + " Header"
			j++
		}
	}
	r := rand.New(rand.NewPCG(13, 14))
	// One round: renaming changes the names that are generated next.
	for round := range 1 {
		ex, err := Generate(Builtin, d)
		if err != nil {
			t.Fatal(err)
		}
		names := globalNames(t, ex)
		numbered := 0
		for _, n := range names {
			if c := n[len(n)-1]; c >= '0' && c <= '9' {
				numbered++
			}
		}
		if round == 0 && numbered == 0 {
			t.Fatal("no numbered package-level names to collide with")
		}
		// The dangerous names are the styles a function uses after it
		// declares a child's variable, such as the container's own style.
		// Name the first child after it; the container itself keeps its
		// name this round, so its style keeps that name too.
		renamed := map[*doc.Node]bool{}
		var rename func(n *doc.Node)
		rename = func(n *doc.Node) {
			if len(n.Children) > 0 && !renamed[n] && n.Children[0].Name != "Header" {
				if st := ex.styleOf[n.ID]; st != "" && r.IntN(4) > 0 {
					ch := n.Children[0]
					if ch.Kind == "text" && r.IntN(2) == 0 {
						ch.Name = ""
						ch.Props["text"] = st
					} else {
						ch.Name = st
					}
					renamed[ch] = true
				}
			}
			for _, ch := range n.Children[min(1, len(n.Children)):] {
				if !renamed[ch] && ch.Name != "Header" && r.IntN(4) == 0 {
					ch.Name = names[r.IntN(len(names))]
					renamed[ch] = true
				}
			}
			for _, ch := range n.Children {
				rename(ch)
			}
		}
		for _, s := range d.Screens {
			rename(s.Root)
			for _, o := range s.Overlays {
				rename(o)
			}
		}
		for _, c := range d.Components {
			rename(c.Root)
		}
	}
	checkInvariant(t, d)
}
