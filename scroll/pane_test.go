package scroll

import (
	"fmt"
	"strings"
	"testing"
)

func rows(from, to int) []string {
	var out []string
	for i := from; i <= to; i++ {
		out = append(out, fmt.Sprint("r", i))
	}
	return out
}

func win(p *Pane, h int) string { return strings.Join(p.Window(h), " ") }

func TestFollowsTheEndByDefault(t *testing.T) {
	var p Pane
	p.Add(rows(1, 10))
	if p.Scrolled() || win(&p, 4) != "r7 r8 r9 r10" {
		t.Errorf("live: %v %q", p.Scrolled(), win(&p, 4))
	}
	p.Add(rows(11, 12))
	if win(&p, 4) != "r9 r10 r11 r12" || p.Unseen() != 0 {
		t.Errorf("live follows: %q %d", win(&p, 4), p.Unseen())
	}
}

func TestPageIsTheScreenMinusTwo(t *testing.T) {
	for h, want := range map[int]int{30: 28, 5: 3, 3: 1, 2: 1, 1: 1, 0: 1} {
		if got := Page(h); got != want {
			t.Errorf("Page(%d) = %d, want %d", h, got, want)
		}
	}
	var p Pane
	p.Add(rows(1, 100))
	p.PageUp(10) // a page is 8 rows: 2 rows of the last page stay in view
	if win(&p, 10) != "r83 r84 r85 r86 r87 r88 r89 r90 r91 r92" {
		t.Errorf("page up: %q", win(&p, 10))
	}
	p.PageDown(10)
	if p.Scrolled() || win(&p, 10) != "r91 r92 r93 r94 r95 r96 r97 r98 r99 r100" {
		t.Errorf("page down is back live: %q", win(&p, 10))
	}
}

func TestStopsAtTheStartAndTheEnd(t *testing.T) {
	var p Pane
	p.Add(rows(1, 20))
	for i := 0; i < 10; i++ {
		p.PageUp(8)
	}
	if win(&p, 8) != "r1 r2 r3 r4 r5 r6 r7 r8" {
		t.Errorf("top: %q", win(&p, 8))
	}
	p.Up(5, 8) // already at the top
	if win(&p, 8) != "r1 r2 r3 r4 r5 r6 r7 r8" {
		t.Errorf("past the top: %q", win(&p, 8))
	}
	p.Down(1000)
	if p.Scrolled() {
		t.Error("past the end")
	}
	p.Top(8)
	if win(&p, 8) != "r1 r2 r3 r4 r5 r6 r7 r8" {
		t.Errorf("Top: %q", win(&p, 8))
	}
	p.Bottom()
	if p.Scrolled() || win(&p, 8) != "r13 r14 r15 r16 r17 r18 r19 r20" {
		t.Errorf("Bottom: %q", win(&p, 8))
	}
}

func TestAShortStreamHasNowhereToScroll(t *testing.T) {
	var p Pane
	p.Add(rows(1, 3))
	p.PageUp(10)
	p.Top(10)
	if p.Scrolled() || win(&p, 10) != "r1 r2 r3" {
		t.Errorf("%v %q", p.Scrolled(), win(&p, 10))
	}
}

func TestNewRowsDoNotMoveTheViewAndAreCounted(t *testing.T) {
	var p Pane
	p.Add(rows(1, 50))
	p.PageUp(10)
	before := win(&p, 10)
	p.Add([]string{"", "head", "words", "more words"}) // a block: a blank row, then text
	if win(&p, 10) != before {
		t.Errorf("the view moved: %q -> %q", before, win(&p, 10))
	}
	if p.Unseen() != 3 {
		t.Errorf("unseen %d, want 3 (the blank row is not news)", p.Unseen())
	}
	if h := Horizon(p.Unseen()); !strings.Contains(h, "↓ 3 new · End to follow") || !strings.Contains(h, "\x1b[2m") {
		t.Errorf("horizon %q", h)
	}
	p.PageDown(10) // not at the end yet
	if !p.Scrolled() || p.Unseen() != 3 {
		t.Errorf("still looking back keeps the count: %v %d", p.Scrolled(), p.Unseen())
	}
	p.Bottom()
	if p.Unseen() != 0 {
		t.Errorf("Bottom clears the count: %d", p.Unseen())
	}
	if !strings.Contains(win(&p, 10), "more words") {
		t.Errorf("back live shows the new rows: %q", win(&p, 10))
	}
}

func TestReachingTheEndByScrollingClearsTheCount(t *testing.T) {
	var p Pane
	p.Add(rows(1, 30))
	p.Up(2, 10)
	p.Add(rows(31, 33))
	if p.Unseen() != 3 {
		t.Fatalf("unseen %d", p.Unseen())
	}
	p.Down(5) // 2 + 3 rows: the end
	if p.Scrolled() || p.Unseen() != 0 {
		t.Errorf("%v %d", p.Scrolled(), p.Unseen())
	}
}

func TestHorizonWithNothingNew(t *testing.T) {
	if h := Horizon(0); !strings.Contains(h, "End to follow") || strings.Contains(h, "new") {
		t.Errorf("%q", h)
	}
}

func TestTheOldestRowsGoWhenThereAreTooMany(t *testing.T) {
	p := Pane{Max: 10}
	p.Add(rows(1, 8))
	p.Add(rows(9, 15))
	if p.Len() != 10 || p.Window(10)[0] != "r6" {
		t.Errorf("%d %q", p.Len(), p.Window(10))
	}
	p.Top(4)
	if win(&p, 4) != "r6 r7 r8 r9" {
		t.Errorf("%q", win(&p, 4))
	}
}

func TestNothingScrolls(t *testing.T) {
	var p Pane
	p.PageUp(10)
	p.Top(10)
	p.Down(3)
	if p.Scrolled() || len(p.Window(10)) != 0 {
		t.Error("an empty stream")
	}
}

func TestResetReplacesRowsAndGoesToTheEnd(t *testing.T) {
	var p Pane
	p.Add(rows(1, 10))
	p.Up(3, 4)
	p.Reset(rows(1, 20))
	if p.Scrolled() || p.Len() != 20 || win(&p, 2) != "r19 r20" {
		t.Errorf("reset: %v %d %q", p.Scrolled(), p.Len(), win(&p, 2))
	}
}
