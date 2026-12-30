package scroll

import (
	"bytes"
	"strings"
	"testing"

	"github.com/havluma/carrier/input"
	"github.com/havluma/carrier/term"
)

func TestDoAndWheelMoveTheView(t *testing.T) {
	var p Pane
	p.Add(rows(1, 100))
	if p.Do(input.ScrollUp) || p.Wheel(term.Event{Type: term.MouseEvent, Wheel: -1}) {
		t.Error("nothing moves before the first Show: the view is not known")
	}
	var buf bytes.Buffer
	r := term.NewRegion(&buf, 40)
	lines := []string{"hint", "> "}
	p.Show(r, lines, 1, 2, 12) // 12 rows: 2 for the box, 1 for the horizon line, 9 for the view
	if p.view != 9 || p.Scrolled() || r.Held() {
		t.Fatalf("live: view %d scrolled %v held %v", p.view, p.Scrolled(), r.Held())
	}
	if !p.Do(input.ScrollUp) || win(&p, 9) != "r85 r86 r87 r88 r89 r90 r91 r92 r93" {
		t.Errorf("a page is 7 rows: %q", win(&p, 9))
	}
	if !p.Wheel(term.Event{Type: term.MouseEvent, Wheel: -1}) || win(&p, 9) != "r82 r83 r84 r85 r86 r87 r88 r89 r90" {
		t.Errorf("a notch is 3 rows: %q", win(&p, 9))
	}
	if !p.Wheel(term.Event{Type: term.MouseEvent, Wheel: 1}) || win(&p, 9) != "r85 r86 r87 r88 r89 r90 r91 r92 r93" {
		t.Errorf("wheel down: %q", win(&p, 9))
	}
	if p.Wheel(term.Event{Type: term.ResizeEvent}) {
		t.Error("a resize is not a wheel")
	}
	if !p.Do(input.ScrollTop) || win(&p, 9) != "r1 r2 r3 r4 r5 r6 r7 r8 r9" {
		t.Errorf("top: %q", win(&p, 9))
	}
	if p.Do(input.ScrollTop) || p.Do(input.ScrollUp) {
		t.Error("nothing moves at the top")
	}
	if !p.Do(input.ScrollBottom) || p.Scrolled() || p.Do(input.ScrollBottom) {
		t.Error("bottom, once")
	}
}

func TestShowHoldsWhileScrolledAndReleasesAtTheEnd(t *testing.T) {
	var p Pane
	p.Add(rows(1, 50))
	var buf bytes.Buffer
	r := term.NewRegion(&buf, 40)
	lines := []string{"hint", "> "}
	p.Show(r, lines, 1, 2, 12)
	if r.Held() {
		t.Fatal("live is not held")
	}
	p.Do(input.ScrollUp)
	buf.Reset()
	p.Show(r, lines, 1, 2, 12)
	out := buf.String()
	if !r.Held() || !strings.Contains(out, "\x1b[?1049h") || !strings.Contains(out, "\x1b[?1000h") {
		t.Fatalf("scrolled: held %v %q", r.Held(), out)
	}
	if !strings.Contains(out, "r35") || !strings.Contains(out, "looking back") {
		t.Errorf("the window and the horizon line are drawn: %q", out)
	}
	// new rows arrive: the view stays, the line says how many
	rowsNew := []string{"", "new head", "new words"}
	p.Add(rowsNew)
	r.Print(strings.Join(rowsNew, "\n"))
	buf.Reset()
	p.Show(r, lines, 1, 2, 12)
	if !strings.Contains(buf.String(), "↓ 2 new · End to follow") || strings.Contains(buf.String(), "new words") {
		t.Errorf("%q", buf.String())
	}
	// nothing changed: nothing is written (idle)
	buf.Reset()
	p.Show(r, lines, 1, 2, 12)
	if buf.Len() != 0 {
		t.Errorf("an idle Show wrote %q", buf.String())
	}
	p.Do(input.ScrollBottom)
	buf.Reset()
	p.Show(r, lines, 1, 2, 12)
	out = buf.String()
	if r.Held() || !strings.Contains(out, "\x1b[?1049l") || !strings.Contains(out, "new words") {
		t.Errorf("released, and the waiting rows are printed: held %v %q", r.Held(), out)
	}
}
