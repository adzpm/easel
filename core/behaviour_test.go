package core

import (
	"testing"
)

// keys turns keystrokes into key events.
func keys(ks ...string) []Event {
	out := make([]Event, len(ks))
	for i, k := range ks {
		out[i] = Event{Type: "key", Key: k}
	}
	return out
}

// typed types text one character at a time.
func typed(s string) []Event {
	var out []Event
	for _, r := range s {
		k := string(r)
		if k == " " {
			k = "space"
		}
		out = append(out, Event{Type: "key", Key: k})
	}
	return out
}

func seq(parts ...[]Event) []Event {
	var out []Event
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func resize(w, h int) []Event { return []Event{{Type: "resize", Width: w, Height: h}} }

// TestBehaviourSignup drives the sign-up sample through typing, focus,
// bindings, overlays, screen changes, pastes and ticks.
func TestBehaviourSignup(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadSamples(t)["signup"]
	runs := []run{
		{name: "type and move focus", start: "s_form", events: seq(
			resize(80, 30), typed("lovelace.dev"), keys("tab"), typed("Ada"), keys("tab", "tab"),
			typed("hello world"), keys("enter"), typed("second line q"), keys("shift+tab", "shift+tab", "backspace", "backspace", "left"),
			[]Event{{Type: "paste", Text: "Byron"}}, keys("tab", "tab", "tab"), typed("note"), keys("tab"),
		)},
		{name: "suggestions and limits", start: "s_form", events: seq(
			resize(100, 40), keys("tab"), typed("A"), keys("down", "tab", "ctrl+a", "ctrl+k"), typed("x"),
			keys("end", "ctrl+w", "ctrl+e"),
		)},
		{name: "overlay and scrolling", start: "s_form", events: seq(
			resize(70, 26), keys("ctrl+t"), keys("shift+tab"), keys("down", "down", "pgdown", "up"),
			keys("ctrl+t", "ctrl+t", "ctrl+k", "ctrl+r"),
		)},
		{name: "navigate and back", start: "s_form", events: seq(
			resize(60, 20), keys("q"), keys("enter"), keys("r", "esc", "esc"), keys("enter"), resize(30, 12), keys("r"),
		)},
		{name: "ticks", start: "s_form", events: seq(
			resize(80, 24),
			[]Event{{Type: "tick"}, {Type: "tick", Screen: "s_form", Path: "n_spin"}, {Type: "tick", Screen: "s_form", Path: "n_card/n_cspin"},
				{Type: "tick", Screen: "s_done", Path: "n_dspin"}, {Type: "tick"}},
			keys("enter"), []Event{{Type: "tick", Screen: "s_done", Path: "n_dspin"}},
		)},
		{name: "quit from the done screen", start: "s_done", events: seq(resize(40, 10), keys("z", "backspace", "x"))},
		{name: "keys between screens", start: "s_form", events: seq(resize(50, 30), keys("ctrl+n", "ctrl+n", "ctrl+p", "enter", "backspace", "f5", "enter", "esc", "q"))},
		{name: "tiny terminal", start: "s_form", events: seq(resize(1, 1), typed("ab"), keys("tab"), resize(5, 3), typed("z"))},
	}
	checkInvariant(t, d, runs...)
}

// TestBehaviourMembers drives the document whose names take the names of
// the generated fields, methods and types.
func TestBehaviourMembers(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go projects")
	}
	d := loadDocs(t, "testdata/adversarial/members.json")["members"]
	checkInvariant(t, d,
		run{name: "keys", start: "s_view", events: seq(resize(70, 30), typed("lbt yFG"), keys("ctrl+h", "ctrl+h"), typed("xy"),
			keys("ctrl+h", "f2", "t", "ctrl+u", "ctrl+k", "down", "f4", "v", "f3", "f3", "日"))},
		run{name: "app", start: "s_app", events: seq(resize(20, 5), []Event{{Type: "tick"}, {Type: "tick", Screen: "s_view", Path: "n_w7/n_c2"}}, keys("v", "f4"))},
	)
}
