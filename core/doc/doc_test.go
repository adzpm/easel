package doc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseChecksStructure(t *testing.T) {
	ok := `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`
	if _, err := Parse([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"not valid JSON": `{`,
		"not an easel":   `{"format":"figma","version":1,"name":"x","screens":[]}`,
		"newer than":     `{"format":"easel","version":99,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`,
		"at least one":   `{"format":"easel","version":1,"name":"x","screens":[]}`,
		"used twice":     `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"s","kind":"text"}}]}`,
		"invalid id":     `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"1 bad","kind":"text"}}]}`,
		"no kind":        `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r"}}]}`,
		"unknown compon": `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"c"}}}]}`,
		"contains itself": `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}],
			"components":[{"id":"a","name":"A","root":{"id":"ra","kind":"instance","props":{"component":"b"}}},
			              {"id":"b","name":"B","root":{"id":"rb","kind":"instance","props":{"component":"a"}}}]}`,
	}
	for want, js := range cases {
		_, err := Parse([]byte(js))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

func TestWalkAndLookups(t *testing.T) {
	d, err := Parse([]byte(`{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":
		{"id":"r","kind":"container","children":[{"id":"a","kind":"text"},{"id":"b","kind":"container","children":[{"id":"c","kind":"text"}]}]}}],
		"components":[{"id":"k","name":"K","root":{"id":"kr","kind":"text"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	Walk(d.Screens[0].Root, func(n *Node) bool {
		seen = append(seen, n.ID)
		return n.ID != "b"
	})
	if strings.Join(seen, ",") != "r,a,b" {
		t.Errorf("walk order %v", seen)
	}
	if d.Screen("s") == nil || d.Screen("x") != nil || d.Component("k") == nil || d.Component("s") != nil {
		t.Error("lookups")
	}
}

func TestComponentsWithTheSameNameAreNotACycle(t *testing.T) {
	js := `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"a"}}}],
		"components":[{"id":"a","name":"Card","root":{"id":"ra","kind":"container","children":[{"id":"i","kind":"instance","props":{"component":"b"}}]}},
		              {"id":"b","name":"Card","root":{"id":"rb","kind":"text"}}]}`
	if _, err := Parse([]byte(js)); err != nil {
		t.Fatal(err)
	}
}

func TestSizeLimits(t *testing.T) {
	// A diamond of components: each holds two copies of the next.
	var comps []string
	for i := range 23 {
		next := `{"id":"t","kind":"text"}`
		if i < 22 {
			next = fmt.Sprintf(`{"id":"x%[1]d","kind":"instance","props":{"component":"c%[2]d"}},{"id":"y%[1]d","kind":"instance","props":{"component":"c%[2]d"}}`, i, i+1)
		}
		comps = append(comps, fmt.Sprintf(`{"id":"c%d","name":"C%d","root":{"id":"r%d","kind":"container","children":[%s]}}`, i, i, i, next))
	}
	js := `{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"c0"}}}],"components":[` + strings.Join(comps, ",") + `]}`
	_, err := Parse([]byte(js))
	if err == nil || !strings.Contains(err.Error(), "once its components are expanded") {
		t.Fatalf("diamond: %v", err)
	}
	deep := `{"id":"leaf","kind":"text"}`
	for i := range MaxDepth + 1 {
		deep = fmt.Sprintf(`{"id":"d%d","kind":"container","children":[%s]}`, i, deep)
	}
	_, err = Parse([]byte(`{"format":"easel","version":1,"name":"x","screens":[{"id":"s","name":"S","root":` + deep + `}]}`))
	if err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Fatalf("deep: %v", err)
	}
}

func TestCheckModule(t *testing.T) {
	for _, ok := range []string{"", "app", "example.com/my-app", "github.com/me/tui_v2"} {
		if err := CheckModule(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"a/../b", "a//b", "a/./b", "/abs", "a b", "a/"} {
		if err := CheckModule(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestInvalidModulesAreRejected(t *testing.T) {
	files, _ := filepath.Glob("../testdata/invalid/module_*.json")
	if len(files) == 0 {
		t.Fatal("no test documents")
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(b); err == nil || !strings.Contains(err.Error(), "Go module") {
			t.Errorf("%s: %v", f, err)
		}
	}
}
