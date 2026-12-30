package input

import (
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
)

func TestUndoRedoWords(t *testing.T) {
	b := NewBox()
	typed(b, "hello big world")
	for i, want := range []string{"hello big ", "hello ", ""} {
		press(b, "ctrl+z")
		if b.Value() != want {
			t.Fatalf("undo %d: %q, want %q", i+1, b.Value(), want)
		}
	}
	press(b, "ctrl+z")
	if b.flash != "nothing to undo" {
		t.Errorf("flash %q", b.flash)
	}
	press(b, "ctrl+y", "ctrl+y")
	if b.Value() != "hello big " {
		t.Errorf("redo: %q", b.Value())
	}
	typed(b, "x") // new typing ends redo
	press(b, "ctrl+y")
	if b.Value() != "hello big x" || b.flash != "nothing to redo" {
		t.Errorf("redo after typing: %q %q", b.Value(), b.flash)
	}
	press(b, "ctrl+z")
	if b.Value() != "hello big " || b.ed.pos != 10 {
		t.Errorf("undo x: %q at %d", b.Value(), b.ed.pos)
	}
}

func TestEscClearsAndUndoRestores(t *testing.T) {
	b := NewBox()
	typed(b, "keep me")
	b.Changed()
	press(b, "esc")
	if b.Value() != "" || !b.Changed() || b.Saved().Box != "" {
		t.Fatalf("esc: %q", b.Value())
	}
	press(b, "esc") // empty box: nothing to clear, nothing to undo
	press(b, "ctrl+z")
	if b.Value() != "keep me" || b.ed.pos != 7 || !b.Changed() {
		t.Errorf("undo: %q at %d", b.Value(), b.ed.pos)
	}
	press(b, "ctrl+y")
	if b.Value() != "" {
		t.Errorf("redo: %q", b.Value())
	}
}

func TestUndoSteps(t *testing.T) {
	b := NewBox()
	typed(b, "ab")
	b.Handle(term.Event{Type: term.PasteEvent, Text: "PASTE"})
	press(b, "shift+enter")
	typed(b, "c")
	press(b, "backspace", "backspace", "backspace")
	for _, want := range []string{"abPASTE\n", "abPASTE\nc", "abPASTE\n", "abPASTE", "ab", ""} {
		press(b, "ctrl+z")
		if b.Value() != want {
			t.Fatalf("undo: %q, want %q", b.Value(), want)
		}
	}
	// a send starts clean; the cap holds
	typed(b, "x")
	press(b, "enter", "enter")
	press(b, "ctrl+z")
	if b.Value() != "" {
		t.Errorf("undo after send: %q", b.Value())
	}
	typed(b, strings.Repeat("a ", 300))
	if len(b.undo) != maxUndo {
		t.Errorf("stack %d", len(b.undo))
	}
}

func TestCtrlZYDecode(t *testing.T) {
	var d term.Decoder
	var got []string
	for _, e := range d.Feed([]byte{0x1a, 0x19}) {
		got = append(got, e.String())
	}
	if strings.Join(got, " ") != "ctrl+z ctrl+y" {
		t.Errorf("%v", got)
	}
}
