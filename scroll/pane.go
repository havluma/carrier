// Package scroll is how a program lets its user page back through the stream
// of what was said (pure, no I/O). The terminal keeps what the program prints
// and scrolls it with the mouse wheel, but a program cannot drive that
// scrollback, so the program keeps the rows it printed in a Pane too. While the
// user looks back, the program shows Pane.Window with term.Region.Hold; rows
// that arrive meanwhile are counted, not shown, so the view does not move
// under the reader, and Horizon says how many came.
package scroll

import (
	"strconv"
	"strings"

	"github.com/havluma/carrier/term"
)

// DefaultMax is how many rows a Pane keeps unless Max says otherwise.
const DefaultMax = 20000

// Overlap is how many rows a page keeps from the one before (so the eye finds
// its place).
const Overlap = 2

// Wheel is how many rows one notch of the mouse wheel moves.
const Wheel = 3

// Pane is the rows of the stream and where the user looks. The zero value is
// ready: it follows the end (live).
type Pane struct {
	Max int // the most rows kept (the oldest go first); 0 = DefaultMax

	rows   []string
	off    int // rows between the view's last row and the end of the stream: 0 = live
	unseen int // rows with text that came while off > 0
	view   int // how many rows the stream has on the screen (Show sets it)
}

// Page is how many rows a page moves on a screen of h rows for the stream
// (Overlap rows stay from the page before; at least 1).
func Page(h int) int { return max(h-Overlap, 1) }

// Add puts rows at the end of the stream. When the user looks back, the view
// stays on the same rows and the rows with text in them are counted as new.
func (p *Pane) Add(rows []string) {
	if len(rows) == 0 {
		return
	}
	p.rows = append(p.rows, rows...)
	if p.off > 0 {
		p.off += len(rows)
		for _, r := range rows {
			if strings.TrimSpace(r) != "" {
				p.unseen++
			}
		}
	}
	if m := p.max(); len(p.rows) > m {
		p.rows = append([]string(nil), p.rows[len(p.rows)-m:]...)
	}
}

// Reset replaces all the rows of the stream, when they were made again for
// another width (a resize). The view goes back to the end: the rows it looked
// at are not the same rows any more.
func (p *Pane) Reset(rows []string) {
	p.rows = append([]string(nil), rows...)
	if m := p.max(); len(p.rows) > m {
		p.rows = append([]string(nil), p.rows[len(p.rows)-m:]...)
	}
	p.off, p.unseen = 0, 0
}

func (p *Pane) max() int {
	if p.Max > 0 {
		return p.Max
	}
	return DefaultMax
}

// Len is how many rows the stream has.
func (p *Pane) Len() int { return len(p.rows) }

// Scrolled says the user looks back (the view is not at the end).
func (p *Pane) Scrolled() bool { return p.off > 0 }

// Unseen is how many rows with text came since the user looked back.
func (p *Pane) Unseen() int { return p.unseen }

// limit is the furthest back the view can go on a screen of h rows: the first
// row of the stream at the top of the view.
func (p *Pane) limit(h int) int { return max(len(p.rows)-max(h, 1), 0) }

// Up moves the view n rows back, down to the stream's first row.
func (p *Pane) Up(n, h int) { p.off = min(p.off+max(n, 0), p.limit(h)) }

// Down moves the view n rows toward the end; at the end the user follows
// again and nothing is new any more.
func (p *Pane) Down(n int) {
	p.off = max(p.off-max(n, 0), 0)
	if p.off == 0 {
		p.unseen = 0
	}
}

// PageUp and PageDown move a page (see Page).
func (p *Pane) PageUp(h int) { p.Up(Page(h), h) }

// PageDown moves a page toward the end.
func (p *Pane) PageDown(h int) { p.Down(Page(h)) }

// Top moves the view to the start of the stream.
func (p *Pane) Top(h int) { p.off = p.limit(h) }

// Bottom goes back to the end: the user follows the stream again.
func (p *Pane) Bottom() { p.off, p.unseen = 0, 0 }

// Window is the rows the view shows on a screen of h rows for the stream: the
// h rows that end off rows before the end of the stream (fewer when the
// stream is shorter).
func (p *Pane) Window(h int) []string {
	h = max(h, 0)
	off := min(p.off, p.limit(h))
	end := len(p.rows) - off
	return p.rows[max(end-h, 0):end]
}

// Horizon is the dim line over the input box while the user looks back: how
// many rows are new, and how to get to them.
func Horizon(unseen int) string {
	if unseen <= 0 {
		return term.Paint("↑ looking back · End to follow", term.Dim)
	}
	return term.Paint("↓ "+strconv.Itoa(unseen)+" new · End to follow", term.Dim)
}
