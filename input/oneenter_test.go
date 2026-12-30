package input

import (
	"testing"

	"github.com/havluma/carrier/term"
)

// One Enter speaks with the default keys; Alt+Enter (ESC CR, which every
// terminal sends) makes a new line; a habitual second Enter sends nothing; a
// paste, bracketed or a burst, stays in the box until Enter.
func TestOneEnterSpeaks(t *testing.T) {
	b := NewBox()
	typed(b, "hi")
	act, text := press(b, "enter")
	if act != Send || text != "hi" || b.Value() != "" {
		t.Fatalf("one Enter must speak: %v %q (box %q)", act, text, b.Value())
	}
	if act, text := press(b, "enter"); act != None || text != "" {
		t.Errorf("a second Enter in the empty box sends nothing: %v %q", act, text)
	}

	typed(b, "a")
	var d term.Decoder
	for _, ev := range d.Feed([]byte("\x1b\r")) { // Alt+Enter as Windows Terminal sends it
		if act, _ := b.Handle(ev); act != None {
			t.Fatalf("Alt+Enter sent: %v", act)
		}
	}
	typed(b, "b")
	if act, text := press(b, "enter"); act != Send || text != "a\nb" {
		t.Errorf("a Alt+Enter b Enter is one message: %v %q", act, text)
	}

	for _, ev := range d.Feed([]byte("\x1b[200~one\r\ntwo\r\nthree\x1b[201~")) {
		if act, _ := b.Handle(ev); act != None {
			t.Fatalf("a bracketed paste sent: %v", act)
		}
	}
	if act, text := press(b, "enter"); act != Send || text != "one\ntwo\nthree" {
		t.Errorf("a pasted text is one message on Enter: %v %q", act, text)
	}
}
