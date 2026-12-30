package term

import (
	"bytes"
	"io"
	"strconv"
	"strings"

	"github.com/havluma/carrier/width"
)

// Region is a few rows at the bottom of the screen that a program keeps up to
// date (an input box, a status line) while everything above it is ordinary
// output that the terminal scrolls and keeps. It never redraws the whole
// screen: a Draw writes only the rows that changed (nothing at all when
// nothing changed), and Print puts text above the region and draws it again
// below.
//
// The region starts at the cursor's row, which must be at the start of an
// empty line. It is meant for raw mode (lines are ended with CR LF here).
// After a resize, call SetWidth: how a terminal reflows rows that were already
// on the screen is its own business, so a stale row may stay in the scrollback.
type Region struct {
	w     io.Writer
	width int

	prev     []string // the rows on the screen now (empty: not drawn)
	at       int      // the row (from the top of the region) the cursor is on
	col      int
	want     []string // what Draw was last asked for
	wantRow  int
	wantCol  int
	haveWant bool

	styled  bool     // the terminal's style may be on after the last write
	alt     bool     // the held stream is on the alternate screen (hold.go)
	altPrev []string // the rows on the alternate screen now
	altRow  int
	altCol  int
	queued  []byte // what Print was given while held

	reset     bool // Reset was called while held: it is done on Release
	resetText string
}

// NewRegion makes a region that writes to w and clips its rows to width.
func NewRegion(w io.Writer, width int) *Region { return &Region{w: w, width: max(width, 1)} }

// Rows is how many rows the region takes on the screen now.
func (r *Region) Rows() int { return len(r.prev) }

// SetWidth tells the region the terminal got another width. It wipes the
// rows it drew and draws them again.
func (r *Region) SetWidth(w int) {
	r.width = max(w, 1)
	if r.alt { // the held rows are drawn again by the next Hold
		r.altPrev = nil
		return
	}
	if len(r.prev) == 0 {
		return
	}
	var b bytes.Buffer
	r.top(&b)
	b.WriteString("\x1b[J")
	r.prev, r.col = nil, 0
	if r.haveWant {
		r.draw(&b, r.want, r.wantRow, r.wantCol)
	}
	r.flush(&b)
}

// Draw makes the region show lines, with the cursor at (row, col) in the
// region (0-based; col counts columns). Each line must be one row: no line
// breaks; what is wider than the terminal is cut.
func (r *Region) Draw(lines []string, row, col int) {
	if len(lines) == 0 {
		lines = []string{""}
	}
	r.want, r.wantRow, r.wantCol, r.haveWant = lines, row, col, true
	if r.alt { // the stream is held: Release draws these
		return
	}
	if r.same(lines, row, col) {
		return
	}
	var b bytes.Buffer
	r.draw(&b, lines, row, col)
	r.flush(&b)
}

// Print writes text above the region (as ordinary output, wrapped by the
// caller) and draws the region again under it.
func (r *Region) Print(text string) {
	if r.alt {
		r.queued = append(r.queued, endLine(text)...)
		return
	}
	var b bytes.Buffer
	r.top(&b)
	b.WriteString("\x1b[J")
	if text != "" {
		r.styled = true // what the text left on is not known
		b.WriteString(crlf(text))
		if !strings.HasSuffix(text, "\n") {
			b.WriteString("\r\n")
		}
	}
	r.prev, r.col = nil, 0
	if r.haveWant {
		r.draw(&b, r.want, r.wantRow, r.wantCol)
	} else {
		b.WriteString("\x1b[?25h")
	}
	r.flush(&b)
}

// Reset wipes the screen and the terminal's scrollback and prints text (the
// whole stream, wrapped again by the caller for the new width) in their place,
// with the region drawn under it. A terminal does not reflow rows that the
// program wrapped itself, so after a resize this is how the old rows get the
// new width. While the stream is held, it is done on Release.
func (r *Region) Reset(text string) {
	if r.alt {
		r.reset, r.resetText, r.queued = true, text, nil
		return
	}
	var b bytes.Buffer
	b.WriteString("\x1b[0m\x1b[H\x1b[2J\x1b[3J")
	if text != "" {
		r.styled = true
		b.WriteString(crlf(text))
		if !strings.HasSuffix(text, "\n") {
			b.WriteString("\r\n")
		}
	}
	r.prev, r.at, r.col = nil, 0, 0 // the cursor is on the row under the text: the region's top
	if r.haveWant {
		r.draw(&b, r.want, r.wantRow, r.wantCol)
	} else {
		b.WriteString("\x1b[?25h")
	}
	r.flush(&b)
}

// Clear wipes the region and leaves the cursor where it began, for the
// program's own output (or the shell) to go on from there.
func (r *Region) Clear() {
	r.Release()
	var b bytes.Buffer
	r.top(&b)
	b.WriteString("\x1b[J\x1b[?25h\x1b[0m")
	r.prev, r.col, r.want, r.haveWant = nil, 0, nil, false
	r.flush(&b)
}

// Close leaves the region on the screen and the cursor on a fresh line under
// it, shown again.
func (r *Region) Close() {
	r.Release()
	var b bytes.Buffer
	if n := len(r.prev); n > 0 {
		if r.at < n-1 {
			b.WriteString("\x1b[" + strconv.Itoa(n-1-r.at) + "B")
		}
		b.WriteString("\r\n")
	}
	b.WriteString("\x1b[?25h\x1b[0m")
	r.prev, r.at, r.col, r.want, r.haveWant = nil, 0, 0, nil, false
	r.flush(&b)
}

func (r *Region) same(lines []string, row, col int) bool {
	if len(lines) != len(r.prev) || row != r.at || col != r.col {
		return false
	}
	for i, l := range lines {
		if l != r.prev[i] {
			return false
		}
	}
	return true
}

// top hides the cursor and moves it to the first column of the region's
// first row.
func (r *Region) top(b *bytes.Buffer) {
	b.WriteString("\x1b[?25l")
	if r.at > 0 {
		b.WriteString("\x1b[" + strconv.Itoa(r.at) + "A")
	}
	b.WriteString("\r")
	r.at = 0
}

// draw writes what differs from prev: of a row that changed only the cells
// from the first one that differs, the cursor moved by the shortest way (rows
// that did not change are skipped, not visited), all in one buffer. Then it
// puts the cursor at (row, col) and shows it.
func (r *Region) draw(b *bytes.Buffer, lines []string, row, col int) {
	n, old := len(lines), len(r.prev)
	cur := r.at                  // the row the cursor is on now
	quiet := n == old && old > 0 // same rows: the cursor stays shown, no flicker to hide
	if !quiet {
		r.top(b)
		cur = 0
		if grow := n - max(old, 1); grow > 0 { // new rows below: make room (the screen scrolls if it must)
			if old > 1 {
				b.WriteString("\x1b[" + strconv.Itoa(old-1) + "B")
			}
			b.WriteString(strings.Repeat("\r\n", grow))
			b.WriteString("\x1b[" + strconv.Itoa(n-1) + "A")
		}
	}
	goTo := func(i int) {
		if d := i - cur; d > 0 {
			b.WriteString("\x1b[" + strconv.Itoa(d) + "B")
		} else if d < 0 {
			b.WriteString("\x1b[" + strconv.Itoa(-d) + "A")
		}
		cur = i
	}
	for i, l := range lines {
		switch {
		case i >= old:
			goTo(i)
			c := width.Clip(l, r.width)
			b.WriteString("\r" + c + "\x1b[K")
			r.styled = endsStyled(c, r.styled)
		case r.prev[i] != l:
			goTo(i)
			p, st := patch(width.Clip(r.prev[i], r.width), width.Clip(l, r.width), r.styled)
			b.WriteString(p)
			r.styled = st
		}
	}
	if n < old { // rows that are not there any more
		goTo(n - 1)
		b.WriteString("\x1b[B\r\x1b[J\x1b[A")
	}
	row = min(max(row, 0), n-1)
	goTo(row)
	b.WriteString("\x1b[" + strconv.Itoa(min(max(col, 0), r.width-1)+1) + "G")
	if !quiet {
		b.WriteString("\x1b[?25h")
	}
	r.prev = append(r.prev[:0:0], lines...)
	r.at, r.col = row, col
}

func (r *Region) flush(b *bytes.Buffer) {
	if b.Len() > 0 {
		_, _ = r.w.Write(b.Bytes())
	}
}

// crlf turns line breaks into CR LF (raw mode does not).
func crlf(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

// endLine makes sure a queued text ends in a line break, so the next text
// queued starts a row of its own.
func endLine(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}
