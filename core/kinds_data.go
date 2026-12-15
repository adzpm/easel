package core

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/list"
	"charm.land/lipgloss/v2/table"
	"charm.land/lipgloss/v2/tree"
)

// outline is a nested list typed as indented lines: two spaces (or a tab)
// per level.
type outline struct {
	text     string
	line     int // its line in the text, from 1
	children []*outline
}

func parseOutline(s string) []*outline {
	type level struct {
		depth int
		items *[]*outline
	}
	var root []*outline
	stack := []level{{-1, &root}}
	var last *outline
	lastDepth := -1
	n := 0
	for line := range strings.SplitSeq(s, "\n") {
		n++
		trimmed := strings.TrimLeft(line, " \t")
		if strings.TrimSpace(trimmed) == "" {
			continue
		}
		indent := line[:len(line)-len(trimmed)]
		depth := strings.Count(indent, "\t") + strings.Count(indent, " ")/2
		item := &outline{text: strings.TrimRight(trimmed, " \t\r"), line: n}
		if last != nil && depth > lastDepth {
			// One level deeper than the previous line, however far it is
			// indented.
			stack = append(stack, level{lastDepth + 1, &last.children})
			depth = lastDepth + 1
		}
		for len(stack) > 1 && stack[len(stack)-1].depth > depth {
			stack = stack[:len(stack)-1]
		}
		if depth < stack[len(stack)-1].depth {
			depth = stack[len(stack)-1].depth
		}
		top := stack[len(stack)-1]
		*top.items = append(*top.items, item)
		last, lastDepth = item, max(depth, 0)
		if top.depth < 0 {
			lastDepth = 0
		}
	}
	return root
}

var listEnumerators = map[string]struct {
	code string
	fn   list.Enumerator
}{
	"bullet":   {"lglist.Bullet", list.Bullet},
	"dash":     {"lglist.Dash", list.Dash},
	"asterisk": {"lglist.Asterisk", list.Asterisk},
	"arabic":   {"lglist.Arabic", list.Arabic},
	"alphabet": {"lglist.Alphabet", list.Alphabet},
	"roman":    {"lglist.Roman", list.Roman},
}

var treeEnumerators = map[string]struct {
	code string
	fn   tree.Enumerator
}{
	"default": {"tree.DefaultEnumerator", tree.DefaultEnumerator},
	"rounded": {"tree.RoundedEnumerator", tree.RoundedEnumerator},
}

// enumSpec styles list and tree enumerators: their color, the block
// background and the one cell of padding Lip Gloss puts after them.
func (l *Leaf) enumSpec() styleSpec {
	var s styleSpec
	fg := l.P.String("enumeratorColor")
	if fg == "" {
		fg = l.fg
	}
	s.foreground(fg)
	s.background(l.bg)
	paddingRight(1)(&s)
	return s
}

func registerData(r *Registry) {
	itemProps := []PropSpec{
		{Name: "enumeratorColor", Label: "Marker color", Type: TypeColor, Group: "Content", Default: "", Help: "Empty uses the text color."},
	}
	r.Register(&Kind{
		Name: "list", Label: "Static list", Category: "Content", Icon: "•", Palette: true, Word: "items", CreateIn: fillInColumn,
		Description: "A list drawn as it is (lipgloss/list). Indent a line by two spaces to nest it. For a list the user moves through, use List under Widgets.",
		Props: group([]PropSpec{
			{Name: "items", Label: "Items", Type: TypeText, Group: "Content", Default: "First\nSecond\nThird"},
			{Name: "enumerator", Label: "Marker", Type: TypeEnum, Group: "Content", Default: "bullet",
				Options: []Option{{"bullet", "Bullet •"}, {"dash", "Dash -"}, {"asterisk", "Asterisk *"}, {"arabic", "1. 2. 3."}, {"alphabet", "A. B. C."}, {"roman", "I. II. III."}}},
		}, itemProps, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Content: listContent,
		Emit:    listEmit,
	})
	r.Register(&Kind{
		Name: "tree", Label: "Tree", Category: "Content", Icon: "├", Palette: true, Word: "outline", CreateIn: fillInColumn,
		Description: "A tree (lipgloss/tree). Indent a line by two spaces to make it a child of the line above.",
		Props: group([]PropSpec{
			{Name: "root", Label: "Root", Type: TypeString, Group: "Content", Default: ".", Help: "Leave empty for a tree without a root line."},
			{Name: "items", Label: "Items", Type: TypeText, Group: "Content", Default: "src\n  main.go\n  view.go\ngo.mod"},
			{Name: "enumerator", Label: "Branches", Type: TypeEnum, Group: "Content", Default: "default",
				Options: []Option{{"default", "Square └──"}, {"rounded", "Rounded ╰──"}}},
		}, itemProps, sizeProps(Hug, Hug), alignProps, spacingProps, borderProps, colorProps, textAttrProps, overlayProps),
		Content: treeContent,
		Emit:    treeEmit,
	})
	tableBorders := []Option{{"normal", "Normal"}, {"rounded", "Rounded"}, {"thick", "Thick"}, {"double", "Double"}, {"hidden", "Hidden"}, {"ascii", "ASCII"}, {"markdown", "Markdown"}}
	r.Register(&Kind{
		Name: "table", Label: "Static table", Category: "Content", Icon: "▦", Palette: true, Word: "rows", CreateIn: fillInColumn,
		Description: "A table drawn as it is (lipgloss/table). One row per line, cells split by |, the first line is the header. For rows the user moves through, use Table under Widgets.",
		Props: group([]PropSpec{
			{Name: "rows", Label: "Rows", Type: TypeText, Group: "Content", Default: "Name | Role\nAda | Admin\nLinus | Maintainer"},
			{Name: "tableBorder", Label: "Lines", Type: TypeEnum, Group: "Content", Default: "rounded", Options: tableBorders},
			{Name: "lineColor", Label: "Line color", Type: TypeColor, Group: "Content", Default: ""},
			{Name: "headerColor", Label: "Header color", Type: TypeColor, Group: "Content", Default: ""},
			{Name: "headerBold", Label: "Bold header", Type: TypeBool, Group: "Content", Default: true},
			{Name: "cellPadding", Label: "Cell padding", Type: TypeInt, Group: "Content", Default: 1.0, Min: intp(0), Max: intp(10)},
			{Name: "rowLines", Label: "Lines between rows", Type: TypeBool, Group: "Content", Default: false},
			{Name: "columnLines", Label: "Lines between columns", Type: TypeBool, Group: "Content", Default: true},
		}, sizeProps(Hug, Hug), alignProps, spacingProps, colorProps, textAttrProps, overlayProps),
		Content: tableContent,
		Emit:    tableEmit,
	})
}

// listChain is the list built from items with the node's enumerator and
// styles, applied the same way at every level.
func listContent(_ *RenderContext, l *Leaf) string {
	enum := listEnumerators[l.P.String("enumerator")]
	es := l.enumSpec().Style()
	is := l.text.Style()
	var build func(items []*outline) *list.List
	build = func(items []*outline) *list.List {
		var args []any
		for _, it := range items {
			args = append(args, it.text)
			if len(it.children) > 0 {
				args = append(args, build(it.children))
			}
		}
		ls := list.New(args...).Enumerator(enum.fn).EnumeratorStyle(es)
		if len(l.text) > 0 {
			ls = ls.ItemStyle(is)
		}
		return ls
	}
	return build(parseOutline(l.P.String("items"))).String()
}

func listEmit(g *Emitter, l *Leaf) string {
	enum := listEnumerators[l.P.String("enumerator")]
	es := g.LocalStyle(l, "Marker", l.enumSpec())
	is := ""
	if len(l.text) > 0 {
		is = g.LocalStyle(l, "Item", l.text)
	}
	var build func(items []*outline, indent string) string
	build = func(items []*outline, indent string) string {
		var b strings.Builder
		b.WriteString("lglist.New(\n")
		for _, it := range items {
			b.WriteString(indent + "\t" + strconv.Quote(it.text) + ",\n")
			if len(it.children) > 0 {
				b.WriteString(indent + "\t" + build(it.children, indent+"\t") + ",\n")
			}
		}
		b.WriteString(indent + ").Enumerator(" + enum.code + ").EnumeratorStyle(" + es + ")")
		if is != "" {
			b.WriteString(".ItemStyle(" + is + ")")
		}
		return b.String()
	}
	return build(parseOutline(l.P.String("items")), "\t") + ".String()"
}

func treeContent(_ *RenderContext, l *Leaf) string {
	enum := treeEnumerators[l.P.String("enumerator")]
	var add func(t *tree.Tree, items []*outline) *tree.Tree
	add = func(t *tree.Tree, items []*outline) *tree.Tree {
		for _, it := range items {
			if len(it.children) > 0 {
				t.Child(add(tree.Root(it.text), it.children))
			} else {
				t.Child(it.text)
			}
		}
		return t
	}
	t := add(tree.Root(l.P.String("root")), parseOutline(l.P.String("items"))).
		Enumerator(enum.fn).
		EnumeratorStyle(l.enumSpec().Style())
	if len(l.text) > 0 {
		t = t.ItemStyle(l.text.Style()).RootStyle(l.text.Style())
	}
	return t.String()
}

func treeEmit(g *Emitter, l *Leaf) string {
	enum := treeEnumerators[l.P.String("enumerator")]
	es := g.LocalStyle(l, "Branch", l.enumSpec())
	var add func(items []*outline, indent string) string
	add = func(items []*outline, indent string) string {
		var b strings.Builder
		for _, it := range items {
			if len(it.children) > 0 {
				b.WriteString(indent + "\t" + "tree.Root(" + strconv.Quote(it.text) + ").Child(\n" + add(it.children, indent+"\t") + indent + "\t),\n")
			} else {
				b.WriteString(indent + "\t" + strconv.Quote(it.text) + ",\n")
			}
		}
		return b.String()
	}
	items := parseOutline(l.P.String("items"))
	var b strings.Builder
	b.WriteString("tree.Root(" + strconv.Quote(l.P.String("root")) + ")")
	if len(items) > 0 {
		b.WriteString(".\n\t\tChild(\n" + add(items, "\t\t") + "\t\t)")
	}
	b.WriteString(".\n\t\tEnumerator(" + enum.code + ").\n\t\tEnumeratorStyle(" + es + ")")
	if len(l.text) > 0 {
		is := g.LocalStyle(l, "Item", l.text)
		b.WriteString(".\n\t\tItemStyle(" + is + ").\n\t\tRootStyle(" + is + ")")
	}
	b.WriteString(".\n\t\tString()")
	return b.String()
}

func parseRows(s string) (headers []string, rows [][]string) {
	for line := range strings.SplitSeq(s, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		cells := strings.Split(line, "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if headers == nil {
			headers = cells
		} else {
			rows = append(rows, cells)
		}
	}
	return headers, rows
}

func (l *Leaf) tableSpecs() (header, cell, line styleSpec) {
	pad := l.P.Int("cellPadding")
	padding := func(s *styleSpec) {
		if pad > 0 {
			s.padding(Sides{0, pad, 0, pad})
		}
	}
	cell = l.textSpec(padding)
	if c := l.P.String("headerColor"); c != "" {
		// The header color replaces the text color.
		header.foreground(c)
		for _, call := range l.text {
			if !strings.HasPrefix(call.code, "Foreground(") {
				header = append(header, call)
			}
		}
	} else {
		header = l.textSpec()
	}
	header.flag("Bold", l.P.Bool("headerBold") && !l.P.Bool("bold"), lipgloss.Style.Bold)
	padding(&header)
	line = nil
	fg := l.P.String("lineColor")
	line.foreground(fg)
	line.background(l.bg)
	return header, cell, line
}

func tableContent(_ *RenderContext, l *Leaf) string {
	headers, rows := parseRows(l.P.String("rows"))
	hs, cs, ls := l.tableSpecs()
	header, cell := hs.Style(), cs.Style()
	t := table.New().
		Border(borders[l.P.String("tableBorder")].border()).
		BorderStyle(ls.Style()).
		BorderRow(l.P.Bool("rowLines")).
		BorderColumn(l.P.Bool("columnLines")).
		StyleFunc(func(row, _ int) lipgloss.Style {
			if row == table.HeaderRow {
				return header
			}
			return cell
		}).
		Headers(headers...).
		Rows(rows...)
	if l.KnownW {
		t = t.Width(l.InnerW)
	}
	return t.String()
}

func tableEmit(g *Emitter, l *Leaf) string {
	headers, rows := parseRows(l.P.String("rows"))
	hs, cs, ls := l.tableSpecs()
	header := g.LocalStyle(l, "Header", hs)
	cell := g.LocalStyle(l, "Cell", cs)
	line := g.LocalStyle(l, "Line", ls)
	quote := func(v []string) string {
		q := make([]string, len(v))
		for i, s := range v {
			q[i] = strconv.Quote(s)
		}
		return strings.Join(q, ", ")
	}
	var b strings.Builder
	b.WriteString("lgtable.New().\n")
	b.WriteString("\t\tBorder(" + borders[l.P.String("tableBorder")].code + ").\n")
	b.WriteString("\t\tBorderStyle(" + line + ").\n")
	if l.P.Bool("rowLines") {
		b.WriteString("\t\tBorderRow(true).\n")
	}
	if !l.P.Bool("columnLines") {
		b.WriteString("\t\tBorderColumn(false).\n")
	}
	b.WriteString("\t\tStyleFunc(func(row, _ int) lipgloss.Style {\n")
	b.WriteString("\t\t\tif row == lgtable.HeaderRow {\n\t\t\t\treturn " + header + "\n\t\t\t}\n")
	b.WriteString("\t\t\treturn " + cell + "\n\t\t}).\n")
	b.WriteString("\t\tHeaders(" + quote(headers) + ")")
	for _, r := range rows {
		b.WriteString(".\n\t\tRow(" + quote(r) + ")")
	}
	if l.W != "" {
		b.WriteString(".\n\t\tWidth(" + l.W + ")")
	}
	b.WriteString(".\n\t\tString()")
	return b.String()
}
