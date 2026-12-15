package core

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// namedKeys are the keys a binding can name, as Bubble Tea writes them in
// KeyPressMsg.String().
var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace, "esc": tea.KeyEscape,
	"space": tea.KeySpace, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	"insert": tea.KeyInsert, "delete": tea.KeyDelete,
	"f1": tea.KeyF1, "f2": tea.KeyF2, "f3": tea.KeyF3, "f4": tea.KeyF4, "f5": tea.KeyF5, "f6": tea.KeyF6,
	"f7": tea.KeyF7, "f8": tea.KeyF8, "f9": tea.KeyF9, "f10": tea.KeyF10, "f11": tea.KeyF11, "f12": tea.KeyF12,
}

// keyMods are the modifiers a keystroke can start with, in the order Bubble
// Tea writes them.
var keyMods = []struct {
	prefix string
	mod    tea.KeyMod
}{{"ctrl+", tea.ModCtrl}, {"alt+", tea.ModAlt}, {"shift+", tea.ModShift}}

// ParseKey turns a keystroke as Bubble Tea writes it ("q", "Q", "ctrl+c",
// "shift+tab", "space", "alt+enter") into the key press a terminal sends for
// it. Only keystrokes whose KeyPressMsg.String() gives them back are
// accepted, so a binding of a valid keystroke can fire, and only those every
// terminal can send: see deliverable.
func ParseKey(s string) (tea.KeyPressMsg, error) {
	bad := func(why string) (tea.KeyPressMsg, error) {
		return tea.KeyPressMsg{}, fmt.Errorf("%q is not a key: %s", s, why)
	}
	rest := s
	var mod tea.KeyMod
	for _, m := range keyMods {
		if strings.HasPrefix(rest, m.prefix) && len(rest) > len(m.prefix) {
			mod |= m.mod
			rest = rest[len(m.prefix):]
		}
	}
	if rest == "" {
		return bad("it is empty")
	}
	var k tea.KeyPressMsg
	if code, ok := namedKeys[rest]; ok {
		k = tea.KeyPressMsg{Code: code, Mod: mod}
		if code == tea.KeySpace && mod == 0 {
			k.Text = " "
		}
	} else {
		r, size := utf8.DecodeRuneInString(rest)
		switch {
		case size != len(rest):
			return bad("use one character or a key name such as enter, tab, esc, up, f1")
		case r == utf8.RuneError || !unicode.IsPrint(r) || unicode.IsSpace(r):
			return bad("it is not a printable character")
		case r == '+' && mod != 0:
			return bad("write the plus key without modifiers")
		case mod&tea.ModShift != 0:
			return bad("shift goes with named keys; write the capital letter or symbol instead")
		case mod != 0 && unicode.IsUpper(r):
			return bad("write letters with modifiers in lower case")
		}
		k = tea.KeyPressMsg{Code: r, Mod: mod}
		if mod == 0 {
			k.Text = rest
		}
	}
	if k.String() != s {
		return bad("Bubble Tea writes it " + strconv.Quote(k.String()))
	}
	if why := deliverable(k, rest); why != "" {
		return bad(why)
	}
	return k, nil
}

// ambiguousCtrl are the control keys a terminal without the kitty keyboard
// protocol (Terminal.app, tmux, most SSH sessions) sends as another key:
// ctrl+i is tab, ctrl+m and ctrl+j are enter, ctrl+[ is esc, ctrl+@ and
// ctrl+space are NUL.
var ambiguousCtrl = map[string]string{
	"i": "tab", "m": "enter", "j": "enter", "[": "esc", "@": "ctrl+space (NUL)",
}

// deliverable returns why most terminals cannot send a keystroke, or "".
// Play and the exported program must see the same keys, so a binding
// takes only keys a plain terminal delivers as themselves.
func deliverable(k tea.KeyPressMsg, base string) string {
	ctrl, alt, shift := k.Mod&tea.ModCtrl != 0, k.Mod&tea.ModAlt != 0, k.Mod&tea.ModShift != 0
	if _, named := namedKeys[base]; named {
		switch {
		case ctrl && (base == "enter" || base == "tab" || base == "backspace" || base == "esc" || base == "space"):
			return "most terminals send ctrl+" + base + " as " + base + " (or NUL for space)"
		case shift && (base == "enter" || base == "space" || base == "backspace" || base == "esc"):
			return "most terminals send shift+" + base + " as " + base
		case alt && base == "esc":
			return "terminals send alt+esc as two escapes"
		}
		return ""
	}
	r, _ := utf8.DecodeRuneInString(base)
	if k.Mod == 0 && unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return "it is a combining or invisible character, which no key types alone"
	}
	if ctrl {
		if as, ok := ambiguousCtrl[base]; ok {
			return "most terminals send ctrl+" + base + " as " + as + ": bind " + strings.Fields(as)[0] + " instead"
		}
		if (r < 'a' || r > 'z') && !strings.ContainsRune(`\]^_`, r) {
			return "terminals send ctrl only with a letter or one of \\ ] ^ _"
		}
	}
	if alt && (base == "[" || base == "O") {
		return "terminals send alt+" + base + " as the start of an escape sequence"
	}
	return ""
}

// keyCode is the Go expression of a key press made by ParseKey, for the
// generated tests.
func keyCode(k tea.KeyPressMsg) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("Code: %d", k.Code))
	if k.Text != "" {
		parts = append(parts, "Text: "+strconv.Quote(k.Text))
	}
	if k.Mod != 0 {
		parts = append(parts, fmt.Sprintf("Mod: %d", k.Mod))
	}
	return "tea.KeyPressMsg{" + strings.Join(parts, ", ") + "}"
}
