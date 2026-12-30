package stream

import (
	"strings"
	"time"

	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

// A live block is something that runs now: an agent's turn, a background
// job. It sits in the program's region, above the horizon line, and is
// drawn again in place whenever its latest step changes. Only when it is done
// does it fold: one line goes into the stream (Fold) and the live block goes
// away. The program decides when; this is only how it looks.

// Live is one thing that runs now.
type Live struct {
	Sp    Speaker   // Helper, Peer, ...
	Name  string    // "Gullcove (#148)", "stream-look"
	What  string    // what it is and why, in a line or two (may be empty)
	Step  string    // its latest step
	Since time.Time // when it started (zero: not told)
}

// LiveWhatRows and LiveStepRows are how many rows what it is and its latest
// step take at most in a live block, which sits in the region: a live block
// is small, and the whole of what it said goes to the stream when it is done.
const (
	LiveWhatRows = 2
	LiveStepRows = 4
)

// Live is the rows of a live block: the head (bar, name, how long it runs,
// dim), what it is (dim), and its latest step. spin is a spinner frame ("" =
// none).
func (r Renderer) Live(l Live, now time.Time, spin string) []string {
	b := r.bar(l.Sp)
	head := r.Head(l.Sp, l.Name, "")
	if spin != "" {
		head += " " + term.Paint(spin, l.Sp.Colour(r.Light))
	}
	if !l.Since.IsZero() {
		head += "  " + term.Paint("running "+Ago(now.Sub(l.Since)), term.Dim)
	}
	out := []string{width.Clip(head, r.Width())}
	if what := firstLine(l.What); what != "" {
		out = append(out, r.capped(b, what, term.Dim, LiveWhatRows)...)
	}
	if step := firstLine(l.Step); step != "" {
		out = append(out, r.capped(b, "now: "+step, "", LiveStepRows)...)
	}
	return out
}

// capped is a line wrapped behind the bar, at most n rows (the rest is the
// stream's, when it is done).
func (r Renderer) capped(bar, line, sgr string, n int) []string {
	rows := Wrap(Plain(line), r.Width()-2, r.Width()-2)
	if len(rows) > n {
		rows = rows[:n]
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = bar + style(row, sgr)
	}
	return out
}

func firstLine(s string) string {
	for _, l := range strings.Split(Plain(s), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return ""
}

// Fold is the one line a live block becomes in the stream when it is done:
// the bar, the name, ✓ or ✗, how long it ran and what came of it (dim),
// all on one row.
func (r Renderer) Fold(sp Speaker, name string, ok bool, took time.Duration, result string) string {
	name = firstLine(name)
	if name == "" {
		name = sp.Label()
	}
	mark, sgr := "✓", term.Green
	if !ok {
		mark, sgr = "✗", term.Red
	}
	row := r.bar(sp) + term.Paint(name, term.Bold+";"+sp.Colour(r.Light)) + " " + term.Paint(mark, sgr)
	if took > 0 {
		row += term.Paint(" "+Ago(took), term.Dim)
	}
	if res := firstLine(result); res != "" {
		row += term.Paint(" · "+res, term.Dim)
	}
	return width.Clip(row, r.Width())
}

// Ago says how long something ran, short: "40s", "12m", "3h 05m".
func Ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return itoa(int(max(d, 0)/time.Second)) + "s"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + "m"
	}
	m := int(d%time.Hour) / int(time.Minute)
	pad := ""
	if m < 10 {
		pad = "0"
	}
	return itoa(int(d/time.Hour)) + "h " + pad + itoa(m) + "m"
}

// Horizon is the one dim line above the input box: the parts (what runs now,
// the next tide, what waits for the person) joined with " · ", as many as fit
// in w columns. A part that does not fit is left out whole (a later, shorter one
// may still fit), and the first part is cut to the row when it alone is too wide;
// empty parts are left out. The line is empty when there is nothing to say.
func Horizon(parts []string, w int) string {
	var keep []string
	n := 0
	for _, p := range parts {
		p = firstLine(p)
		if p == "" {
			continue
		}
		pw := width.String(p)
		if len(keep) > 0 {
			pw += 3
		}
		if n+pw > w {
			if len(keep) == 0 {
				keep, n = append(keep, width.Clip(p, w)), w
			}
			continue
		}
		keep, n = append(keep, p), n+pw
	}
	if len(keep) == 0 {
		return ""
	}
	return term.Paint(strings.Join(keep, " · "), term.Dim)
}
