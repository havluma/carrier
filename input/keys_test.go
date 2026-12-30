package input

import (
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
)

func TestPasteNeverSends(t *testing.T) {
	b := NewBox()
	act, _ := b.Handle(term.Event{Type: term.PasteEvent, Text: "one\r\ntwo\nthree"})
	if act != None || b.Value() != "one\ntwo\nthree" {
		t.Errorf("a paste is text: %v %q", act, b.Value())
	}
	// a burst of keys with Enters in it (a paste the terminal did not mark) is text too
	b.SetValue("")
	for _, e := range []term.Event{term.Rune('a', 0), enterKey(true), enterKey(true), term.Rune('b', 0), enterKey(true), enterKey(true)} {
		if act, _ := b.Handle(e); act != None {
			t.Fatalf("Enter sent: %v", act)
		}
	}
	if b.Value() != "a\n\nb\n\n" {
		t.Errorf("%q", b.Value())
	}
}

func TestSendKeyIsOneValue(t *testing.T) {
	b := NewBox()
	if h := b.hint(); !strings.Contains(h, "Enter speaks · Alt+Enter new line") {
		t.Errorf("the hint says how to speak: %q", h)
	}
	// flipped: Ctrl+Enter sends, Enter twice speaks
	b.Keys.Send = "ctrl+enter"
	if h := b.hint(); !strings.Contains(h, "Enter twice to speak") {
		t.Errorf("flipped hint: %q", h)
	}
	// the default: Enter sends, Ctrl+Enter makes a line
	b.Keys.Send = ""
	typed(b, "hi")
	if act, _ := press(b, "ctrl+enter"); act != None || b.Value() != "hi\n" {
		t.Errorf("Ctrl+Enter is a line now: %v %q", act, b.Value())
	}
	b.SetValue("hi")
	if act, text := press(b, "enter"); act != Send || text != "hi" {
		t.Errorf("Enter sends: %v %q", act, text)
	}
}

func TestKeyName(t *testing.T) {
	for in, want := range map[string]string{"ctrl+enter": "Ctrl+Enter", "enter": "Enter", "alt+enter": "Alt+Enter"} {
		if got := keyName(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
