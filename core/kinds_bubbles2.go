package core

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/filepicker"
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/paginator"
	"charm.land/bubbles/v2/stopwatch"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/timer"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/adzpm/parfait/core/doc"
)

// The rest of Bubbles: list, table, paginator, timer, stopwatch and file
// picker.

func registerBubbles2(r *Registry) {
	registerItemList(r)
	registerDataTable(r)
	registerPaginator(r)
	registerTimer(r)
	registerStopwatch(r)
	registerFilePicker(r)
}

// ----- list -----

// listItem is the item of every list: a title and a description. The
// generated code declares the same type (listItemDecl).
type listItem struct{ title, description string }

func (i listItem) Title() string       { return i.title }
func (i listItem) Description() string { return i.description }
func (i listItem) FilterValue() string { return i.title }

var listItemDecl = decl{key: "listItem", name: "listItem", shared: true, code: func(name string) string {
	return fmt.Sprintf(`// %[1]s is an item of a list: a title and a description. A list holds its
// items as list.Item; read one back with item.(%[1]s).
type %[1]s struct {
	title, description string
}

// Title, Description and FilterValue make %[1]s a list.Item that
// list.DefaultDelegate draws and the filter matches by its title.
func (i %[1]s) Title() string       { return i.title }
func (i %[1]s) Description() string { return i.description }
func (i %[1]s) FilterValue() string { return i.title }
`, name)
}}

// The size a list keeps on an axis it hugs.
const (
	listWidth  = 40
	listHeight = 14
)

func registerItemList(r *Registry) {
	type T = list.Model
	w := &widgetOf[T]{
		setupOps: listSetup,
		update:   func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		// Its own keys, but the quit keys, which the generated code turns off:
		// the app's bindings decide when to quit.
		keys: &ownKeys[T]{typ: "list.KeyMap", get: func(t *T) any { return t.KeyMap }, yield: []string{"Quit", "ForceQuit"},
			fresh: func() T {
				l := list.New([]list.Item{listItem{title: "a"}}, list.NewDefaultDelegate(), listWidth, listHeight)
				l.DisableQuitKeybindings()
				return l
			}},
		// Typed text goes to it while its filter is being typed.
		text: &cond[T]{code: "\x00.SettingFilter()", fn: func(t *T) bool { return t.SettingFilter() }},
		scroll: &wheelOf[T]{
			up:   op[T]{code: "\x00.CursorUp()", apply: func(t *T) { t.CursorUp() }},
			down: op[T]{code: "\x00.CursorDown()", apply: func(t *T) { t.CursorDown() }},
		},
		sizeOn:  func(*box) (bool, bool) { return true, true },
		sizeOps: sizeBoth[T](func(t *T, n int) { t.SetWidth(n) }, func(t *T, n int) { t.SetHeight(n) }),
		view: func(*Leaf) (string, func(*T) string) {
			return declTok("listView") + "(\x00)", listView
		},
		evs: []*eventImpl{{
			spec:    EventSpec{Name: "chosen", Label: "Item chosen", Keys: []string{"enter"}, Value: "the chosen item", Help: "Enter chooses the item under the cursor while the list has the keyboard (and is not filtering)."},
			trigger: onKey, param: "item", typ: declTok("listItem"),
			guard: func(param string) string {
				if param == "" {
					param = "_"
				}
				return "if " + param + ", ok := \x00.SelectedItem().(" + declTok("listItem") + "); ok && !\x00.SettingFilter()"
			},
			fires: func(l live, _ tea.Msg) bool {
				t := valueOf[T](l)
				_, ok := t.SelectedItem().(listItem)
				return ok && !t.SettingFilter()
			},
		}},
		declsOf: func(Props) []decl { return []decl{listItemDecl, listViewDecl} },
	}
	r.Register(&Kind{
		Name: "itemlist", Label: "List", Category: "Data", Icon: "☰", Palette: true, Word: "list",
		Description: "A list the user moves through and filters (bubbles/list): items with a title and a description, pages, a status bar and its own help. Enter chooses an item.",
		Props: group([]PropSpec{
			{Name: "items", Label: "Items", Type: TypeList, Group: "Content", Default: []any{}, MaxItems: 1000, Item: "Item",
				Fields: []PropSpec{
					{Name: "title", Label: "Title", Type: TypeString, Default: ""},
					{Name: "description", Label: "Description", Type: TypeString, Default: ""},
				}},
			{Name: "title", Label: "Title", Type: TypeString, Group: "Content", Default: "List"},
			{Name: "filtering", Label: "Filter", Type: TypeBool, Group: "Content", Default: true, Help: "/ filters the items by their titles."},
			{Name: "showTitle", Label: "Title bar", Type: TypeBool, Group: "Content", Default: true},
			{Name: "showStatusBar", Label: "Status bar", Type: TypeBool, Group: "Content", Default: true},
			{Name: "showPagination", Label: "Pages", Type: TypeBool, Group: "Content", Default: true},
			{Name: "showHelp", Label: "Help", Type: TypeBool, Group: "Content", Default: true},
			{Name: "showDescription", Label: "Descriptions", Type: TypeBool, Group: "Content", Default: true},
			{Name: "infinite", Label: "Wrap around", Type: TypeBool, Group: "Content", Default: false, Help: "Moving past the last item goes to the first."},
			{Name: "itemName", Label: "Item word", Type: TypeString, Group: "Content", Default: "item", Help: "The status bar counts the items with this word and the next."},
			{Name: "itemsName", Label: "Items word", Type: TypeString, Group: "Content", Default: "items"},
			colorProp("titleColor", "Title bar", "The title bar's background. Empty keeps the Bubbles default."),
			colorProp("selectedColor", "Selected", "The selected item's color. Empty keeps the Bubbles default."),
		}, focusProps(false), []PropSpec{
			{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Fill}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug keeps the list's own width (40 cells), fixed is a number of cells, fill takes the space the container leaves."},
			{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Fill}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug keeps the list's own height (14 lines), fixed is a number of lines, fill takes the space the container leaves."},
		}, spacingProps, borderProps, colorProps, overlayProps),
		Create: map[string]any{"items": []any{
			map[string]any{"title": "Raspberry Pi", "description": "A small computer"},
			map[string]any{"title": "Nutella", "description": "It's good on toast"},
			map[string]any{"title": "Bitter melon", "description": "It cools you down"},
		}},
		Widget: &Widget{Package: "charm.land/bubbles/v2/list", Type: "list.Model", Focusable: true, impl: w},
	})
}

func listSetup(p Props) []op[list.Model] {
	type T = list.Model
	var items []list.Item
	var codes []string
	for _, it := range p.List("items") {
		title, _ := it["title"].(string)
		desc, _ := it["description"].(string)
		items = append(items, listItem{title: title, description: desc})
		fields := []string{"title: " + strconv.Quote(title)}
		if desc != "" {
			fields = append(fields, "description: "+strconv.Quote(desc))
		}
		codes = append(codes, declTok("listItem")+"{"+strings.Join(fields, ", ")+"}")
	}
	itemsCode := "nil"
	if len(codes) > 0 {
		itemsCode = "[]list.Item{\n" + strings.Join(codes, ",\n") + ",\n}"
	}
	// The delegate draws the items.
	var dlines []string
	var dops []func(*list.DefaultDelegate)
	// On a background, the items carry it (see behind).
	for _, o := range behind(list.NewDefaultItemStyles(true), p.bg, "d.Styles.") {
		dlines = append(dlines, o.code)
		dops = append(dops, func(d *list.DefaultDelegate) { o.apply(&d.Styles) })
	}
	if !p.Bool("showDescription") {
		dlines = append(dlines, "d.ShowDescription = false")
		dops = append(dops, func(d *list.DefaultDelegate) { d.ShowDescription = false })
	}
	if c := p.String("selectedColor"); c != "" {
		for _, f := range []string{"SelectedTitle", "SelectedDesc"} {
			dlines = append(dlines, fmt.Sprintf("d.Styles.%[1]s = d.Styles.%[1]s.Foreground(%[2]s).BorderForeground(%[2]s)", f, colorCode(c)))
		}
		dops = append(dops, func(d *list.DefaultDelegate) {
			d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(lipgloss.Color(c)).BorderForeground(lipgloss.Color(c))
			d.Styles.SelectedDesc = d.Styles.SelectedDesc.Foreground(lipgloss.Color(c)).BorderForeground(lipgloss.Color(c))
		})
	}
	var ops []op[T]
	delegate := "list.NewDefaultDelegate()"
	if len(dlines) > 0 {
		ops = append(ops, op[T]{pre: true, code: "d := list.NewDefaultDelegate()\n" + strings.Join(dlines, "\n"), apply: func(*T) {}})
		delegate = "d"
	}
	ops = append(ops, op[T]{
		code: fmt.Sprintf("list.New(%s, %s, %d, %d)", itemsCode, delegate, listWidth, listHeight),
		apply: func(t *T) {
			d := list.NewDefaultDelegate()
			for _, o := range dops {
				o(&d)
			}
			*t = list.New(items, d, listWidth, listHeight)
		},
	})
	if v := p.String("title"); v != "List" {
		ops = append(ops, opf(func(t *T) { t.Title = v }, "\x00.Title = %s", strconv.Quote(v)))
	}
	// On a background, the list's own parts carry it too: its title bar,
	// status bar, pagination and help, and its filter input (whose styles
	// the list copied when it was made).
	if p.bg != "" {
		ops = append(ops, onField(behind(list.DefaultStyles(true), p.bg, fieldTok+".Styles.", "Filter"), func(t *T) *list.Styles { return &t.Styles })...)
		ops = append(ops, onField(behind(help.New().Styles, p.bg, fieldTok+".Help.Styles."), func(t *T) *help.Styles { return &t.Help.Styles })...)
		fops := behind(textinput.DefaultDarkStyles(), p.bg, "s.")
		ops = append(ops, op[T]{
			code: "s := " + fieldTok + ".FilterInput.Styles()\n" + behindCode(fops) + "\n" + fieldTok + ".FilterInput.SetStyles(s)",
			apply: func(t *T) {
				s := t.FilterInput.Styles()
				for _, o := range fops {
					o.apply(&s)
				}
				t.FilterInput.SetStyles(s)
			},
		})
	}
	if c := p.String("titleColor"); c != "" {
		ops = append(ops, opf(func(t *T) { t.Styles.Title = t.Styles.Title.Background(lipgloss.Color(c)) },
			"\x00.Styles.Title = \x00.Styles.Title.Background(%s)", colorCode(c)))
	}
	flags := []struct {
		prop, method string
		set          func(*T, bool)
	}{
		{"filtering", "SetFilteringEnabled", func(t *T, v bool) { t.SetFilteringEnabled(v) }},
		{"showTitle", "SetShowTitle", func(t *T, v bool) { t.SetShowTitle(v) }},
		{"showStatusBar", "SetShowStatusBar", func(t *T, v bool) { t.SetShowStatusBar(v) }},
		{"showPagination", "SetShowPagination", func(t *T, v bool) { t.SetShowPagination(v) }},
		{"showHelp", "SetShowHelp", func(t *T, v bool) { t.SetShowHelp(v) }},
	}
	for _, f := range flags {
		if !p.Bool(f.prop) {
			set := f.set
			ops = append(ops, opf(func(t *T) { set(t, false) }, "\x00.%s(false)", f.method))
		}
	}
	if p.Bool("infinite") {
		ops = append(ops, opf(func(t *T) { t.InfiniteScrolling = true }, "\x00.InfiniteScrolling = true"))
	}
	if one, many := p.String("itemName"), p.String("itemsName"); one != "item" || many != "items" {
		ops = append(ops, opf(func(t *T) { t.SetStatusBarItemName(one, many) }, "\x00.SetStatusBarItemName(%s, %s)", strconv.Quote(one), strconv.Quote(many)))
	}
	ops = append(ops, op[T]{
		code:  "// The list's own quit keys (q, esc, ctrl+c) are off: the app's key\n// bindings decide when to quit.\n\x00.DisableQuitKeybindings()",
		apply: func(t *T) { t.DisableQuitKeybindings() },
	})
	return ops
}

// sizeBoth gives a widget its inner width and height on the axes the
// layout sizes.
func sizeBoth[T any](setW, setH func(*T, int)) func(Props, dim, dim) []op[T] {
	return func(_ Props, width, height dim) []op[T] {
		var out []op[T]
		if width.ok {
			n := width.n
			out = append(out, op[T]{code: "\x00.SetWidth(" + width.code + ")", apply: func(t *T) { setW(t, n) }})
		}
		if height.ok {
			n := height.n
			out = append(out, op[T]{code: "\x00.SetHeight(" + height.code + ")", apply: func(t *T) { setH(t, n) }})
		}
		return out
	}
}

func plainView[T any](fn func(*T) string) func(*Leaf) (string, func(*T) string) {
	return func(*Leaf) (string, func(*T) string) { return "\x00.View()", fn }
}

// ----- table -----

func registerDataTable(r *Registry) {
	type T = table.Model
	w := &widgetOf[T]{
		// It gives no commands.
		selfAddressed: true,
		setupOps:      tableSetup,
		update:        func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		keysOnly:      true,
		scroll: &wheelOf[T]{
			up:   op[T]{code: "\x00.MoveUp(1)", apply: func(t *T) { t.MoveUp(1) }},
			down: op[T]{code: "\x00.MoveDown(1)", apply: func(t *T) { t.MoveDown(1) }},
		},
		focusFn:   func(t *T) tea.Cmd { t.Focus(); return nil },
		blurFn:    func(t *T) { t.Blur() },
		focusedFn: func(t *T) bool { return t.Focused() },
		focusSrc:  [3]string{"\x00.Focus()", "\x00.Blur()", "\x00.Focused()"},
		keys:      &ownKeys[T]{typ: "table.KeyMap", get: func(t *T) any { return t.KeyMap }, fresh: func() T { return table.New() }},
		sizeOn:    func(*box) (bool, bool) { return true, true },
		sizeOps:   sizeBoth[T](func(t *T, n int) { t.SetWidth(n) }, func(t *T, n int) { t.SetHeight(n) }),
		view:      plainView[T](func(t *T) string { return t.View() }),
		evs: []*eventImpl{{
			spec:    EventSpec{Name: "chosen", Label: "Row chosen", Keys: []string{"enter"}, Value: "the chosen row", Help: "Enter chooses the row under the cursor while the table has the keyboard."},
			trigger: onKey, param: "row", typ: "table.Row",
			guard: func(param string) string {
				if param == "" {
					return "if \x00.SelectedRow() != nil"
				}
				return "if " + param + " := \x00.SelectedRow(); " + param + " != nil"
			},
			fires: func(l live, _ tea.Msg) bool { return valueOf[T](l).SelectedRow() != nil },
		}},
		declsOf: func(p Props) []decl {
			return []decl{{key: columnsKey(p), name: "Columns", doc: "are the columns of", code: func(string) string { return columnsCode(p) }}}
		},
	}
	r.Register(&Kind{
		Name: "datatable", Label: "Table", Category: "Data", Icon: "▤", Palette: true, Word: "table",
		Description: "A table the user moves through (bubbles/table): columns, rows and a selected row. Enter chooses a row.",
		Props: group([]PropSpec{
			{Name: "columns", Label: "Columns", Type: TypeList, Group: "Content", Default: []any{}, MaxItems: 20, Item: "Column",
				Fields: []PropSpec{
					{Name: "id", Label: "ID", Type: TypeString, Default: ""},
					{Name: "title", Label: "Title", Type: TypeString, Default: ""},
					{Name: "width", Label: "Width", Type: TypeInt, Default: 10.0, Min: intp(1), Max: intp(200)},
				}},
			{Name: "rows", Label: "Rows", Type: TypeList, Group: "Content", Default: []any{}, MaxItems: 500, Item: "Row", Follows: "columns"},
			{Name: "headerBorder", Label: "Header line", Type: TypeBool, Group: "Content", Default: false, Help: "A line under the header."},
			colorProp("headerColor", "Header", "Empty keeps the Bubbles default."),
			colorProp("selectedColor", "Selected", "The selected row's text. Empty keeps the Bubbles default."),
			colorProp("selectedBackground", "Selected background", "Empty keeps the Bubbles default."),
		}, focusProps(true), []PropSpec{
			{Name: "width", Label: "Width", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Hug}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug fits the columns, fixed is a number of cells, fill takes the space the container leaves."},
			{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Hug}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug shows every row, fixed is a number of lines (the header included), fill takes the space the container leaves."},
		}, spacingProps, borderProps, colorProps, overlayProps),
		Create: map[string]any{
			"columns": []any{
				map[string]any{"id": "c1", "title": "Name", "width": 12.0},
				map[string]any{"id": "c2", "title": "Language", "width": 10.0},
			},
			"rows": []any{
				map[string]any{"c1": "Bubble Tea", "c2": "Go"},
				map[string]any{"c1": "Lip Gloss", "c2": "Go"},
				map[string]any{"c1": "Glow", "c2": "Go"},
			},
		},
		Widget: &Widget{Package: "charm.land/bubbles/v2/table", Type: "table.Model", Focusable: true, impl: w},
	})
}

func columnsKey(p Props) string { return "columns:" + p.node.ID }

func tableColumns(p Props) []table.Column {
	var out []table.Column
	for _, c := range p.List("columns") {
		title, _ := c["title"].(string)
		width, _ := toInt(c["width"])
		out = append(out, table.Column{Title: title, Width: width})
	}
	return out
}

func columnsCode(p Props) string {
	var lines []string
	for _, c := range tableColumns(p) {
		lines = append(lines, fmt.Sprintf("{Title: %s, Width: %d},", strconv.Quote(c.Title), c.Width))
	}
	if len(lines) == 0 {
		return "[]table.Column{}"
	}
	return "[]table.Column{\n" + strings.Join(lines, "\n") + "\n}"
}

func tableSetup(p Props) []op[table.Model] {
	type T = table.Model
	cols := tableColumns(p)
	rows := p.Rows("rows")
	trows := make([]table.Row, len(rows))
	var rowCodes []string
	for i, r := range rows {
		trows[i] = table.Row(r)
		q := make([]string, len(r))
		for j, c := range r {
			q[j] = strconv.Quote(c)
		}
		rowCodes = append(rowCodes, "{"+strings.Join(q, ", ")+"},")
	}
	rowsCode := "[]table.Row{}"
	if len(rowCodes) > 0 {
		rowsCode = "[]table.Row{\n" + strings.Join(rowCodes, "\n") + "\n}"
	}
	ops := []op[T]{{
		code:  "table.New(\ntable.WithColumns(" + declTok(columnsKey(p)) + "),\ntable.WithRows(" + rowsCode + "),\n)",
		apply: func(t *T) { *t = table.New(table.WithColumns(cols), table.WithRows(trows)) },
	}}
	type S = table.Styles
	// On a background, every cell carries it (see behind).
	sops := behind(table.DefaultStyles(), p.bg, "s.")
	if p.Bool("headerBorder") {
		sops = append(sops, op[S]{
			code:  "s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true)",
			apply: func(s *S) { s.Header = s.Header.BorderStyle(lipgloss.NormalBorder()).BorderBottom(true) },
		})
	}
	sops = append(sops, fg([]styleField[S]{{"Header", func(s *S) *lipgloss.Style { return &s.Header }}}, p.String("headerColor"), false)...)
	sops = append(sops, fg([]styleField[S]{{"Selected", func(s *S) *lipgloss.Style { return &s.Selected }}}, p.String("selectedColor"), false)...)
	sops = append(sops, fg([]styleField[S]{{"Selected", func(s *S) *lipgloss.Style { return &s.Selected }}}, p.String("selectedBackground"), true)...)
	ops = append(ops, stylesOp("table.DefaultStyles()", table.DefaultStyles, sops, "%s.SetStyles(s)", func(t *T, s S) { t.SetStyles(s) })...)
	// The size on the axes it hugs: the columns side by side (each cell has a
	// cell of padding on both sides), and every row under the header.
	b := resolveBox(p.node, p.kind, inherit{})
	if b.width.Mode == Hug {
		n := 0
		for _, c := range cols {
			n += c.Width + 2
		}
		ops = append(ops, opf(func(t *T) { t.SetWidth(n) }, "\x00.SetWidth(%d)", n))
	}
	if b.height.Mode == Hug {
		header := 1
		if p.Bool("headerBorder") {
			header = 2
		}
		n := len(rows) + header
		ops = append(ops, opf(func(t *T) { t.SetHeight(n) }, "\x00.SetHeight(%d)", n))
	}
	return ops
}

// ----- paginator -----

func registerPaginator(r *Registry) {
	type T = paginator.Model
	w := &widgetOf[T]{
		// It gives no commands.
		selfAddressed: true,
		setupOps:      paginatorSetup,
		update:        func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		keysOnly:      true,
		keys:          &ownKeys[T]{typ: "paginator.KeyMap", get: func(t *T) any { return t.KeyMap }, fresh: func() T { return paginator.New() }},
		view:          plainView[T](func(t *T) string { return t.View() }),
	}
	r.Register(&Kind{
		Name: "paginator", Label: "Paginator", Category: "Data", Icon: "◦", Palette: true, Word: "pages",
		Description: "Pages as dots or numbers (bubbles/paginator). The arrow and page keys turn the page while it has the keyboard.",
		Props: group([]PropSpec{
			{Name: "style", Label: "Style", Type: TypeEnum, Group: "Content", Default: "dots", Options: []Option{{"dots", "Dots • ○"}, {"arabic", "Numbers 1/5"}}},
			{Name: "pages", Label: "Pages", Type: TypeInt, Group: "Content", Default: 5.0, Min: intp(1), Max: intp(1000)},
			{Name: "page", Label: "Page", Type: TypeInt, Group: "Content", Default: 1.0, Min: intp(1), Max: intp(1000), Help: "The page it starts on."},
			colorProp("activeColor", "Current page", "The dot of the page shown. Empty keeps the Bubbles default."),
			colorProp("inactiveColor", "Other pages", "Empty keeps the Bubbles default."),
		}, focusProps(false), sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/paginator", Type: "paginator.Model", Focusable: true, impl: w},
	})
}

func paginatorSetup(p Props) []op[paginator.Model] {
	type T = paginator.Model
	ops := []op[T]{{code: "paginator.New()", apply: func(t *T) { *t = paginator.New() }}}
	if p.String("style") == "dots" {
		ops = append(ops, opf(func(t *T) { t.Type = paginator.Dots }, "\x00.Type = paginator.Dots"))
	}
	if n := p.Int("pages"); n != 1 {
		ops = append(ops, opf(func(t *T) { t.SetTotalPages(n) }, "\x00.SetTotalPages(%d)", n))
	}
	if page := min(p.Int("page"), p.Int("pages")) - 1; page > 0 {
		ops = append(ops, opf(func(t *T) { t.Page = page }, "\x00.Page = %d", page))
	}
	// A colored dot ends with a reset: on a background, every dot then
	// carries the background, the plain one too, or the cells after the
	// colored dot show the terminal's (see behind).
	colored := p.String("activeColor") != "" || p.String("inactiveColor") != ""
	dot := func(prop, field string, glyph string, set func(*T, string)) {
		c := p.String(prop)
		if c == "" && (p.bg == "" || !colored) {
			return
		}
		st, code := lipgloss.NewStyle(), "lipgloss.NewStyle()"
		if c != "" {
			st, code = st.Foreground(lipgloss.Color(c)), code+".Foreground("+colorCode(c)+")"
		}
		if p.bg != "" {
			st, code = st.Background(lipgloss.Color(p.bg)), code+".Background("+colorCode(p.bg)+")"
		}
		v := st.Render(glyph)
		ops = append(ops, opf(func(t *T) { set(t, v) }, "\x00.%s = %s.Render(%s)", field, code, strconv.Quote(glyph)))
	}
	dot("activeColor", "ActiveDot", "•", func(t *T, v string) { t.ActiveDot = v })
	dot("inactiveColor", "InactiveDot", "○", func(t *T, v string) { t.InactiveDot = v })
	return ops
}

// ----- timer and stopwatch -----

// durationCode is the Go of a duration of ms milliseconds.
func durationCode(ms int) string {
	unit := func(n int, name string) string {
		if n == 1 {
			return "time." + name
		}
		return strconv.Itoa(n) + " * time." + name
	}
	switch {
	case ms%3600000 == 0:
		return unit(ms/3600000, "Hour")
	case ms%60000 == 0:
		return unit(ms/60000, "Minute")
	case ms%1000 == 0:
		return unit(ms/1000, "Second")
	}
	return unit(ms, "Millisecond")
}

var intervalProp = PropSpec{Name: "interval", Label: "Interval", Type: TypeInt, Group: "Content", Default: 1000.0, Min: intp(10), Max: intp(3600000),
	Help: "How often it ticks, in milliseconds."}

func registerTimer(r *Registry) {
	type T = timer.Model
	// newTimer is the timer as designed: its constructor, and the restart
	// verb's new timer.
	newTimer := func(p Props) op[T] {
		d := time.Duration(p.Int("timeout")) * time.Second
		iv := p.Int("interval")
		if iv == 1000 {
			return op[T]{code: "timer.New(" + durationCode(p.Int("timeout")*1000) + ")", apply: func(t *T) { *t = timer.New(d) }}
		}
		i := time.Duration(iv) * time.Millisecond
		return op[T]{
			code:  "timer.New(" + durationCode(p.Int("timeout")*1000) + ", timer.WithInterval(" + durationCode(iv) + "))",
			apply: func(t *T) { *t = timer.New(d, timer.WithInterval(i)) },
		}
	}
	w := &widgetOf[T]{
		// Its ticks and starts carry its ID.
		selfAddressed: true,
		setupOps:      func(p Props) []op[T] { return []op[T]{newTimer(p)} },
		verbList: []*verbImpl{
			callVerb("start", "Start", "Counts down from where it stopped; nothing once the time is up.", "Start", func(w live) tea.Cmd { return valueOf[T](w).Start() }),
			callVerb("stop", "Stop", "Pauses it.", "Stop", func(w live) tea.Cmd { return valueOf[T](w).Stop() }),
			callVerb("toggle", "Start or stop", "Stops it if it runs, starts it if not.", "Toggle", func(w live) tea.Cmd { return valueOf[T](w).Toggle() }),
			{
				spec: VerbSpec{Name: "restart", Label: "Restart", Help: "Counts down again from the full time, running."},
				code: func(p Props, _ *doc.Binding) ([]string, string) {
					return []string{
						"// A timer has no Reset: a new one, as designed, takes its place and\n// starts. The old one's ticks carry its ID and are ignored.",
						fieldTok + " = " + newTimer(p).code,
					}, fieldTok + ".Init()"
				},
				run: func(w live, p Props, _ *doc.Binding) tea.Cmd {
					t := valueOf[T](w)
					newTimer(p).apply(t)
					return t.Init()
				},
			},
		},
		init: func(p Props) *cmdOp[T] {
			if p.Bool("running") {
				return &cmdOp[T]{code: "\x00.Init()", run: func(t *T) tea.Cmd { return t.Init() }}
			}
			// A new timer runs: stopping it makes Start work later.
			return &cmdOp[T]{code: "\x00.Stop()", run: func(t *T) tea.Cmd { return t.Stop() }}
		},
		update: func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		wait:   func(t *T) time.Duration { return t.Interval },
		view:   plainView[T](func(t *T) string { return t.View() }),
		evs: []*eventImpl{{
			spec:    EventSpec{Name: "timeout", Label: "Time is up", Help: "The timer ran out."},
			trigger: onMsg, msgType: "timer.TimeoutMsg",
			isMsg: func(msg tea.Msg) bool { _, ok := msg.(timer.TimeoutMsg); return ok },
			guard: func(string) string { return "if msg.ID == \x00.ID()" },
			fires: func(l live, msg tea.Msg) bool { return msg.(timer.TimeoutMsg).ID == valueOf[T](l).ID() },
		}},
	}
	r.Register(&Kind{
		Name: "timer", Label: "Timer", Category: "Status", Icon: "⏲", Palette: true, Word: "timer",
		Description: "A countdown (bubbles/timer). An event binding can run when it runs out; a binding can start, stop or restart it.",
		// Bubbles' timer takes its interval off until the time is not above
		// zero: an interval that does not divide the time ends below zero.
		Warn: func(p Props) []PropWarning {
			if iv := p.Int("interval"); (p.Int("timeout")*1000)%iv != 0 {
				return []PropWarning{{Prop: "interval", Message: fmt.Sprintf("%d s is not a multiple of %d ms: the timer ends on a time below zero, as Bubbles' timer counts.", p.Int("timeout"), iv)}}
			}
			return nil
		},
		Props: group([]PropSpec{
			{Name: "timeout", Label: "Time", Type: TypeInt, Group: "Content", Default: 60.0, Min: intp(1), Max: intp(86400), Help: "Seconds to count down."},
			intervalProp,
			{Name: "running", Label: "Running", Type: TypeBool, Group: "Content", Default: true, Help: "It starts counting when the program starts."},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/timer", Type: "timer.Model", impl: w},
	})
}

func registerStopwatch(r *Registry) {
	type T = stopwatch.Model
	w := &widgetOf[T]{
		// Its ticks, starts and resets carry its ID.
		selfAddressed: true,
		setupOps: func(p Props) []op[T] {
			iv := p.Int("interval")
			if iv == 1000 {
				return []op[T]{{code: "stopwatch.New()", apply: func(t *T) { *t = stopwatch.New() }}}
			}
			i := time.Duration(iv) * time.Millisecond
			return []op[T]{{
				code:  "stopwatch.New(stopwatch.WithInterval(" + durationCode(iv) + "))",
				apply: func(t *T) { *t = stopwatch.New(stopwatch.WithInterval(i)) },
			}}
		},
		init: func(p Props) *cmdOp[T] {
			if !p.Bool("running") {
				return nil
			}
			return &cmdOp[T]{code: "\x00.Init()", run: func(t *T) tea.Cmd { return t.Init() }}
		},
		update: func(t *T, msg tea.Msg) (cmd tea.Cmd) { *t, cmd = t.Update(msg); return cmd },
		clock:  true,
		verbList: []*verbImpl{
			callVerb("start", "Start", "Runs from where it stopped.", "Start", func(w live) tea.Cmd { return valueOf[T](w).Start() }),
			callVerb("stop", "Stop", "Pauses it.", "Stop", func(w live) tea.Cmd { return valueOf[T](w).Stop() }),
			callVerb("toggle", "Start or stop", "Stops it if it runs, starts it if not.", "Toggle", func(w live) tea.Cmd { return valueOf[T](w).Toggle() }),
			callVerb("reset", "Reset", "Back to zero; it keeps running or stopped.", "Reset", func(w live) tea.Cmd { return valueOf[T](w).Reset() }),
		},
		wait: func(t *T) time.Duration { return t.Interval },
		view: plainView[T](func(t *T) string { return t.View() }),
	}
	r.Register(&Kind{
		Name: "stopwatch", Label: "Stopwatch", Category: "Status", Icon: "⏱", Palette: true, Word: "stopwatch",
		Description: "The time since it started (bubbles/stopwatch). A binding can start, stop or reset it.",
		Props: group([]PropSpec{
			intervalProp,
			{Name: "running", Label: "Running", Type: TypeBool, Group: "Content", Default: true, Help: "It starts when the program starts."},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Widget: &Widget{Package: "charm.land/bubbles/v2/stopwatch", Type: "stopwatch.Model", impl: w},
	})
}

// listView is what a list shows, cut to its height: Bubbles v2.2.2's list
// draws its title, its help and "No items." whatever its height, so a list
// shorter than those (a few lines, as a spring sizing it passes through)
// draws taller than its height (charmbracelet/bubbles#1146). The export
// does the same (listViewDecl).
func listView(l *list.Model) string {
	v := l.View()
	if h := l.Height(); h > 0 {
		if lines := strings.Split(v, "\n"); len(lines) > h {
			v = strings.Join(lines[:h], "\n")
		}
	}
	return v
}

var listViewDecl = decl{key: "listView", name: "listView", shared: true, code: func(name string) string {
	return fmt.Sprintf(`// %[1]s is what a list shows, cut to its height: Bubbles v2.2.2's list
// draws its title, its help and "No items." whatever its height, so a short
// list draws taller than its height (charmbracelet/bubbles#1146). Drop this
// once fixed.
func %[1]s(l list.Model) string {
	v := l.View()
	if h := l.Height(); h > 0 {
		if lines := strings.Split(v, "\n"); len(lines) > h {
			v = strings.Join(lines[:h], "\n")
		}
	}
	return v
}
`, name)
}}

// ----- file picker -----

// pickerView is what a file picker shows, cut to its height: Bubbles
// v2.2.2's picker ends a listing that fills its height with an empty line
// more. The export does the same (pickerViewDecl).
func pickerView(p *filepicker.Model) string {
	v := p.View()
	if h := p.Height(); h > 0 {
		if lines := strings.Split(v, "\n"); len(lines) > h {
			v = strings.Join(lines[:h], "\n")
		}
	}
	return v
}

var pickerViewDecl = decl{key: "pickerView", name: "pickerView", shared: true, code: func(name string) string {
	return fmt.Sprintf(`// %[1]s is what a file picker shows, cut to its height: Bubbles v2.2.2's
// picker ends a listing that fills its height with an empty line more.
// Drop this once fixed.
func %[1]s(p filepicker.Model) string {
	v := p.View()
	if h := p.Height(); h > 0 {
		if lines := strings.Split(v, "\n"); len(lines) > h {
			v = strings.Join(lines[:h], "\n")
		}
	}
	return v
}
`, name)
}}

// pickerHeight is the height a file picker keeps when it hugs.
const pickerHeight = 10

func registerFilePicker(r *Registry) {
	type T = filepicker.Model
	w := &widgetOf[T]{
		// Its listings carry its ID.
		selfAddressed: true,
		setupOps:      filePickerSetup,
		init: func(Props) *cmdOp[T] {
			return &cmdOp[T]{code: "\x00.Init()", run: func(t *T) tea.Cmd { return readSamples(t, t.CurrentDirectory, t.ShowHidden) }}
		},
		update: func(t *T, msg tea.Msg) tea.Cmd {
			if m, ok := msg.(pickerDirMsg); ok {
				// The answer to a read, for this picker only (the program's
				// readDirMsg carries the picker's ID).
				if m.model == t && m.err == nil {
					setPickerFiles(t, m.entries)
				}
				return nil
			}
			var cmd tea.Cmd
			*t, cmd = t.Update(msg)
			if cmd != nil && classify(cmd) == cmdDir {
				// The picker reads the directory it moved to.
				return readSamples(t, t.CurrentDirectory, t.ShowHidden)
			}
			return cmd
		},
		keys:   &ownKeys[T]{typ: "filepicker.KeyMap", get: func(t *T) any { return t.KeyMap }, fresh: filepicker.New},
		sizeOn: func(*box) (bool, bool) { return false, true },
		sizeOps: func(_ Props, _, height dim) []op[T] {
			if !height.ok {
				return nil
			}
			n := height.n
			return []op[T]{
				{code: "\x00.SetHeight(" + height.code + ")", apply: func(t *T) { t.SetHeight(n) }},
				{
					// Bubbles v2.2.2's picker widens the rows it shows when it reads
					// a directory or gets a window size, not in SetHeight: a size
					// (which it ignores, AutoHeight being off) makes it show as
					// many rows as its new height. Drop this once fixed.
					code: "// Bubbles v2.2.2's picker shows as many rows as its height only once it\n" +
						"// reads a directory or gets a window size: an empty size (AutoHeight is\n" +
						"// off) makes it follow SetHeight now. Drop this once fixed.\n" +
						"\x00, _ = \x00.Update(tea.WindowSizeMsg{})",
					apply: func(t *T) { *t, _ = t.Update(tea.WindowSizeMsg{}) },
				},
			}
		},
		view: func(*Leaf) (string, func(*T) string) {
			return declTok("pickerView") + "(\x00)", pickerView
		},
		declsOf: func(Props) []decl { return []decl{pickerViewDecl} },
		evs: []*eventImpl{{
			spec:    EventSpec{Name: "selected", Label: "File selected", Value: "the path of the selected file", Help: "Enter selects the file under the cursor while the picker has the keyboard."},
			trigger: onAfter, param: "path", typ: "string",
			guard: func(param string) string {
				if param == "" {
					param = "_"
				}
				return "if ok, " + param + " := \x00.DidSelectFile(msg); ok"
			},
			fires: func(l live, msg tea.Msg) bool { ok, _ := valueOf[T](l).DidSelectFile(msg); return ok },
		}},
	}
	r.Register(&Kind{
		Name: "filepicker", Label: "File picker", Category: "Input", Icon: "▸", Palette: true, Word: "picker",
		Description: "Files and directories to choose from (bubbles/filepicker). The exported program lists its directory; the canvas and Play list the sample files.",
		// Both are drafts: what is not valid is left out, and said quietly.
		Warn: func(p Props) []PropWarning {
			var out []PropWarning
			if err := checkPickerDir(p.String("directory")); err != nil {
				out = append(out, PropWarning{Prop: "directory", Message: upperFirst(err.Error()) + ": the picker starts in the directory the program runs in."})
			}
			_, problems := parseSamples(p.String("files"))
			for _, m := range problems {
				out = append(out, PropWarning{Prop: "files", Message: m})
			}
			return out
		},
		Props: group([]PropSpec{
			{Name: "directory", Label: "Directory", Type: TypeString, Group: "Content", Default: ".",
				Help: "Where the exported program starts, relative to the directory it runs in."},
			{Name: "files", Label: "Sample files", Type: TypeText, Group: "Content", Default: "",
				Help: "What the canvas and Play show in that directory: one per line, indented under its directory; a directory ends with /, a file may end with its size in bytes."},
			{Name: "allowedTypes", Label: "File types", Type: TypeString, Group: "Content", Default: "", Help: "Endings it lets you select, such as .go .md; empty allows every file."},
			{Name: "allowFiles", Label: "Select files", Type: TypeBool, Group: "Content", Default: true},
			{Name: "allowDirs", Label: "Select directories", Type: TypeBool, Group: "Content", Default: false},
			{Name: "showHidden", Label: "Hidden files", Type: TypeBool, Group: "Content", Default: false},
			{Name: "showPermissions", Label: "Permissions", Type: TypeBool, Group: "Content", Default: true},
			{Name: "showSize", Label: "Sizes", Type: TypeBool, Group: "Content", Default: true},
			colorProp("selectedColor", "Selected", "Empty keeps the Bubbles default."),
			colorProp("directoryColor", "Directories", "Empty keeps the Bubbles default."),
		}, focusProps(false), []PropSpec{
			widthProp(Hug),
			{Name: "height", Label: "Height", Type: TypeSize, Group: "Layout", Default: map[string]any{"mode": Fixed, "value": float64(pickerHeight)}, Min: intp(0), Max: intp(MaxTerminal),
				Help: "Hug shows 10 rows, fixed is a number of rows, fill takes the space the container leaves."},
		}, spacingProps, borderProps, colorProps, overlayProps),
		Create: map[string]any{"files": "docs/\n  guide.md 2048\n  notes.txt 512\nsrc/\n  main.go 1300\nREADME.md 4100\ngo.mod 120"},
		Widget: &Widget{Package: "charm.land/bubbles/v2/filepicker", Type: "filepicker.Model", Focusable: true, impl: w},
	})
}

// allowedTypes splits a picker's file types.
func allowedTypes(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
}

func filePickerSetup(p Props) []op[filepicker.Model] {
	type T = filepicker.Model
	ops := []op[T]{{code: "filepicker.New()", apply: func(t *T) { *t = filepicker.New() }}}
	if dir := cleanDir(p.String("directory")); dir != "." {
		ops = append(ops, opf(func(t *T) { t.CurrentDirectory = dir }, "\x00.CurrentDirectory = %s", strconv.Quote(dir)))
	}
	ops = append(ops, op[T]{
		code:  "// The layout gives the picker its height.\n\x00.AutoHeight = false",
		apply: func(t *T) { t.AutoHeight = false },
	})
	if ts := allowedTypes(p.String("allowedTypes")); len(ts) > 0 {
		ops = append(ops, opf(func(t *T) { t.AllowedTypes = ts }, "\x00.AllowedTypes = %s", stringsCode(ts)))
	}
	flag := func(prop, field string, def bool, set func(*T, bool)) {
		if v := p.Bool(prop); v != def {
			ops = append(ops, opf(func(t *T) { set(t, v) }, "\x00.%s = %t", field, v))
		}
	}
	flag("allowFiles", "FileAllowed", true, func(t *T, v bool) { t.FileAllowed = v })
	flag("allowDirs", "DirAllowed", false, func(t *T, v bool) { t.DirAllowed = v })
	flag("showHidden", "ShowHidden", false, func(t *T, v bool) { t.ShowHidden = v })
	flag("showPermissions", "ShowPermissions", true, func(t *T, v bool) { t.ShowPermissions = v })
	flag("showSize", "ShowSize", true, func(t *T, v bool) { t.ShowSize = v })
	ops = append(ops, onField(behind(filepicker.DefaultStyles(), p.bg, fieldTok+".Styles."), func(t *T) *filepicker.Styles { return &t.Styles })...)
	if c := p.String("selectedColor"); c != "" {
		for _, f := range []string{"Cursor", "Selected"} {
			ops = append(ops, opf(func(t *T) {
				if f == "Cursor" {
					t.Styles.Cursor = t.Styles.Cursor.Foreground(lipgloss.Color(c))
				} else {
					t.Styles.Selected = t.Styles.Selected.Foreground(lipgloss.Color(c))
				}
			}, "\x00.Styles.%[1]s = \x00.Styles.%[1]s.Foreground(%[2]s)", f, colorCode(c)))
		}
	}
	if c := p.String("directoryColor"); c != "" {
		ops = append(ops, opf(func(t *T) { t.Styles.Directory = t.Styles.Directory.Foreground(lipgloss.Color(c)) },
			"\x00.Styles.Directory = \x00.Styles.Directory.Foreground(%s)", colorCode(c)))
	}
	b := resolveBox(p.node, p.kind, inherit{})
	if b.height.Mode == Hug {
		ops = append(ops, opf(func(t *T) { t.SetHeight(pickerHeight) }, "\x00.SetHeight(%d)", pickerHeight))
	}
	return ops
}

func cleanDir(dir string) string {
	if checkPickerDir(dir) != nil {
		return "."
	}
	return filepath.ToSlash(filepath.Clean(dir))
}
