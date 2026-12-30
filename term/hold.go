package term

import (
	"bytes"
	"strconv"

	"github.com/havluma/carrier/width"
)

// Hold shows the stream as it was, instead of the live region: view is a
// window of the stream's earlier rows (a scroll.Pane's Window), lines are the
// region's own rows (the hint row, the input box, a line saying there is
// more), the cursor is at (row, col) in lines, and h is the height of the
// terminal. The terminal's own scrollback cannot be driven by a program, so a
// program that lets its user page back through the stream does it here: on
// the alternate screen, which Hold enters the first time and in which it
// writes only the rows that changed, and which gives the mouse wheel to the
// program (as MouseEvent; the terminal's own wheel scrolling is off there).
//
// The screen that was there before is not touched; Release brings it back.
// Print while held queues its text, so nothing is lost, and Draw while held only remembers its rows: call Draw with the live rows as always, and Hold besides when the stream is held. A view of fewer than
// h-len(lines) rows sits at the bottom; one of more is cut at the top.
func (r *Region) Hold(view, lines []string, row, col, h int) {
	if len(lines) == 0 {
		lines = []string{""}
	}
	h = max(h, 1)
	if len(lines) > h { // the box is taller than the screen: its last rows
		cut := len(lines) - h
		lines, row = lines[cut:], max(row-cut, 0)
	}
	vh := h - len(lines)
	if len(view) > vh {
		view = view[len(view)-vh:]
	}
	rows := make([]string, 0, h)
	for i := len(view); i < vh; i++ {
		rows = append(rows, "")
	}
	rows = append(append(rows, view...), lines...)
	row += vh
	var b bytes.Buffer
	if !r.alt {
		b.WriteString("\x1b[?1049h\x1b[?1000h\x1b[?1006h")
		r.alt, r.altPrev = true, nil
	}
	if len(r.altPrev) != len(rows) {
		b.WriteString("\x1b[2J")
		r.altPrev = nil
	}
	if r.altPrev != nil && row == r.altRow && col == r.altCol && sameRows(rows, r.altPrev) {
		r.flush(&b)
		return
	}
	b.WriteString("\x1b[?25l")
	for i, l := range rows {
		if r.altPrev == nil || r.altPrev[i] != l {
			b.WriteString("\x1b[" + strconv.Itoa(i+1) + ";1H" + width.Clip(l, r.width) + "\x1b[K")
		}
	}
	b.WriteString("\x1b[" + strconv.Itoa(row+1) + ";" + strconv.Itoa(min(max(col, 0), r.width-1)+1) + "H\x1b[?25h")
	r.altPrev, r.altRow, r.altCol = rows, row, col
	r.flush(&b)
}

// Held says whether the region shows the held stream now (see Hold).
func (r *Region) Held() bool { return r.alt }

// Release goes back to the live region: the alternate screen ends, the screen
// that was there comes back as it was, and what was printed meanwhile is
// printed now. It does nothing when nothing is held.
func (r *Region) Release() {
	if !r.alt {
		return
	}
	r.flush(bytes.NewBufferString("\x1b[?1006l\x1b[?1000l\x1b[?1049l"))
	r.alt, r.altPrev = false, nil
	if r.reset {
		t := r.resetText
		r.reset, r.resetText = false, ""
		r.Reset(t)
	} else if q := r.queued; len(q) > 0 {
		r.queued = nil
		r.Print(string(q)) // draws the rows Draw was last given
	} else if r.haveWant {
		r.Draw(r.want, r.wantRow, r.wantCol)
	}
}

func sameRows(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
