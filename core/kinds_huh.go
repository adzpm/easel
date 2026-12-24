package core

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/adzpm/parfait/core/doc"
)

// Huh forms. A form is a widget whose children are its groups, and a
// group's children its fields: they are nodes of the layer tree, but they
// live inside huh.Form, not as widgets of the screen (Kind.Owns). The core
// builds the real form from them, and the export writes the same builder
// chain: each call is one value with its Go and its run-time twin (fcall),
// so the two cannot set a form up differently.
//
// The export gives each form a small type of its own, the way Huh's
// documentation embeds a form in a model: the *huh.Form, the key map it
// reads and a pointer to a struct of its values, which the fields write
// (Value(&values.Email)). The constructor makes all three, so a component
// placed twice has two forms with two sets of values, and nothing is
// package-level state.

// huhPkg is the import path of Huh.
const huhPkg = "charm.land/huh/v2"

// Limits of forms.
const (
	maxFormOptions = 200
	maxFormLines   = 100
)

// formState is a running form: what the generated form type holds.
type formState struct {
	form   *huh.Form
	keys   *huh.KeyMap
	values []any // each field's value cell, by field node ID order
	// pickers are the file pickers inside the form's file picker fields,
	// by field: the core gives them the sample files where they would read
	// the disk (see huhPicker).
	pickers map[huh.Field]*filepicker.Model
	// groupOf is the group of each field, by its place in the form.
	groupOf map[huh.Field]int
	plan    *formPlan
	files   sampleFS
	// blurred: the screen's keyboard is elsewhere, and the focused field is
	// blurred (see keepBlurred).
	blurred bool
	// touched: a key or a paste reached it since it started (see
	// startsAgain).
	touched bool
	hold    *formHold
	// sized, width and height are the size the layout gave it (see setSize).
	sized         bool
	width, height int
}

// startsAgain reports whether "Start again" makes a new form: always from a
// key, but from an event (the form's own completed or aborted, or another
// form's) only when a key or a paste reached the form since it started, or
// it has not ended. A form with nothing to fill in completes as it shows:
// started again on its completion, it would complete again at once, for
// ever, with no time passing and no input. The generated code does the
// same.
func startsAgain(t *formState, b *doc.Binding) bool {
	return b == nil || b.Event == nil || t.touched || t.form.State == huh.StateNormal
}

// setSize gives the form the size the layout gives it (-1: none on that
// axis), as the generated form's setSize does: Huh lays a group's fields out
// when the form takes a message, not when its size changes, so an empty
// message lays them out at the new size. A size the form has changes
// nothing.
func (t *formState) setSize(width, height int) {
	if t.sized && width == t.width && height == t.height {
		return
	}
	t.sized, t.width, t.height = true, width, height
	if width >= 0 {
		t.form.WithWidth(width)
	}
	if height >= 0 {
		t.form.WithHeight(height)
	}
	_, _ = t.form.Update(nil)
}

// keepBlurred blurs the focused field of a form that does not have the
// screen's keyboard, as the generated form's does: Huh focuses a field as
// it starts and as it moves on (a reply of its own arriving late), and only
// the form that has the keyboard may show a focused field.
func (t *formState) keepBlurred() {
	if t.blurred && t.form.State == huh.StateNormal {
		field := t.form.GetFocusedField()
		t.hold.on, t.hold.err = true, field.Error()
		field.Blur()
		t.hold.on = false
		// Huh draws a group again only when the form takes a message.
		_, _ = t.form.Update(nil)
	}
}

// fcall is one call of a Huh builder chain: its Go, as it follows the dot
// (`Title("Email")`), and the same call at run time.
type fcall[F any] struct {
	code  string
	apply func(f F, b *formBuild) F
}

// formBuild is what a run-time build of a form needs: the cells its fields
// write, and the sample files its file pickers read.
type formBuild struct {
	cells map[*doc.Node]any
	files sampleFS
	// pickers collects the file pickers inside the form.
	pickers map[huh.Field]*filepicker.Model
	hold    *formHold
}

// formHold keeps a field's check as it is while the form blurs the field,
// as the generated formHold does: Huh checks a field it blurs, and the
// keyboard going to another widget is not the user leaving the field, so
// blurring must change what is drawn only (see keepBlurred).
type formHold struct {
	on  bool
	err error
}

// held is a field's check under the form's hold: while the form blurs the
// field, it says what the field said before.
func held[T any](h *formHold, check func(T) error) func(T) error {
	return func(v T) error {
		if h.on {
			return h.err
		}
		return check(v)
	}
}

// addCheck adds a field's Validate call: its validator, under the form's
// hold.
func addCheck[F any, T any](c *chain[F], code string, validate func(F, func(T) error) F, run func(T) error) {
	c.addB("Validate("+declTok("formHold.held")+"(hold, "+code+"))", func(x F, b *formBuild) F { return validate(x, held(b.hold, run)) })
}

// fieldPlan is one field of a form: its builder chain and its value.
type fieldPlan struct {
	node  *doc.Node
	kind  *Kind
	ctor  string   // "huh.NewInput()"
	calls []string // the calls' Go, in order
	build func(b *formBuild) huh.Field
	value *valuePlan // nil for a note
	check *checkPlan // nil without checks
	word  string     // "input", for comments
	label string     // how comments name the field: `the input "Email"`
	typ   string     // the Go type of the field: "*huh.Input"
}

// valuePlan is a field's value in the form's values struct.
type valuePlan struct {
	name string // the struct field
	typ  string // string, bool or []string
	// init is the Go of the initial value in the struct literal, "" for the
	// zero value; cell makes the run-time cell with the same value.
	init string
	cell func() any
	// what says what the value holds, for the struct field's comment.
	what string
}

// checkPlan is a field's validator: a generated function that runs the
// checks the design chose, then leaves room for the developer's own.
type checkPlan struct {
	param string // its parameter: s, accepted, chosen
	typ   string
	// stmts are the checks' Go, each returning an error from the function;
	// run is the same at run time.
	stmts []string
	run   func(v any) error
	own   bool // the design asks for a place for the developer's checks
}

// groupPlan is one group of a form.
type groupPlan struct {
	node   *doc.Node
	fields []*fieldPlan
	calls  []string
	apply  []func(g *huh.Group) *huh.Group
}

// formPlan is a form as designed: what both the runtime and the export
// build.
type formPlan struct {
	node   *doc.Node
	groups []*groupPlan
	fields []*fieldPlan // every field, in order
	// keys are the statements that set up the key map, with the same at run
	// time.
	keys     []string
	keysRun  func(k *huh.KeyMap)
	calls    []string // the form's calls after huh.NewForm(...)
	apply    []func(f *huh.Form) *huh.Form
	hasPick  bool // a field is a file picker
	multi    bool // a field is a multi-select (see formDrops)
	abortKey string
	help     bool // the design shows the help line (see Blur)
	checks   bool // a field has a check (see formHold)
}

// abort keys a form can be given.
var formAbortKeys = []Option{{"none", "None"}, {"esc", "Esc"}, {"ctrl+c", "Ctrl+C"}}

var huhThemes = []struct {
	name, label, code string
	fn                func(bool) *huh.Styles
}{
	{"charm", "Charm", "huh.ThemeCharm", huh.ThemeCharm},
	{"dracula", "Dracula", "huh.ThemeDracula", huh.ThemeDracula},
	{"catppuccin", "Catppuccin", "huh.ThemeCatppuccin", huh.ThemeCatppuccin},
	{"base16", "Base 16", "huh.ThemeBase16", huh.ThemeBase16},
	{"base", "Base", "huh.ThemeBase", huh.ThemeBase},
}

func huhTheme(name string) (string, func(bool) *huh.Styles) {
	for _, t := range huhThemes {
		if t.name == name {
			return t.code, t.fn
		}
	}
	return huhThemes[0].code, huhThemes[0].fn
}

// Props of the fields.

func fieldText(def string) []PropSpec {
	return []PropSpec{
		{Name: "title", Label: "Title", Type: TypeString, Group: "Field", Default: def},
		{Name: "description", Label: "Description", Type: TypeText, Group: "Field", Default: ""},
	}
}

// textChecks are the checks of a field whose value is text.
var textChecks = []PropSpec{
	{Name: "required", Label: "Required", Type: TypeBool, Group: "Checks", Default: false, Help: "Huh's ValidateNotEmpty: the field cannot be left empty."},
	{Name: "minLength", Label: "Min length", Type: TypeInt, Group: "Checks", Default: 0.0, Min: intp(0), Max: intp(10000), Help: "Huh's ValidateMinLength, in characters; 0 is none."},
	{Name: "maxLength", Label: "Max length", Type: TypeInt, Group: "Checks", Default: 0.0, Min: intp(0), Max: intp(10000), Help: "Huh's ValidateMaxLength, in characters; 0 is none."},
}

var ownCheck = PropSpec{Name: "ownCheck", Label: "Own check", Type: TypeBool, Group: "Checks", Default: false,
	Help: "The export writes the field's validator with a place for your own checks, after the ones above."}

// optionFields are the fields of an option of a select or a multi-select.
var optionsProp = PropSpec{Name: "options", Label: "Options", Type: TypeList, Group: "Options", MaxItems: maxFormOptions, Item: "Option",
	Default: []any{},
	Fields: []PropSpec{
		{Name: "label", Label: "Label", Type: TypeString, Default: ""},
		{Name: "value", Label: "Value", Type: TypeString, Default: ""},
		{Name: "selected", Label: "Selected", Type: TypeBool, Default: false},
	},
	Help: "What the field shows (label) and what it gives your code (value). Selected options are chosen at start."}

func registerHuh(r *Registry) {
	registerForm(r)
	r.Register(&Kind{
		Name: "formgroup", Label: "Group", Category: "Input", Icon: "▤", Word: "group", NameProp: "title", Owns: true, Parents: []string{"form"},
		Description: "A page of a form (huh.NewGroup): its fields show together, and the form moves to the next group when they are done.",
		Props: []PropSpec{
			{Name: "title", Label: "Title", Type: TypeString, Group: "Group", Default: ""},
			{Name: "description", Label: "Description", Type: TypeText, Group: "Group", Default: ""},
		},
		Template: []Template{{Kind: "forminput"}},
	})
	part := []string{"formgroup"}
	r.Register(&Kind{
		Name: "forminput", Label: "Input", Category: "Input", Icon: "⌶", Word: "input", NameProp: "title", Parents: part,
		Description: "A one-line text field of a form (huh.NewInput).",
		Warn:        textWarnings,
		Props: group(fieldText("Input"), []PropSpec{
			{Name: "placeholder", Label: "Placeholder", Type: TypeString, Group: "Field", Default: ""},
			{Name: "value", Label: "Value", Type: TypeString, Group: "Field", Default: "", Help: "The text it starts with."},
			{Name: "prompt", Label: "Prompt", Type: TypeString, Group: "Field", Default: "> "},
			{Name: "charLimit", Label: "Char limit", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(10000), Help: "The most characters it takes; 0 is no limit."},
			{Name: "echo", Label: "Echo", Type: TypeEnum, Group: "Field", Default: "normal",
				Options: []Option{{"normal", "Text"}, {"password", "Password"}, {"none", "Hidden"}}},
			{Name: "inline", Label: "Inline", Type: TypeBool, Group: "Field", Default: false, Help: "The title and the input on one line."},
			{Name: "suggestions", Label: "Suggestions", Type: TypeList, Group: "Field", Default: []any{}, MaxItems: maxFormOptions, Item: "Suggestion",
				Fields: []PropSpec{{Name: "text", Label: "Suggestion", Type: TypeString, Default: ""}},
				Help:   "Completions offered as you type; ctrl+e accepts one."},
		}, textChecks, []PropSpec{ownCheck}),
	})
	r.Register(&Kind{
		Name: "formtext", Label: "Text", Category: "Input", Icon: "¶", Word: "text", NameProp: "title", Parents: part,
		Description: "A multi-line text field of a form (huh.NewText).",
		Warn:        textWarnings,
		Props: group(fieldText("Text"), []PropSpec{
			{Name: "placeholder", Label: "Placeholder", Type: TypeString, Group: "Field", Default: ""},
			{Name: "value", Label: "Value", Type: TypeText, Group: "Field", Default: "", Help: "The text it starts with."},
			{Name: "lines", Label: "Lines", Type: TypeInt, Group: "Field", Default: 5.0, Min: intp(1), Max: intp(maxFormLines)},
			{Name: "charLimit", Label: "Char limit", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(100000), Help: "The most characters it takes; 0 is no limit."},
			{Name: "lineNumbers", Label: "Line numbers", Type: TypeBool, Group: "Field", Default: false},
			// No external editor: see the ExternalEditor call below.
		}, textChecks, []PropSpec{ownCheck}),
	})
	r.Register(&Kind{
		Name: "formselect", Label: "Select", Category: "Input", Icon: "◉", Word: "choice", NameProp: "title", Parents: part,
		Description: "One option out of several (huh.NewSelect). / filters the options.",
		Warn:        optionWarnings(true),
		Props: group(fieldText("Select"), []PropSpec{optionsProp,
			{Name: "inline", Label: "Inline", Type: TypeBool, Group: "Field", Default: false, Help: "One option at a time, with ← and →."},
			{Name: "height", Label: "Height", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(maxFormLines), Help: "Lines of options it shows, scrolling the rest; 0 shows them all."},
			ownCheck,
		}),
		Template: nil,
	})
	r.Register(&Kind{
		Name: "formmultiselect", Label: "Multi-select", Category: "Input", Icon: "☑", Word: "choices", NameProp: "title", Parents: part,
		Description: "Any number of options (huh.NewMultiSelect). x or space toggles one.",
		Warn:        optionWarnings(false),
		Props: group(fieldText("Multi-select"), []PropSpec{optionsProp,
			{Name: "limit", Label: "Limit", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(maxFormOptions), Help: "The most options it takes; 0 is no limit."},
			{Name: "height", Label: "Height", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(maxFormLines), Help: "Lines of options it shows, scrolling the rest; 0 shows them all."},
			{Name: "filterable", Label: "Filter", Type: TypeBool, Group: "Field", Default: true, Help: "/ filters the options."},
			{Name: "minSelected", Label: "At least", Type: TypeInt, Group: "Checks", Default: 0.0, Min: intp(0), Max: intp(maxFormOptions), Help: "The fewest options it accepts; 0 is no check."},
			ownCheck,
		}),
	})
	r.Register(&Kind{
		Name: "formconfirm", Label: "Confirm", Category: "Input", Icon: "◐", Word: "confirm", NameProp: "title", Parents: part,
		Description: "A yes or no question (huh.NewConfirm).",
		Props: group(fieldText("Are you sure?"), []PropSpec{
			{Name: "affirmative", Label: "Yes label", Type: TypeString, Group: "Field", Default: "Yes"},
			{Name: "negative", Label: "No label", Type: TypeString, Group: "Field", Default: "No", Help: "Empty leaves only the yes button."},
			{Name: "value", Label: "Yes at start", Type: TypeBool, Group: "Field", Default: false},
			{Name: "inline", Label: "Inline", Type: TypeBool, Group: "Field", Default: false},
			{Name: "mustAccept", Label: "Must be yes", Type: TypeBool, Group: "Checks", Default: false, Help: "The form does not go on until the answer is yes (terms to accept)."},
			ownCheck,
		}),
	})
	r.Register(&Kind{
		Name: "formnote", Label: "Note", Category: "Input", Icon: "✎", Word: "note", NameProp: "title", Parents: part,
		Description: "Text between the fields (huh.NewNote); it takes no value.",
		Props: group(fieldText("Note"), []PropSpec{
			{Name: "next", Label: "Next button", Type: TypeBool, Group: "Field", Default: false},
			{Name: "nextLabel", Label: "Button label", Type: TypeString, Group: "Field", Default: "Next"},
			{Name: "height", Label: "Height", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(maxFormLines), Help: "Lines it takes; 0 is its own."},
		}),
	})
	r.Register(&Kind{
		Name: "formfilepicker", Label: "File picker", Category: "Input", Icon: "▸", Word: "file", NameProp: "title", Parents: part,
		Description: "A file to choose (huh.NewFilePicker). The program lists its directory; the canvas and Play list the sample files, as for the file picker widget.",
		Warn:        pickerWarnings,
		Props: group(fieldText("File"), []PropSpec{
			{Name: "directory", Label: "Directory", Type: TypeString, Group: "Field", Default: ".",
				Help: "Where the exported program starts, relative to the directory it runs in."},
			{Name: "files", Label: "Sample files", Type: TypeText, Group: "Field", Default: "",
				Help: "What the canvas and Play show in that directory: one per line, indented under its directory; a directory ends with /, a file may end with its size in bytes."},
			{Name: "allowedTypes", Label: "File types", Type: TypeString, Group: "Field", Default: "", Help: "Endings it lets you select, such as .go .md; empty allows every file."},
			{Name: "allowFiles", Label: "Select files", Type: TypeBool, Group: "Field", Default: true},
			{Name: "allowDirs", Label: "Select directories", Type: TypeBool, Group: "Field", Default: false},
			{Name: "showHidden", Label: "Hidden files", Type: TypeBool, Group: "Field", Default: false},
			{Name: "showPermissions", Label: "Permissions", Type: TypeBool, Group: "Field", Default: true},
			{Name: "showSize", Label: "Sizes", Type: TypeBool, Group: "Field", Default: false},
			{Name: "height", Label: "Height", Type: TypeInt, Group: "Field", Default: 0.0, Min: intp(0), Max: intp(maxFormLines), Help: "Lines the picker takes while open; 0 is Huh's own."},
			// No checks: Huh clears a file picker's error on every message, so
			// no check of it holds the form (charmbracelet/huh#859, fix proposed
			// in charmbracelet/huh#863). They come back once a release has the
			// fix; TestEveryCheckHoldsTheForm holds them to it.
		}),
		Create: map[string]any{"files": "docs/\n  guide.md 2048\n  notes.txt 512\nREADME.md 4100\ngo.mod 120"},
	})
}

// pickerWarnings are the drafts of a picker's directory and sample files
// (see the file picker widget).
func pickerWarnings(p Props) []PropWarning {
	var out []PropWarning
	if err := checkPickerDir(p.String("directory")); err != nil {
		out = append(out, PropWarning{Prop: "directory", Message: upperFirst(err.Error()) + ": the picker starts in the directory the program runs in."})
	}
	_, problems := parseSamples(p.String("files"))
	for _, m := range problems {
		out = append(out, PropWarning{Prop: "files", Message: m})
	}
	return out
}

// optionWarnings says what an option list does that Huh may not show as
// meant.
func optionWarnings(single bool) func(p Props) []PropWarning {
	return func(p Props) []PropWarning {
		var out []PropWarning
		opts := p.List("options")
		if len(opts) == 0 {
			out = append(out, PropWarning{Prop: "options", Message: "It has no options: there is nothing to choose."})
		}
		seen := map[string]bool{}
		selected, dup := 0, false
		for _, o := range opts {
			v, _ := o["value"].(string)
			if seen[v] && !dup {
				// One warning says it; the other options still count.
				out = append(out, PropWarning{Prop: "options", Message: fmt.Sprintf("Two options have the value %q: choosing either gives your code the same value.", v)})
				dup = true
			}
			seen[v] = true
			if s, _ := o["selected"].(bool); s {
				selected++
			}
		}
		if single && selected > 1 {
			out = append(out, PropWarning{Prop: "options", Message: "More than one option is selected: a select starts on the first of them."})
		}
		if single {
			return out
		}
		// Checks no choice can pass: the form could never go on.
		least, limit := p.Int("minSelected"), p.Int("limit")
		if least > len(opts) {
			out = append(out, PropWarning{Prop: "minSelected", Message: fmt.Sprintf("At least %d options, but it has %d: the form can never go on.", least, len(opts))})
		}
		if limit > 0 && least > limit {
			out = append(out, PropWarning{Prop: "minSelected", Message: fmt.Sprintf("At least %d options, but its limit takes %d: the form can never go on.", least, limit)})
		}
		return out
	}
}

// textWarnings are the checks of a text field that no text can pass: the
// form could never go on.
func textWarnings(p Props) []PropWarning {
	var out []PropWarning
	least, most, limit := p.Int("minLength"), p.Int("maxLength"), p.Int("charLimit")
	if most > 0 && least > most {
		out = append(out, PropWarning{Prop: "minLength", Message: fmt.Sprintf("At least %d characters and at most %d: no text passes both, so the form can never go on.", least, most)})
	}
	if limit > 0 && least > limit {
		out = append(out, PropWarning{Prop: "minLength", Message: fmt.Sprintf("At least %d characters, but it takes %d at most (its char limit): the form can never go on.", least, limit)})
	}
	return out
}

// The form.

func registerForm(r *Registry) {
	type T = formState
	w := &widgetOf[T]{
		setupOps: func(p Props) []op[T] {
			return []op[T]{{code: declTok(formKey(p.node, "ctor")) + "()", apply: func(t *T) { *t = newFormState(r, p, p.files) }}}
		},
		typeFor: func(p Props) string { return declTok(formKey(p.node, "type")) },
		init: func(Props) *cmdOp[T] {
			return &cmdOp[T]{code: "\x00.Init()", run: func(t *T) tea.Cmd {
				cmd := t.form.Init()
				t.keepBlurred()
				return cmd
			}}
		},
		focusFn: func(t *T) tea.Cmd {
			t.blurred = false
			if t.plan.help {
				t.form.WithShowHelp(true)
			}
			if t.form.State != huh.StateNormal {
				return nil
			}
			cmd := t.form.GetFocusedField().Focus()
			_, _ = t.form.Update(nil)
			return cmd
		},
		focusReturns: true,
		blurFn: func(t *T) {
			t.blurred = true
			if t.plan.help {
				t.form.WithShowHelp(false)
			}
			t.keepBlurred()
		},
		focusedAtStart: true,
		focusedFn:      func(t *T) bool { return !t.blurred },
		focusSrc:       [3]string{"\x00.Focus()", "\x00.Blur()", "!\x00.blurred"},
		update: func(t *T, msg tea.Msg) tea.Cmd {
			switch msg.(type) {
			case tea.KeyPressMsg, tea.PasteMsg:
				t.touched = true
			}
			if m, ok := msg.(pickerDirMsg); ok && m.err == nil {
				// The sample files a picker of the form read, as its readDirMsg
				// gives them; the form then takes the message like any other.
				// Huh passes a message to the fields of the group shown only
				// (the group of the focused field): a picker of another group
				// never gets its files.
				shown := t.groupOf[t.form.GetFocusedField()]
				for field, fp := range t.pickers {
					if fp == m.model && t.groupOf[field] == shown {
						setPickerFiles(fp, m.entries)
					}
				}
			}
			if t.plan.multi && formDrops(t.form, t.keys, msg) {
				return nil
			}
			quit := yieldQuit(t.form, t.keys, msg)
			field := t.form.GetFocusedField()
			form, cmd := t.form.Update(msg)
			t.keys.Quit.SetEnabled(quit)
			if f, ok := form.(*huh.Form); ok {
				t.form = f
			}
			// Huh focused another field (a move of its own arriving late).
			if t.form.GetFocusedField() != field {
				t.keepBlurred()
			}
			return cmd
		},
		keysWhen: &keyWhen[T]{
			code: declTok("formKeeps") + "(\x00.form, \x00.keys, msg)",
			fn:   func(t *T, k tea.KeyPressMsg) bool { return formKeeps(t.form, t.keys, k) },
		},
		sizeOn: func(*box) (bool, bool) { return true, true },
		always: true,
		sizeOps: func(_ Props, width, height dim) []op[T] {
			w, h, wc, hc := -1, -1, "-1", "-1"
			if width.ok {
				w, wc = width.n, width.code
			}
			if height.ok {
				h, hc = height.n, height.code
			}
			return []op[T]{{code: "\x00.setSize(" + wc + ", " + hc + ")", apply: func(t *T) { t.setSize(w, h) }}}
		},
		view: func(*Leaf) (string, func(*T) string) {
			return "\x00.form.View()", func(t *T) string { return t.form.View() }
		},
		evs: []*eventImpl{
			formEvent("completed", "Completed", "The last group's fields are done (enter on the last field).", huh.StateCompleted, "huh.StateCompleted"),
			formEvent("aborted", "Aborted", "The form's abort key was pressed while it had the keyboard.", huh.StateAborted, "huh.StateAborted"),
		},
		verbList: []*verbImpl{{
			spec: VerbSpec{Name: "reset", Label: "Start again", Help: "A new form as designed, its values at their initial ones, on its first group."},
			code: func(p Props, b *doc.Binding) ([]string, string) {
				again := []string{
					"// A new form as designed, blurred as this one is if the keyboard is",
					"// elsewhere.",
					"blurred := \x00.blurred",
					"\x00 = " + declTok(formKey(p.node, "ctor")) + "()",
					"if blurred {\n\t\x00.Blur()\n}",
				}
				if b == nil || b.Event == nil {
					return again, "\x00.Init()"
				}
				// See startsAgain.
				return append(append([]string{
					"// A form that completed (or was aborted) with no key or paste since it",
					"// started has nothing to fill in: it completes as it shows, and starting",
					"// it again from an event would start it again for ever.",
					"var startedAgain tea.Cmd",
					"if \x00.touched || \x00.form.State == huh.StateNormal {",
				}, again...), "startedAgain = \x00.Init()", "}"), "startedAgain"
			},
			run: func(l live, p Props, b *doc.Binding) tea.Cmd {
				t := valueOf[T](l)
				if !startsAgain(t, b) {
					return nil
				}
				blurred := t.blurred
				*t = newFormState(r, p, t.files)
				if blurred {
					l.blur()
				}
				cmd := t.form.Init()
				t.keepBlurred()
				return cmd
			},
		}},
		declsOf: func(p Props) []decl { return formDecls(r, p) },
		// "Start again" puts a new Huh form in its place.
		instanceOf: &instanceOp[T]{code: "\x00.form", fn: func(t *T) any { return t.form }},
	}
	r.Register(&Kind{
		Name: "form", Label: "Form", Category: "Input", Icon: "☷", Palette: true, Word: "form", Owns: true,
		Description: "A form made with Huh (huh.Form): groups of fields, shown one group at a time or side by side. It is one stop of the screen's focus order; inside it, Huh moves between the fields.",
		Props: group([]PropSpec{
			{Name: "theme", Label: "Theme", Type: TypeEnum, Group: "Form", Default: "charm", Options: func() []Option {
				var out []Option
				for _, t := range huhThemes {
					out = append(out, Option{t.name, t.label})
				}
				return out
			}()},
			{Name: "dark", Label: "Dark variant", Type: TypeBool, Group: "Form", Default: true, Help: "Huh's themes come in a light and a dark variant; the form keeps this one whatever the terminal."},
			{Name: "layout", Label: "Layout", Type: TypeEnum, Group: "Form", Default: "default",
				Options: []Option{{"default", "One group at a time"}, {"stack", "Stack"}, {"columns", "Columns"}, {"grid", "Grid"}}},
			{Name: "columns", Label: "Columns", Type: TypeInt, Group: "Form", Default: 2.0, Min: intp(1), Max: intp(10), Help: "Groups side by side.",
				When: &PropWhen{Prop: "layout", Values: []string{"columns", "grid"}}},
			{Name: "rows", Label: "Rows", Type: TypeInt, Group: "Form", Default: 2.0, Min: intp(1), Max: intp(10), Help: "Rows of groups.",
				When: &PropWhen{Prop: "layout", Values: []string{"grid"}}},
			{Name: "showHelp", Label: "Help", Type: TypeBool, Group: "Form", Default: true, Help: "The keys of the field under the form."},
			{Name: "showErrors", Label: "Errors", Type: TypeBool, Group: "Form", Default: true, Help: "What a check says when it fails."},
			{Name: "abortKey", Label: "Abort key", Type: TypeEnum, Group: "Form", Default: "none", Options: formAbortKeys,
				Help: "The key that aborts the form while it has the keyboard (its \"Form aborted\" event). None turns Huh's own (ctrl+c) off: the app's bindings decide when to quit."},
		}, focusProps(false), []PropSpec{
			{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Fill}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug keeps Huh's own width (80 cells), fixed is a number of cells, fill takes the space the container leaves."},
			{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Hug}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug keeps each group's own height, fixed is a number of lines, fill takes the space the container leaves."},
		}, spacingProps, borderProps, colorProps, overlayProps),
		Template: []Template{{Kind: "formgroup", Children: []Template{{Kind: "forminput", Props: map[string]any{"title": "Name"}}}}},
		// For the editor's hints: typed text and every key a field may keep;
		// tab and shift+tab reach the bindings at the ends of the form.
		Widget: &Widget{Package: huhPkg, Type: "huh.Form", Focusable: true, Text: true, Keys: formKeysDefault(), impl: w},
	})
}

// claimsKey reports whether a form of the node keeps a key it does not get
// from its fields: its abort key (see analysis.claimsQuit).
func (w *widgetOf[T]) claimsKey(p Props, k string) bool {
	return p.kind.Name == "form" && p.String("abortKey") == k
}

// formEvent is a form's event: its state changed to the given one.
func formEvent(name, label, help string, state huh.FormState, code string) *eventImpl {
	return &eventImpl{
		spec:    EventSpec{Name: name, Label: label, Help: help, Value: "the form's values"},
		trigger: onEdge, param: "values",
		paramOf: func(p Props) string { return declTok(formKey(p.node, "values")) },
		argCode: "*\x00.values",
		state:   func(l live) int { return int(valueOf[formState](l).form.State) },
		// The state of the field holds its form, which the update changes in
		// place: read it before and after.
		stateCode: "\x00.form.State",
		edge:      func(before, after int) bool { return before != after && after == int(state) },
		edgeCode: func(before, after string) string {
			return before + " != " + code + " && " + after + " == " + code
		},
	}
}

// formKey is the key of a declaration of a form node.
func formKey(n *doc.Node, what string) string { return "form." + what + ":" + n.ID }

// newFormState builds a form at run time. files are the sample files its
// file pickers read; nil keeps those of a form built before.
func newFormState(reg *Registry, p Props, files sampleFS) formState {
	plan := planForm(reg, p)
	b := &formBuild{cells: map[*doc.Node]any{}, files: files, pickers: map[huh.Field]*filepicker.Model{}, hold: &formHold{}}
	var values []any
	for _, f := range plan.fields {
		if f.value != nil {
			c := f.value.cell()
			b.cells[f.node] = c
			values = append(values, c)
		}
	}
	keys := huh.NewDefaultKeyMap()
	plan.keysRun(keys)
	var groups []*huh.Group
	groupOf := map[huh.Field]int{}
	for gi, g := range plan.groups {
		var fields []huh.Field
		for _, f := range g.fields {
			field := f.build(b)
			groupOf[field] = gi
			fields = append(fields, field)
		}
		grp := huh.NewGroup(fields...)
		for _, a := range g.apply {
			grp = a(grp)
		}
		groups = append(groups, grp)
	}
	form := huh.NewForm(groups...).WithKeyMap(keys)
	for _, a := range plan.apply {
		form = a(form)
	}
	return formState{form: form, keys: keys, values: values, pickers: b.pickers, groupOf: groupOf, plan: plan, files: files, hold: b.hold}
}

// pickerField is a Huh file picker field as the core builds it: the
// commands it gives that would read a directory read the sample files
// instead (see readSamples), for its own picker. Huh asks a field for them
// when it focuses it (in any group, as groups start) and as it moves
// through directories; the wrapper sees every one, so each read goes to the
// picker that asked.
type pickerField struct {
	*huh.FilePicker
	fp *filepicker.Model
}

func (p *pickerField) Focus() tea.Cmd { return redirect(p.FilePicker.Focus(), p.fp) }

func (p *pickerField) Init() tea.Cmd { return redirect(p.FilePicker.Init(), p.fp) }

func (p *pickerField) Update(msg tea.Msg) (huh.Model, tea.Cmd) {
	_, cmd := p.FilePicker.Update(msg)
	return p, redirect(cmd, p.fp)
}

// redirect replaces the directory reads of cmd, in batches and sequences
// too, by reads of the sample files for the picker fp.
func redirect(cmd tea.Cmd, fp *filepicker.Model) tea.Cmd {
	if cmd == nil {
		return nil
	}
	switch classify(cmd) {
	case cmdDir:
		if fp == nil {
			return cmd
		}
		return readSamples(fp, fp.CurrentDirectory, fp.ShowHidden)
	case cmdRun:
		return (&dirRedirect{cmd: cmd, fp: fp}).run
	}
	return cmd
}

// dirRedirect runs a command and redirects the reads in the batch or
// sequence it gives (see redirect).
type dirRedirect struct {
	cmd tea.Cmd
	fp  *filepicker.Model
}

func (d *dirRedirect) run() tea.Msg {
	msg := d.cmd()
	if cmds, ok := cmdSlice(msg); ok {
		v := reflect.ValueOf(msg)
		out := reflect.MakeSlice(v.Type(), len(cmds), len(cmds))
		for i, c := range cmds {
			out.Index(i).Set(reflect.ValueOf(redirect(c, d.fp)))
		}
		return out.Interface()
	}
	return msg
}

// huhPicker returns the Bubbles file picker inside a Huh file picker field:
// Huh keeps it unexported, and reads the disk with it when the field is
// built (CurrentDirectory) and when it opens.
func huhPicker(f *huh.FilePicker) *filepicker.Model {
	v := reflect.ValueOf(f).Elem().FieldByName("picker")
	return (*filepicker.Model)(unsafe.Pointer(v.UnsafeAddr()))
}

// readNow gives a picker the sample files of a directory, as the read Huh
// makes when it builds a file picker field: it reads the disk at once, and
// the program finds the files of the directory it runs in.
func readNow(fp *filepicker.Model, files sampleFS, dir string) {
	if files == nil {
		return
	}
	if m, ok := files.answer(readRequest{model: fp, dir: dir, hidden: fp.ShowHidden}).(pickerDirMsg); ok && m.err == nil {
		setPickerFiles(fp, m.entries)
	}
}

// The plan: what both sides build.

// planForm works out a form's groups and fields.
func planForm(reg *Registry, p Props) *formPlan {
	plan := &formPlan{node: p.node}
	names := map[string]bool{}
	for _, gn := range p.node.Children {
		gk := reg.Kind(gn.Kind)
		if gk == nil || gn.Kind != "formgroup" {
			continue
		}
		gp := props{node: gn, kind: gk}
		g := &groupPlan{node: gn}
		for _, fn := range gn.Children {
			fk := reg.Kind(fn.Kind)
			if fk == nil {
				continue
			}
			f := planField(props{node: fn, kind: fk}, names)
			if f == nil {
				continue
			}
			plan.hasPick = plan.hasPick || fn.Kind == "formfilepicker"
			plan.multi = plan.multi || fn.Kind == "formmultiselect"
			plan.checks = plan.checks || f.check != nil
			g.fields = append(g.fields, f)
			plan.fields = append(plan.fields, f)
		}
		if t := gp.String("title"); t != "" {
			g.calls = append(g.calls, "Title("+strconv.Quote(t)+")")
			g.apply = append(g.apply, func(x *huh.Group) *huh.Group { return x.Title(t) })
		}
		if d := gp.String("description"); d != "" {
			g.calls = append(g.calls, "Description("+strconv.Quote(d)+")")
			g.apply = append(g.apply, func(x *huh.Group) *huh.Group { return x.Description(d) })
		}
		plan.groups = append(plan.groups, g)
	}
	// The key map: Huh's, with its quit key as the design says.
	switch k := p.String("abortKey"); k {
	case "none":
		plan.keys = []string{
			"// Huh's quit key (ctrl+c) would end the form behind the app's back: the",
			"// app's bindings decide when to quit, so it is off.",
			"keys.Quit.SetEnabled(false)",
		}
		plan.keysRun = func(km *huh.KeyMap) { km.Quit.SetEnabled(false) }
	case "ctrl+c":
		plan.abortKey = k
		plan.keys = []string{"// ctrl+c, Huh's quit key, aborts the form while it has the keyboard."}
		plan.keysRun = func(*huh.KeyMap) {}
	default:
		plan.abortKey = k
		plan.keys = []string{
			"// " + k + " aborts the form while it has the keyboard, in place of Huh's ctrl+c.",
			"keys.Quit = key.NewBinding(key.WithKeys(" + strconv.Quote(k) + "))",
		}
		plan.keysRun = func(km *huh.KeyMap) { km.Quit = key.NewBinding(key.WithKeys(k)) }
	}
	code, fn := huhTheme(p.String("theme"))
	dark := p.Bool("dark")
	// The theme made once (see formTheme in codegen_form.go).
	plan.calls = append(plan.calls, fmt.Sprintf("WithTheme(%s(%s(%t)))", declTok("formTheme"), code, dark))
	plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form {
		styles := fn(dark)
		return f.WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return styles }))
	})
	cols, rows := p.Int("columns"), p.Int("rows")
	switch p.String("layout") {
	case "stack":
		plan.calls = append(plan.calls, "WithLayout(huh.LayoutStack)")
		plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form { return f.WithLayout(huh.LayoutStack) })
	case "columns":
		plan.calls = append(plan.calls, fmt.Sprintf("WithLayout(huh.LayoutColumns(%d))", cols))
		plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form { return f.WithLayout(huh.LayoutColumns(cols)) })
	case "grid":
		plan.calls = append(plan.calls, fmt.Sprintf("WithLayout(huh.LayoutGrid(%d, %d))", rows, cols))
		plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form { return f.WithLayout(huh.LayoutGrid(rows, cols)) })
	}
	plan.help = p.Bool("showHelp")
	if !p.Bool("showHelp") {
		plan.calls = append(plan.calls, "WithShowHelp(false)")
		plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form { return f.WithShowHelp(false) })
	}
	if !p.Bool("showErrors") {
		plan.calls = append(plan.calls, "WithShowErrors(false)")
		plan.apply = append(plan.apply, func(f *huh.Form) *huh.Form { return f.WithShowErrors(false) })
	}
	return plan
}

// chain is a Huh builder chain of a field of type F.
type chain[F any] struct {
	calls []fcall[F]
}

func (c *chain[F]) add(code string, apply func(F) F) {
	c.calls = append(c.calls, fcall[F]{code: code, apply: func(f F, _ *formBuild) F { return apply(f) }})
}

func (c *chain[F]) addB(code string, apply func(F, *formBuild) F) {
	c.calls = append(c.calls, fcall[F]{code: code, apply: apply})
}

func (c *chain[F]) codes() []string {
	out := make([]string, len(c.calls))
	for i, k := range c.calls {
		out[i] = k.code
	}
	return out
}

func (c *chain[F]) run(f F, b *formBuild) F {
	for _, k := range c.calls {
		f = k.apply(f, b)
	}
	return f
}

// titled adds a field's title and description.
func titled[F interface {
	Title(string) F
	Description(string) F
}](c *chain[F], p Props) {
	if t := p.String("title"); t != "" {
		c.add("Title("+strconv.Quote(t)+")", func(f F) F { return f.Title(t) })
	}
	if d := p.String("description"); d != "" {
		c.add("Description("+strconv.Quote(d)+")", func(f F) F { return f.Description(d) })
	}
}

// valueName names a field's value in the values struct: by the field's
// name, its title or its kind.
func valueName(p Props, names map[string]bool) string {
	name := p.node.Name
	if name == "" {
		name = textName(p.String("title"))
	}
	id := upperCamel(lowerCamel(name, p.kind.Word))
	return unique(id, names)
}

// fieldLabel names a field in comments: `the input "Email"`.
func fieldLabel(p Props) string {
	what := strings.ToLower(p.kind.Label)
	name := p.node.Name
	if name == "" {
		name = strings.TrimSpace(strings.SplitN(p.String("title"), "\n", 2)[0])
	}
	if name == "" {
		return "the " + what
	}
	return "the " + what + " " + strconv.Quote(name)
}

// textCheckPlan is the validator of a field whose value is text.
func textCheckPlan(p Props) *checkPlan {
	c := &checkPlan{param: "s", typ: "string", own: p.Bool("ownCheck")}
	var runs []func(string) error
	if p.Bool("required") {
		c.stmts = append(c.stmts, "if err := huh.ValidateNotEmpty()(s); err != nil {\n\treturn err\n}")
		runs = append(runs, huh.ValidateNotEmpty())
	}
	if p.kind.has("minLength") {
		if n := p.Int("minLength"); n > 0 {
			c.stmts = append(c.stmts, fmt.Sprintf("if err := huh.ValidateMinLength(%d)(s); err != nil {\n\treturn err\n}", n))
			runs = append(runs, huh.ValidateMinLength(n))
		}
		if n := p.Int("maxLength"); n > 0 {
			c.stmts = append(c.stmts, fmt.Sprintf("if err := huh.ValidateMaxLength(%d)(s); err != nil {\n\treturn err\n}", n))
			runs = append(runs, huh.ValidateMaxLength(n))
		}
	}
	if len(runs) == 0 && !c.own {
		return nil
	}
	c.run = func(v any) error {
		s, _ := v.(string)
		for _, r := range runs {
			if err := r(s); err != nil {
				return err
			}
		}
		return nil
	}
	return c
}

// stringCell makes the value cell of a text field.
func stringCell(v string) func() any { return func() any { s := v; return &s } }

func planField(p Props, names map[string]bool) *fieldPlan {
	f := &fieldPlan{node: p.node, kind: p.kind, word: strings.ToLower(p.kind.Label), label: fieldLabel(p)}
	value := func(typ, init, what string, cell func() any) {
		f.value = &valuePlan{name: valueName(p, names), typ: typ, init: init, cell: cell, what: what}
	}
	cellOf := func(b *formBuild) any { return b.cells[p.node] }
	checkCode := func() string { return declTok(formKey(p.node, "check")) }
	switch p.kind.Name {
	case "forminput":
		type F = *huh.Input
		c := &chain[F]{}
		titled(c, p)
		if v := p.String("placeholder"); v != "" {
			c.add("Placeholder("+strconv.Quote(v)+")", func(x F) F { return x.Placeholder(v) })
		}
		if v := p.String("prompt"); v != "> " {
			c.add("Prompt("+strconv.Quote(v)+")", func(x F) F { return x.Prompt(v) })
		}
		if n := p.Int("charLimit"); n > 0 {
			c.add(fmt.Sprintf("CharLimit(%d)", n), func(x F) F { return x.CharLimit(n) })
		}
		switch p.String("echo") {
		case "password":
			c.add("EchoMode(huh.EchoModePassword)", func(x F) F { return x.EchoMode(huh.EchoModePassword) })
		case "none":
			c.add("EchoMode(huh.EchoModeNone)", func(x F) F { return x.EchoMode(huh.EchoModeNone) })
		}
		if p.Bool("inline") {
			c.add("Inline(true)", func(x F) F { return x.Inline(true) })
		}
		if sugg := suggestionsOf(p); len(sugg) > 0 {
			c.add("Suggestions("+stringsCode(sugg)+")", func(x F) F { return x.Suggestions(sugg) })
		}
		f.check = textCheckPlan(p)
		if f.check != nil {
			ck := f.check
			addCheck(c, checkCode(), F.Validate, func(s string) error { return ck.run(s) })
		}
		init := p.String("value")
		value("string", quoteOrEmpty(init), "the text typed", stringCell(init))
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*string)) })
		f.ctor, f.calls, f.typ = "huh.NewInput()", c.codes(), "*huh.Input"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewInput(), b) }
	case "formtext":
		type F = *huh.Text
		c := &chain[F]{}
		titled(c, p)
		if v := p.String("placeholder"); v != "" {
			c.add("Placeholder("+strconv.Quote(v)+")", func(x F) F { return x.Placeholder(v) })
		}
		if n := p.Int("lines"); n != 5 {
			c.add(fmt.Sprintf("Lines(%d)", n), func(x F) F { return x.Lines(n) })
		}
		if n := p.Int("charLimit"); n > 0 {
			c.add(fmt.Sprintf("CharLimit(%d)", n), func(x F) F { return x.CharLimit(n) })
		}
		if p.Bool("lineNumbers") {
			c.add("ShowLineNumbers(true)", func(x F) F { return x.ShowLineNumbers(true) })
		}
		// Huh's external editor (ctrl+e) gives its text back through
		// Bubble Tea's ExecProcess, whose message reaches every Text field of
		// every form, and Huh's Text takes it focused or not: off until
		// charmbracelet/huh#686 is fixed (charmbracelet/huh#687 proposes it).
		c.add("// $EDITOR stays off: the text it gives back reaches every Text field\n"+
			"// of every form (charmbracelet/huh#686). Turn it on once Huh fixes it.\n"+
			"ExternalEditor(false)", func(x F) F { return x.ExternalEditor(false) })
		f.check = textCheckPlan(p)
		if f.check != nil {
			ck := f.check
			addCheck(c, checkCode(), F.Validate, func(s string) error { return ck.run(s) })
		}
		init := p.String("value")
		value("string", quoteOrEmpty(init), "the text typed", stringCell(init))
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*string)) })
		f.ctor, f.calls, f.typ = "huh.NewText()", c.codes(), "*huh.Text"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewText(), b) }
	case "formselect":
		type F = *huh.Select[string]
		c := &chain[F]{}
		titled(c, p)
		opts, initial := optionsOf(p)
		if len(opts) > 0 {
			c.add("Options("+optionsCode(opts)+")", func(x F) F { return x.Options(huhOptions(opts)...) })
		}
		if n := p.Int("height"); n > 0 {
			c.add(fmt.Sprintf("Height(%d)", n), func(x F) F { return x.Height(n) })
		}
		if p.Bool("inline") {
			c.add("Inline(true)", func(x F) F { return x.Inline(true) })
		}
		if p.Bool("ownCheck") {
			f.check = &checkPlan{param: "chosen", typ: "string", own: true, run: func(any) error { return nil }}
			addCheck(c, checkCode(), F.Validate, func(string) error { return nil })
		}
		init := ""
		if len(initial) > 0 {
			init = initial[0]
		}
		value("string", quoteOrEmpty(init), "the value of the option chosen", stringCell(init))
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*string)) })
		f.ctor, f.calls, f.typ = "huh.NewSelect[string]()", c.codes(), "*huh.Select[string]"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewSelect[string](), b) }
	case "formmultiselect":
		type F = *huh.MultiSelect[string]
		c := &chain[F]{}
		titled(c, p)
		opts, initial := optionsOf(p)
		if len(opts) > 0 {
			c.add("Options("+optionsCode(opts)+")", func(x F) F { return x.Options(huhOptions(opts)...) })
		}
		if n := p.Int("limit"); n > 0 {
			c.add(fmt.Sprintf("Limit(%d)", n), func(x F) F { return x.Limit(n) })
		}
		if n := p.Int("height"); n > 0 {
			c.add(fmt.Sprintf("Height(%d)", n), func(x F) F { return x.Height(n) })
		}
		if !p.Bool("filterable") {
			c.add("Filterable(false)", func(x F) F { return x.Filterable(false) })
		}
		least := p.Int("minSelected")
		if least > 0 || p.Bool("ownCheck") {
			ck := &checkPlan{param: "chosen", typ: "[]string", own: p.Bool("ownCheck")}
			msg := fmt.Sprintf("select at least %d", least)
			if least > 0 {
				ck.stmts = append(ck.stmts, fmt.Sprintf("if len(chosen) < %d {\n\treturn errors.New(%s)\n}", least, strconv.Quote(msg)))
			}
			ck.run = func(v any) error {
				if s, _ := v.([]string); len(s) < least {
					return stringError(msg)
				}
				return nil
			}
			f.check = ck
			addCheck(c, checkCode(), F.Validate, func(s []string) error { return ck.run(s) })
		}
		initCode := ""
		if len(initial) > 0 {
			initCode = stringsCode(initial)
		}
		value("[]string", initCode, "the values of the options chosen", func() any { s := slices.Clone(initial); return &s })
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*[]string)) })
		f.ctor, f.calls, f.typ = "huh.NewMultiSelect[string]()", c.codes(), "*huh.MultiSelect[string]"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewMultiSelect[string](), b) }
	case "formconfirm":
		type F = *huh.Confirm
		c := &chain[F]{}
		titled(c, p)
		if v := p.String("affirmative"); v != "Yes" {
			c.add("Affirmative("+strconv.Quote(v)+")", func(x F) F { return x.Affirmative(v) })
		}
		if v := p.String("negative"); v != "No" {
			c.add("Negative("+strconv.Quote(v)+")", func(x F) F { return x.Negative(v) })
		}
		if p.Bool("inline") {
			c.add("Inline(true)", func(x F) F { return x.Inline(true) })
		}
		if must := p.Bool("mustAccept"); must || p.Bool("ownCheck") {
			ck := &checkPlan{param: "accepted", typ: "bool", own: p.Bool("ownCheck")}
			const msg = "this must be accepted"
			if must {
				ck.stmts = append(ck.stmts, "if !accepted {\n\treturn errors.New("+strconv.Quote(msg)+")\n}")
			}
			ck.run = func(v any) error {
				if b, _ := v.(bool); must && !b {
					return stringError(msg)
				}
				return nil
			}
			f.check = ck
			addCheck(c, checkCode(), F.Validate, func(b bool) error { return ck.run(b) })
		}
		init := p.Bool("value")
		initCode := ""
		if init {
			initCode = "true"
		}
		value("bool", initCode, "the answer, true for yes", func() any { b := init; return &b })
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*bool)) })
		f.ctor, f.calls, f.typ = "huh.NewConfirm()", c.codes(), "*huh.Confirm"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewConfirm(), b) }
	case "formnote":
		type F = *huh.Note
		c := &chain[F]{}
		titled(c, p)
		if n := p.Int("height"); n > 0 {
			c.add(fmt.Sprintf("Height(%d)", n), func(x F) F { return x.Height(n) })
		}
		if p.Bool("next") {
			c.add("Next(true)", func(x F) F { return x.Next(true) })
			if v := p.String("nextLabel"); v != "Next" {
				c.add("NextLabel("+strconv.Quote(v)+")", func(x F) F { return x.NextLabel(v) })
			}
		}
		f.ctor, f.calls, f.typ = "huh.NewNote()", c.codes(), "*huh.Note"
		f.build = func(b *formBuild) huh.Field { return c.run(huh.NewNote(), b) }
	case "formfilepicker":
		type F = *huh.FilePicker
		c := &chain[F]{}
		titled(c, p)
		flag := func(prop, method string, def bool, set func(F, bool) F) {
			if v := p.Bool(prop); v != def {
				c.add(fmt.Sprintf("%s(%t)", method, v), func(x F) F { return set(x, v) })
			}
		}
		flag("showHidden", "ShowHidden", false, F.ShowHidden)
		flag("showSize", "ShowSize", false, F.ShowSize)
		flag("showPermissions", "ShowPermissions", true, F.ShowPermissions)
		flag("allowFiles", "FileAllowed", true, F.FileAllowed)
		flag("allowDirs", "DirAllowed", false, F.DirAllowed)
		if ts := allowedTypes(p.String("allowedTypes")); len(ts) > 0 {
			c.add("AllowedTypes("+stringsCode(ts)+")", func(x F) F { return x.AllowedTypes(ts) })
		}
		if dir := cleanDir(p.String("directory")); dir != "." {
			// Huh reads the directory at once; the core gives the picker the
			// sample files there.
			c.addB("CurrentDirectory("+strconv.Quote(dir)+")", func(x F, b *formBuild) F {
				x = x.CurrentDirectory(dir)
				readNow(huhPicker(x), b.files, dir)
				return x
			})
		}
		if n := p.Int("height"); n > 0 {
			c.add(fmt.Sprintf("Height(%d)", n), func(x F) F { return x.Height(n) })
		}
		value("string", "", "the path of the file chosen", stringCell(""))
		vn := f.value.name
		c.addB("Value(&values."+vn+")", func(x F, b *formBuild) F { return x.Value(cellOf(b).(*string)) })
		f.ctor, f.calls, f.typ = "huh.NewFilePicker()", c.codes(), "*huh.FilePicker"
		f.build = func(b *formBuild) huh.Field {
			x := huh.NewFilePicker()
			// NewFilePicker reads the directory the program runs in at once.
			fp := huhPicker(x)
			readNow(fp, b.files, ".")
			field := &pickerField{FilePicker: c.run(x, b), fp: fp}
			b.pickers[field] = fp
			return field
		}
	default:
		return nil
	}
	return f
}

// stringError is an error with a fixed message, as errors.New makes in the
// export.
type stringError string

func (e stringError) Error() string { return string(e) }

func quoteOrEmpty(s string) string {
	if s == "" {
		return ""
	}
	return strconv.Quote(s)
}

// option is an option of a select or a multi-select.
type option struct{ label, value string }

// optionsOf returns the options of a field and the values of those selected
// at start.
func optionsOf(p Props) ([]option, []string) {
	var out []option
	var selected []string
	for _, it := range p.List("options") {
		l, _ := it["label"].(string)
		v, _ := it["value"].(string)
		out = append(out, option{l, v})
		if s, _ := it["selected"].(bool); s {
			selected = append(selected, v)
		}
	}
	return out, selected
}

func huhOptions(opts []option) []huh.Option[string] {
	out := make([]huh.Option[string], len(opts))
	for i, o := range opts {
		out[i] = huh.NewOption(o.label, o.value)
	}
	return out
}

// optionsCode is the Go of the options: huh.NewOptions when every label is
// its value, huh.NewOption for each otherwise.
func optionsCode(opts []option) string {
	same := true
	for _, o := range opts {
		same = same && o.label == o.value
	}
	var items []string
	for _, o := range opts {
		if same {
			items = append(items, strconv.Quote(o.value))
		} else {
			items = append(items, "huh.NewOption("+strconv.Quote(o.label)+", "+strconv.Quote(o.value)+")")
		}
	}
	if same {
		if len(items) <= 4 {
			return "huh.NewOptions(" + strings.Join(items, ", ") + ")..."
		}
		return "huh.NewOptions(\n" + strings.Join(items, ",\n") + ",\n)..."
	}
	if len(items) == 1 {
		return items[0]
	}
	return "\n" + strings.Join(items, ",\n") + ",\n"
}

// Keys.

// formKeeps reports whether a form that has the keyboard keeps a key (the
// generated formKeeps does the same; see useFormKeeps): typed text while
// its focused field takes text; the keys of that field's help, which Huh
// turns on and off as the field changes (tab at its last field and
// shift+tab at its first are off, so they reach the screen's bindings and
// move the keyboard on); its other keys in the form's key map and those of
// the Bubbles widget inside it, while the field acts on them (a file
// picker's only while it is open, a select's half pages unless it is
// inline); and its abort key.
func formKeeps(form *huh.Form, keys *huh.KeyMap, msg tea.KeyPressMsg) bool {
	if form.State != huh.StateNormal {
		return false
	}
	if key.Matches(msg, keys.Quit) || key.Matches(msg, form.KeyBinds()...) {
		return true
	}
	var other []key.Binding
	switch field := form.GetFocusedField().(type) {
	case *huh.Input:
		if msg.Text != "" {
			return true
		}
		other = append(innerBindings(textinputKeyMap), keyFields(keys, formExtras["forminput"])...)
	case *huh.Text:
		if msg.Text != "" {
			return true
		}
		other = append(innerBindings(textareaKeyMap), keyFields(keys, formExtras["formtext"])...)
	case *huh.Select[string]:
		if field.GetFiltering() {
			if msg.Text != "" {
				return true
			}
			other = innerBindings(textinputKeyMap)
		}
		// Huh turns an inline select's left and right on (see Select.Inline):
		// it moves one option at a time, so its half pages do nothing.
		inline := helpOn(form, keys.Select.Left)
		for _, f := range formExtras["formselect"] {
			if !inline || !strings.Contains(f, "HalfPage") {
				other = append(other, keyFields(keys, []string{f})...)
			}
		}
	case *huh.MultiSelect[string]:
		if field.GetFiltering() {
			if msg.Text != "" {
				return true
			}
			other = innerBindings(textinputKeyMap)
		}
		other = append(other, keyFields(keys, formExtras["formmultiselect"])...)
	case *huh.FilePicker, *pickerField:
		// Huh turns Close on while the picker is open (see setPicking): its
		// other keys move through the files it shows.
		if helpOn(form, keys.FilePicker.Close) {
			other = keyFields(keys, formExtras["formfilepicker"])
		}
	case *huh.Confirm:
		other = keyFields(keys, formExtras["formconfirm"])
	case *huh.Note:
		other = keyFields(keys, formExtras["formnote"])
	}
	for _, b := range other {
		if slices.Contains(b.Keys(), msg.String()) {
			return true
		}
	}
	return false
}

// helpOn reports whether the focused field of a form has a key of its help
// on: Huh keeps a copy of the form's key map in each field and turns the
// keys on and off there, as the field changes, so the field's help (its
// KeyBinds) is where its state shows.
func helpOn(form *huh.Form, b key.Binding) bool {
	for _, l := range form.KeyBinds() {
		if slices.Equal(l.Keys(), b.Keys()) && l.Help() == b.Help() {
			return l.Enabled()
		}
	}
	return false
}

// formFields are, for each field kind, its part of Huh's key map and a
// field of it as Huh's default key map sets it up.
var formFields = []struct {
	kind, part string
	fresh      func() huh.Field
}{
	{"forminput", "Input", func() huh.Field { return huh.NewInput() }},
	{"formtext", "Text", func() huh.Field { return huh.NewText() }},
	{"formselect", "Select", func() huh.Field { return huh.NewSelect[string]() }},
	{"formmultiselect", "MultiSelect", func() huh.Field { return huh.NewMultiSelect[string]() }},
	{"formconfirm", "Confirm", func() huh.Field { return huh.NewConfirm() }},
	{"formnote", "Note", func() huh.Field { return huh.NewNote() }},
	{"formfilepicker", "FilePicker", func() huh.Field { return huh.NewFilePicker() }},
}

// formExtras are, for each field kind, the fields of its part of Huh's key
// map that its help (KeyBinds) does not list, as "Select.GotoTop": read
// from Huh's own types and fields, so that a key Huh adds is not left out.
// A form keeps those keys whatever their state (see formKeeps).
var formExtras = func() map[string][]string {
	out := map[string][]string{}
	km := huh.NewDefaultKeyMap()
	parts := reflect.ValueOf(km).Elem()
	for _, ff := range formFields {
		listed := ff.fresh().WithKeyMap(km).KeyBinds()
		part := parts.FieldByName(ff.part)
		for _, name := range bindingFields(part.Interface()) {
			b := part.FieldByName(name).Interface().(key.Binding)
			found := false
			for _, l := range listed {
				found = found || (slices.Equal(l.Keys(), b.Keys()) && l.Help() == b.Help())
			}
			if !found {
				out[ff.kind] = append(out[ff.kind], ff.part+"."+name)
			}
		}
	}
	return out
}()

// keyFields reads fields of a Huh key map by their path ("Select.GotoTop").
func keyFields(keys *huh.KeyMap, paths []string) []key.Binding {
	out := make([]key.Binding, 0, len(paths))
	v := reflect.ValueOf(keys).Elem()
	for _, p := range paths {
		f := v
		for _, part := range strings.Split(p, ".") {
			f = f.FieldByName(part)
		}
		out = append(out, f.Interface().(key.Binding))
	}
	return out
}

// bindingsOf lists every key.Binding field of a key map struct, in order.
func bindingsOf(km any) []key.Binding {
	v := reflect.ValueOf(km)
	var out []key.Binding
	for i := range v.NumField() {
		if b, ok := v.Field(i).Interface().(key.Binding); ok {
			out = append(out, b)
		}
	}
	return out
}

// bindingFields lists the names of the key.Binding fields of a key map
// type, in order, but those of skip.
func bindingFields(km any, skip ...string) []string {
	t := reflect.TypeOf(km)
	var out []string
	for i := range t.NumField() {
		if t.Field(i).Type == reflect.TypeFor[key.Binding]() && !slices.Contains(skip, t.Field(i).Name) {
			out = append(out, t.Field(i).Name)
		}
	}
	return out
}

// huhSets are the fields of the Bubbles key maps inside Huh's fields that
// Huh sets to keys of its own key map: an input's suggestion key (ctrl+e,
// AcceptSuggestion), a text's new line (alt+enter and ctrl+j, NewLine).
// The field's help lists those.
var huhSets = map[string][]string{"textinput": {"AcceptSuggestion"}, "textarea": {"InsertNewline"}}

// innerSkip returns the fields of an inner key map Huh sets itself.
func innerSkip(km any) []string {
	switch km.(type) {
	case textinput.KeyMap:
		return huhSets["textinput"]
	case textarea.KeyMap:
		return huhSets["textarea"]
	}
	return nil
}

// innerBindings lists the bindings of the Bubbles key map inside a field,
// but those Huh sets to its own keys.
func innerBindings(km any) []key.Binding {
	v := reflect.ValueOf(km)
	var out []key.Binding
	for _, f := range bindingFields(km, innerSkip(km)...) {
		out = append(out, v.FieldByName(f).Interface().(key.Binding))
	}
	return out
}

// The default key maps of the Bubbles widgets inside Huh's fields.
var (
	textinputKeyMap = textinput.DefaultKeyMap()
	textareaKeyMap  = textarea.DefaultKeyMap()
)

// formKeysDefault lists every key a form may keep, for the editor's warning
// about bindings that use them.
func formKeysDefault() []string {
	km := huh.NewDefaultKeyMap()
	var out []string
	seen := map[string]bool{}
	add := func(bs []key.Binding) {
		for _, b := range bs {
			for _, k := range b.Keys() {
				if !seen[k] {
					seen[k] = true
					out = append(out, k)
				}
			}
		}
	}
	for _, sub := range []any{km.Input, km.Text, km.Select, km.MultiSelect, km.Confirm, km.Note, km.FilePicker} {
		add(bindingsOf(sub))
	}
	add(innerBindings(textinputKeyMap))
	add(innerBindings(textareaKeyMap))
	return slices.DeleteFunc(out, func(k string) bool { return k == "tab" || k == "shift+tab" })
}

// showGroups makes the forms of a model show the group that holds the node
// sel, for the canvas: Huh moves to it as it does when the fields before it
// are done (NextGroup, and what its commands give the form). It reports
// whether a form moved.
func (a *analysis) showGroups(m *modelState, sel string) bool {
	moved := false
	for _, n := range m.order {
		if n.Kind != "form" {
			continue
		}
		target := -1
		for i, g := range n.Children {
			doc.Walk(g, func(x *doc.Node) bool {
				if x.ID == sel {
					target = i
				}
				return target < 0
			})
		}
		t := valueOf[formState](m.widgets[n.ID])
		for range max(0, target) {
			msgs := expand(t.form.NextGroup(), nil, nil)
			for i := 0; i < len(msgs) && i < maxFollowUps; i++ {
				if r, ok := msgs[i].(readRequest); ok && a.files != nil {
					msgs[i] = a.files.answer(r)
				}
				msgs = expand(m.widgets[n.ID].update(msgs[i]), msgs, nil)
			}
			moved = true
		}
	}
	return moved
}

// yieldQuit turns the form's abort key off for a key press its focused
// field takes itself, as its live help says (esc ends a select's filter, and
// closes an open file picker): Huh reads the abort key first and would abort
// the whole form. It returns whether the abort key was on, to turn it back
// after the key. The generated form's Update does the same.
func yieldQuit(form *huh.Form, keys *huh.KeyMap, msg tea.Msg) bool {
	on := keys.Quit.Enabled()
	if k, ok := msg.(tea.KeyPressMsg); ok && on && key.Matches(k, keys.Quit) && key.Matches(k, form.KeyBinds()...) {
		keys.Quit.SetEnabled(false)
	}
	return on
}

// formDrops reports whether a form drops a message instead of passing it to
// Huh: a key that would toggle the option under a multi-select's cursor
// while the cursor is on no option. Huh v2.0.3 moves that cursor below zero
// when an arrow key moves it while a filter matches nothing, and keeps it
// there when the filter ends; the toggle then indexes the options with it
// and panics (charmbracelet/huh#849, fix proposed in charmbracelet/huh#852). The
// export does the same (see formDecls); drop both once a Huh release has
// the fix.
func formDrops(form *huh.Form, keys *huh.KeyMap, msg tea.Msg) bool {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok || form.State != huh.StateNormal {
		return false
	}
	field, ok := form.GetFocusedField().(*huh.MultiSelect[string])
	if !ok || field.GetFiltering() || !key.Matches(k, keys.MultiSelect.Toggle) {
		return false
	}
	return !hovers(field)
}

// hovers reports whether a multi-select's cursor is on an option: Hovered
// panics as the toggle does when it is not.
func hovers(field *huh.MultiSelect[string]) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_, ok = field.Hovered()
	return ok
}
