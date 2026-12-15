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

// motionRuns drive the motion sample: a component placed twice (each copy
// its own spring), a drawer whose bouncy height goes below zero, a viewport
// whose width moves, a block shaken past its edge and back by its own
// event, a sheet that slides up, and on the other screen springs far off
// screen and a block thinner than its frame, with 1x1 terminals in flight.
var motionRuns = []run{
	{name: "chips", start: "s_main", events: seq(resize(70, 24), wait(200), keys("f2"), wait(120), keys("f2"), wait(40), keys("f2"), wait(2500))},
	{name: "drawer", start: "s_main", events: seq(resize(60, 22), keys("f3"), ticks(12), keys("f3"), wait(90), keys("f3"), wait(3000), keys("f3"), wait(3000))},
	{name: "pane and shake", start: "s_main", events: seq(resize(70, 24), keys("f4"), wait(300), keys("down", "f6"), wait(160), keys("f5", "f6"), wait(2500))},
	{name: "sheet", start: "s_main", events: seq(resize(60, 20), keys("f7"), wait(100), keys("f8"), wait(80), keys("f7"), wait(200), keys("f7"), wait(30), keys("f8"), wait(1500))},
	{name: "edges", start: "s_main", events: seq(resize(50, 16), wait(50), keys("f9"), wait(200), keys("f2", "f3"), wait(300), resize(1, 1), wait(100), resize(7, 3), keys("f2"), wait(500), keys("esc"), wait(100), keys("f9"), wait(6000))},
}

// TestBehaviourMotion holds the motion sample to the invariant.
func TestBehaviourMotion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["motion"]
	var runs []run
	for _, r := range motionRuns {
		runs = append(runs, r)
		held := r
		held.name += ", replies held"
		held.hold = holdSome(uint64(len(r.name)) + 3)
		held.nodraw = drawSome(uint64(len(r.name)) + 5)
		runs = append(runs, held)
	}
	checkInvariant(t, d, runs...)
}
