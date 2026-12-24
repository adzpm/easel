package core

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The package's tests in parts, for CI: PARFAIT_SHARD=i/N runs the i-th of N
// parts (1 to N). Each top-level test belongs to one part, by a hash of its
// name; a test that splits its cases (splitTests) runs in every part, and
// each of its cases in one, by a hash of the case's name. A case of another
// part is skipped with shardSkip, so that every part lists every case and
// cmd/shardcheck can tell from the parts' go test -json output that each
// test and case ran exactly once. Without PARFAIT_SHARD, or with -run,
// everything runs.
var shard struct{ i, n int }

// shardSkip is the reason a case of another part is skipped with.
const shardSkip = "runs in another shard"

// splitTests are the tests that split their cases between the parts with
// shardRun: the heavy ones, whose cases are worth spreading.
var splitTests = map[string]bool{
	"TestBehaviourProps":                    true,
	"TestInvariant":                         true,
	"TestSizeSpringBorderExport":            true,
	"TestSizesFoldedToNothing":              true,
	"TestViewportShowsItsBlocksLikeAColumn": true,
}

func TestMain(m *testing.M) {
	flag.Parse()
	if err := setShard(os.Getenv("PARFAIT_SHARD")); err != nil {
		fmt.Fprintln(os.Stderr, "PARFAIT_SHARD:", err)
		os.Exit(2)
	}
	code := m.Run()
	removeExportCaches()
	os.Exit(code)
}

// setShard reads PARFAIT_SHARD and keeps, with -run, the tests of its part.
func setShard(v string) error {
	if v == "" {
		return nil
	}
	i, n, ok := strings.Cut(v, "/")
	if !ok {
		return fmt.Errorf("%q is not i/N", v)
	}
	var err error
	if shard.i, err = strconv.Atoi(i); err != nil {
		return err
	}
	if shard.n, err = strconv.Atoi(n); err != nil {
		return err
	}
	if shard.n < 1 || shard.i < 1 || shard.i > shard.n {
		return fmt.Errorf("%q: i must be 1 to N", v)
	}
	if flag.Lookup("test.run").Value.String() != "" {
		// Tests chosen by name (a test running the test binary again, or
		// one replayed by hand) run whatever the part.
		shard.i, shard.n = 0, 0
		return nil
	}
	names, err := packageTests(".")
	if err != nil {
		return err
	}
	var mine []string
	for _, name := range names {
		if splitTests[name] || inShard(name) {
			mine = append(mine, regexp.QuoteMeta(name))
		}
	}
	for name := range splitTests {
		if !slices.Contains(names, name) {
			return fmt.Errorf("%s splits its cases but is not a test of the package", name)
		}
	}
	if len(mine) == 0 {
		return fmt.Errorf("part %d of %d has no tests", shard.i, shard.n)
	}
	return flag.Set("test.run", "^("+strings.Join(mine, "|")+")$")
}

// inShard reports whether a test or case (by its full name) belongs to the
// part this run is.
func inShard(name string) bool {
	h := fnv.New32a()
	h.Write([]byte(name))
	return int(h.Sum32()%uint32(shard.n)) == shard.i-1
}

// packageTests lists the tests, fuzz targets and examples the package's
// test files declare, as go test finds them (cmd/shardcheck compares the
// parts with go test -list).
func packageTests(dir string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		return nil, err
	}
	var names []string
	fset := token.NewFileSet()
	for _, f := range files {
		file, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			for _, prefix := range []string{"Test", "Fuzz", "Example"} {
				// A test or fuzz target takes one parameter, an example none.
				if (prefix == "Example") != (fn.Type.Params.NumFields() == 0) {
					continue
				}
				if rest, ok := strings.CutPrefix(fn.Name.Name, prefix); ok && fn.Name.Name != "TestMain" && (rest == "" || !isLower(rest[0])) {
					names = append(names, fn.Name.Name)
				}
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

func isLower(b byte) bool { return 'a' <= b && b <= 'z' }

// shardRun is t.Run for a case of a test in splitTests: in a part, a case
// of another part is skipped.
func shardRun(t *testing.T, name string, f func(t *testing.T)) bool {
	t.Helper()
	if shard.n == 0 {
		return t.Run(name, f)
	}
	top, _, _ := strings.Cut(t.Name(), "/")
	if !splitTests[top] {
		t.Fatalf("%s splits its cases between the shards: add it to splitTests", top)
	}
	if !inShard(t.Name() + "/" + name) {
		return t.Run(name, func(t *testing.T) { t.Skip(shardSkip) })
	}
	return t.Run(name, f)
}

// runCases splits a document's runs into cases of at most size runs each,
// for a test in splitTests to give each case to one part: the export of a
// large document is then built and checked in a few parts, each replaying
// some of its sessions. A document with size runs or fewer is one case,
// named after it.
func runCases(name string, runs []run, size int) (names []string, cases [][]run) {
	if len(runs) <= size {
		return []string{name}, [][]run{runs}
	}
	n := (len(runs) + size - 1) / size
	for i := range n {
		from, to := i*len(runs)/n, (i+1)*len(runs)/n
		names = append(names, fmt.Sprintf("%s runs %d-%d of %d", name, from+1, to, len(runs)))
		cases = append(cases, runs[from:to])
	}
	return names, cases
}
