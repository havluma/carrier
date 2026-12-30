package stream

import (
	"strings"
	"unicode"

	"github.com/havluma/carrier/width"
)

// Marks of a bold span inside a row (private use characters: they are not
// in text, and they have no width).
const (
	bold0 = "\uE000"
	bold1 = "\uE001"
)

// Wrap cuts one line of text into rows: the first at most first columns, the
// others at most rest, continuing under the text (a bullet or a number keeps
// its hanging indent). A word longer than a row is broken in the middle.
// **bold** is marked with bold0/bold1 around each bold run on a row.
func Wrap(line string, first, rest int) []string {
	cells := cellsOf(strings.TrimRightFunc(line, unicode.IsSpace))
	hang := hanging(cells)
	if hang >= rest/2 {
		hang = 0
	}
	full := max(rest-hang, 4)
	limit := max(first, 4)
	var rows [][]cell
	var cur []cell
	curW, hasWord := 0, false
	next := func() {
		rows = append(rows, cur)
		cur, curW, hasWord, limit = nil, 0, false, full
	}
	i := 0
	for i < len(cells) && cells[i].r == ' ' { // the indent of the line stays
		i++
	}
	cur, curW = append(cur, cells[:i]...), i
	for i < len(cells) {
		g := i
		for i < len(cells) && cells[i].r == ' ' {
			i++
		}
		gap, w := cells[g:i], i
		for i < len(cells) && cells[i].r != ' ' {
			i++
		}
		word := cells[w:i]
		gw, ww := cellsWidth(gap), cellsWidth(word)
		if hasWord && curW+gw+ww <= limit {
			cur, curW = append(cur, gap...), curW+gw
		} else if hasWord {
			next() // the spaces at a break are dropped
		}
		if curW+ww <= limit {
			cur, curW, hasWord = append(cur, word...), curW+ww, true
			continue
		}
		for _, c := range word { // longer than a row: broken in the middle
			cw := width.Rune(c.r)
			if curW+cw > limit && curW > 0 {
				next()
			}
			cur, curW = append(cur, c), curW+cw
		}
		hasWord = true
	}
	if len(cur) > 0 || len(rows) == 0 {
		rows = append(rows, cur)
	}
	out := make([]string, len(rows))
	for k, row := range rows {
		out[k] = render(row)
		if k > 0 {
			out[k] = strings.Repeat(" ", hang) + out[k]
		}
	}
	return out
}

func cellsWidth(cs []cell) int {
	n := 0
	for _, c := range cs {
		n += width.Rune(c.r)
	}
	return n
}

type cell struct {
	r    rune
	bold bool
}

func cellString(cs []cell) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteRune(c.r)
	}
	return b.String()
}

// cellsOf reads the **bold** marks of a text.
func cellsOf(s string) []cell {
	var out []cell
	bold := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] == '*' && i+1 < len(rs) && rs[i+1] == '*' {
			if bold || closes(rs[i+2:]) {
				bold = !bold
				i++
				continue
			}
		}
		out = append(out, cell{rs[i], bold})
	}
	return out
}

// closes says whether a ** comes later on the line before a second one
// would make it empty (so "2**3" alone is text, and **x** is bold).
func closes(rs []rune) bool {
	for i := 0; i+1 < len(rs); i++ {
		if rs[i] == '*' && rs[i+1] == '*' {
			return i > 0
		}
	}
	return false
}

// render writes a row of cells, each bold run between bold0 and bold1.
func render(row []cell) string {
	var b strings.Builder
	in := false
	for _, c := range row {
		if c.bold != in {
			if c.bold {
				b.WriteString(bold0)
			} else {
				b.WriteString(bold1)
			}
			in = c.bold
		}
		b.WriteRune(c.r)
	}
	if in {
		b.WriteString(bold1)
	}
	return b.String()
}

// hanging is the width of the indent and bullet a line starts with: where
// the rows after the first start.
func hanging(cells []cell) int {
	s := cellString(cells)
	n := len(s) - len(strings.TrimLeft(s, " "))
	body := s[n:]
	for _, p := range []string{"- ", "* ", "• ", "· ", "+ "} {
		if strings.HasPrefix(body, p) {
			return n + width.String(p)
		}
	}
	d := 0
	for d < len(body) && d < 3 && body[d] >= '0' && body[d] <= '9' {
		d++
	}
	if d > 0 && len(body) > d+1 && (body[d] == '.' || body[d] == ')') && body[d+1] == ' ' {
		return n + d + 2
	}
	return n
}
