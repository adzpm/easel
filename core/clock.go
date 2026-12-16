package core

import (
	"runtime"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

// The app's clock. A command that waits for time (a tea.Tick: a spinner's
// next frame, a timer's next second, a progress bar's or a spring's next
// frame) is held with the time it is due, and runs when the clock reaches
// that time, as Bubble Tea runs it in a goroutine of its own when its timer
// fires. Play moves the clock with real time, the tests with a fake one
// (testing/synctest), the canvas never: it shows the design at rest.

// heldCmd is a command the app holds until it is due.
type heldCmd struct {
	seq int           // the order it was held in: the program holds them in the same order
	due time.Duration // when it is due, on the app's clock
	cmd tea.Cmd       // the tea.Tick, or nil when msg is set
	msg tea.Msg       // the message, for a command the core made
	// ch receives what cmd gives, when it runs in a goroutine of its own
	// (see runHeld).
	ch chan tea.Msg
}

// hold keeps a command until it is due.
func (app *App) hold(h heldMsg) {
	app.held = append(app.held, &heldCmd{seq: app.holds, due: app.now + max(0, h.wait), cmd: h.cmd, msg: h.msg})
	app.holds++
}

// Now is the time since the app started, on its clock.
func (app *App) Now() time.Duration { return app.now }

// NextDue returns when the next held command is due, on the app's clock;
// ok is false when none is held: nothing will happen until an input comes.
func (app *App) NextDue() (due time.Duration, ok bool) {
	if h := app.nextHeld(); h != nil {
		return h.due, true
	}
	return 0, false
}

// nextHeld is the held command that comes due first: the earliest, and of
// those due at the same time the one held first.
func (app *App) nextHeld() *heldCmd {
	var next *heldCmd
	for _, h := range app.held {
		if next == nil || h.due < next.due || h.due == next.due && h.seq < next.seq {
			next = h
		}
	}
	return next
}

// maxAdvanced bounds the messages one Advance delivers, against a spring or
// a ticker that would never stop asking for the next frame faster than
// time passes.
const maxAdvanced = 100000

// Advance moves the app's clock by d: every held command that comes due on
// the way runs at its time, in order, and the messages it leads to are
// delivered before the next one runs. A program that quits or crashes on
// the way stops the clock there.
//
// In the browser (see background), a held command whose timer has not
// fired yet stops the clock just before its time: the next Advance runs it.
func (app *App) Advance(d time.Duration) {
	end := app.now + max(0, d)
	for n := 0; !app.Quit && app.Crash == ""; n++ {
		h := app.nextHeld()
		if h == nil || h.due > end {
			break
		}
		if n == maxAdvanced {
			app.Truncated = true
			return
		}
		app.setNow(h.due)
		msg, ok := app.runHeld(h)
		if !ok {
			return
		}
		app.held = slices.DeleteFunc(app.held, func(x *heldCmd) bool { return x == h })
		app.Run(msg)
	}
	if !app.Quit && app.Crash == "" {
		app.setNow(end)
	}
}

// DeliverNext runs the next held command at its time and delivers what it
// leads to, as Advance does; it reports false when none is held. The tests
// step through time with it.
func (app *App) DeliverNext() (tea.Msg, bool) {
	h := app.nextHeld()
	if h == nil || app.Quit || app.Crash != "" {
		return nil, false
	}
	app.setNow(max(app.now, h.due))
	msg, ok := app.runHeld(h)
	if !ok {
		return nil, false
	}
	app.held = slices.DeleteFunc(app.held, func(x *heldCmd) bool { return x == h })
	return msg, true
}

// runHeld runs a held command that is due: a tea.Tick's timer has fired by
// then, since the clock never runs ahead of the time that really passed
// (the tests' fake clock is moved to the app's before, Play's clock follows
// real time and only ever falls behind it). In the browser a command must
// not block, so it runs in a goroutine of its own, and a timer a few
// microseconds short of its time (the clocks differ in their rounding)
// makes the clock stop there until the next Advance.
func (app *App) runHeld(h *heldCmd) (tea.Msg, bool) {
	if h.cmd == nil {
		return h.msg, true
	}
	if !app.background {
		return h.cmd(), true
	}
	if h.ch == nil {
		h.ch = make(chan tea.Msg, 1)
		cmd := h.cmd
		go func() { h.ch <- cmd() }()
	}
	for range 4 {
		select {
		case msg := <-h.ch:
			return msg, true
		default:
			runtime.Gosched()
		}
	}
	return nil, false
}

// InBackground makes the app run held commands without blocking (see
// runHeld): the browser cannot wait.
func InBackground() AppOption {
	return func(app *App) { app.background = true }
}

// OnClock tells fn the app's clock each time it moves, before what is due
// then runs: in the browser, the WebAssembly runtime's clock follows it
// while Play runs, so that a tea.Tick made at a time of the app's clock
// waits from that time, however late the browser runs the step.
func OnClock(fn func(now time.Duration)) AppOption {
	return func(app *App) { app.onClock = fn }
}

// setNow moves the app's clock.
func (app *App) setNow(now time.Duration) {
	app.now = now
	if app.onClock != nil {
		app.onClock(now)
	}
}
