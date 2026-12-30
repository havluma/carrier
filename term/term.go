package term

import (
	"errors"
	"os"
	"sync"

	xterm "golang.org/x/term"
)

// Term is the terminal in raw mode: Events brings what is typed (and resizes),
// Write draws.
type Term struct {
	in, out *os.File
	state   *xterm.State
	ev      chan Event
	done    chan struct{}
	once    sync.Once
	sys     sysState

	mu   sync.Mutex
	w, h int
}

// ErrNotTerminal is what Open says when input or output is not a terminal.
var ErrNotTerminal = errors.New("not a terminal")

const (
	pasteOn  = "\x1b[?2004h"
	pasteOff = "\x1b[?2004l"
	// a safety net on Close: the mouse is only on while Region.Hold shows the stream
	mouseOff = "\x1b[?1006l\x1b[?1000l"
)

// Open puts the terminal in raw mode (no echo, no line editing, keys come as
// they are typed), asks for bracketed paste, and starts reading. Close puts
// everything back; call it before the program ends.
func Open() (*Term, error) {
	t := &Term{in: os.Stdin, out: os.Stdout, ev: make(chan Event, 32), done: make(chan struct{})}
	if !xterm.IsTerminal(int(t.in.Fd())) || !xterm.IsTerminal(int(t.out.Fd())) {
		return nil, ErrNotTerminal
	}
	var err error
	if t.state, err = xterm.MakeRaw(int(t.in.Fd())); err != nil {
		return nil, err
	}
	t.w, t.h, _ = xterm.GetSize(int(t.out.Fd()))
	if err := t.start(); err != nil {
		_ = xterm.Restore(int(t.in.Fd()), t.state)
		return nil, err
	}
	_, _ = t.out.WriteString(pasteOn)
	return t, nil
}

// Events is what happens at the terminal: keys, pastes, resizes. Nothing is
// sent while nothing happens. It is never closed; ClosedEvent says the input
// ended.
func (t *Term) Events() <-chan Event { return t.ev }

// Size is the width and height of the terminal in columns and rows.
func (t *Term) Size() (w, h int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if w, h, err := xterm.GetSize(int(t.out.Fd())); err == nil {
		t.w, t.h = w, h
	}
	return max(t.w, 1), max(t.h, 1)
}

// Write writes to the terminal.
func (t *Term) Write(p []byte) (int, error) { return t.out.Write(p) }

// Close gives the terminal back: cooked mode, no bracketed paste, cursor
// shown. It is safe to call twice.
func (t *Term) Close() error {
	var err error
	t.once.Do(func() {
		_, _ = t.out.WriteString(pasteOff + mouseOff + "\x1b[?25h\x1b[0m")
		close(t.done)
		t.stop()
		err = xterm.Restore(int(t.in.Fd()), t.state)
	})
	return err
}

// send hands an event on, unless the terminal was closed.
func (t *Term) send(e Event) {
	select {
	case t.ev <- e:
	case <-t.done:
	}
}

// resized reports the size when it changed.
func (t *Term) resized() {
	t.mu.Lock()
	ow, oh := t.w, t.h
	t.mu.Unlock()
	w, h := t.Size()
	if w != ow || h != oh {
		t.send(Event{Type: ResizeEvent, W: w, H: h})
	}
}
