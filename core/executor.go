package core

import (
	"reflect"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The command executor. Bubble Tea runs the commands a model returns and
// sends their messages back; the runtime and the behavioural tests run them
// the same deterministic way:
//
//   - a command that answers at once (a batch, a sequence, a timer's
//     timeout, a stopwatch's start, a list's filter, tea.Quit) runs now, and
//     its message is delivered after the message being handled, in order;
//     batches and sequences are flattened, depth first;
//   - a command that waits for time with tea.Tick (a spinner's, a timer's
//     or a stopwatch's next tick, a progress bar's or a spring's next frame)
//     is held: the app keeps it with the time it is due, and runs it when
//     its clock reaches that time (see App.Advance). How long it waits is
//     known from the widget whose command it is (see routed): Bubble Tea's
//     tea.Tick does not say;
//   - a cursor blink, which waits for time otherwise, is left out: cursors
//     do not blink on the canvas or in Play;
//   - a command that reads the environment (the clipboard) is left out too;
//   - a file picker reading a directory answers from the design's sample
//     files in the core, and from the same files on disk in the tests.
//
// Commands are told apart by the name of their function, which the Go
// runtime keeps in every build. The generated tests classify them with the
// same table (harnessCommands) and fail on a command it does not list, so
// a Bubbles update that adds one cannot slip through.

// Kinds of command.
const (
	cmdUnknown = iota
	cmdRun     // answers at once: run it
	cmdTime    // waits for time, a cursor blink: left out
	cmdEnv     // reads the environment: left out
	cmdDir     // a file picker reads a directory
	// cmdExec hands the terminal to another program (tea.Exec,
	// tea.ExecProcess): its callback's message arrives later, outside any
	// command's return value, so no reply routing sees it, and neither the
	// canvas nor Play can show it. No generated code may give one: the
	// runtime reports it like an unknown command, and the generated tests
	// fail on it.
	cmdExec
	// cmdTick waits for time with tea.Tick: the executor holds it until it
	// is due (see heldMsg).
	cmdTick
)

// commandKinds classifies the commands of Bubble Tea and Bubbles by the name
// of their function: a name ending in "." or "[" is a prefix.
var commandKinds = []struct {
	name string
	kind int
}{
	{"charm.land/bubbletea/v2.compactCmds[", cmdRun}, // tea.Batch, tea.Sequence
	{"charm.land/bubbletea/v2.Quit", cmdRun},
	{"charm.land/bubbletea/v2.Tick.", cmdTick},
	// A spinner's first tick answers at once.
	{"charm.land/bubbles/v2/spinner.Model.Tick-fm", cmdRun},
	{"charm.land/bubbles/v2/cursor.(*Model).Blink.", cmdTime},
	{"charm.land/bubbles/v2/list.(*Model).NewStatusMessage.", cmdTime},
	{"charm.land/bubbles/v2/cursor.Blink", cmdRun},
	{"charm.land/bubbles/v2/textinput.Blink", cmdRun},
	{"charm.land/bubbles/v2/textarea.Blink", cmdRun},
	{"charm.land/bubbles/v2/textinput.Paste", cmdEnv},
	{"charm.land/bubbles/v2/textarea.Paste", cmdEnv},
	{"charm.land/bubbles/v2/timer.Model.startStop.", cmdRun},
	{"charm.land/bubbles/v2/timer.Model.timedout.", cmdRun},
	{"charm.land/bubbles/v2/stopwatch.Model.Start.", cmdRun},
	{"charm.land/bubbles/v2/stopwatch.Model.Stop.", cmdRun},
	{"charm.land/bubbles/v2/stopwatch.Model.Reset.", cmdRun},
	{"charm.land/bubbles/v2/list.filterItems.", cmdRun},
	{"charm.land/bubbles/v2/filepicker.Model.readDir.", cmdDir},
	// Huh: moving between fields and groups, and the refresh of the fields
	// of the group shown (their TitleFunc and the like, which parfait does not
	// design: they answer nothing).
	{"charm.land/huh/v2.NextField", cmdRun},
	{"charm.land/huh/v2.PrevField", cmdRun},
	{"charm.land/huh/v2.nextGroup", cmdRun},
	{"charm.land/huh/v2.prevGroup", cmdRun},
	{"charm.land/huh/v2.(*Group).Init.func1", cmdRun},
	// The size of the window, which a form asks for when it starts: the
	// program has it already, and the tests send sizes of their own.
	{"charm.land/bubbletea/v2.RequestWindowSize", cmdEnv},
	// Another program in the terminal (a text field's external editor).
	{"charm.land/bubbletea/v2.ExecProcess.", cmdExec},
	{"charm.land/bubbletea/v2.Exec.", cmdExec},
}

// coreCommands are the runtime's own commands: the messages a binding asks
// the app for, and the sample files a file picker reads.
var coreCommands = []struct {
	name string
	kind int
}{
	{"github.com/adzpm/parfait/core.msgCmd.", cmdRun},
	{"github.com/adzpm/parfait/core.readSamples.", cmdRun},
	// A widget's commands, wrapped so that their replies come back to it (see
	// routed.wrap): only commands that answer at once are.
	{"github.com/adzpm/parfait/core.(*routed).run-fm", cmdRun},
	// A form's command whose directory reads go to the sample files (see
	// redirect).
	{"github.com/adzpm/parfait/core.(*dirRedirect).run-fm", cmdRun},
	// A command held until it is due, with the time it waits (see heldMsg).
	{"github.com/adzpm/parfait/core.(*holding).run-fm", cmdRun},
	{"github.com/adzpm/parfait/core.(*holding).runMsg-fm", cmdRun},
	// The command of one of an event's bindings, in a test that delivers
	// their messages last binding first (see markBinding).
	{"github.com/adzpm/parfait/core.markBinding.", cmdRun},
}

// funcName is the name of a command's function.
func funcName(cmd tea.Cmd) string {
	if f := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()); f != nil {
		return f.Name()
	}
	return ""
}

func classify(cmd tea.Cmd) int {
	name := funcName(cmd)
	for _, table := range [][]struct {
		name string
		kind int
	}{commandKinds, coreCommands} {
		for _, c := range table {
			if name == c.name || (strings.HasSuffix(c.name, ".") || strings.HasSuffix(c.name, "[")) && strings.HasPrefix(name, c.name) {
				return c.kind
			}
		}
	}
	return cmdUnknown
}

// msgCmd is the command that sends a message, as the generated showScreen
// and goBack are.
func msgCmd(msg tea.Msg) tea.Cmd {
	return func() tea.Msg { return msg }
}

// cmdSlice returns the commands of a batch or a sequence message.
func cmdSlice(msg tea.Msg) ([]tea.Cmd, bool) {
	if b, ok := msg.(tea.BatchMsg); ok {
		return b, true
	}
	v := reflect.ValueOf(msg)
	if v.Kind() != reflect.Slice || v.Type().Elem() != reflect.TypeFor[tea.Cmd]() {
		return nil, false
	}
	out := make([]tea.Cmd, v.Len())
	for i := range out {
		out[i], _ = v.Index(i).Interface().(tea.Cmd)
	}
	return out, true
}

// expand runs the commands of cmd that answer at once and appends their
// messages to out, in order. Commands it does not know are reported to
// unknown and left out.
func expand(cmd tea.Cmd, out []tea.Msg, unknown func(string)) []tea.Msg {
	if cmd == nil {
		return out
	}
	switch classify(cmd) {
	case cmdRun:
	case cmdTime, cmdEnv:
		return out
	case cmdTick:
		// Only the widget whose command it is knows how long it waits: one
		// that reaches the executor unwrapped would be held wrong.
		if unknown != nil {
			unknown(funcName(cmd) + " (waits for a time parfait cannot tell)")
		}
		return out
	case cmdExec:
		if unknown != nil {
			unknown(funcName(cmd) + " (hands the terminal to another program)")
		}
		return out
	default:
		if unknown != nil {
			unknown(funcName(cmd))
		}
		return out
	}
	msg := cmd()
	if msg == nil {
		return out
	}
	if b, ok := msg.(boundMsg); ok {
		// The messages of one of an event's bindings, tagged with the
		// event and the binding (but those held for their time).
		n := len(out)
		out = expand(b.cmd, out, unknown)
		for j := n; j < len(out); j++ {
			if _, held := out[j].(heldMsg); !held {
				out[j] = taggedMsg{b.group, b.i, out[j]}
			}
		}
		return out
	}
	if cmds, ok := cmdSlice(msg); ok {
		for _, c := range cmds {
			out = expand(c, out, unknown)
		}
		return out
	}
	return append(out, msg)
}

// maxFollowUps bounds the messages one event leads to, against commands that
// would answer each other forever.
const maxFollowUps = 1000

// Replies. Most messages a widget's command answers with carry no address
// (a list's filter matches, a text input's paste): Bubble Tea delivers them
// whenever the command ends, to the whole program, by which time the
// keyboard, or the screen shown, may have moved on. The runtime and the
// exported program wrap the commands of every widget whose messages do not
// carry its ID (routed) so that they come back addressed to it (replyMsg),
// whatever has the keyboard when they arrive. The generated code declares
// the same three things (replyTo, routed, reply), and the executor of the
// tests sees through a routed command to the one it wraps.

// replyMsg is a reply addressed to the widget whose command gave it: the
// screen, then the focus path of the widget.
type replyMsg struct {
	screen, path string
	from         any // the widget's instance (see widgetImpl.instance)
	msg          tea.Msg
}

// routed is a command of one widget: its replies go back to the widget
// when address is set, and the tea.Tick commands it leads to are held for
// as long as wait says.
type routed struct {
	screen, path string
	from         any
	address      bool
	wait         func() time.Duration
	cmd          tea.Cmd
}

// wrap wraps one command of the widget so that its replies come back to it
// (see route). It is classified here, when it is wrapped: only a command
// that answers at once can give a reply now, so only such a command is
// wrapped (and the executor runs the wrapper like any command that answers
// at once), what it gives wrapped in turn; a tea.Tick is held with the time
// it waits; one that reads the environment or is unknown stays as it is,
// for the executor to leave out or report by its own name.
func (r *routed) wrap(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	switch classify(cmd) {
	case cmdRun:
		c := *r
		c.cmd = cmd
		return c.run
	case cmdTick:
		if r.wait != nil {
			return (&holding{wait: r.wait(), cmd: cmd}).run
		}
	}
	return cmd
}

// run is what the generated routed.run does: it runs the command, wraps the
// commands of a batch or a sequence the same way, and addresses every
// other message but Bubble Tea's own (see isReply).
func (r *routed) run() tea.Msg {
	msg := r.cmd()
	if cmds, ok := cmdSlice(msg); ok {
		v := reflect.ValueOf(msg)
		out := reflect.MakeSlice(v.Type(), len(cmds), len(cmds))
		for i, c := range cmds {
			out.Index(i).Set(reflect.ValueOf(r.wrap(c)))
		}
		return out.Interface()
	}
	if r.address && isReply(msg) {
		return replyMsg{screen: r.screen, path: r.path, from: r.from, msg: msg}
	}
	return msg
}

// heldMsg is a command the executor holds until the app's clock reaches
// the time it is due: a tea.Tick of a widget, with how long it waits, or a
// frame of the app's own springs, with its message.
type heldMsg struct {
	wait time.Duration
	cmd  tea.Cmd // run when it is due; its timer has fired by then
	msg  tea.Msg // or the message it gives, when the core made it
}

// holding is a tea.Tick of a widget with the time it waits: the executor
// runs it to learn that, and holds the tick (see heldMsg).
type holding struct {
	wait time.Duration
	cmd  tea.Cmd
}

func (h *holding) run() tea.Msg { return heldMsg{wait: h.wait, cmd: h.cmd} }

// holdFor is a command the executor holds for wait before it delivers msg:
// the app's own frames (see motion).
func holdFor(wait time.Duration, msg tea.Msg) tea.Cmd {
	return (&holding{wait: wait, cmd: func() tea.Msg { return msg }}).runMsg
}

func (h *holding) runMsg() tea.Msg { return heldMsg{wait: h.wait, msg: h.cmd()} }

// isReply reports whether a message a widget's command gave answers that
// widget alone: every message but Bubble Tea's own (quitting, the window's
// size). A list's filter matches, a text input's clipboard paste and Huh's
// moves between a form's fields carry no address of their own.
func isReply(msg tea.Msg) bool {
	t := reflect.TypeOf(msg)
	if t == nil {
		return false
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.PkgPath() != teaPkg
}

// teaPkg is Bubble Tea's package path.
const teaPkg = "charm.land/bubbletea/v2"

// boundMsg is what markBinding's command gives: the command of the i-th
// binding of an event that ran several (group numbers the event).
type boundMsg struct {
	group, i int
	cmd      tea.Cmd
}

// markBinding marks the command of the i-th binding of an event, in a test
// that delivers the messages of an event's bindings last binding first (see
// screenState.bindings).
func markBinding(group, i int, cmd tea.Cmd) tea.Cmd {
	return func() tea.Msg { return boundMsg{group, i, cmd} }
}

// taggedMsg is a message of the i-th binding of an event (see boundMsg),
// waiting in the executor's queue.
type taggedMsg struct {
	group, i int
	msg      tea.Msg
}

// untag returns the message a queue holds.
func untag(m tea.Msg) tea.Msg {
	if t, ok := m.(taggedMsg); ok {
		return t.msg
	}
	return m
}

// pick returns where in queue the message to deliver next is, at being the
// one next in order (ready, when set, tells which may go now). A message of
// one of an event's bindings gives way to the first ready one of the last
// of its bindings that still has one: the bindings' messages go last
// binding first, as Bubble Tea may deliver them, each binding's in order.
func pick(queue []tea.Msg, at int, ready func(j int) bool) int {
	first, ok := queue[at].(taggedMsg)
	if !ok {
		return at
	}
	best := at
	for j, m := range queue {
		if t, ok := m.(taggedMsg); ok && t.group == first.group && t.i > queue[best].(taggedMsg).i && (ready == nil || ready(j)) {
			best = j
		}
	}
	return best
}
