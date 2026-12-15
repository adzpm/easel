package core

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/easel/core/doc"
)

// Event is one message for a running design, or time passing, in a form
// the browser can send and a test can print as Go: Play mode and the
// behavioural invariant both drive the app with events.
type Event struct {
	// Type is "resize", "key", "paste", "wheel", or "time" and "tick" for
	// time passing: "time" moves the app's clock by Ms milliseconds, "tick"
	// to the time the next held command is due (see App.Advance).
	Type string `json:"type"`
	// Width and Height are the terminal size of a resize.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Key is a keystroke as ParseKey reads it: "a", "A", "ctrl+c", "enter".
	Key string `json:"key,omitempty"`
	// Text is the text of a paste.
	Text string `json:"text,omitempty"`
	// Dir is "up" or "down" for a turn of the mouse wheel.
	Dir string `json:"dir,omitempty"`
	// Ms is how long a "time" event lets pass, in milliseconds.
	Ms int `json:"ms,omitempty"`
}

// MaxAdvance is the most time one event lets pass: Play skips what a tab
// put to sleep owes beyond it, and the tests do not wait longer.
const MaxAdvance = time.Minute

// Msgs returns the message of an input event for this app, or none for an
// event of time passing (see Apply).
func (app *App) Msgs(e Event) ([]tea.Msg, error) {
	switch e.Type {
	case "resize":
		if e.Width < 1 || e.Height < 1 || e.Width > MaxTerminal || e.Height > MaxTerminal {
			return nil, fmt.Errorf("terminal size %dx%d is out of range", e.Width, e.Height)
		}
		return []tea.Msg{tea.WindowSizeMsg{Width: e.Width, Height: e.Height}}, nil
	case "key":
		k, err := ParseKey(e.Key)
		if err != nil {
			return nil, err
		}
		return []tea.Msg{k}, nil
	case "paste":
		return []tea.Msg{tea.PasteMsg{Content: e.Text}}, nil
	case "wheel":
		switch e.Dir {
		case "up":
			return []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelUp}}, nil
		case "down":
			return []tea.Msg{tea.MouseWheelMsg{Button: tea.MouseWheelDown}}, nil
		}
		return nil, fmt.Errorf("the wheel turns up or down, not %q", e.Dir)
	case "time":
		if e.Ms < 0 || time.Duration(e.Ms)*time.Millisecond > MaxAdvance {
			return nil, fmt.Errorf("time moves by 0 to %d ms, not %d", MaxAdvance.Milliseconds(), e.Ms)
		}
		return nil, nil
	case "tick":
		return nil, nil
	}
	return nil, errors.New("unknown event " + strconv.Quote(e.Type))
}

// Wait is how much an event of time passing moves the app's clock: its
// milliseconds, or up to the next held command ("tick"; nothing when none
// is held).
func (app *App) Wait(e Event) time.Duration {
	switch e.Type {
	case "time":
		return min(MaxAdvance, max(0, time.Duration(e.Ms)*time.Millisecond))
	case "tick":
		if due, ok := app.NextDue(); ok {
			return due - app.now
		}
	}
	return 0
}

// Apply runs an event: its message and what that leads to, or time
// passing (see Advance).
func (app *App) Apply(e Event) error {
	msgs, err := app.Msgs(e)
	if err != nil {
		return err
	}
	if e.Type == "time" || e.Type == "tick" {
		app.Advance(app.Wait(e))
		return nil
	}
	for _, msg := range msgs {
		app.Run(msg)
	}
	return nil
}

// eventCodes are the Go expressions of an input event's messages in a
// generated test.
func eventCodes(e Event) ([]string, error) {
	switch e.Type {
	case "resize":
		return []string{fmt.Sprintf("tea.WindowSizeMsg{Width: %d, Height: %d}", e.Width, e.Height)}, nil
	case "key":
		k, err := ParseKey(e.Key)
		if err != nil {
			return nil, err
		}
		return []string{keyCode(k)}, nil
	case "paste":
		return []string{"tea.PasteMsg{Content: " + strconv.Quote(e.Text) + "}"}, nil
	case "wheel":
		if e.Dir == "up" {
			return []string{"tea.MouseWheelMsg{Button: tea.MouseWheelUp}"}, nil
		}
		return []string{"tea.MouseWheelMsg{Button: tea.MouseWheelDown}"}, nil
	case "time", "tick":
		return nil, nil
	}
	return nil, errors.New("unknown event " + strconv.Quote(e.Type))
}

// widgetAt finds a running widget and its node by path.
func (m *modelState) widgetAt(path string) (*doc.Node, live) {
	ids := splitPath(path)
	for _, id := range ids[:len(ids)-1] {
		m = m.parts[id]
		if m == nil {
			return nil, nil
		}
	}
	id := ids[len(ids)-1]
	for _, n := range m.order {
		if n.ID == id {
			return n, m.widgets[id]
		}
	}
	return nil, nil
}

func splitPath(p string) []string {
	var out []string
	start := 0
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			out = append(out, p[start:i])
			start = i + 1
		}
	}
	return append(out, p[start:])
}

func joinPath(insts []string, id string) string {
	p := ""
	for _, in := range insts {
		p += in + "/"
	}
	return p + id
}
