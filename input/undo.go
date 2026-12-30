package input

import (
	"unicode"

	"github.com/havluma/carrier/term"
)

// maxUndo is how many steps of the box are kept to go back through.
const maxUndo = 200

// state is the box as it was: the text and the cursor.
type state struct {
	text []rune
	pos  int
}

// kind says what a change of the text was, so typing can be grouped.
type kind uint8

const (
	other    kind = iota // a paste, a clear, a new line, a cut, a draft...: a step of its own
	typing               // a character typed
	backward             // Backspace
	forward              // Delete
)

// run is the typing or deleting that goes on and may take one more key into
// its step: the cursor is where it left it, and space says whether the last
// character was a blank (a word is one step, with the blank that ends it).
type run struct {
	kind  kind
	pos   int
	space bool
}

func (b *Box) snap() state { return state{text: append([]rune(nil), b.ed.text...), pos: b.ed.pos} }

// keep puts s on the undo stack (the oldest goes when it is full).
func (b *Box) keep(s state) {
	b.undo = append(b.undo, s)
	if over := len(b.undo) - maxUndo; over > 0 {
		b.undo = append([]state(nil), b.undo[over:]...)
	}
}

// forget empties undo and redo (a new text: sent, restored).
func (b *Box) forget() { b.undo, b.redo, b.run = nil, nil, run{} }

// edited records that the text changed from before: a new step, or one more
// key in the step that is going on. New text ends redo.
func (b *Box) edited(before state, ev term.Event, hadSel bool) {
	b.redo = nil
	k, space := other, false
	if ev.Type == term.KeyEvent && !hadSel {
		switch {
		case ev.Code == term.CodeRune && ev.Mod&(term.ModCtrl|term.ModAlt) == 0:
			k, space = typing, unicode.IsSpace(ev.Rune)
		case ev.Code == term.CodeBackspace && ev.Mod == 0 && before.pos > 0:
			k, space = backward, unicode.IsSpace(before.text[before.pos-1])
		case ev.Code == term.CodeDelete && ev.Mod == 0 && before.pos < len(before.text):
			k, space = forward, unicode.IsSpace(before.text[before.pos])
		}
	}
	r := b.run
	same := k != other && r.kind == k && r.pos == before.pos
	if same {
		switch k {
		case backward:
			same = !(space && !r.space) // a blank after letters starts a new step
		default:
			same = !(r.space && !space) // a letter after a blank starts a new step
		}
	}
	if !same {
		b.keep(before)
	}
	b.run = run{}
	if k != other {
		b.run = run{kind: k, pos: b.ed.pos, space: space}
	}
}

// restore puts a state in the box.
func (b *Box) restore(s state) {
	b.ed.text = append([]rune(nil), s.text...)
	b.ed.sel, b.ed.want = -1, -1
	b.ed.pos = min(max(s.pos, 0), len(b.ed.text))
	b.cyc, b.run = nil, run{}
	b.histAt, b.draft = len(b.hist), ""
}

// back goes one step back (Ctrl+Z).
func (b *Box) back() {
	n := len(b.undo)
	if n == 0 {
		b.flash = "nothing to undo"
		return
	}
	b.redo = append(b.redo, b.snap())
	s := b.undo[n-1]
	b.undo = b.undo[:n-1]
	b.restore(s)
}

// again goes one step forward again (Ctrl+Y).
func (b *Box) again() {
	n := len(b.redo)
	if n == 0 {
		b.flash = "nothing to redo"
		return
	}
	b.keep(b.snap())
	s := b.redo[n-1]
	b.redo = b.redo[:n-1]
	b.restore(s)
}

// clear empties the box (Esc), one step that can be undone. The text is
// gone from the saved box too (the host saves what Changed says); the
// drafts kept with Ctrl+S stay.
func (b *Box) clear() {
	b.ed.sel = -1
	if len(b.ed.text) == 0 {
		return
	}
	b.ed.Reset()
	b.histAt, b.draft = len(b.hist), ""
	b.flash = "cleared: Ctrl+Z brings it back"
}
