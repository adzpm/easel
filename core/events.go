package core

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/easel/core/doc"
)

// Event is one message for a running design, in a form the browser can
// send and a test can print as Go: Play mode and the behavioural invariant
// both drive the app with events.
type Event struct {
	// Type is "resize", "key", "paste", "tick" or "wheel".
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
	// Screen and Path name the widget a tick is for (Path as FocusPath
	// writes it). A tick without them moves every widget that ticks (every
	// spinner) by a frame.
	Screen string `json:"screen,omitempty"`
	Path   string `json:"path,omitempty"`
}

// Msgs returns the messages of an event for this app: one, or a tick of
// every kind that ticks for a tick without a target.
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
	case "tick":
		if e.Screen == "" && e.Path == "" {
			var out []tea.Msg
			for _, k := range tickKinds(app.a.reg) {
				if all := k.Widget.impl.ticker().all; all != nil {
					out = append(out, all)
				}
			}
			return out, nil
		}
		n, w, err := app.ticking(e)
		if err != nil {
			return nil, err
		}
		return []tea.Msg{app.a.reg.Kind(n.Kind).Widget.impl.ticker().msg(w)}, nil
	}
	return nil, errors.New("unknown event " + strconv.Quote(e.Type))
}

// ticking finds the widget a tick is for.
func (app *App) ticking(e Event) (*doc.Node, live, error) {
	s := app.byID[e.Screen]
	if s == nil {
		return nil, nil, fmt.Errorf("no screen %q", e.Screen)
	}
	n, w := s.model.widgetAt(e.Path)
	if w == nil || app.a.reg.Kind(n.Kind).Widget.impl.ticker() == nil {
		return nil, nil, fmt.Errorf("nothing ticks at %q on the screen %q", e.Path, e.Screen)
	}
	return n, w, nil
}

// Wait is how long a tick for one widget comes after the one before: its
// interval. The tests let that much time pass (on a fake clock) before
// they send it, so a stopwatch measures it; Play mode sends ticks on time.
func (app *App) Wait(e Event) time.Duration {
	if e.Type != "tick" || (e.Screen == "" && e.Path == "") {
		return 0
	}
	n, _, err := app.ticking(e)
	if err != nil {
		return 0
	}
	k := app.a.reg.Kind(n.Kind)
	return time.Duration(k.Widget.impl.ticker().interval(props{node: n, kind: k})) * time.Millisecond
}

// eventCodes are the Go expressions of an event's messages in a generated
// test, from the app value a.
func eventCodes(reg *Registry, e Event, ex *Export) ([]string, error) {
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
	case "tick":
		if e.Screen == "" && e.Path == "" {
			var out []string
			for _, k := range tickKinds(reg) {
				if t := k.Widget.impl.ticker(); t.all != nil {
					out = append(out, t.allCode)
				}
			}
			return out, nil
		}
		w, ok := ex.widgets[e.Screen+" "+e.Path]
		if !ok {
			return nil, fmt.Errorf("no widget %q on the screen %q", e.Path, e.Screen)
		}
		return []string{reg.Kind(w.kind).Widget.impl.ticker().code(w.expr)}, nil
	}
	return nil, errors.New("unknown event " + strconv.Quote(e.Type))
}

// tickKinds are the registered kinds whose widgets tick.
func tickKinds(reg *Registry) []*Kind {
	var out []*Kind
	for _, k := range reg.Kinds() {
		if k.Widget != nil && k.Widget.impl.ticker() != nil {
			out = append(out, k)
		}
	}
	return out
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

// Tickers lists the widgets of the app that tick (spinners, timers,
// stopwatches), with how often each ticks in milliseconds, for Play mode,
// which sends their ticks.
func (app *App) Tickers() []TickerInfo {
	var out []TickerInfo
	for _, s := range app.screens {
		var walk func(m *modelState, insts []string)
		walk = func(m *modelState, insts []string) {
			for _, n := range m.order {
				if p, ok := m.parts[n.ID]; ok {
					walk(p, append(append([]string(nil), insts...), n.ID))
					continue
				}
				k := app.a.reg.Kind(n.Kind)
				if t := k.Widget.impl.ticker(); t != nil {
					out = append(out, TickerInfo{Screen: s.screen.ID, Path: joinPath(insts, n.ID), Interval: t.interval(props{node: n, kind: k})})
				}
			}
		}
		walk(s.model, nil)
	}
	return out
}

// TickerInfo is a widget of a running app that ticks.
type TickerInfo struct {
	Screen   string `json:"screen"`
	Path     string `json:"path"`
	Interval int    `json:"interval"`
}

func joinPath(insts []string, id string) string {
	p := ""
	for _, in := range insts {
		p += in + "/"
	}
	return p + id
}
