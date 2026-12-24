// Command shardcheck tells whether CI's parts of a test run ran everything
// exactly once.
//
//	shardcheck tests -list list.txt [-skip regexp] part1.json part2.json ...
//
// checks the parts of the core's tests (PARFAIT_SHARD, see core/shard_test.go)
// from their go test -json output: every test that go test -list lists
// (but those -skip leaves to other jobs) ran in exactly one part, except a
// test that splits its cases, which runs in every part, each of its cases
// in exactly one and skipped as "runs in another shard" in the others, and
// no other subtest of it in more than one; no part ran no test. A test the
// parts do not know of, or know of twice, fails it.
//
//	shardcheck sweep -seeds 240 stats1.json stats2.json ...
//
// checks the parts of the seed sweep (PARFAIT_SWEEP_STATS, see
// core/seeds_test.go): together they ran the seeds from the first part's
// first seed on, each once, and over all of them the sessions reached the
// minimums each seed is held to on average.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// shardSkip is the reason core/shard_test.go skips a case of another part
// with.
const shardSkip = "runs in another shard"

func main() {
	if len(os.Args) < 2 {
		fail("usage: shardcheck tests|sweep ...")
	}
	var problems []string
	switch os.Args[1] {
	case "tests":
		fs := flag.NewFlagSet("tests", flag.ExitOnError)
		list := fs.String("list", "", "the output of go test -list '.*'")
		skip := fs.String("skip", "", "tests the parts leave out (as go test -skip)")
		_ = fs.Parse(os.Args[2:])
		problems = checkTests(*list, *skip, fs.Args())
	case "sweep":
		fs := flag.NewFlagSet("sweep", flag.ExitOnError)
		seeds := fs.Int("seeds", 0, "how many seeds the parts ran together")
		_ = fs.Parse(os.Args[2:])
		problems = checkSweep(*seeds, fs.Args())
	default:
		fail("usage: shardcheck tests|sweep ...")
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, p)
		}
		os.Exit(1)
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(2)
}

// result is how a test or case ended in a part.
type result struct {
	action string // pass, fail or skip
	away   bool   // skipped as a case of another part
}

// readPart reads a part's go test -json output.
func readPart(path string) (map[string]*result, float64) {
	f, err := os.Open(path)
	if err != nil {
		fail(err.Error())
	}
	defer func() { _ = f.Close() }()
	out := map[string]*result{}
	elapsed := 0.0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		var e struct {
			Action, Test, Output string
			Elapsed              float64
		}
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Test == "" {
			if e.Action == "pass" || e.Action == "fail" {
				elapsed = e.Elapsed
			}
			continue
		}
		r := out[e.Test]
		if r == nil {
			r = &result{}
			out[e.Test] = r
		}
		switch e.Action {
		case "pass", "fail", "skip":
			r.action = e.Action
		case "output":
			if strings.Contains(e.Output, ": "+shardSkip+"\n") {
				r.away = true
			}
		}
	}
	if err := sc.Err(); err != nil {
		fail(path + ": " + err.Error())
	}
	return out, elapsed
}

func checkTests(listFile, skip string, parts []string) []string {
	if listFile == "" || len(parts) < 2 {
		fail("usage: shardcheck tests -list list.txt [-skip regexp] part1.json part2.json ...")
	}
	data, err := os.ReadFile(listFile)
	if err != nil {
		fail(err.Error())
	}
	var skipRE *regexp.Regexp
	if skip != "" {
		skipRE = regexp.MustCompile(skip)
	}
	// What go test runs: tests, fuzz targets' seeds, examples; not
	// benchmarks.
	listed := map[string]bool{}
	left := map[string]bool{}
	runs := regexp.MustCompile(`^(Test|Fuzz|Example)\w*$`)
	for line := range strings.SplitSeq(string(data), "\n") {
		name := strings.TrimSpace(line)
		if !runs.MatchString(name) {
			continue
		}
		if skipRE != nil && skipRE.MatchString(name) {
			left[name] = true
		} else {
			listed[name] = true
		}
	}
	if len(listed) == 0 {
		fail(listFile + " lists no tests")
	}

	var problems []string
	results := make([]map[string]*result, len(parts))
	for i, p := range parts {
		var elapsed float64
		results[i], elapsed = readPart(p)
		ran, away := 0, 0
		for name, r := range results[i] {
			if r.away {
				away++
			} else if !strings.Contains(name, "/") {
				ran++
			}
		}
		fmt.Printf("part %d (%s): %d tests, %d cases of other parts skipped, %.0f s\n", i+1, p, ran, away, elapsed)
		if ran == 0 {
			problems = append(problems, fmt.Sprintf("part %d ran no test", i+1))
		}
	}

	// Every top-level name any part saw.
	seen := map[string][]int{}
	for i, res := range results {
		for name := range res {
			if top, _, _ := strings.Cut(name, "/"); top == name {
				seen[name] = append(seen[name], i+1)
			}
		}
	}
	for name := range listed {
		if len(seen[name]) == 0 {
			problems = append(problems, fmt.Sprintf("%s ran in no part: the parts do not see it", name))
		}
	}
	for name := range left {
		if len(seen[name]) > 0 {
			problems = append(problems, fmt.Sprintf("%s ran in parts %v: it is left to another job", name, seen[name]))
		}
	}
	splits, cases := 0, 0
	for _, name := range slices.Sorted(maps.Keys(seen)) {
		in := seen[name]
		if !listed[name] && !left[name] {
			problems = append(problems, fmt.Sprintf("%s ran in parts %v but go test -list does not list it", name, in))
			continue
		}
		// The cases of a split test: those some part skipped as another's.
		var split []string
		for _, res := range results {
			for c, r := range res {
				if r.away && strings.HasPrefix(c, name+"/") && !slices.Contains(split, c) {
					split = append(split, c)
				}
			}
		}
		if len(split) == 0 {
			if len(in) != 1 {
				problems = append(problems, fmt.Sprintf("%s ran in parts %v: once is enough", name, in))
			}
			continue
		}
		splits++
		if len(in) != len(parts) {
			problems = append(problems, fmt.Sprintf("%s splits its cases but ran only in parts %v", name, in))
		}
		sort.Strings(split)
		for _, c := range split {
			cases++
			var ranIn, missing []int
			for i, res := range results {
				switch r := res[c]; {
				case r == nil:
					missing = append(missing, i+1)
				case !r.away:
					ranIn = append(ranIn, i+1)
				}
			}
			if len(missing) > 0 {
				problems = append(problems, fmt.Sprintf("%s: parts %v do not know of it: the parts must list the same cases", c, missing))
			}
			if len(ranIn) != 1 {
				problems = append(problems, fmt.Sprintf("%s ran in parts %v: it must run in exactly one", c, ranIn))
			}
		}
		// A subtest of a split test that is no case (a plain t.Run where
		// shardRun was meant) runs in every part that runs its test.
		other := map[string][]int{}
		for i, res := range results {
			for sub := range res {
				if !strings.HasPrefix(sub, name+"/") || slices.Contains(split, sub) || slices.ContainsFunc(split, func(c string) bool { return strings.HasPrefix(sub, c+"/") }) {
					continue
				}
				other[sub] = append(other[sub], i+1)
			}
		}
		for _, sub := range slices.Sorted(maps.Keys(other)) {
			if in := other[sub]; len(in) > 1 {
				problems = append(problems, fmt.Sprintf("%s ran in parts %v: a subtest of a split test must be a case (shardRun), or it runs in every part", sub, in))
			}
		}
	}
	fmt.Printf("%d tests listed, %d of them split into %d cases, %d left to other jobs\n", len(listed), splits, cases, len(left))
	return problems
}

// sweepPart is what a part of the sweep writes (see core/seeds_test.go).
type sweepPart struct {
	First   int                `json:"first"`
	Seeds   int                `json:"seeds"`
	Counts  map[string]int64   `json:"counts"`
	PerSeed map[string]float64 `json:"perSeed"`
}

func checkSweep(seeds int, parts []string) []string {
	if seeds <= 0 || len(parts) == 0 {
		fail("usage: shardcheck sweep -seeds N stats1.json ...")
	}
	var all []sweepPart
	for _, p := range parts {
		data, err := os.ReadFile(p)
		if err != nil {
			fail(err.Error())
		}
		var s sweepPart
		if err := json.Unmarshal(data, &s); err != nil {
			fail(p + ": " + err.Error())
		}
		all = append(all, s)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].First < all[j].First })
	var problems []string
	// The seeds: from the first part's first, one after the other.
	next, total := all[0].First, 0
	for _, s := range all {
		if s.First != next {
			problems = append(problems, fmt.Sprintf("a part starts at seed %d where %d was expected: seeds missed or run twice", s.First, next))
		}
		next = s.First + s.Seeds
		total += s.Seeds
	}
	if total != seeds {
		problems = append(problems, fmt.Sprintf("the parts ran %d seeds, not %d", total, seeds))
	}
	sum := map[string]int64{}
	minimum := map[string]float64{}
	for _, s := range all {
		for k, v := range s.Counts {
			sum[k] += v
		}
		for k, v := range s.PerSeed {
			if minimum[k] != 0 && minimum[k] != v {
				problems = append(problems, fmt.Sprintf("the parts hold %s to different minimums", k))
			}
			minimum[k] = v
		}
	}
	for _, k := range slices.Sorted(maps.Keys(minimum)) {
		want := int64(math.Ceil(minimum[k] * float64(total)))
		fmt.Printf("%-40s %8d over %d seeds (at least %d)\n", k, sum[k], total, want)
		if sum[k] < want {
			problems = append(problems, fmt.Sprintf("over %d seeds %s is %d, under the %d it must reach", total, k, sum[k], want))
		}
	}
	return problems
}
