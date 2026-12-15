package core

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adzpm/easel/core/doc"
)

// clipboardText is what the fake clipboard holds.
const clipboardText = "PASTED"

// clipboardDoc has two screens, each with a form, a text input and a text
// area; f1 and f2 show them. Every widget that has a screen's keyboard, and
// the focused field of every form, takes a paste if one reaches it.
const clipboardDoc = `{"format": "easel", "version": 3, "name": "Clipboard",
 "keys": [
  {"id": "k_a", "keys": ["f1"], "action": "screen", "target": "s_a"},
  {"id": "k_b", "keys": ["f2"], "action": "screen", "target": "s_b"},
  {"id": "k_next", "keys": ["tab"], "action": "focusNext"}],
 "screens": [
  {"id": "s_a", "name": "A", "root": {"id": "a_root", "kind": "container", "props": {"width": {"mode": "fill"}, "height": {"mode": "fill"}}, "children": [
   {"id": "a_form", "kind": "form", "name": "Left", "props": {"width": {"mode": "fill"}}, "children": [
    {"id": "a_g", "kind": "formgroup", "children": [{"id": "a_in", "kind": "forminput", "props": {"title": "Name"}}]}]},
   {"id": "a_input", "kind": "textinput", "props": {"placeholder": "", "width": {"mode": "fill"}}},
   {"id": "a_area", "kind": "textarea", "props": {"placeholder": "", "width": {"mode": "fill"}, "height": {"mode": "fixed", "value": 2}}}]}},
  {"id": "s_b", "name": "B", "root": {"id": "b_root", "kind": "container", "props": {"width": {"mode": "fill"}, "height": {"mode": "fill"}}, "children": [
   {"id": "b_input", "kind": "textinput", "props": {"placeholder": "", "width": {"mode": "fill"}}},
   {"id": "b_form", "kind": "form", "name": "Right", "props": {"width": {"mode": "fill"}}, "children": [
    {"id": "b_g", "kind": "formgroup", "children": [{"id": "b_text", "kind": "formtext", "props": {"title": "Note"}}]}]},
   {"id": "b_area", "kind": "textarea", "props": {"placeholder": "", "width": {"mode": "fill"}, "height": {"mode": "fixed", "value": 2}}}]}}]}`

// clipboardSession starts on B, where the text input has the keyboard and
// the form's text field is focused, and shows A: ctrl+v in A's form input,
// its text input and its text area each paste there alone (the form's
// input twice: Huh's own bug, charmbracelet/huh#726), never into B's
// widgets, which still hold a focused field; then B takes a paste of its
// own.
var clipboardSession = seq(resize(60, 16), keys("f1", "ctrl+v", "tab", "ctrl+v", "tab", "ctrl+v", "f2", "ctrl+v", "f1"))

// TestClipboardPasteReachesOneWidget runs the real Paste commands of Bubbles'
// text input and text area, which read the clipboard, in the core and in the
// exported program, with a fake clipboard first in PATH (never the real
// one): the paste goes to the widget whose command read it, on its own
// screen. The test runs itself again with that PATH, since the clipboard
// package looks for its tools when the program starts.
func TestClipboardPasteReachesOneWidget(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a Go project")
	}
	if os.Getenv("EASEL_FAKE_CLIPBOARD") == "" {
		bin := t.TempDir()
		script := "#!/bin/sh\nprintf " + clipboardText + "\n"
		for _, tool := range []string{"pbpaste", "xclip", "xsel"} {
			if err := os.WriteFile(filepath.Join(bin, tool), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestClipboardPasteReachesOneWidget$", "-test.count=1")
		var env []string
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "PATH=") && !strings.HasPrefix(e, "WAYLAND_DISPLAY=") {
				env = append(env, e)
			}
		}
		cmd.Env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "EASEL_FAKE_CLIPBOARD="+bin)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "PASS") {
			t.Fatalf("with the fake clipboard: %v\n%s", err, out)
		}
		return
	}
	// Only the fake clipboard may answer.
	if p, err := exec.LookPath("pbpaste"); err == nil && filepath.Dir(p) != os.Getenv("EASEL_FAKE_CLIPBOARD") {
		t.Fatalf("pbpaste is %s, not the fake one", p)
	}
	// The core leaves the paste commands out (the browser has no clipboard
	// for them); here both sides run them.
	saved := append([]struct {
		name string
		kind int
	}(nil), commandKinds...)
	t.Cleanup(func() { commandKinds = saved })
	for i, c := range commandKinds {
		if strings.HasSuffix(c.name, "/textinput.Paste") || strings.HasSuffix(c.name, "/textarea.Paste") {
			commandKinds[i].kind = cmdRun
		}
	}
	var d doc.Document
	if err := json.Unmarshal([]byte(clipboardDoc), &d); err != nil {
		t.Fatal(err)
	}
	// The core: each paste where it was made.
	count := func(events []Event) int {
		return strings.Count(viewOf(t, playCore(t, &d, "s_b", events)), clipboardText)
	}
	for _, c := range []struct {
		upTo int
		want int
		what string
	}{
		{3, 2, "ctrl+v in A's form input pastes into it (twice: huh#726)"},
		{5, 3, "ctrl+v in A's text input pastes into it"},
		{7, 4, "ctrl+v in A's text area pastes into it"},
		{8, 0, "B's focused text input and form field took none of A's pastes"},
		{9, 1, "ctrl+v in B's text input pastes into it"},
		{10, 4, "A kept its own pastes, and took none of B's"},
	} {
		if got := count(clipboardSession[:c.upTo]); got != c.want {
			t.Errorf("%s: %d pastes shown, want %d", c.what, got, c.want)
		}
	}
	// The program: the same, frame by frame.
	checkRuns(t, &d, []run{
		{name: "clipboard", start: "s_b", events: clipboardSession},
		{name: "clipboard held", start: "s_b", events: clipboardSession, hold: holdAll(2)},
	})
}
