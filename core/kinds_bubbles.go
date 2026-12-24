package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/adzpm/parfait/core/doc"
)

// Property groups of the Bubbles kinds.

func focusProps(text bool) []PropSpec {
	out := []PropSpec{
		{Name: "focusable", Label: "Takes focus", Type: TypeBool, Group: "Focus", Default: true,
			Help: "Whether the widget takes the keyboard in its turn. The screen's focus order sets the turn."},
	}
	if text {
		out = append(out, PropSpec{Name: "focusBorderColor", Label: "Focused border", Type: TypeColor, Group: "Focus", Default: "",
			Help: "The border color while the widget has the keyboard. Empty keeps the border color."})
	}
	return out
}

var cursorProps = []PropSpec{
	{Name: "cursorColor", Label: "Cursor color", Type: TypeColor, Group: "Cursor", Default: "", Help: "Empty keeps the Bubbles default."},
	{Name: "cursorBlink", Label: "Blink", Type: TypeBool, Group: "Cursor", Default: true,
		Help: "The cursor blinks in the terminal. Play mode shows it steady."},
}

func widthProp(mode string) PropSpec {
	return PropSpec{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": mode}, Min: intp(0), Max: intp(MaxTerminal),
		Help: "Hug keeps the widget's own width, fixed is a number of cells, fill takes the space the container leaves."}
}

func heightProp(def map[string]any) PropSpec {
	return PropSpec{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: def, Min: intp(0), Max: intp(MaxTerminal),
		Help: "Hug keeps the widget's own height, fixed is a number of lines, fill takes the space the container leaves."}
}

func colorProp(name, label, help string) PropSpec {
	return PropSpec{Name: name, Label: label, Type: TypeColor, Group: "Colors", Default: "", Help: help}
}

// styleColor appends an op that sets the foreground of a Bubbles style
// field: path is the field as Go code relative to the widget's styles
// variable, get and set reach it at run time.
type styleField[S any] struct {
	path string
	get  func(*S) *lipgloss.Style
}

func fg[S any](fields []styleField[S], c string, bg bool) []op[S] {
	if c == "" {
		return nil
	}
	method := "Foreground"
	if bg {
		method = "Background"
	}
	var out []op[S]
	for _, f := range fields {
		out = append(out, op[S]{
			code: fmt.Sprintf("s.%[1]s = s.%[1]s.%[2]s(%[3]s)", f.path, method, colorCode(c)),
			apply: func(s *S) {
				st := f.get(s)
				if bg {
					*st = st.Background(lipgloss.Color(c))
				} else {
					*st = st.Foreground(lipgloss.Color(c))
				}
			},
		})
	}
	return out
}

// stylesOp turns ops on a styles value into one op on the widget: get the
// default styles, change them, set them.
func stylesOp[T, S any](defaults string, def func() S, ops []op[S], set string, apply func(*T, S)) []op[T] {
	if len(ops) == 0 {
		return nil
	}
	lines := []string{"s := " + defaults}
	for _, o := range ops {
		lines = append(lines, o.code)
	}
	lines = append(lines, fmt.Sprintf(set, fieldTok))
	return []op[T]{{
		code: strings.Join(lines, "\n"),
		apply: func(t *T) {
			s := def()
			for _, o := range ops {
				o.apply(&s)
			}
			apply(t, s)
		},
	}}
}

func registerBubbles(r *Registry) {
	registerTextInput(r)
	registerTextArea(r)
	registerSpinner(r)
	registerProgress(r)
	registerViewport(r)
	registerHelp(r)
	registerBubbles2(r)
}

// ----- text input -----

var echoModes = map[string]struct {
	code string
	mode textinput.EchoMode
}{
	"normal":   {"textinput.EchoNormal", textinput.EchoNormal},
	"password": {"textinput.EchoPassword", textinput.EchoPassword},
	"none":     {"textinput.EchoNone", textinput.EchoNone},
}

func registerTextInput(r *Registry) {
	w := &widgetOf[textinput.Model]{
		setupOps: textInputSetup,
		init: func(p Props) *cmdOp[textinput.Model] {
			if p.Bool("cursorBlink") {
				return &cmdOp[textinput.Model]{code: "textinput.Blink", run: func(*textinput.Model) tea.Cmd { return textinput.Blink }}
			}
			return nil
		},
		update:       func(t *textinput.Model, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		text:         &cond[textinput.Model]{fn: func(*textinput.Model) bool { return true }},
		after:        textInputAfter,
		focusFn:      func(t *textinput.Model) tea.Cmd { return t.Focus() },
		focusReturns: true,
		blurFn:       func(t *textinput.Model) { t.Blur() },
		focusedFn:    func(t *textinput.Model) bool { return t.Focused() },
		focusSrc:     [3]string{"\x00.Focus()", "\x00.Blur()", "\x00.Focused()"},
		// Its keys, but the suggestion keys (tab, up, down), which go to the
		// key bindings first: tab often moves the focus.
		keys: &ownKeys[textinput.Model]{typ: "textinput.KeyMap", get: func(t *textinput.Model) any { return t.KeyMap },
			yield: []string{"AcceptSuggestion", "NextSuggestion", "PrevSuggestion"}, fresh: textinput.New},
		sizeOn: func(*box) (bool, bool) { return true, false },
		sizeOps: func(p Props, width, _ dim) []op[textinput.Model] {
			if !width.ok {
				return nil
			}
			// The input draws its prompt, then Width cells, then one for the
			// cursor.
			reserve := lipgloss.Width(p.String("prompt")) + 1
			n := max(1, width.n-reserve)
			return []op[textinput.Model]{{
				code:  "\x00.SetWidth(" + minusCode(width.code, reserve, 1) + ")",
				apply: func(t *textinput.Model) { t.SetWidth(n) },
			}}
		},
		view: func(*Leaf) (string, func(*textinput.Model) string) {
			return "\x00.View()", func(t *textinput.Model) string { return t.View() }
		},
	}
	r.Register(&Kind{
		Name: "textinput", Label: "Text input", Category: "Input", Icon: "⌶", Palette: true, Word: "input",
		Description: "A one-line text field (bubbles/textinput). It takes typed text when it has the keyboard.",
		Props: group([]PropSpec{
			{Name: "value", Label: "Value", Type: TypeString, Group: "Content", Default: "", Help: "The text it starts with."},
			{Name: "placeholder", Label: "Placeholder", Type: TypeString, Group: "Content", Default: "Type here"},
			{Name: "prompt", Label: "Prompt", Type: TypeString, Group: "Content", Default: "> "},
			{Name: "echo", Label: "Echo", Type: TypeEnum, Group: "Content", Default: "normal",
				Options: []Option{{"normal", "Text"}, {"password", "Password"}, {"none", "Hidden"}}},
			{Name: "charLimit", Label: "Max length", Type: TypeInt, Group: "Content", Default: 0.0, Min: intp(0), Max: intp(10000),
				Help: "The most characters it takes; 0 is no limit."},
			{Name: "suggestions", Label: "Suggestions", Type: TypeList, Group: "Content", Default: []any{}, MaxItems: 200, Item: "Suggestion",
				Fields: []PropSpec{{Name: "text", Label: "Suggestion", Type: TypeString, Default: ""}},
				Help:   "Completions offered as you type; tab accepts one."},
			colorProp("promptColor", "Prompt", "Empty keeps the Bubbles default."),
			colorProp("textColor", "Text", "Empty keeps the Bubbles default."),
			colorProp("placeholderColor", "Placeholder", "Empty keeps the Bubbles default."),
		}, cursorProps, focusProps(true), []PropSpec{widthProp(Hug)}, spacingProps, borderProps, colorProps, overlayProps),
		CreateIn: fillInColumn,
		Widget:   &Widget{Package: "charm.land/bubbles/v2/textinput", Type: "textinput.Model", Focusable: true, Text: true, impl: w},
	})
}

// textInputAfter refreshes the matched suggestions of an input that has
// suggestions after each of its updates: Bubbles v2.2.2 does not after a
// paste, so Tab then panics or completes with a stale suggestion.
func textInputAfter(p Props) []op[textinput.Model] {
	if len(suggestionsOf(p)) == 0 {
		return nil
	}
	return []op[textinput.Model]{{
		code: "// Bubbles v2.2.2 keeps stale suggestions after a paste (Tab panics); drop this once fixed.\n" +
			"\x00.SetSuggestions(\x00.AvailableSuggestions())",
		apply: func(t *textinput.Model) { t.SetSuggestions(t.AvailableSuggestions()) },
	}}
}

// suggestionsOf returns the non-empty suggestions of a text input.
func suggestionsOf(p Props) []string {
	var out []string
	for _, it := range p.List("suggestions") {
		if s, _ := it["text"].(string); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func textInputSetup(p Props) []op[textinput.Model] {
	type T = textinput.Model
	ops := []op[T]{{code: "textinput.New()", apply: func(t *T) { *t = textinput.New() }}}
	if v := p.String("prompt"); v != "> " {
		ops = append(ops, opf(func(t *T) { t.Prompt = v }, "\x00.Prompt = %s", strconv.Quote(v)))
	}
	if v := p.String("placeholder"); v != "" {
		ops = append(ops, opf(func(t *T) { t.Placeholder = v }, "\x00.Placeholder = %s", strconv.Quote(v)))
	}
	if v := p.String("echo"); v != "normal" {
		e := echoModes[v]
		ops = append(ops, opf(func(t *T) { t.EchoMode = e.mode }, "\x00.EchoMode = %s", e.code))
	}
	if n := p.Int("charLimit"); n > 0 {
		ops = append(ops, opf(func(t *T) { t.CharLimit = n }, "\x00.CharLimit = %d", n))
	}
	if sugg := suggestionsOf(p); len(sugg) > 0 {
		ops = append(ops,
			opf(func(t *T) { t.ShowSuggestions = true }, "\x00.ShowSuggestions = true"),
			opf(func(t *T) { t.SetSuggestions(sugg) }, "\x00.SetSuggestions(%s)", stringsCode(sugg)))
	}
	type S = textinput.Styles
	field := func(path string, get func(*S) *lipgloss.Style) styleField[S] { return styleField[S]{path, get} }
	// On a background, the prompt, the text and the placeholder carry it
	// (see behind).
	sops := behind(textinput.DefaultDarkStyles(), p.bg, "s.")
	sops = append(sops, fg([]styleField[S]{
		field("Focused.Prompt", func(s *S) *lipgloss.Style { return &s.Focused.Prompt }),
		field("Blurred.Prompt", func(s *S) *lipgloss.Style { return &s.Blurred.Prompt }),
	}, p.String("promptColor"), false)...)
	sops = append(sops, fg([]styleField[S]{
		field("Focused.Text", func(s *S) *lipgloss.Style { return &s.Focused.Text }),
		field("Blurred.Text", func(s *S) *lipgloss.Style { return &s.Blurred.Text }),
	}, p.String("textColor"), false)...)
	sops = append(sops, fg([]styleField[S]{
		field("Focused.Placeholder", func(s *S) *lipgloss.Style { return &s.Focused.Placeholder }),
		field("Blurred.Placeholder", func(s *S) *lipgloss.Style { return &s.Blurred.Placeholder }),
	}, p.String("placeholderColor"), false)...)
	sops = append(sops, cursorOps[S](p, func(s *S) *textinput.CursorStyle { return &s.Cursor })...)
	ops = append(ops, stylesOp(
		"textinput.DefaultDarkStyles()", textinput.DefaultDarkStyles, sops,
		"%s.SetStyles(s)", func(t *T, s S) { t.SetStyles(s) })...)
	if v := p.String("value"); v != "" {
		ops = append(ops, opf(func(t *T) { t.SetValue(v) }, "\x00.SetValue(%s)", strconv.Quote(v)))
	}
	return ops
}

// cursorOps set the cursor of a text input or text area: both packages have
// a CursorStyle with the same fields.
func cursorOps[S any, C textinput.CursorStyle | textarea.CursorStyle](p Props, get func(*S) *C) []op[S] {
	var out []op[S]
	if c := p.String("cursorColor"); c != "" {
		out = append(out, op[S]{
			code: "s.Cursor.Color = " + colorCode(c),
			apply: func(s *S) {
				switch cs := any(get(s)).(type) {
				case *textinput.CursorStyle:
					cs.Color = lipgloss.Color(c)
				case *textarea.CursorStyle:
					cs.Color = lipgloss.Color(c)
				}
			},
		})
	}
	if !p.Bool("cursorBlink") {
		out = append(out, op[S]{
			code: "s.Cursor.Blink = false",
			apply: func(s *S) {
				switch cs := any(get(s)).(type) {
				case *textinput.CursorStyle:
					cs.Blink = false
				case *textarea.CursorStyle:
					cs.Blink = false
				}
			},
		})
	}
	return out
}

// minusCode is the Go expression of max(least, code-n), folded when code
// is a number.
func minusCode(code string, n, least int) string {
	if v, err := strconv.Atoi(code); err == nil {
		return strconv.Itoa(max(least, v-n))
	}
	return fmt.Sprintf("max(%d, %s-%d)", least, code, n)
}

func stringsCode(v []string) string {
	q := make([]string, len(v))
	for i, s := range v {
		q[i] = strconv.Quote(s)
	}
	return "[]string{" + strings.Join(q, ", ") + "}"
}

// ----- text area -----

func registerTextArea(r *Registry) {
	w := &widgetOf[textarea.Model]{
		setupOps: textAreaSetup,
		init: func(p Props) *cmdOp[textarea.Model] {
			if p.Bool("cursorBlink") {
				return &cmdOp[textarea.Model]{code: "textarea.Blink", run: func(*textarea.Model) tea.Cmd { return textarea.Blink }}
			}
			return nil
		},
		update:       func(t *textarea.Model, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		text:         &cond[textarea.Model]{fn: func(*textarea.Model) bool { return true }},
		focusFn:      func(t *textarea.Model) tea.Cmd { return t.Focus() },
		focusReturns: true,
		blurFn:       func(t *textarea.Model) { t.Blur() },
		focusedFn:    func(t *textarea.Model) bool { return t.Focused() },
		focusSrc:     [3]string{"\x00.Focus()", "\x00.Blur()", "\x00.Focused()"},
		keys:         &ownKeys[textarea.Model]{typ: "textarea.KeyMap", get: func(t *textarea.Model) any { return t.KeyMap }, fresh: textarea.New},
		sizeOn:       func(*box) (bool, bool) { return true, true },
		sizeOps: func(_ Props, width, height dim) []op[textarea.Model] {
			var out []op[textarea.Model]
			if width.ok {
				n := width.n
				out = append(out, op[textarea.Model]{code: "\x00.SetWidth(" + width.code + ")", apply: func(t *textarea.Model) { t.SetWidth(n) }})
			}
			if height.ok {
				n := height.n
				out = append(out, op[textarea.Model]{code: "\x00.SetHeight(" + height.code + ")", apply: func(t *textarea.Model) { t.SetHeight(n) }})
			}
			return out
		},
		view: func(*Leaf) (string, func(*textarea.Model) string) {
			return "\x00.View()", func(t *textarea.Model) string { return t.View() }
		},
	}
	r.Register(&Kind{
		Name: "textarea", Label: "Text area", Category: "Input", Icon: "¶", Palette: true, Word: "editor",
		Description: "A multi-line text editor (bubbles/textarea). It takes typed text when it has the keyboard.",
		Props: group([]PropSpec{
			{Name: "value", Label: "Value", Type: TypeText, Group: "Content", Default: "", Help: "The text it starts with."},
			{Name: "placeholder", Label: "Placeholder", Type: TypeString, Group: "Content", Default: "Write something"},
			{Name: "prompt", Label: "Prompt", Type: TypeString, Group: "Content", Default: "┃ "},
			{Name: "lineNumbers", Label: "Line numbers", Type: TypeBool, Group: "Content", Default: true},
			{Name: "charLimit", Label: "Max length", Type: TypeInt, Group: "Content", Default: 0.0, Min: intp(0), Max: intp(100000),
				Help: "The most characters it takes; 0 is no limit."},
			colorProp("textColor", "Text", "Empty keeps the Bubbles default."),
			colorProp("placeholderColor", "Placeholder", "Empty keeps the Bubbles default."),
			colorProp("promptColor", "Prompt", "Empty keeps the Bubbles default."),
			colorProp("lineNumberColor", "Line numbers", "Empty keeps the Bubbles default."),
		}, cursorProps, focusProps(true), []PropSpec{widthProp(Fill), heightProp(map[string]any{"mode": Fixed, "value": 6.0})},
			spacingProps, borderProps, colorProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/textarea", Type: "textarea.Model", Focusable: true, Text: true, impl: w},
	})
}

// textareaWidth is the width textarea.New gives a text area.
const textareaWidth = 40

func textAreaSetup(p Props) []op[textarea.Model] {
	type T = textarea.Model
	ops := []op[T]{{code: "textarea.New()", apply: func(t *T) { *t = textarea.New() }}}
	reflow := false
	if v := p.String("prompt"); v != "┃ " {
		ops = append(ops, opf(func(t *T) { t.Prompt = v }, "\x00.Prompt = %s", strconv.Quote(v)))
		reflow = true
	}
	if !p.Bool("lineNumbers") {
		ops = append(ops, opf(func(t *T) { t.ShowLineNumbers = false }, "\x00.ShowLineNumbers = false"))
		reflow = true
	}
	if reflow {
		// The text area measures its prompt and line numbers in SetWidth.
		ops = append(ops, opf(func(t *T) { t.SetWidth(textareaWidth) }, "\x00.SetWidth(%d)", textareaWidth))
	}
	if v := p.String("placeholder"); v != "" {
		ops = append(ops, opf(func(t *T) { t.Placeholder = v }, "\x00.Placeholder = %s", strconv.Quote(v)))
	}
	if n := p.Int("charLimit"); n > 0 {
		ops = append(ops, opf(func(t *T) { t.CharLimit = n }, "\x00.CharLimit = %d", n))
	}
	type S = textarea.Styles
	field := func(path string, get func(*S) *lipgloss.Style) styleField[S] { return styleField[S]{path, get} }
	both := func(name string, get func(*textarea.StyleState) *lipgloss.Style) []styleField[S] {
		return []styleField[S]{
			field("Focused."+name, func(s *S) *lipgloss.Style { return get(&s.Focused) }),
			field("Blurred."+name, func(s *S) *lipgloss.Style { return get(&s.Blurred) }),
		}
	}
	// On a background, every part of the text area carries it (see behind).
	sops := behind(textarea.DefaultDarkStyles(), p.bg, "s.")
	sops = append(sops, fg(both("Text", func(s *textarea.StyleState) *lipgloss.Style { return &s.Text }), p.String("textColor"), false)...)
	sops = append(sops, fg(both("Placeholder", func(s *textarea.StyleState) *lipgloss.Style { return &s.Placeholder }), p.String("placeholderColor"), false)...)
	sops = append(sops, fg(both("Prompt", func(s *textarea.StyleState) *lipgloss.Style { return &s.Prompt }), p.String("promptColor"), false)...)
	sops = append(sops, fg(both("LineNumber", func(s *textarea.StyleState) *lipgloss.Style { return &s.LineNumber }), p.String("lineNumberColor"), false)...)
	sops = append(sops, cursorOps[S](p, func(s *S) *textarea.CursorStyle { return &s.Cursor })...)
	ops = append(ops, stylesOp(
		"textarea.DefaultDarkStyles()", textarea.DefaultDarkStyles, sops,
		"%s.SetStyles(s)", func(t *T, s S) { t.SetStyles(s) })...)
	if v := p.String("value"); v != "" {
		ops = append(ops, opf(func(t *T) { t.SetValue(v) }, "\x00.SetValue(%s)", strconv.Quote(v)))
	}
	return ops
}

// ----- spinner -----

var spinners = []struct {
	name, label, code string
	s                 spinner.Spinner
}{
	{"line", "Line |", "spinner.Line", spinner.Line},
	{"dot", "Dot ⣾", "spinner.Dot", spinner.Dot},
	{"miniDot", "Mini dot ⠋", "spinner.MiniDot", spinner.MiniDot},
	{"jump", "Jump ⢄", "spinner.Jump", spinner.Jump},
	{"pulse", "Pulse █", "spinner.Pulse", spinner.Pulse},
	{"points", "Points ∙∙∙", "spinner.Points", spinner.Points},
	{"globe", "Globe 🌍", "spinner.Globe", spinner.Globe},
	{"moon", "Moon 🌑", "spinner.Moon", spinner.Moon},
	{"monkey", "Monkey 🙈", "spinner.Monkey", spinner.Monkey},
	{"meter", "Meter ▱▱▱", "spinner.Meter", spinner.Meter},
	{"hamburger", "Hamburger ☱", "spinner.Hamburger", spinner.Hamburger},
	{"ellipsis", "Ellipsis …", "spinner.Ellipsis", spinner.Ellipsis},
}

func spinnerOf(name string) (string, spinner.Spinner) {
	for _, s := range spinners {
		if s.name == name {
			return s.code, s.s
		}
	}
	return spinners[0].code, spinners[0].s
}

func registerSpinner(r *Registry) {
	var options []Option
	for _, s := range spinners {
		options = append(options, Option{s.name, s.label})
	}
	w := &widgetOf[spinner.Model]{
		// Its ticks carry its ID.
		selfAddressed: true,
		setupOps: func(p Props) []op[spinner.Model] {
			name := p.String("spinner")
			code, s := spinnerOf(name)
			if name == "line" {
				return []op[spinner.Model]{{code: "spinner.New()", apply: func(t *spinner.Model) { *t = spinner.New() }}}
			}
			return []op[spinner.Model]{{
				code:  "spinner.New(spinner.WithSpinner(" + code + "))",
				apply: func(t *spinner.Model) { *t = spinner.New(spinner.WithSpinner(s)) },
			}}
		},
		init: func(Props) *cmdOp[spinner.Model] {
			return &cmdOp[spinner.Model]{code: "\x00.Tick", run: func(t *spinner.Model) tea.Cmd { return t.Tick }}
		},
		update: func(t *spinner.Model, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		// Its next frame comes after its spinner's FPS (a duration).
		wait: func(t *spinner.Model) time.Duration { return t.Spinner.FPS },
		view: func(*Leaf) (string, func(*spinner.Model) string) {
			return "\x00.View()", func(t *spinner.Model) string { return t.View() }
		},
	}
	r.Register(&Kind{
		Name: "spinner", Label: "Spinner", Category: "Status", Icon: "◌", Palette: true, Word: "spinner",
		Description: "An activity indicator (bubbles/spinner). Its text color is the spinner's color.",
		Props: group([]PropSpec{
			{Name: "spinner", Label: "Spinner", Type: TypeEnum, Group: "Content", Default: "dot", Options: options},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/spinner", Type: "spinner.Model", impl: w},
	})
}

// ----- progress -----

// progressFrame is how long a progress bar waits for its next frame while
// it moves: Bubbles' progress package animates at 60 frames a second.
const progressFrame = time.Second / 60

// percentValue is the value of the progress verbs: a percent.
var percentValue = &VerbValue{Unit: "%", Min: 0, Max: 100, Default: 10}

// percentVerb is a progress verb that takes a percent: method is SetPercent,
// IncrPercent or DecrPercent, and fn calls it.
func percentVerb(name, label, help, method string, fn func(t *progress.Model, f float64) tea.Cmd) *verbImpl {
	frac := func(b *doc.Binding) float64 {
		if b.Value == nil {
			return 0
		}
		return float64(*b.Value) / 100
	}
	return &verbImpl{
		spec: VerbSpec{Name: name, Label: label, Help: help, Value: percentValue},
		code: func(_ Props, b *doc.Binding) ([]string, string) {
			return nil, fieldTok + "." + method + "(" + strconv.FormatFloat(frac(b), 'g', -1, 64) + ")"
		},
		run: func(w live, _ Props, b *doc.Binding) tea.Cmd { return fn(valueOf[progress.Model](w), frac(b)) },
	}
}

func registerProgress(r *Registry) {
	type T = progress.Model
	w := &widgetOf[T]{
		// Its frames carry its ID.
		selfAddressed: true,
		setupOps:      progressSetup,
		sizeOn:        func(*box) (bool, bool) { return true, false },
		sizeOps: func(_ Props, width, _ dim) []op[T] {
			if !width.ok {
				return nil
			}
			n := width.n
			return []op[T]{{code: "\x00.SetWidth(" + width.code + ")", apply: func(t *T) { t.SetWidth(n) }}}
		},
		update: func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		wait:   func(*T) time.Duration { return progressFrame },
		// The bar shows where its spring is (View); the canvas shows the
		// design at rest, the percent it is set to.
		view: func(l *Leaf) (string, func(*T) string) {
			return "\x00.View()", func(t *T) string {
				if l.designed {
					return t.ViewAs(t.Percent())
				}
				return t.View()
			}
		},
		verbList: []*verbImpl{
			percentVerb("set", "Set to", "Moves the bar to a percent, with its spring.", "SetPercent",
				func(t *T, f float64) tea.Cmd { return t.SetPercent(f) }),
			percentVerb("increase", "Increase by", "Moves the bar up by a percent, up to 100%.", "IncrPercent",
				func(t *T, f float64) tea.Cmd { return t.IncrPercent(f) }),
			percentVerb("decrease", "Decrease by", "Moves the bar down by a percent, down to 0%.", "DecrPercent",
				func(t *T, f float64) tea.Cmd { return t.DecrPercent(f) }),
		},
		moves: &movesOp[T]{
			code: "\x00.IsAnimating()",
			fn:   func(t *T) bool { return t.IsAnimating() },
			// SetPercent to the percent it moves to starts its frames again,
			// from where it is.
			resume:     "\x00.SetPercent(\x00.Percent())",
			resumeFunc: func(t *T) tea.Cmd { return t.SetPercent(t.Percent()) },
		},
	}
	r.Register(&Kind{
		Name: "progress", Label: "Progress", Category: "Status", Icon: "▰", Palette: true, Word: "bar",
		Description: "A progress bar (bubbles/progress) that moves to its percent with its own spring. A binding sets it, or moves it up or down; your code calls SetPercent.",
		Props: group([]PropSpec{
			{Name: "percent", Label: "Percent", Type: TypeInt, Group: "Content", Default: 40.0, Min: intp(0), Max: intp(100),
				Help: "Where it is set at start: it fills to it as its screen first shows."},
			{Name: "showPercent", Label: "Show percent", Type: TypeBool, Group: "Content", Default: true},
			{Name: "fill", Label: "Fill", Type: TypeEnum, Group: "Content", Default: "block",
				Options: []Option{{"block", "Block █"}, {"half", "Half block ▌"}}},
			colorProp("barColor", "Bar", "Empty keeps the Bubbles default."),
			colorProp("barColor2", "Gradient to", "A second color blends the bar from the first one to it."),
			colorProp("emptyColor", "Empty", "Empty keeps the Bubbles default."),
		}, []PropSpec{widthProp(Fill)}, spacingProps, borderProps, colorProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/progress", Type: "progress.Model", impl: w},
	})
}

func progressSetup(p Props) []op[progress.Model] {
	type T = progress.Model
	var codes []string
	var opts []progress.Option
	if c, c2 := p.String("barColor"), p.String("barColor2"); c2 != "" {
		from := c
		if from == "" {
			from = "#7571F9" // the Bubbles default
		}
		codes = append(codes, "progress.WithColors("+colorCode(from)+", "+colorCode(c2)+")")
		opts = append(opts, progress.WithColors(lipgloss.Color(from), lipgloss.Color(c2)))
	} else if c != "" {
		codes = append(codes, "progress.WithColors("+colorCode(c)+")")
		opts = append(opts, progress.WithColors(lipgloss.Color(c)))
	}
	if p.String("fill") == "half" {
		codes = append(codes, "progress.WithFillCharacters(progress.DefaultFullCharHalfBlock, progress.DefaultEmptyCharBlock)")
		opts = append(opts, progress.WithFillCharacters(progress.DefaultFullCharHalfBlock, progress.DefaultEmptyCharBlock))
	}
	if !p.Bool("showPercent") {
		codes = append(codes, "progress.WithoutPercentage()")
		opts = append(opts, progress.WithoutPercentage())
	}

	ops := []op[T]{{code: "progress.New(" + strings.Join(codes, ", ") + ")", apply: func(t *T) { *t = progress.New(opts...) }}}
	if c := p.String("emptyColor"); c != "" {
		ops = append(ops, opf(func(t *T) { t.EmptyColor = lipgloss.Color(c) }, "\x00.EmptyColor = %s", colorCode(c)))
	}
	if n := p.Int("percent"); n > 0 {
		// It moves there once its screen shows (see shown).
		f := float64(n) / 100
		ops = append(ops, opf(func(t *T) { t.SetPercent(f) }, "\x00.SetPercent(%s)", strconv.FormatFloat(f, 'g', -1, 64)))
	}
	return ops
}

// ----- help -----

func registerHelp(r *Registry) {
	w := &widgetOf[help.Model]{
		// It gives no commands.
		selfAddressed: true,
		setupOps:      helpSetup,
		sizeOn:        func(*box) (bool, bool) { return true, false },
		sizeOps: func(_ Props, width, _ dim) []op[help.Model] {
			if !width.ok {
				return nil
			}
			n := width.n
			return []op[help.Model]{{code: "\x00.SetWidth(" + width.code + ")", apply: func(t *help.Model) { t.SetWidth(n) }}}
		},
		view: func(l *Leaf) (string, func(*help.Model) string) {
			return "\x00.View(" + l.keys.code + ")", func(t *help.Model) string { return t.View(l.keys.runtime) }
		},
	}
	r.Register(&Kind{
		Name: "help", Label: "Help", Category: "Status", Icon: "?", Palette: true, Word: "help",
		Description: "The key bindings of the screen, then the app's (bubbles/help). In a component it shows the app's.",
		Props: group([]PropSpec{
			{Name: "full", Label: "Full help", Type: TypeBool, Group: "Content", Default: false, Help: "Show the bindings in a column instead of one line."},
			{Name: "separator", Label: "Separator", Type: TypeString, Group: "Content", Default: " • "},
			colorProp("keyColor", "Keys", "Empty keeps the Bubbles default."),
			colorProp("descColor", "Descriptions", "Empty keeps the Bubbles default."),
			colorProp("separatorColor", "Separator", "Empty keeps the Bubbles default."),
		}, []PropSpec{widthProp(Hug)}, spacingProps, borderProps, colorProps, overlayProps),
		CreateIn: fillInColumn,
		Widget:   &Widget{Package: "charm.land/bubbles/v2/help", Type: "help.Model", impl: w},
	})
}

func helpSetup(p Props) []op[help.Model] {
	type T = help.Model
	ops := []op[T]{{code: "help.New()", apply: func(t *T) { *t = help.New() }}}
	if p.Bool("full") {
		ops = append(ops, opf(func(t *T) { t.ShowAll = true }, "\x00.ShowAll = true"))
	}
	if v := p.String("separator"); v != " • " {
		ops = append(ops, opf(func(t *T) { t.ShortSeparator = v }, "\x00.ShortSeparator = %s", strconv.Quote(v)))
	}
	set := func(c string, fields ...string) {
		if c == "" {
			return
		}
		for _, f := range fields {
			ops = append(ops, opf(func(t *T) {
				st := helpStyle(&t.Styles, f)
				*st = st.Foreground(lipgloss.Color(c))
			}, "\x00.Styles.%[1]s = \x00.Styles.%[1]s.Foreground(%[2]s)", f, colorCode(c)))
		}
	}
	// On a background, the keys and their descriptions carry it (see
	// behind).
	ops = append(ops, onField(behind(help.New().Styles, p.bg, fieldTok+".Styles."), func(t *T) *help.Styles { return &t.Styles })...)
	set(p.String("keyColor"), "ShortKey", "FullKey")
	set(p.String("descColor"), "ShortDesc", "FullDesc")
	set(p.String("separatorColor"), "ShortSeparator", "FullSeparator", "Ellipsis")
	return ops
}

func helpStyle(s *help.Styles, name string) *lipgloss.Style {
	switch name {
	case "ShortKey":
		return &s.ShortKey
	case "FullKey":
		return &s.FullKey
	case "ShortDesc":
		return &s.ShortDesc
	case "FullDesc":
		return &s.FullDesc
	case "ShortSeparator":
		return &s.ShortSeparator
	case "FullSeparator":
		return &s.FullSeparator
	}
	return &s.Ellipsis
}

// ----- viewport -----

func registerViewport(r *Registry) {
	type T = viewport.Model
	w := &widgetOf[T]{
		// It gives no commands.
		selfAddressed: true,
		setupOps: func(Props) []op[T] {
			return []op[T]{{code: "viewport.New()", apply: func(t *T) { *t = viewport.New() }}}
		},
		update: func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		scroll: &wheelOf[T]{native: true},
		keys:   &ownKeys[T]{typ: "viewport.KeyMap", get: func(t *T) any { return t.KeyMap }, fresh: func() T { return viewport.New() }},
		// The layout sizes it whatever its box does: hugging, it takes the
		// size of its content.
		always: true,
		sizeOps: func(_ Props, width, height dim) []op[T] {
			wc, hc := "lipgloss.Width(\x00.GetContent())", "lipgloss.Height(\x00.GetContent())"
			if width.ok {
				wc = width.code
			}
			if height.ok {
				hc = height.code
			}
			return []op[T]{
				{code: "\x00.SetWidth(" + wc + ")", apply: func(t *T) { t.SetWidth(viewportSize(width, lipgloss.Width(t.GetContent()))) }},
				{code: "\x00.SetHeight(" + hc + ")", apply: func(t *T) { t.SetHeight(viewportSize(height, lipgloss.Height(t.GetContent()))) }},
			}
		},
		view: func(*Leaf) (string, func(*T) string) {
			return "\x00.View()", func(t *T) string { return t.View() }
		},
	}
	r.Register(&Kind{
		Name: "viewport", Label: "Viewport", Category: "Data", Icon: "⇕", Palette: true, Container: true, Word: "scroller",
		Description: "A scrolling area (bubbles/viewport). Its blocks are the content it starts with, laid out at its width; it scrolls with the arrow and page keys when it has the keyboard.",
		Props: group([]PropSpec{
			{Name: "gap", Label: "Gap", Type: TypeInt, Group: "Layout", Default: 0.0, Min: intp(0), Max: intp(100), Help: "Lines between blocks."},
			widthProp(Fill), heightProp(map[string]any{"mode": Fill}),
			alignProps[0],
		}, focusProps(false), spacingProps, borderProps, colorProps, overlayProps),
		Layout: &Layout{
			Set:     func(l live, content string) { valueOf[T](l).SetContent(content) },
			Code:    "\x00.SetContent(\x01)",
			Get:     func(l live) string { return valueOf[T](l).GetContent() },
			GetCode: "\x00.GetContent()",
			Offset: func(l live) (int, int) {
				t := valueOf[T](l)
				return t.XOffset(), t.YOffset()
			},
		},
		Widget: &Widget{Package: "charm.land/bubbles/v2/viewport", Type: "viewport.Model", Focusable: true, impl: w},
	})
}

func viewportSize(d dim, content int) int {
	if d.ok {
		return d.n
	}
	return content
}
