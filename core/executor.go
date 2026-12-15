package core

import (
	"reflect"
	"runtime"
	"strings"
	"unsafe"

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
//   - a command that waits for time (a spinner's or a timer's next tick, a
//     cursor blink) is left out: Play mode sends those ticks on a timer and
//     the tests at chosen steps (see tickSpec);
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
	cmdTime    // waits for time: left out
	cmdEnv     // reads the environment: left out
	cmdDir     // a file picker reads a directory
)

// commandKinds classifies the commands of Bubble Tea and Bubbles by the name
// of their function: a name ending in "." or "[" is a prefix.
var commandKinds = []struct {
	name string
	kind int
}{
	{"charm.land/bubbletea/v2.compactCmds[", cmdRun}, // tea.Batch, tea.Sequence
	{"charm.land/bubbletea/v2.Quit", cmdRun},
	{"charm.land/bubbletea/v2.Tick.", cmdTime},
	{"charm.land/bubbletea/v2.Every.", cmdTime},
	{"charm.land/bubbles/v2/spinner.Model.Tick-fm", cmdTime},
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
}

// coreCommands are the runtime's own commands: the messages a binding asks
// the app for, and the sample files a file picker reads.
var coreCommands = []struct {
	name string
	kind int
}{
	{"github.com/adzpm/easel/core.msgCmd.", cmdRun},
	{"github.com/adzpm/easel/core.readSamples.", cmdRun},
}

// funcName is the name of a command's function.
func funcName(cmd tea.Cmd) string {
	if f := runtime.FuncForPC(reflect.ValueOf(cmd).Pointer()); f != nil {
		return f.Name()
	}
	return ""
}

func classify(cmd tea.Cmd) int {
	if r, ok := routedOf(cmd); ok {
		// A routed command answers at once when the command it wraps does.
		return classify(r.cmd)
	}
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

// Replies. Some messages a widget's command answers with carry no address
// (a list's filter matches): Bubble Tea delivers them whenever the command
// ends, by which time the keyboard, or the screen shown, may have moved on.
// The runtime and the exported program wrap the commands of such a widget
// (routed) so that those messages come back addressed to it (replyMsg),
// whatever has the keyboard when they arrive. The generated code declares
// the same three things (replyTo, routed, reply), and the executor of the
// tests sees through a routed command to the one it wraps.

// replyMsg is a reply addressed to the widget whose command gave it: the
// screen, then the focus path of the widget.
type replyMsg struct {
	screen, path string
	msg          tea.Msg
}

// routed is a command whose replies go back to one widget.
type routed struct {
	screen, path string
	cmd          tea.Cmd
	isReply      func(tea.Msg) bool
}

// routeTo wraps a widget's command so that its replies come back to it.
func routeTo(screen, path string, isReply func(tea.Msg) bool, cmd tea.Cmd) tea.Cmd {
	if cmd == nil || isReply == nil {
		return cmd
	}
	return (&routed{screen: screen, path: path, cmd: cmd, isReply: isReply}).run
}

// run is what the generated routed.run does: it runs the command, addresses
// a reply, and wraps the commands of a batch or a sequence the same way.
func (r *routed) run() tea.Msg {
	msg := r.cmd()
	if r.isReply(msg) {
		return replyMsg{screen: r.screen, path: r.path, msg: msg}
	}
	if cmds, ok := cmdSlice(msg); ok {
		v := reflect.ValueOf(msg)
		out := reflect.MakeSlice(v.Type(), len(cmds), len(cmds))
		for i, c := range cmds {
			out.Index(i).Set(reflect.ValueOf(routeTo(r.screen, r.path, r.isReply, c)))
		}
		return out.Interface()
	}
	return msg
}

// routedOf returns the routed command a command is, if it is one. A
// method value is a closure that holds its receiver after its code pointer;
// the core reads its own type only.
func routedOf(cmd tea.Cmd) (*routed, bool) {
	if reflect.ValueOf(cmd).Pointer() != routedRun {
		return nil, false
	}
	type methodValue struct {
		_ uintptr // the code
		r *routed
	}
	return (*(**methodValue)(unsafe.Pointer(&cmd))).r, true
}

var routedRun = reflect.ValueOf((&routed{}).run).Pointer()
