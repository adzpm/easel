package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"charm.land/bubbles/v2/filepicker"
	tea "charm.land/bubbletea/v2"

	"github.com/adzpm/parfait/core/doc"
)

// File pickers and the file system.
//
// The exported program's file picker reads the real file system, from the
// directory the design gives it. The browser has none: a file picker's
// design holds a small tree of sample files (the "files" prop), and the
// canvas and Play show those. The tree of every picker of the document is
// merged into one sample file system, each picker's below its directory,
// so that pickers that meet agree.
//
// The core runs the real bubbles/filepicker model. When it asks to read a
// directory (a command the core cannot run in the browser), the core reads
// the sample files instead and gives the model what its own readDir would
// have: the entries sorted the same way, hidden files left out the same
// way. The behavioural tests create the same files on disk, run the core
// against them (WithFiles) and the generated program in that directory: the
// program reads them with the real filepicker, and every frame must match.
// The export holds none of this: its picker starts in its directory.

// Limits of the sample files.
const (
	maxSampleFiles = 500
	maxSampleDepth = 8
	maxSampleSize  = 1 << 30 // bytes of one file
)

// sampleEntry is a file or a directory of the sample files.
type sampleEntry struct {
	name string
	dir  bool
	size int64
}

// sampleFS answers a file picker's directory reads.
type sampleFS interface {
	answer(r readRequest) tea.Msg
}

// readRequest is a file picker asking for a directory: the core's command
// in place of the picker's readDir.
type readRequest struct {
	model  *filepicker.Model
	dir    string
	hidden bool // the picker shows hidden files
}

// pickerDirMsg gives a file picker the entries of a directory, as the
// picker's readDirMsg does; with err set, it is the picker's errorMsg.
type pickerDirMsg struct {
	model   *filepicker.Model
	entries []os.DirEntry
	err     error
}

// readSamples is the command that reads a directory for a picker.
func readSamples(t *filepicker.Model, dir string, hidden bool) tea.Cmd {
	return func() tea.Msg { return readRequest{model: t, dir: dir, hidden: hidden} }
}

// pickerEntries sorts and filters directory entries as the file picker's
// readDir does: directories first, then by name; hidden files only when
// the picker shows them.
func pickerEntries(entries []os.DirEntry, hidden bool) []os.DirEntry {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir() == entries[j].IsDir() {
			return entries[i].Name() < entries[j].Name()
		}
		return entries[i].IsDir()
	})
	if hidden {
		return entries
	}
	var out []os.DirEntry
	for _, e := range entries {
		if isHidden, _ := filepicker.IsHidden(e.Name()); !isHidden {
			out = append(out, e)
		}
	}
	return out
}

// setPickerFiles is what the file picker's Update does with a readDirMsg:
// it takes the entries and widens the rows it shows. Bubbles keeps both
// fields unexported; the behavioural tests compare the result with the
// real picker reading the same files.
func setPickerFiles(t *filepicker.Model, entries []os.DirEntry) {
	v := reflect.ValueOf(t).Elem()
	field := func(name string) reflect.Value {
		f := v.FieldByName(name)
		return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
	}
	field("files").Set(reflect.ValueOf(entries))
	minIdx, maxIdx := field("minIdx"), field("maxIdx")
	bottom := int(minIdx.Int())
	if t.Height() >= 1 {
		bottom += t.Height() - 1
	}
	maxIdx.SetInt(int64(max(int(maxIdx.Int()), bottom)))
}

// virtualFS is the sample files of a document: directory path -> entries.
type virtualFS map[string][]sampleEntry

func (v virtualFS) answer(r readRequest) tea.Msg {
	list, ok := v[filepath.Clean(r.dir)]
	if !ok {
		return pickerDirMsg{model: r.model, err: fs.ErrNotExist}
	}
	entries := make([]os.DirEntry, len(list))
	for i, e := range list {
		entries[i] = sampleDirEntry{e}
	}
	return pickerDirMsg{model: r.model, entries: pickerEntries(entries, r.hidden)}
}

// diskFS reads the sample files the tests created under root.
type diskFS struct{ root string }

func (d diskFS) answer(r readRequest) tea.Msg {
	entries, err := os.ReadDir(filepath.Join(d.root, r.dir))
	if err != nil {
		return pickerDirMsg{model: r.model, err: err}
	}
	return pickerDirMsg{model: r.model, entries: pickerEntries(entries, r.hidden)}
}

// sampleDirEntry is a sample file as an os.DirEntry and its fs.FileInfo.
// Directories measure 4096 bytes, as on most Linux file systems; the
// program shows what its own file system says.
type sampleDirEntry struct{ e sampleEntry }

func (s sampleDirEntry) Name() string               { return s.e.name }
func (s sampleDirEntry) IsDir() bool                { return s.e.dir }
func (s sampleDirEntry) Type() fs.FileMode          { return s.Mode().Type() }
func (s sampleDirEntry) Info() (fs.FileInfo, error) { return s, nil }
func (s sampleDirEntry) Size() int64 {
	if s.e.dir {
		return 4096
	}
	return s.e.size
}
func (s sampleDirEntry) Mode() fs.FileMode {
	if s.e.dir {
		return fs.ModeDir | 0o755
	}
	return 0o644
}
func (s sampleDirEntry) ModTime() time.Time { return time.Time{} }
func (s sampleDirEntry) Sys() any           { return nil }

// sampleNode is a line of the sample files as written: a name, a size and
// the entries of a directory.
type sampleNode struct {
	entry    sampleEntry
	children []*sampleNode
}

// parseSamples reads the sample files of a picker: one entry per line,
// indented by two spaces (or a tab) per level; a name ending in "/" is a
// directory; a file's size in bytes may follow its name. A line that is
// not a valid entry is left out, with the entries indented under it, and
// problems says why, line by line: the text is a draft the user may be
// in the middle of typing, never refused.
func parseSamples(text string) (nodes []*sampleNode, problems []string) {
	count := 0
	problem := func(o *outline, err error) {
		problems = append(problems, fmt.Sprintf("Line %d: %v.", o.line, err))
	}
	var build func(os []*outline, depth int) []*sampleNode
	build = func(os []*outline, depth int) []*sampleNode {
		var out []*sampleNode
		seen := map[string]bool{}
		for _, o := range os {
			if count == maxSampleFiles {
				problem(o, fmt.Errorf("more than %d sample files: the rest are left out", maxSampleFiles))
				count++
			}
			if count > maxSampleFiles {
				return out
			}
			if depth > maxSampleDepth {
				problem(o, fmt.Errorf("sample files nest deeper than %d levels", maxSampleDepth))
				continue
			}
			n, err := sampleOf(o.text)
			if err == nil && seen[strings.ToLower(n.entry.name)] {
				err = fmt.Errorf("two sample files are named %q (some file systems cannot hold both)", n.entry.name)
			}
			if err != nil {
				problem(o, err)
				continue
			}
			count++
			seen[strings.ToLower(n.entry.name)] = true
			if len(o.children) > 0 && !n.entry.dir {
				problem(o.children[0], fmt.Errorf("the sample file %q holds files: end a directory's name with /", n.entry.name))
			} else {
				n.children = build(o.children, depth+1)
			}
			out = append(out, n)
		}
		return out
	}
	return build(parseOutline(text), 1), problems
}

// sampleOf reads one line of sample files.
func sampleOf(line string) (*sampleNode, error) {
	n := &sampleNode{}
	if name, ok := strings.CutSuffix(line, "/"); ok {
		n.entry = sampleEntry{name: name, dir: true}
	} else {
		name := line
		if i := strings.LastIndexAny(line, " \t"); i > 0 {
			if size, err := strconv.ParseInt(line[i+1:], 10, 64); err == nil {
				if size < 0 || size > maxSampleSize {
					return nil, fmt.Errorf("the sample file %q is larger than 1 GiB", strings.TrimSpace(line[:i]))
				}
				name, n.entry.size = strings.TrimRight(line[:i], " \t"), size
			}
		}
		n.entry.name = name
	}
	if err := checkName(n.entry.name, "sample file"); err != nil {
		return nil, err
	}
	return n, nil
}

// checkName refuses names that are not one portable file name; what says
// what the name is ("sample file", "directory").
func checkName(name, what string) error {
	switch {
	case name == "" || name == "." || name == "..":
		return fmt.Errorf("%q cannot name a %s", name, what)
	case len(name) > 255 || !utf8.ValidString(name):
		return fmt.Errorf("the %s name %q is too long or not UTF-8", what, name)
	case strings.ContainsAny(name, `/\`):
		return fmt.Errorf("the %s name %q holds a slash: put files in a directory by indenting them", what, name)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("the %s name %q holds a control character", what, name)
		}
	}
	return nil
}

// checkPickerDir checks a picker's directory: a relative path that stays
// below the directory the program runs in.
func checkPickerDir(dir string) error {
	if dir == "." {
		return nil
	}
	if !filepath.IsLocal(dir) || strings.Contains(dir, `\`) || len(dir) > 200 {
		return fmt.Errorf("the directory %q must be relative and stay below the directory the program runs in", dir)
	}
	for _, part := range strings.Split(filepath.ToSlash(filepath.Clean(dir)), "/") {
		if err := checkName(part, "directory"); err != nil {
			return err
		}
	}
	return nil
}

// readsSamples reports whether a kind is a file picker, which the canvas and
// Play give the sample files: the widget, or a form's field.
func readsSamples(kind string) bool { return kind == "filepicker" || kind == "formfilepicker" }

// samples merges the sample files of every file picker of the document,
// each below its directory, in document order: what a picker defines
// first stays. What a later picker loses that way is said on it (see
// sampleConflicts).
func (a *analysis) samples() virtualFS {
	v, _ := a.mergeSamples()
	return v
}

// sampleConflicts tells, by file picker, what of its sample files another
// picker earlier in the document already defines differently: a file where
// it has a directory, or the other way round, or a file of another size.
func (a *analysis) sampleConflicts() map[*doc.Node][]string {
	if a.conflicts == nil {
		_, a.conflicts = a.mergeSamples()
	}
	return a.conflicts
}

func (a *analysis) mergeSamples() (virtualFS, map[*doc.Node][]string) {
	v := virtualFS{".": nil}
	conflicts := map[*doc.Node][]string{}
	var picker *doc.Node
	conflict := func(dir string, want sampleEntry, got *sampleEntry) {
		p := filepath.ToSlash(filepath.Join(dir, want.name))
		switch {
		case got.dir && !want.dir:
			conflicts[picker] = append(conflicts[picker], fmt.Sprintf("%s is a directory in a file picker before this one: its file is left out.", p))
		case !got.dir && want.dir:
			conflicts[picker] = append(conflicts[picker], fmt.Sprintf("%s is a file in a file picker before this one: its directory is left out.", p))
		case !got.dir && got.size != want.size:
			conflicts[picker] = append(conflicts[picker], fmt.Sprintf("%s has another size in a file picker before this one, which it keeps.", p))
		}
	}
	add := func(dir string, e sampleEntry) *sampleEntry {
		for i := range v[dir] {
			if v[dir][i].name == e.name {
				return &v[dir][i]
			}
		}
		v[dir] = append(v[dir], e)
		if e.dir {
			if _, ok := v[filepath.Join(dir, e.name)]; !ok {
				v[filepath.Join(dir, e.name)] = nil
			}
		}
		return &v[dir][len(v[dir])-1]
	}
	var place func(dir string, nodes []*sampleNode)
	place = func(dir string, nodes []*sampleNode) {
		for _, n := range nodes {
			got := add(dir, n.entry)
			conflict(dir, n.entry, got)
			if got.dir && n.entry.dir {
				place(filepath.Join(dir, n.entry.name), n.children)
			}
		}
	}
	each := func(root *doc.Node) {
		doc.Walk(root, func(n *doc.Node) bool {
			if !readsSamples(n.Kind) {
				return true
			}
			picker = n
			p := props{node: n, kind: a.reg.Kind(n.Kind)}
			// What is not valid is left out, as the picker's setup does (see
			// cleanDir and parseSamples).
			dir := filepath.FromSlash(cleanDir(p.String("directory")))
			nodes, _ := parseSamples(p.String("files"))
			// The directories that lead to the picker's.
			at := "."
			if dir != "." {
				for _, part := range strings.Split(filepath.ToSlash(dir), "/") {
					got := add(at, sampleEntry{name: part, dir: true})
					if !got.dir {
						conflicts[n] = append(conflicts[n], fmt.Sprintf("%s is a file in a file picker before this one: this picker's directory and files are left out.", filepath.ToSlash(filepath.Join(at, part))))
						return true
					}
					at = filepath.Join(at, part)
				}
			}
			place(dir, nodes)
			return true
		})
	}
	for _, s := range a.doc.Screens {
		each(s.Root)
		for _, o := range s.Overlays {
			each(o)
		}
	}
	for _, c := range a.doc.Components {
		each(c.Root)
	}
	return v, conflicts
}

// WriteSamples creates the sample files of a document under root, as the
// behavioural tests do: directories 0755, files 0644 of their size.
func WriteSamples(reg *Registry, d *doc.Document, root string) error {
	return analyze(reg, d).samples().write(root)
}

func (v virtualFS) write(root string) error {
	dirs := make([]string, 0, len(v))
	for dir := range v {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		p := filepath.Join(root, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return err
		}
		if err := os.Chmod(p, 0o755); err != nil {
			return err
		}
		for _, e := range v[dir] {
			if e.dir {
				continue
			}
			f := filepath.Join(p, e.name)
			if err := os.WriteFile(f, nil, 0o644); err != nil {
				return err
			}
			if err := errors.Join(os.Truncate(f, e.size), os.Chmod(f, 0o644)); err != nil {
				return err
			}
		}
	}
	return nil
}

// sampleList lists the sample files as the generated tests create them:
// directories end with "/", files have their size.
func (v virtualFS) sampleList() []sampleFile {
	dirs := make([]string, 0, len(v))
	for dir := range v {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	var out []sampleFile
	for _, dir := range dirs {
		if dir != "." {
			out = append(out, sampleFile{path: filepath.ToSlash(dir) + "/"})
		}
		for _, e := range v[dir] {
			if !e.dir {
				out = append(out, sampleFile{path: filepath.ToSlash(filepath.Join(dir, e.name)), size: e.size})
			}
		}
	}
	return out
}

type sampleFile struct {
	path string
	size int64
}
