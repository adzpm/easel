package doc

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestParseChecksStructure(t *testing.T) {
	ok := `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`
	if _, err := Parse([]byte(ok)); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"not valid JSON":                       `{`,
		"not a parfait":                        `{"format":"figma","version":1,"name":"x","screens":[]}`,
		"newer than":                           `{"format":"parfait","version":99,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`,
		"at least one":                         `{"format":"parfait","version":1,"name":"x","screens":[]}`,
		"used twice":                           `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"s","kind":"text"}}]}`,
		"invalid id":                           `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"1 bad","kind":"text"}}]}`,
		"no kind":                              `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r"}}]}`,
		"component the document does not have": `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"c"}}}]}`,
		"contains itself": `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}],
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
	d, err := Parse([]byte(`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":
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
	js := `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"a"}}}],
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
	js := `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"instance","props":{"component":"c0"}}}],"components":[` + strings.Join(comps, ",") + `]}`
	_, err := Parse([]byte(js))
	if err == nil || !strings.Contains(err.Error(), "once its components are expanded") {
		t.Fatalf("diamond: %v", err)
	}
	deep := `{"id":"leaf","kind":"text"}`
	for i := range MaxDepth + 1 {
		deep = fmt.Sprintf(`{"id":"d%d","kind":"container","children":[%s]}`, i, deep)
	}
	_, err = Parse([]byte(`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":` + deep + `}]}`))
	if err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Fatalf("deep: %v", err)
	}
}

func TestMigrateVersion1(t *testing.T) {
	// A stage 1 document whose ID k_quit is taken: the migration picks
	// another one, and adds the quit binding stage 1 exports had.
	js := `{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"k_quit","kind":"text"}}]}`
	d, err := Parse([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if d.Version != Version || len(d.Keys) != 1 {
		t.Fatalf("version %d keys %+v", d.Version, d.Keys)
	}
	b := d.Keys[0]
	if b.ID != "k_quit2" || b.Action != ActionQuit || strings.Join(b.Keys, ",") != "q,ctrl+c" {
		t.Fatalf("quit binding %+v", b)
	}
	// A current document is left alone.
	again, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := Parse(again)
	if err != nil || len(d2.Keys) != 1 {
		t.Fatalf("reparse: %v %+v", err, d2)
	}
	for _, bad := range []string{
		`{"format":"parfait","version":3,"name":"x","screens":[]}`,
		`{"format":"parfait","version":0,"name":"x","screens":[]}`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestBindingIDsAreUnique(t *testing.T) {
	js := `{"format":"parfait","version":2,"name":"x","keys":[{"id":"r","keys":["q"],"action":"quit"}],
		"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`
	if _, err := Parse([]byte(js)); err == nil || !strings.Contains(err.Error(), "used twice") {
		t.Fatalf("got %v", err)
	}
}

// TestUnknownFieldsFromVersion4: a version 3 document migrates to version 4
// as it is, and a field it does not know is dropped, as before; from
// version 4 on a field this parfait does not know is refused, wherever it is,
// with a message that says to update, so that an older parfait never drops
// what a newer one wrote.
func TestUnknownFieldsFromVersion4(t *testing.T) {
	doc := func(version int, top, node, binding string) string {
		return fmt.Sprintf(`{"format":"parfait","version":%d,"name":"x"%s,"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"%s},
			"keys":[{"id":"k","keys":["q"],"action":"quit"%s}]}]}`, version, top, node, binding)
	}
	d, err := Parse([]byte(doc(3, "", "", "")))
	if err != nil || d.Version != Version {
		t.Fatalf("version 3: %v, version %v", err, d)
	}
	if _, err := Parse([]byte(doc(3, `,"later":1`, `,"animate":true`, `,"value":2`))); err != nil {
		t.Errorf("version 3 with fields it never had: %v", err)
	}
	for _, c := range []struct{ top, node, binding, field string }{
		{`,"later":1`, "", "", `"later"`},
		{"", `,"animate":true`, "", `"animate"`},
		{"", "", `,"amount":2`, `"amount"`},
		{"", `,"motion":{"prop":"x","frequency":5,"damping":1,"bounce":2}`, "", `"bounce"`},
	} {
		for _, v := range []int{4, Version} {
			_, err := Parse([]byte(doc(v, c.top, c.node, c.binding)))
			if err == nil || !strings.Contains(err.Error(), c.field) || !strings.Contains(err.Error(), "update parfait") {
				t.Errorf("version %d with %s: %v", v, c.field, err)
			}
		}
	}
	if _, err := Parse([]byte(doc(4, "", "", "") + ` {}`)); err == nil {
		t.Error("a document followed by more JSON was read")
	}
}

// TestVersion3FormsMigrate: version 4 drops the props forms had before it in
// builds that were never released (a file picker field's checks, a text
// field's external editor), and keeps every other.
func TestVersion3FormsMigrate(t *testing.T) {
	js := `{"format":"parfait","version":3,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"f","kind":"form","children":[{"id":"g","kind":"formgroup","children":[
		{"id":"p","kind":"formfilepicker","props":{"title":"File","required":true,"ownCheck":true}},
		{"id":"t","kind":"formtext","props":{"title":"Bio","editor":true,"required":true}}]}]}}],
		"components":[{"id":"c","name":"C","root":{"id":"p2","kind":"formfilepicker","props":{"required":true}}}]}`
	d, err := Parse([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	props := map[string]map[string]any{}
	d.walkAll(func(n *Node) { props[n.ID] = n.Props })
	if len(props["p"]) != 1 || props["p"]["title"] != "File" || len(props["p2"]) != 0 {
		t.Errorf("the pickers keep %v and %v", props["p"], props["p2"])
	}
	if _, ok := props["t"]["editor"]; ok || props["t"]["required"] != true {
		t.Errorf("the text field keeps %v", props["t"])
	}
}

// TestVersion4Migrates: a version 4 document opens in version 5 as it is;
// one of a later version says to update parfait.
func TestVersion4Migrates(t *testing.T) {
	js := `{"format":"parfait","version":4,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text","props":{"text":"hi"}},
		"keys":[{"id":"k","keys":["q"],"action":"quit"}]}]}`
	d, err := Parse([]byte(js))
	if err != nil || d.Version != 5 || d.Screens[0].Root.Props["text"] != "hi" || d.Screens[0].Keys[0].Action != ActionQuit {
		t.Fatalf("%v: %+v", err, d)
	}
	_, err = Parse([]byte(strings.Replace(js, `"version":4`, `"version":6`, 1)))
	if err == nil || !strings.Contains(err.Error(), "update parfait") {
		t.Fatalf("version 6: %v", err)
	}
	// Motion in a version 4 document is not what version 4 wrote.
	_, err = Parse([]byte(strings.Replace(js, `"text":"hi"}`, `"text":"hi"},"motion":{"prop":"x","frequency":5,"damping":1}`, 1)))
	if err == nil || !strings.Contains(err.Error(), `"motion"`) {
		t.Fatalf("version 4 with motion: %v", err)
	}
}

func TestParseFormerName(t *testing.T) {
	d, err := Parse([]byte(`{"format":"easel","version":5,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if d.Format != Format {
		t.Fatalf("format %q, want %q", d.Format, Format)
	}
}
