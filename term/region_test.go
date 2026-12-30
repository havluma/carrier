package term

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/havluma/carrier/width"
)

// screen is a tiny terminal for the tests: it knows text, CR, LF, and the few
// escape sequences the region writes (cursor up/down/column, erase).
type screen struct {
	w, h   int
	rows   [][]rune
	x, y   int
	hidden bool
	main   [][]rune // the main screen while the alternate one is shown
	mx, my int
	mouse  bool
}

func newScreen(w, h int) *screen {
	s := &screen{w: w, h: h}
	for i := 0; i < h; i++ {
		s.rows = append(s.rows, []rune(strings.Repeat(" ", w)))
	}
	return s
}

func (s *screen) lf() {
	if s.y == s.h-1 {
		s.rows = append(s.rows[1:], []rune(strings.Repeat(" ", s.w)))
		return
	}
	s.y++
}

func (s *screen) Write(p []byte) (int, error) {
	str := string(p)
	for i := 0; i < len(str); {
		c := str[i]
		switch {
		case c == '\r':
			s.x = 0
			i++
		case c == '\n':
			s.lf()
			i++
		case c == 0x1b && i+1 < len(str) && str[i+1] == '[':
			j := i + 2
			for j < len(str) && (str[j] < 0x40 || str[j] > 0x7e) {
				j++
			}
			s.csi(str[i+2:j], str[j])
			i = j + 1
		default:
			r := []rune(str[i:])[0]
			if s.x >= s.w { // deferred wrap
				s.x = 0
				s.lf()
			}
			s.rows[s.y][s.x] = r
			s.x += width.Rune(r)
			i += len(string(r))
		}
	}
	return len(p), nil
}

func (s *screen) csi(params string, final byte) {
	n := 1
	if params != "" && params[0] != '?' {
		n = 0
		for _, c := range params {
			n = n*10 + int(c-'0')
		}
	}
	switch final {
	case 'A':
		s.y = max(0, s.y-n)
	case 'B':
		s.y = min(s.h-1, s.y+n)
	case 'G':
		s.x = n - 1
	case 'K':
		for x := s.x; x < s.w; x++ {
			s.rows[s.y][x] = ' '
		}
	case 'H':
		var r, c int
		fmt.Sscanf(params, "%d;%d", &r, &c)
		s.y, s.x = min(max(r-1, 0), s.h-1), min(max(c-1, 0), s.w-1)
	case 'J':
		if params == "2" {
			for y := range s.rows {
				s.rows[y] = []rune(strings.Repeat(" ", s.w))
			}
			break
		}
		for x := s.x; x < s.w; x++ {
			s.rows[s.y][x] = ' '
		}
		for y := s.y + 1; y < s.h; y++ {
			s.rows[y] = []rune(strings.Repeat(" ", s.w))
		}
	case 'h', 'l':
		switch params {
		case "?25":
			s.hidden = final == 'l'
		case "?1049": // the alternate screen: the main one waits, with its cursor
			if final == 'h' {
				s.main, s.mx, s.my = s.rows, s.x, s.y
				s.rows = newScreen(s.w, s.h).rows
			} else if s.main != nil {
				s.rows, s.x, s.y, s.main = s.main, s.mx, s.my, nil
			}
		case "?1000", "?1006":
			s.mouse = final == 'h'
		}
	case 'm':
	default:
		panic("unknown sequence " + params + string(final))
	}
}

func (s *screen) row(y int) string { return strings.TrimRight(string(s.rows[y]), " ") }

// at puts the cursor at the start of line y, like a shell prompt that was entered.
func (s *screen) at(y int) *screen { s.y, s.x = y, 0; return s }

type recorder struct {
	s *screen
	n int // bytes written
}

func (r *recorder) Write(p []byte) (int, error) { r.n += len(p); return r.s.Write(p) }

func TestRegionFirstDrawAndCursor(t *testing.T) {
	s := newScreen(20, 10)
	s.Write([]byte("$ ls\r\nfile\r\n"))
	r := NewRegion(s, 20)
	r.Draw([]string{"hint", "> abc", "   def"}, 1, 5)
	want := []string{"$ ls", "file", "hint", "> abc", "   def"}
	for i, w := range want {
		if s.row(i) != w {
			t.Errorf("row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 3 || s.x != 5 || s.hidden {
		t.Errorf("cursor at (%d,%d) hidden=%v, want (5,3)", s.x, s.y, s.hidden)
	}
	if r.Rows() != 3 {
		t.Errorf("rows %d", r.Rows())
	}
}

func TestRegionWritesOnlyWhatChanged(t *testing.T) {
	rec := &recorder{s: newScreen(20, 10).at(2)}
	r := NewRegion(rec, 20)
	r.Draw([]string{"one", "two", "three"}, 2, 5)
	rec.n = 0
	r.Draw([]string{"one", "two", "three"}, 2, 5)
	if rec.n != 0 {
		t.Errorf("an unchanged draw wrote %d bytes: idle must be silent", rec.n)
	}
	r.Draw([]string{"one", "TWO", "three"}, 2, 5)
	if rec.s.row(3) != "TWO" || rec.s.row(2) != "one" || rec.s.row(4) != "three" {
		t.Errorf("screen: %q %q %q", rec.s.row(2), rec.s.row(3), rec.s.row(4))
	}
	var buf bytes.Buffer
	r2 := NewRegion(&buf, 20)
	r2.Draw([]string{"one", "two", "three"}, 2, 5)
	buf.Reset()
	r2.Draw([]string{"one", "TWO", "three"}, 2, 5)
	out := buf.String()
	if !strings.Contains(out, "TWO") || strings.Contains(out, "one") || strings.Contains(out, "three") {
		t.Errorf("only the changed row should be written: %q", out)
	}
	if strings.Contains(out, "\x1b[2J") || strings.Contains(out, "\x1b[H") {
		t.Errorf("the whole screen was cleared: %q", out)
	}
}

func TestRegionGrowsAndShrinks(t *testing.T) {
	s := newScreen(20, 10).at(0)
	s.Write([]byte("top\r\n\r\n"))
	r := NewRegion(s, 20)
	r.Draw([]string{"a"}, 0, 1)
	r.Draw([]string{"a", "b", "c", "d"}, 3, 2)
	for i, w := range []string{"top", "", "a", "b", "c", "d"} {
		if s.row(i) != w {
			t.Errorf("grown: row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 5 || s.x != 2 {
		t.Errorf("cursor (%d,%d)", s.x, s.y)
	}
	r.Draw([]string{"a", "b"}, 1, 0)
	for i, w := range []string{"top", "", "a", "b", "", "", ""} {
		if s.row(i) != w {
			t.Errorf("shrunk: row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 3 || s.x != 0 {
		t.Errorf("cursor (%d,%d)", s.x, s.y)
	}
}

func TestRegionAtTheBottomScrolls(t *testing.T) {
	s := newScreen(20, 5).at(3)
	s.Write([]byte("last\r\n")) // the cursor is on the bottom row, fresh
	r := NewRegion(s, 20)
	r.Draw([]string{"x1", "x2", "x3"}, 2, 3)
	got := []string{s.row(2), s.row(3), s.row(4)}
	if strings.Join(got, "|") != "x1|x2|x3" {
		t.Errorf("rows: %q", got)
	}
	if s.row(1) != "last" {
		t.Errorf("what was above must stay: %q", s.row(1))
	}
	if s.y != 4 || s.x != 3 {
		t.Errorf("cursor (%d,%d)", s.x, s.y)
	}
	r.Draw([]string{"x1", "x2", "x3", "x4"}, 3, 0)
	got = []string{s.row(1), s.row(2), s.row(3), s.row(4)}
	if strings.Join(got, "|") != "x1|x2|x3|x4" {
		t.Errorf("rows: %q", got)
	}
}

func TestRegionPrintGoesAbove(t *testing.T) {
	s := newScreen(20, 10).at(2)
	r := NewRegion(s, 20)
	r.Draw([]string{"hint", ">", ""}, 1, 2)
	r.Print("hello\nworld")
	for i, w := range []string{"", "", "hello", "world", "hint", ">", ""} {
		if s.row(i) != w {
			t.Errorf("row %d = %q, want %q", i, s.row(i), w)
		}
	}
	if s.y != 5 || s.x != 2 {
		t.Errorf("cursor (%d,%d)", s.x, s.y)
	}
	r.Print("more\n")
	if s.row(4) != "more" || s.row(5) != "hint" {
		t.Errorf("rows %q %q", s.row(4), s.row(5))
	}
}

func TestRegionPrintBeforeDrawAndLongRows(t *testing.T) {
	s := newScreen(10, 6).at(0)
	r := NewRegion(s, 10)
	r.Print("hi")
	if s.row(0) != "hi" || s.y != 1 {
		t.Errorf("row0 %q y=%d", s.row(0), s.y)
	}
	r.Draw([]string{"0123456789ABCDEF"}, 0, 99) // wider than the screen: cut, cursor kept inside
	if s.row(1) != "0123456789" || s.y != 1 || s.x != 9 {
		t.Errorf("row1 %q cursor (%d,%d)", s.row(1), s.x, s.y)
	}
}

func TestRegionSetWidthAndClose(t *testing.T) {
	s := newScreen(20, 10).at(0)
	r := NewRegion(s, 20)
	r.Draw([]string{"a", "b"}, 1, 1)
	r.SetWidth(15)
	if s.row(0) != "a" || s.row(1) != "b" || s.row(2) != "" {
		t.Errorf("rows %q %q %q", s.row(0), s.row(1), s.row(2))
	}
	r.Draw([]string{"a", "b"}, 0, 0)
	r.Close()
	if s.y != 2 || s.x != 0 || s.hidden {
		t.Errorf("after Close the cursor is on the fresh line below: (%d,%d) hidden=%v", s.x, s.y, s.hidden)
	}
	if s.row(0) != "a" || s.row(1) != "b" {
		t.Errorf("Close must leave the rows")
	}
}

func TestRegionClear(t *testing.T) {
	s := newScreen(20, 10).at(1)
	r := NewRegion(s, 20)
	r.Draw([]string{"a", "b"}, 1, 1)
	r.Clear()
	if s.row(1) != "" || s.row(2) != "" || s.y != 1 || s.x != 0 {
		t.Errorf("rows %q %q cursor (%d,%d)", s.row(1), s.row(2), s.x, s.y)
	}
}

func TestResetPutsTheRegionBelowTheTextWhateverRowTheCursorWasOn(t *testing.T) {
	s := newScreen(20, 10).at(1)
	r := NewRegion(s, 20)
	r.Draw([]string{"a", "b", "c"}, 2, 0) // the cursor is on the last row of the region
	r.Reset("s1\ns2\ns3")
	want := make([]string, 10)
	copy(want, []string{"s1", "s2", "s3", "a", "b", "c"})
	for y, w := range want {
		if s.row(y) != w {
			t.Fatalf("after Reset row %d = %q, want %q", y, s.row(y), w)
		}
	}
	r.Draw([]string{"a", "b", "c2"}, 2, 0) // a redraw must not climb into the stream
	want[5] = "c2"
	for y, w := range want {
		if s.row(y) != w {
			t.Fatalf("after Draw row %d = %q, want %q", y, s.row(y), w)
		}
	}
}

func TestResetClearsScrollbackAndPrintsAgain(t *testing.T) {
	var out bytes.Buffer
	r := NewRegion(&out, 40)
	r.Draw([]string{"> box"}, 0, 5)
	out.Reset()
	r.Reset("one\ntwo")
	got := out.String()
	for _, want := range []string{"\x1b[2J", "\x1b[3J", "one\r\ntwo\r\n", "> box"} {
		if !strings.Contains(got, want) {
			t.Errorf("Reset wrote %q, missing %q", got, want)
		}
	}
	if strings.Index(got, "\x1b[3J") > strings.Index(got, "one") || strings.Index(got, "two") > strings.Index(got, "> box") {
		t.Errorf("wrong order: %q", got)
	}
	// while held it waits for Release
	r.Hold([]string{"x"}, []string{"> box"}, 0, 5, 5)
	out.Reset()
	r.Reset("new")
	if out.Len() != 0 {
		t.Errorf("held: Reset wrote %q", out.String())
	}
	r.Release()
	if !strings.Contains(out.String(), "new\r\n") || !strings.Contains(out.String(), "\x1b[3J") {
		t.Errorf("Release did not reset: %q", out.String())
	}
}
