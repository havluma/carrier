// Package input is the input box: a small editor of its own (free multi-line
// text, a selection, word jumps, wrapping, history, drafts, Tab completion)
// that takes the carrier's terminal events and gives back the rows to draw.
//
// The editing logic (editor.go, complete.go) is plain code on runes and
// knows no terminal; box.go is the keys and the look.
package input

import (
	"strings"
	"unicode"

	"github.com/havluma/carrier/width"
)

// editor is the text, the cursor, an optional selection and the wrapping.
type editor struct {
	text []rune
	pos  int // the cursor, a position in text
	sel  int // the other end of a selection; -1: none
	want int // the column up/down try to keep; -1: take it from the cursor
	w    int // the width rows are wrapped to
	top  int // the first row shown
}

func newEditor() *editor { return &editor{sel: -1, want: -1, w: 80} }

func (e *editor) Value() string { return string(e.text) }

func (e *editor) SetValue(s string) {
	e.text = []rune(s)
	e.pos, e.sel, e.want, e.top = len(e.text), -1, -1, 0
}

func (e *editor) Reset() { e.SetValue("") }

// runeW is the columns a character takes in the box (at least one: a
// character that takes none would be invisible and hard to delete).
func runeW(r rune) int { return max(1, width.Rune(r)) }

// selection is [lo, hi) (empty when nothing is selected).
func (e *editor) selection() (lo, hi int) {
	if e.sel < 0 {
		return e.pos, e.pos
	}
	return min(e.sel, e.pos), max(e.sel, e.pos)
}

func (e *editor) hasSel() bool { return e.sel >= 0 && e.sel != e.pos }

func (e *editor) selected() string {
	lo, hi := e.selection()
	return string(e.text[lo:hi])
}

// clean makes pasted text fit: LF line breaks, a tab as spaces, no control characters.
func clean(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(s)
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)) {
			return -1
		}
		return r
	}, s)
}

// replace puts s in place of text[lo:hi] and the cursor after it.
func (e *editor) replace(lo, hi int, s string) {
	r := []rune(s)
	out := make([]rune, 0, len(e.text)-(hi-lo)+len(r))
	e.text = append(append(append(out, e.text[:lo]...), r...), e.text[hi:]...)
	e.pos, e.sel, e.want = lo+len(r), -1, -1
}

// insert types s over the selection.
func (e *editor) insert(s string) {
	lo, hi := e.selection()
	e.replace(lo, hi, s)
}

// del removes the selection, or the character before (back) or after the cursor.
func (e *editor) del(back bool) {
	lo, hi := e.selection()
	switch {
	case lo != hi:
	case back && lo > 0:
		lo--
	case !back && hi < len(e.text):
		hi++
	}
	e.replace(lo, hi, "")
}

// goTo moves the cursor; extend keeps (or starts) a selection.
func (e *editor) goTo(p int, extend bool) {
	if extend && e.sel < 0 {
		e.sel = e.pos
	} else if !extend {
		e.sel = -1
	}
	e.pos, e.want = min(max(p, 0), len(e.text)), -1
	if e.sel == e.pos {
		e.sel = -1
	}
}

func (e *editor) wordLeft() int {
	p := e.pos
	for p > 0 && unicode.IsSpace(e.text[p-1]) {
		p--
	}
	for p > 0 && !unicode.IsSpace(e.text[p-1]) {
		p--
	}
	return p
}

func (e *editor) wordRight() int {
	p := e.pos
	for p < len(e.text) && unicode.IsSpace(e.text[p]) {
		p++
	}
	for p < len(e.text) && !unicode.IsSpace(e.text[p]) {
		p++
	}
	return p
}

// rows cuts the text into rows [from, to): at line breaks, and long lines
// after the last space that fits (else in the middle of a word).
func (e *editor) rows() [][2]int {
	w := max(4, e.w)
	var out [][2]int
	for start := 0; ; {
		end := start
		for end < len(e.text) && e.text[end] != '\n' {
			end++
		}
		a, cw, sp := start, 0, -1
		for i := start; i < end; i++ {
			rw := runeW(e.text[i])
			if cw+rw > w {
				cut := i
				if sp >= a {
					cut = sp + 1
				}
				out = append(out, [2]int{a, cut})
				a, cw, sp = cut, 0, -1
				for j := a; j < i; j++ {
					cw += runeW(e.text[j])
				}
			}
			if e.text[i] == ' ' {
				sp = i
			}
			cw += rw
		}
		out = append(out, [2]int{a, end})
		if end >= len(e.text) {
			return out
		}
		start = end + 1
	}
}

// rowOf is the row the cursor is on (at a soft wrap, the later one).
func (e *editor) rowOf(rows [][2]int) int {
	for i, r := range rows {
		if e.pos >= r[0] && e.pos < r[1] || e.pos == r[1] && (e.pos == len(e.text) || e.text[e.pos] == '\n') {
			return i
		}
	}
	return len(rows) - 1
}

// rowEnd is the last place the cursor can stand on a row.
func (e *editor) rowEnd(r [2]int) int {
	if r[1] < len(e.text) && e.text[r[1]] != '\n' && r[1] > r[0] {
		return r[1] - 1 // a soft wrap: the end is the next row's start
	}
	return r[1]
}

func (e *editor) firstRow() bool { r := e.rows(); return e.rowOf(r) == 0 }
func (e *editor) lastRow() bool  { r := e.rows(); return e.rowOf(r) == len(r)-1 }

// cols is how many columns text[from:to] takes.
func (e *editor) cols(from, to int) int {
	n := 0
	for _, r := range e.text[from:to] {
		n += runeW(r)
	}
	return n
}

// vert moves d rows up or down, keeping the column; at the first/last row
// only a selection goes on to the very start/end. False: it did not move.
func (e *editor) vert(d int, extend bool) bool {
	rows := e.rows()
	r := e.rowOf(rows)
	if r+d < 0 || r+d >= len(rows) {
		if !extend {
			return false
		}
		if d < 0 {
			e.goTo(0, true)
		} else {
			e.goTo(len(e.text), true)
		}
		return true
	}
	want := e.want
	if want < 0 {
		want = e.cols(rows[r][0], e.pos)
	}
	t, p, cw := rows[r+d], rows[r+d][0], 0
	for end := e.rowEnd(t); p < end && cw < want; p++ {
		cw += runeW(e.text[p])
	}
	e.goTo(p, extend)
	e.want = want
	return true
}

func (e *editor) rowStartEnd(end bool) int {
	rows := e.rows()
	r := rows[e.rowOf(rows)]
	if end {
		return e.rowEnd(r)
	}
	return r[0]
}

// height is how many rows the box needs (at most limit).
func (e *editor) height(limit int) int { return min(max(len(e.rows()), 1), limit) }

// scroll keeps the cursor's row among the h rows shown and says the first one.
func (e *editor) scroll(rows [][2]int, h int) int {
	cur := e.rowOf(rows)
	e.top = min(max(min(e.top, cur), cur-h+1), max(0, len(rows)-h))
	return e.top
}

// ---- completion ----

func isNameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-_.", r)
}

// token is the name being typed before the cursor.
func (e *editor) token() (from int, prefix string) {
	p := e.pos
	for p > 0 && isNameRune(e.text[p-1]) {
		p--
	}
	return p, string(e.text[p:e.pos])
}

// cycle is a Tab in progress: the name at [from, to) is one of cands.
type cycle struct {
	from, to int
	cands    []string
	at       int
}
