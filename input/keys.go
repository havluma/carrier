package input

import "strings"

// KeyMap is the keys a host may want to change, kept in one place. Keys are
// named as term.Event's String says them: "ctrl+enter", "enter", "alt+enter".
//
// By default one Enter speaks (a pasted Enter never does), and Alt+Enter makes
// a new line: every terminal sends it (ESC CR), while Shift+Enter and
// Ctrl+Enter are new lines only where the terminal tells them from Enter.
type KeyMap struct {
	// Send is the key that sends the text (default "enter"); every other Enter
	// (Shift, Alt, Ctrl) makes a new line. Send "ctrl+enter" turns the box
	// around: Enter makes a new line and Enter on an empty last line (Enter
	// twice) speaks, since a terminal may not tell Ctrl+Enter from Enter.
	Send string
	// NoEnterTwice turns Enter twice off (with a Send other than Enter): then
	// only Send speaks and Enter is always a new line.
	NoEnterTwice bool
	// TextEnds gives Ctrl+Home / Ctrl+End to the text (its start and end) instead
	// of the host, which otherwise jumps its stream to the top and back to the
	// live bottom with them (the actions ScrollTop and ScrollBottom; End in an
	// empty box is ScrollBottom too). PgUp / PgDn are always the host's.
	TextEnds bool
}

// DefaultKeys is what a Box uses when Keys is not set.
var DefaultKeys = KeyMap{Send: "enter"}

// twice says whether Enter on an empty last line speaks.
func (k KeyMap) twice() bool { return !k.NoEnterTwice && k.send() != "enter" }

func (k KeyMap) send() string {
	if k.Send == "" {
		return DefaultKeys.Send
	}
	return k.Send
}

// SendName is the send key as a person writes it ("Ctrl+Enter").
func (k KeyMap) SendName() string { return keyName(k.send()) }

// hint is the dim row that says the main keys, the way to speak first.
func (k KeyMap) hint(names bool) string {
	var h string
	switch {
	case k.twice():
		h = "Enter twice to speak"
	case k.send() == "enter":
		h = "Enter speaks · Alt+Enter new line"
	default:
		h = k.SendName() + " to speak · Enter new line"
	}
	if names {
		h += " · Tab names"
	}
	return h + " · Ctrl+S keep · Ctrl+D drafts · PgUp scroll"
}

func keyName(s string) string {
	parts := strings.Split(s, "+")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, "+")
}
