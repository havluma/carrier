package input

import (
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
)

// enterKey is a plain Enter; burst says it arrived together with other input.
func enterKey(burst bool) term.Event {
	e := term.Event{Type: term.KeyEvent, Code: term.CodeEnter}
	e.Burst = burst
	return e
}

// twiceBox is a box with the old keys: Ctrl+Enter sends, Enter twice speaks.
func twiceBox() *Box {
	b := NewBox()
	b.Keys.Send = "ctrl+enter"
	return b
}

func TestEnterTwiceSpeaks(t *testing.T) {
	b := twiceBox()
	typed(b, "one")
	if act, _ := press(b, "enter"); act != None || b.Value() != "one\n" {
		t.Fatalf("the first Enter is a new line: %v %q", act, b.Value())
	}
	typed(b, "two")
	press(b, "enter")
	act, text := press(b, "enter")
	if act != Send || text != "one\ntwo" || b.Value() != "" {
		t.Errorf("Enter on an empty last line speaks, the empty line dropped: %v %q %q", act, text, b.Value())
	}
	if h := b.History(); len(h) != 1 || h[0] != "one\ntwo" {
		t.Errorf("history: %q", h)
	}
	// Ctrl+Enter still speaks at once, where a terminal can tell it
	typed(b, "x")
	if act, text := press(b, "ctrl+enter"); act != Send || text != "x" {
		t.Errorf("Ctrl+Enter speaks: %v %q", act, text)
	}
	// Shift+Enter, Alt+Enter make lines, never speak; Ctrl+J does nothing
	typed(b, "x")
	for _, k := range []string{"shift+enter", "alt+enter", "shift+enter", "ctrl+j"} {
		if act, text := press(b, k); act != None || text != "" {
			t.Errorf("%s must not send: %v %q", k, act, text)
		}
	}
	if b.Value() != "x\n\n\n" {
		t.Errorf("Shift+Enter and Alt+Enter make lines: %q", b.Value())
	}
	// blanks on the last line count as empty
	b.SetValue("hi\n  ")
	if act, text := press(b, "enter"); act != Send || text != "hi" {
		t.Errorf("a blank last line speaks: %v %q", act, text)
	}
}

func TestEnterInAnEmptyBoxDoesNothing(t *testing.T) {
	b := NewBox()
	for i := 0; i < 3; i++ {
		if act, text := press(b, "enter"); act != None || text != "" || b.Value() != "" {
			t.Fatalf("Enter in an empty box: %v %q %q", act, text, b.Value())
		}
	}
	if strings.Contains(b.hint(), "nothing to send") {
		t.Errorf("Enter in an empty box is quiet: %q", b.hint())
	}
	b.Keys.Send = "ctrl+enter"
	if act, _ := press(b, "ctrl+enter"); act != None || !strings.Contains(b.hint(), "nothing to send") {
		t.Errorf("an empty box sends nothing: %v", act)
	}
	b.SetValue(" \n ")
	if act, _ := press(b, "enter"); act != None || b.Value() != " \n " {
		t.Errorf("a box with only blanks is empty too: %v %q", act, b.Value())
	}
}

func TestEnterTwiceOnlyAtTheEnd(t *testing.T) {
	b := twiceBox()
	b.SetValue("a\n\nb")
	press(b, "left", "left") // on the empty middle line, not at the end
	if act, _ := press(b, "enter"); act != None || b.Value() != "a\n\n\nb" {
		t.Errorf("Enter in the middle is a line: %v %q", act, b.Value())
	}
	b.SetValue("a\n")
	press(b, "left")
	if act, _ := press(b, "enter"); act != None || b.Value() != "a\n\n" {
		t.Errorf("the cursor not at the end: %v %q", act, b.Value())
	}
	b.SetValue("a\n")
	press(b, "shift+left") // a selection: Enter replaces it
	if act, _ := press(b, "enter"); act != None {
		t.Errorf("a selection: %v", act)
	}
}

func TestBurstEnterNeverSpeaks(t *testing.T) {
	b := twiceBox()
	typed(b, "a")
	for i := 0; i < 3; i++ {
		if act, _ := b.Handle(enterKey(true)); act != None {
			t.Fatalf("a pasted Enter sent: %v", act)
		}
	}
	if b.Value() != "a\n\n\n" {
		t.Errorf("a pasted Enter is a line: %q", b.Value())
	}
	if act, text := press(b, "enter"); act != Send || text != "a" {
		t.Errorf("a typed Enter after the paste speaks: %v %q", act, text)
	}
	// the same when Enter is the send key
	b.Keys.Send = "enter"
	typed(b, "b")
	if act, _ := b.Handle(enterKey(true)); act != None || b.Value() != "b\n" {
		t.Errorf("a pasted Enter is a line also then: %v %q", act, b.Value())
	}
}

func TestNoEnterTwice(t *testing.T) {
	b := twiceBox()
	b.Keys.NoEnterTwice = true
	typed(b, "a")
	if act, _ := press(b, "enter", "enter"); act != None || b.Value() != "a\n\n" {
		t.Errorf("Enter only makes lines: %v %q", act, b.Value())
	}
	if h := b.hint(); !strings.Contains(h, "Ctrl+Enter to speak · Enter new line") {
		t.Errorf("hint: %q", h)
	}
	if act, text := press(b, "ctrl+enter"); act != Send || text != "a" {
		t.Errorf("Ctrl+Enter speaks: %v %q", act, text)
	}
}

func TestEnterTwiceIgnoresTrailingBlanks(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		back   int // runes the cursor sits before the end
		speaks bool
		sent   string
	}{
		{"before trailing spaces", "hi\n   ", 3, true, "hi"},
		{"before trailing tab and CR", "hi\n\t\r", 2, true, "hi"},
		{"before trailing ZWSP", "hi\n\u200b", 1, true, "hi"},
		{"before trailing NBSP", "hi\n\u00a0\u00a0", 2, true, "hi"},
		{"cursor at end", "hi\n \u200b", 0, true, "hi"},
		{"real text after the cursor", "hi\nthere  ", 7, false, ""},
		{"real text then blanks, no empty line", "hi  ", 2, false, ""},
	}
	for _, c := range cases {
		b := twiceBox()
		b.ed.insert(c.text)
		for i := 0; i < c.back; i++ {
			press(b, "left")
		}
		act, text := press(b, "enter")
		if c.speaks && (act != Send || text != c.sent) {
			t.Errorf("%s: want send %q, got %v %q", c.name, c.sent, act, text)
		}
		if !c.speaks && (act != None || !strings.Contains(b.Value(), "\n")) {
			t.Errorf("%s: want a new line, got %v %q", c.name, act, b.Value())
		}
	}
}
