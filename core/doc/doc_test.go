package doc

import (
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
