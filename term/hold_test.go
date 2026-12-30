package term

import (
	"strings"
	"testing"
)

func TestHoldShowsTheStreamAndReleaseBringsTheScreenBack(t *testing.T) {
	s := newScreen(20, 8)
	s.Write([]byte("$ run\r\n"))
	r := NewRegion(s, 20)
	r.Draw([]string{"hint", "> abc"}, 1, 5)
	r.Print("one\ntwo")
	before := []string{s.row(0), s.row(1), s.row(2), s.row(3), s.row(4)}
	if strings.Join(before, "|") != "$ run|one|two|hint|> abc" {
		t.Fatalf("screen: %q", before)
	}

	view := []string{"old 1", "old 2", "old 3"}
	r.Hold(view, []string{"more below", "hint", "> abc"}, 2, 5, 8)
	if !r.Held() || !s.mouse {
		t.Error("held: the alternate screen with the mouse on")
	}
	want := []string{"", "", "old 1", "old 2", "old 3", "more below", "hint", "> abc"}
	for i, w := range want {
		if s.row(i) != w {
			t.Errorf("held row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 7 || s.x != 5 {
		t.Errorf("cursor (%d,%d), want (5,7)", s.x, s.y)
	}

	// what is printed while held waits; the held screen does not change
	r.Print("three")
	if s.row(4) != "old 3" {
		t.Errorf("print leaked into the held screen: %q", s.row(4))
	}
	r.Draw([]string{"hint", "> abcd"}, 1, 6) // a plain draw is not shown either
	if s.row(7) != "> abc" {
		t.Errorf("draw leaked: %q", s.row(7))
	}

	r.Release()
	if r.Held() || s.mouse {
		t.Error("released: the mouse is off")
	}
	want = []string{"$ run", "one", "two", "three", "hint", "> abcd"}
	for i, w := range want {
		if s.row(i) != w {
			t.Errorf("released row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 5 || s.x != 6 {
		t.Errorf("cursor (%d,%d), want (6,5)", s.x, s.y)
	}
}

func TestHoldWritesOnlyWhatChangedAndIdleIsSilent(t *testing.T) {
	rec := &recorder{s: newScreen(20, 6)}
	r := NewRegion(rec, 20)
	lines := []string{"hint", "> "}
	r.Hold([]string{"a", "b", "c", "d"}, lines, 1, 2, 6)
	rec.n = 0
	r.Hold([]string{"a", "b", "c", "d"}, lines, 1, 2, 6)
	if rec.n != 0 {
		t.Errorf("an unchanged hold wrote %d bytes: idle must be silent", rec.n)
	}
	r.Hold([]string{"b", "c", "d", "e"}, lines, 1, 2, 6) // scrolled by one
	if rec.s.row(0) != "b" || rec.s.row(3) != "e" || rec.s.row(5) != ">" {
		t.Errorf("rows %q %q %q", rec.s.row(0), rec.s.row(3), rec.s.row(5))
	}
	rec.n = 0
	r.Hold([]string{"b", "c", "d", "e"}, lines, 1, 3, 6) // the cursor moved only
	if rec.n == 0 || rec.n > 20 {
		t.Errorf("a cursor move wrote %d bytes", rec.n)
	}
}

func TestHoldFitsTheScreen(t *testing.T) {
	s := newScreen(10, 4)
	r := NewRegion(s, 10)
	r.Hold([]string{"1", "2", "3", "4", "5"}, []string{"x", "y"}, 1, 0, 4) // two rows left for the view
	for i, w := range []string{"4", "5", "x", "y"} {
		if s.row(i) != w {
			t.Errorf("row %d = %q, want %q", i, s.row(i), w)
		}
	}
	r.Close() // leaves the alternate screen too
	if r.Held() {
		t.Error("Close releases")
	}
}
