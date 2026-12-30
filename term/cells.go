package term

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/havluma/carrier/width"
)

// A row on the screen is a run of cells and styles. When a row changes a
// little (a key typed in the input box), only the cells from the first one that
// differs are written, after a cursor move to that column; the row's old tail
// is erased only when the new row is shorter.

// tok is one cell (or a zero-width mark) or one style sequence of a row.
type tok struct {
	s   string
	w   int  // columns
	sgr bool // a style sequence (ESC [ ... m)
}

// tokens cuts a row into cells and style sequences. ok is false when the row
// holds some other escape sequence: then the row is written whole.
func tokens(s string) (t []tok, ok bool) {
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := i + 1
			if j >= len(s) || s[j] != '[' {
				return nil, false
			}
			for j++; j < len(s) && (s[j] < 0x40 || s[j] > 0x7e); j++ {
			}
			if j >= len(s) || s[j] != 'm' {
				return nil, false
			}
			t = append(t, tok{s: s[i : j+1], sgr: true})
			i = j + 1
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		t = append(t, tok{s: s[i : i+size], w: width.Rune(r)})
		i += size
	}
	return t, true
}

func isReset(s string) bool { return s == "\x1b[0m" || s == "\x1b[m" }

// zero says token i is a mark with no width of its own (it belongs to the cell before).
func zero(t []tok, i int) bool { return i < len(t) && !t[i].sgr && t[i].w == 0 }

// patch is what makes the cursor, at the start of a row on the screen that
// shows old, show cur instead (both already clipped): it ends with the cursor
// somewhere on the row. dirty says whether the terminal's style may be left
// on by what the row was before (the style the last write left); the second
// result says whether it may be on after.
func patch(old, cur string, dirty bool) (out string, after bool) {
	full := "\r" + cur + "\x1b[K"
	o, ok1 := tokens(old)
	n, ok2 := tokens(cur)
	after = endsStyled(cur, dirty)
	if !ok1 || !ok2 {
		return full, after
	}
	k := 0
	for k < len(o) && k < len(n) && o[k] == n[k] {
		k++
	}
	for k > 0 && (zero(n, k) || zero(o, k)) { // a mark belongs to the cell before it
		k--
	}
	if k == len(o) && k == len(n) {
		return "", dirty
	}
	col := 0
	var style []string // the style in force where the cells that changed begin
	for _, t := range n[:k] {
		col += t.w
		if t.sgr {
			if isReset(t.s) {
				style = style[:0]
			} else {
				style = append(style, t.s)
			}
		}
	}
	if col == 0 {
		return full, after
	}
	var b strings.Builder
	b.WriteString("\x1b[" + strconv.Itoa(col+1) + "G")
	if dirty || len(style) > 0 {
		b.WriteString("\x1b[0m")
		for _, s := range style {
			b.WriteString(s)
		}
	}
	nw, ow := col, col
	for _, t := range n[k:] {
		b.WriteString(t.s)
		nw += t.w
	}
	for _, t := range o[k:] {
		ow += t.w
	}
	if nw < ow {
		b.WriteString("\x1b[K")
	}
	if b.Len() >= len(full) {
		return full, after
	}
	return b.String(), after
}

// endsStyled says whether the terminal's style may be on after s was written
// (dirty: whether it was before).
func endsStyled(s string, dirty bool) bool {
	i := strings.LastIndex(s, "\x1b[")
	if i < 0 {
		return dirty
	}
	j := i + 2
	for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
		j++
	}
	if j >= len(s) {
		return true
	}
	return !(s[j] == 'm' && isReset(s[i:j+1]))
}
