package core

import (
	"testing"
)

// launchRuns drive the six-module sample: the sidebar folding away and back
// (pressed again in flight), the deploy panel sliding in, its form filled,
// the panel sliding out and closing once it came to rest, the rollout bar
// moved by keys, and the screens changed while things move.
var launchRuns = []run{
	{name: "sidebar", start: "s_home", events: seq(resize(100, 30), wait(400), keys("f2"), wait(100), keys("f2"), wait(50), keys("f2"), wait(1500), keys("f3"), wait(1200))},
	{name: "deploy", start: "s_home", events: seq(resize(90, 26), wait(300), keys("ctrl+d"), wait(200), keys("right", "enter"), wait(30), keys("left", "enter"), wait(2000))},
	{name: "rollout", start: "s_home", events: seq(resize(80, 24), keys("+"), wait(40), keys("+", "+"), wait(500), keys("-"), wait(17), keys("ctrl+r"), ticks(20))},
	{name: "screens mid-flight", start: "s_home", events: seq(resize(80, 24), wait(50), keys("f1"), wait(100), keys("esc"), wait(30), keys("f2", "f1"), wait(300), keys("esc"), wait(1500))},
	{name: "overlay closed mid-flight", start: "s_home", events: seq(resize(70, 20), keys("ctrl+d"), wait(60), keys("ctrl+d"), wait(400), keys("ctrl+d"), wait(100), resize(40, 12), wait(800))},
}

// TestBehaviourLaunch holds the six-module sample to the invariant through
// its springs and frames.
func TestBehaviourLaunch(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["launch"]
	var runs []run
	for _, r := range launchRuns {
		runs = append(runs, r)
		held := r
		held.name += ", replies held"
		held.hold = holdSome(uint64(len(r.name)))
		held.nodraw = drawSome(uint64(len(r.name)) + 9)
		runs = append(runs, held)
	}
	checkInvariant(t, d, runs...)
}
