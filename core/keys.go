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
// accepted, so a binding of a valid keystroke can fire. Shift goes with
// named keys only: shift and a letter is the capital letter.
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
	return k, nil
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
