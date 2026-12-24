package core

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
)

func TestParseKey(t *testing.T) {
	good := map[string]tea.KeyPressMsg{
		"q":          {Code: 'q', Text: "q"},
		"Q":          {Code: 'Q', Text: "Q"},
		"?":          {Code: '?', Text: "?"},
		"日":          {Code: '日', Text: "日"},
		"space":      {Code: tea.KeySpace, Text: " "},
		"ctrl+c":     {Code: 'c', Mod: tea.ModCtrl},
		"alt+enter":  {Code: tea.KeyEnter, Mod: tea.ModAlt},
		"shift+tab":  {Code: tea.KeyTab, Mod: tea.ModShift},
		"ctrl+alt+x": {Code: 'x', Mod: tea.ModCtrl | tea.ModAlt},
		"f12":        {Code: tea.KeyF12},
		"+":          {Code: '+', Text: "+"},
	}
	for s, want := range good {
		k, err := ParseKey(s)
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if k != want || k.String() != s {
			t.Errorf("%q: got %+v (%q), want %+v", s, k, k.String(), want)
		}
	}
	// Keys a terminal without the kitty protocol sends as other keys, and
	// characters no key types alone, are refused with the reason.
	refused := map[string]string{
		"ctrl+i": "tab", "ctrl+m": "enter", "ctrl+j": "enter", "ctrl+[": "esc", "ctrl+@": "NUL",
		"ctrl+space": "NUL", "shift+space": "as space", "shift+enter": "as enter", "ctrl+enter": "as enter",
		"ctrl+tab": "as tab", "ctrl+backspace": "as backspace", "ctrl+esc": "as esc", "shift+esc": "as esc",
		"shift+backspace": "as backspace", "alt+esc": "two escapes", "alt+[": "escape sequence",
		"ctrl+1": "letter", "ctrl+.": "letter", "ctrl+alt+i": "tab",
		"\u0301": "combining", "\u200d": "not a printable", "\ufe0f": "combining",
	}
	for s, why := range refused {
		if _, err := ParseKey(s); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: got %v, want a refusal that says %q", s, err, why)
		}
	}
	for _, s := range []string{"ctrl+h", "ctrl+\\", "ctrl+]", "ctrl+_", "alt+enter", "shift+tab", "ctrl+up", "alt+backspace", "ctrl+alt+x"} {
		if _, err := ParseKey(s); err != nil {
			t.Errorf("%q refused: %v", s, err)
		}
	}
	for _, s := range []string{"", " ", "ctrl+", "ab", "Enter", "ctrl+C", "shift+a", "alt+shift+x", "ctrl+ ", "\x00", "\t", "ctrl+shift+alt+x", "ctrl++", "f13", "space+ctrl"} {
		if k, err := ParseKey(s); err == nil {
			t.Errorf("%q accepted as %+v", s, k)
		}
	}
}

func TestBindingKeysAreChecked(t *testing.T) {
	base := `{"format":"parfait","version":2,"name":"t","keys":[{"id":"k1","name":"Quit","keys":["q"],"action":"quit"}],
	"screens":[{"id":"s","name":"S","root":{"id":"r","kind":"text"},"keys":[%s]}]}`
	cases := map[string]string{
		`{"id":"k2","keys":["q"],"action":"none"}`:                        "already uses",
		`{"id":"k2","keys":["x","x"],"action":"none"}`:                    "already uses",
		`{"id":"k2","keys":["Ctrl+X"],"action":"none"}`:                   "is not a key",
		`{"id":"k2","keys":["ctrl+x"],"action":"screen","target":"nope"}`: "does not exist",
		`{"id":"k2","keys":["ctrl+x"],"action":"overlay","target":"r"}`:   "not on the screen",
		`{"id":"k2","keys":["ctrl+x"],"action":"fly"}`:                    "unknown action",
		`{"id":"k2","keys":[],"action":"none"}`:                           "no keys",
		`{"id":"k2","keys":["ctrl+x"],"action":"quit","target":"s"}`:      "does not take",
	}
	for js, want := range cases {
		d, err := parseDocLoose(strings.Replace(base, "%s", js, 1))
		if err == nil {
			err = Builtin.Validate(d)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", js, err, want)
		}
	}
}

// parseDocLoose parses a document, returning the error instead of failing.
func parseDocLoose(js string) (*doc.Document, error) { return doc.Parse([]byte(js)) }
