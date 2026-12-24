package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adzpm/parfait/core/doc"
)

func moduleDoc(name, module string) *doc.Document {
	return &doc.Document{Format: doc.Format, Version: doc.Version, Name: name, Module: module,
		Screens: []*doc.Screen{{ID: "s", Name: "S", Root: &doc.Node{ID: "r", Kind: "text", Props: map[string]any{"text": "hi"}}}}}
}

// Module paths the go command refuses as a main module, given explicitly.
var refusedModules = []string{
	"go", "toolchain", "std", "all", "cmd", "tool", "main", "C", "fmt", "net/http", "unsafe", "builtin", "cmd/go",
	"charm.land/lipgloss/v2", "charm.land/lipgloss/v2/list", "github.com/charmbracelet/x/ansi", "golang.org/x/sys",
	"a/../b", "x/.hidden", "a~1/b", "a./b", "a//b", "/abs", "a b",
}

func TestRefusedModules(t *testing.T) {
	for _, m := range refusedModules {
		if err := Builtin.Validate(moduleDoc("x", m)); err == nil || !strings.Contains(err.Error(), "Go module") {
			t.Errorf("%q: %v", m, err)
		}
	}
	files, _ := filepath.Glob("testdata/invalid/module_*.json")
	more, _ := filepath.Glob("testdata/invalid/mod_*.json")
	for _, f := range append(files, more...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := doc.Parse(b)
		if err == nil {
			err = Builtin.Validate(d)
		}
		if err == nil || !strings.Contains(err.Error(), "Go module") {
			t.Errorf("%s: %v", f, err)
		}
	}
}

// TestModulesBuild exports a project for every reserved name, as a
// project name the module is derived from, and for accepted explicit
// paths, and builds, vets and tests each one.
func TestModulesBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	var docs []*doc.Document
	for _, name := range append([]string{"Test", "Vendor", "Local", "Internal", "Net HTTP"}, refusedModules[:12]...) {
		docs = append(docs, moduleDoc(name, ""))
	}
	for _, m := range []string{"test", "vendor", "x/v0", "example.com/x/v1", "Foo/Bar", "a+b", "gopkg.in/foo", "cmd/thing", "go/x", "std/x", "charm.land", "github.com/charmbracelet"} {
		docs = append(docs, moduleDoc("x", m))
	}
	for _, d := range docs {
		t.Run(fmt.Sprintf("name %q module %q", d.Name, d.Module), func(t *testing.T) {
			t.Parallel()
			ex, err := Generate(Builtin, d)
			if err != nil {
				t.Fatal(err)
			}
			if err := CheckModule(ex.Module); err != nil {
				t.Fatal(err)
			}
			checkInvariant(t, d)
		})
	}
}
