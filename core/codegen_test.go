package core

import (
	"strings"
	"testing"
)

func TestGeneratedNamesDoNotClash(t *testing.T) {
	d := mustDoc(t, `{"format":"easel","version":1,"name":"Names","components":[
		{"id":"c1","name":"Main","root":{"id":"cr","kind":"text"}}],"screens":[
		{"id":"s1","name":"Main","root":{"id":"a","kind":"container","children":[{"id":"x","kind":"list","name":"list"},{"id":"y","kind":"instance","props":{"component":"c1"}}]}},
		{"id":"s2","name":"Components","root":{"id":"b","kind":"text","name":"func"}},
		{"id":"s3","name":"main!","root":{"id":"c","kind":"text"}},
		{"id":"s4","name":"42","root":{"id":"d","kind":"text"}}]}`)
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, f := range ex.Files {
		if paths[f.Path] {
			t.Errorf("file %s written twice", f.Path)
		}
		paths[f.Path] = true
	}
	types := map[string]bool{}
	flags := map[string]bool{}
	for _, s := range ex.Screens {
		if types[s.Type] || flags[s.Flag] {
			t.Errorf("screen %s reuses a name: %+v", s.Name, s)
		}
		types[s.Type], flags[s.Flag] = true, true
	}
	if ex.Screens[0].File != "main_screen.go" || ex.Screens[1].File != "components_screen.go" {
		t.Errorf("first screen: %+v", ex.Screens[0])
	}
	if ex.Module != "names" {
		t.Errorf("module %q", ex.Module)
	}
}

func TestGeneratedCodeReads(t *testing.T) {
	d := mustDoc(t, `{"format":"easel","version":1,"name":"t","screens":[{"id":"s","name":"Home","root":
	{"id":"r","kind":"container","name":"Page","props":{"width":{"mode":"fill"},"height":{"mode":"fill"},"padding":[1,2,1,2]},"children":[
		{"id":"a","kind":"text","name":"Title","props":{"text":"Hi","bold":true}},
		{"id":"b","kind":"text","name":"Body","props":{"text":"x","width":{"mode":"fill"},"height":{"mode":"fill"}}}]}}]}`)
	ex, err := Generate(Builtin, d)
	if err != nil {
		t.Fatal(err)
	}
	var src string
	for _, f := range ex.Files {
		if f.Path == "home_screen.go" {
			src = f.Content
		}
	}
	for _, want := range []string{
		`homeTitleStyle = lipgloss.NewStyle().Bold(true)`,
		`func (m homeModel) pageView(width, height int) string {`,
		`w := max(0, width-homeStyle.GetHorizontalFrameSize())`,
		`body := lipgloss.NewStyle().Width(w).Height(rest).Render("x")`,
		`return tea.NewView(m.pageView(m.width, m.height))`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q in\n%s", want, src)
		}
	}
}
