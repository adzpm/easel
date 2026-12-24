package core

import (
	"bytes"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

var update = flag.Bool("update", false, "rewrite schema/document.schema.json")

const schemaPath = "../schema/document.schema.json"

func TestSchemaIsCurrent(t *testing.T) {
	want, err := DocumentSchema(Builtin)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(schemaPath, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("schema/document.schema.json is out of date: run go test ./core -run TestSchemaIsCurrent -update")
	}
}

func TestDocumentsMatchSchema(t *testing.T) {
	c := jsonschema.NewCompiler()
	f, err := os.Open(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	raw, err := jsonschema.UnmarshalJSON(f)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.AddResource("document.schema.json", raw); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("document.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	check := func(name string, b []byte) {
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if err := sch.Validate(v); err != nil {
			t.Errorf("%s does not match the schema: %v", name, err)
		}
	}
	files, _ := filepath.Glob("testdata/samples/*.json")
	for _, p := range files {
		b, _ := os.ReadFile(p)
		check(p, b)
	}
	g := &randomDoc{r: rand.New(rand.NewPCG(5, 6)), reg: Builtin}
	b, _ := json.Marshal(g.doc(20))
	check("random document", b)

	// And the schema rejects what the core rejects.
	bad := []string{
		`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text","props":{"bold":"yes"}}}]}`,
		`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text","children":[{"id":"c","kind":"text"}]}}]}`,
		`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"marquee"}}]}`,
		`{"format":"parfait","version":1,"name":"x","screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text","props":{"width":{"mode":"wide"}}}}]}`,
	}
	for _, js := range bad {
		v, _ := jsonschema.UnmarshalJSON(bytes.NewReader([]byte(js)))
		if sch.Validate(v) == nil {
			t.Errorf("schema accepts %s", js)
		}
	}
}
