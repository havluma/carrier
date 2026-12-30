// Package term is the carrier's own terminal layer: raw mode, keys and resizes
// as events, and a region at the bottom of the screen that is drawn without
// ever redrawing the whole screen.
//
// Input is event-driven. On Windows the console is read with ReadConsoleInputW
// (virtual terminal input) after a wait on the console handle; elsewhere with a
// blocking read; resizes come from the console event or from SIGWINCH. There
// is no timer and no polling loop: when nothing is typed, nothing runs.
package term

import (
	"strconv"
	"strings"
)

// Type says what an Event is.
type Type uint8

// The types of event.
const (
	KeyEvent    Type = iota + 1 // a key: Code, Rune, Mod
	PasteEvent                  // text pasted as one piece (bracketed paste): Text
	ResizeEvent                 // the window changed size: W, H
	ClosedEvent                 // the input ended (nothing more will come)
	TraceEvent                  // what was read, raw, only when Trace is set: Text
	MouseEvent                  // the mouse wheel turned (only while Region.Hold has asked for the mouse): Wheel
)

// Code is which key.
type Code uint8

// The keys. A character is CodeRune with Rune set; Ctrl+letter is CodeRune
// with the lower case letter in Rune and ModCtrl (Ctrl+J, which is a line
// feed, is Ctrl+J and not Enter).
const (
	CodeRune Code = iota
	CodeEnter
	CodeTab // with ModShift: Shift+Tab
	CodeBackspace
	CodeDelete
	CodeEsc
	CodeUp
	CodeDown
	CodeLeft
	CodeRight
	CodeHome
	CodeEnd
	CodePgUp
	CodePgDown
	CodeInsert
	CodeF1 // F1 .. F12 are CodeF1 .. CodeF1+11
)

// Mod are the modifier keys held with a key.
type Mod uint8

// The modifiers.
const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
)

// Event is something that happened at the terminal.
type Event struct {
	Type Type
	Code Code   // KeyEvent
	Rune rune   // KeyEvent with CodeRune
	Mod  Mod    // KeyEvent
	Text string // PasteEvent
	// Burst says a key came together with other input (in one read, or right
	// after one), as a paste does when the terminal sends no brackets. Typing
	// by hand is never that quick, so a host does not act on such an Enter.
	Burst bool
	W, H  int // ResizeEvent
	// Wheel is the way the mouse wheel turned (MouseEvent): -1 up (back in
	// time, toward the start of the stream), +1 down.
	Wheel int
}

// Key makes a key event (for tests and for programs that feed a box).
func Key(code Code, mod Mod) Event { return Event{Type: KeyEvent, Code: code, Mod: mod} }

// Rune makes the event of a typed character.
func Rune(r rune, mod Mod) Event { return Event{Type: KeyEvent, Code: CodeRune, Rune: r, Mod: mod} }

// F is the event of function key n (1..12).
func F(n int, mod Mod) Event { return Key(CodeF1+Code(n-1), mod) }

var codeNames = [...]string{"", "enter", "tab", "backspace", "delete", "esc", "up", "down", "left", "right", "home", "end", "pgup", "pgdown", "insert"}

// String says the event the way a person would write the key: "ctrl+shift+left",
// "f5", "a", "alt+enter".
func (e Event) String() string {
	switch e.Type {
	case PasteEvent:
		return "paste(" + strconv.Itoa(len([]rune(e.Text))) + ")"
	case ResizeEvent:
		return "resize " + strconv.Itoa(e.W) + "x" + strconv.Itoa(e.H)
	case TraceEvent:
		return e.Text
	case MouseEvent:
		if e.Wheel < 0 {
			return "wheel up"
		}
		return "wheel down"
	case ClosedEvent:
		return "closed"
	}
	var parts []string
	if e.Mod&ModCtrl != 0 {
		parts = append(parts, "ctrl")
	}
	if e.Mod&ModAlt != 0 {
		parts = append(parts, "alt")
	}
	if e.Mod&ModShift != 0 {
		parts = append(parts, "shift")
	}
	switch {
	case e.Code == CodeRune && e.Rune == ' ':
		parts = append(parts, "space")
	case e.Code == CodeRune:
		parts = append(parts, string(e.Rune))
	case e.Code >= CodeF1:
		parts = append(parts, "f"+strconv.Itoa(int(e.Code-CodeF1)+1))
	default:
		parts = append(parts, codeNames[e.Code])
	}
	return strings.Join(parts, "+")
}
