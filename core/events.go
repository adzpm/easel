package core

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/easel/core/doc"
)

// Event is one message for a running design, in a form the browser can
// send and a test can print as Go: Play mode and the behavioural invariant
// both drive the app with events.
type Event struct {
	// Type is "resize", "key", "paste" or "tick".
	Type string `json:"type"`
	// Width and Height are the terminal size of a resize.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Key is a keystroke as ParseKey reads it: "a", "A", "ctrl+c", "enter".
	Key string `json:"key,omitempty"`
	// Text is the text of a paste.
	Text string `json:"text,omitempty"`
	// Screen and Path name the widget a tick is for (Path as FocusPath
	// writes it). A tick without them moves every widget that ticks (every
	// spinner) by a frame.
	Screen string `json:"screen,omitempty"`
	Path   string `json:"path,omitempty"`
}

// Msg returns the message of an event for this app.
func (app *App) Msg(e Event) (tea.Msg, error) {
	switch e.Type {
	case "resize":
		if e.Width < 1 || e.Height < 1 || e.Width > MaxTerminal || e.Height > MaxTerminal {
			return nil, fmt.Errorf("terminal size %dx%d is out of range", e.Width, e.Height)
		}
		return tea.WindowSizeMsg{Width: e.Width, Height: e.Height}, nil
	case "key":
		return ParseKey(e.Key)
	case "paste":
		return tea.PasteMsg{Content: e.Text}, nil
	case "tick":
		if e.Screen == "" && e.Path == "" {
			return tickAll(app.a.reg), nil
		}
		s := app.byID[e.Screen]
		if s == nil {
			return nil, fmt.Errorf("no screen %q", e.Screen)
		}
		n, w := s.model.widgetAt(e.Path)
		if w == nil || app.a.reg.Kind(n.Kind).Widget.impl.ticker() == nil {
			return nil, fmt.Errorf("nothing ticks at %q on the screen %q", e.Path, e.Screen)
		}
		return app.a.reg.Kind(n.Kind).Widget.impl.ticker().msg(w), nil
	}
	return nil, errors.New("unknown event " + strconv.Quote(e.Type))
}

// eventCode is the Go expression of an event's message in a generated test,
// from the app value a.
func eventCode(reg *Registry, e Event, ex *Export) (string, error) {
	switch e.Type {
	case "resize":
		return fmt.Sprintf("tea.WindowSizeMsg{Width: %d, Height: %d}", e.Width, e.Height), nil
	case "key":
		k, err := ParseKey(e.Key)
		if err != nil {
			return "", err
		}
		return keyCode(k), nil
	case "paste":
		return "tea.PasteMsg{Content: " + strconv.Quote(e.Text) + "}", nil
	case "tick":
		if e.Screen == "" && e.Path == "" {
			return tickAllCode(reg), nil
		}
		w, ok := ex.widgets[e.Screen+" "+e.Path]
		if !ok {
			return "", fmt.Errorf("no widget %q on the screen %q", e.Path, e.Screen)
		}
		return reg.Kind(w.kind).Widget.impl.ticker().code(w.expr), nil
	}
	return "", errors.New("unknown event " + strconv.Quote(e.Type))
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

// tickAll is the message of a tick without a target: the "all" tick of
// every kind that ticks, batched when there are several.
func tickAll(reg *Registry) tea.Msg {
	ks := tickKinds(reg)
	if len(ks) == 1 {
		return ks[0].Widget.impl.ticker().all
	}
	var msgs tea.BatchMsg
	for _, k := range ks {
		all := k.Widget.impl.ticker().all
		msgs = append(msgs, func() tea.Msg { return all })
	}
	return msgs
}

func tickAllCode(reg *Registry) string {
	ks := tickKinds(reg)
	if len(ks) == 1 {
		return ks[0].Widget.impl.ticker().allCode
	}
	var parts []string
	for _, k := range ks {
		parts = append(parts, "func() tea.Msg { return "+k.Widget.impl.ticker().allCode+" }")
	}
	return "tea.BatchMsg{" + strings.Join(parts, ", ") + "}"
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

// Spinners lists the widgets of the app that tick (spinners), with how
// often each ticks in milliseconds, for Play mode, which sends their ticks.
func (app *App) Spinners() []SpinnerInfo {
	var out []SpinnerInfo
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
					out = append(out, SpinnerInfo{Screen: s.screen.ID, Path: joinPath(insts, n.ID), Interval: t.interval(props{node: n, kind: k})})
				}
			}
		}
		walk(s.model, nil)
	}
	return out
}

// SpinnerInfo is a widget of a running app that ticks.
type SpinnerInfo struct {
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
