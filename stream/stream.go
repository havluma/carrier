// Package stream is how what is said looks in a scrolling stream: one block
// for each time someone speaks, with a thin coloured bar at its left (one
// colour for each kind of speaker, the same every time), the speaker's name
// and the time, dim, on the block's first line, and the text wrapped to the
// width. Nothing is cut: a long line goes on to the next row, never "…".
//
// It is the pure part, text in and rows out, so it is quick to test and the
// same for every program that has a stream (a console, a chat):
// the program prints the rows (term.Region.Print), and keeps the live blocks
// (Live) and the horizon line (Horizon) in its region, where they change in
// place. Nothing here runs by itself.
package stream

import (
	"strings"
	"time"

	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

// Speaker is who is speaking: a role. Its look (its label and the colour of
// its bar) is in Palette.
type Speaker uint8

// The roles. A program may add speakers of its own after System
// (System+1, ...), each with a look in Palette.
const (
	Person Speaker = iota + 1 // the person at the keyboard
	Agent                     // the agent the person talks with
	Helper                    // a helper doing one task for someone
	Peer                      // another agent, or a program
	System                    // what only happens: news, an event, a failure
)

// Roles are the roles, in the order they are listed.
var Roles = []Speaker{Person, Agent, Helper, Peer, System}

// Look is how a speaker looks: its label (the name of a block that has no
// name of its own) and its colour, a 256-colour code for a dark terminal and
// a deeper one for a light terminal.
type Look struct {
	Label       string
	Dark, Light int
}

// Palette is every speaker's look, soft and readable by default (the system
// grey, so what only happens stands back from what is said). A program sets
// its own names and colours, and adds its own speakers, before it renders;
// it is not changed while rows are made.
var Palette = map[Speaker]Look{
	Person: {"you", 110, 25},     // soft blue
	Agent:  {"agent", 80, 30},    // sea green-teal
	Helper: {"helper", 179, 130}, // sand, amber
	Peer:   {"peer", 176, 91},    // heather, violet
	System: {"system", 245, 243}, // grey
}

// Label is the speaker's label in Palette.
func (s Speaker) Label() string { return Palette[s].Label }

// Colour is the speaker's colour as an SGR code ("38;5;110"): for a dark
// terminal, or for a light one when light is true; "" for a speaker with no
// look in Palette.
func (s Speaker) Colour(light bool) string {
	c, ok := Palette[s]
	if !ok {
		return ""
	}
	n := c.Dark
	if light {
		n = c.Light
	}
	return "38;5;" + itoa(n)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// Bar is the bar at the left of a block (half a cell wide).
const Bar = "▌"

// Part is some text of a block, with an SGR style for all of it ("" = plain).
type Part struct {
	Text  string
	Style string
}

// Renderer makes the rows of the stream for a terminal width.
type Renderer struct {
	W     int  // the terminal's width
	Light bool // a light terminal: the deeper colours
}

// Width is the width of a row: the last column stays free.
func (r Renderer) Width() int { return max(r.W-1, 20) }

func (r Renderer) bar(sp Speaker) string { return term.Paint(Bar, sp.Colour(r.Light)) + " " }

// Block is a new block: a blank row, then a first row with the speaker's name
// (bold, in the speaker's colour; the speaker's label when name is empty) and
// the time, dim, then the rows of parts. It is nil when parts say nothing.
func (r Renderer) Block(sp Speaker, name string, at, now time.Time, parts ...Part) []string {
	body := r.rows(sp, parts)
	if len(body) == 0 {
		return nil
	}
	return append([]string{"", r.Head(sp, name, Stamp(at, now))}, body...)
}

// Head is the first row of a block: the bar, the name and the time.
func (r Renderer) Head(sp Speaker, name, time string) string {
	name = strings.TrimSpace(Plain(strings.ReplaceAll(name, "\n", " ")))
	if name == "" {
		name = sp.Label()
	}
	room := r.Width() - 2
	if time != "" {
		room -= width.String(time) + 2
	}
	name = width.Clip(name, max(room, 4))
	row := r.bar(sp) + term.Paint(name, term.Bold+";"+sp.Colour(r.Light))
	if time != "" {
		row += "  " + term.Paint(time, term.Dim)
	}
	return row
}

// More is more rows of the block that is open (no blank row, no head).
func (r Renderer) More(sp Speaker, parts ...Part) []string { return r.rows(sp, parts) }

// rows is the rows of parts, each behind the speaker's bar. A blank line in
// the text is a row with the bar only; several are one; none ends the block.
func (r Renderer) rows(sp Speaker, parts []Part) []string {
	b := r.bar(sp)
	var out []string
	blank := false
	for _, p := range parts {
		for _, line := range strings.Split(Plain(p.Text), "\n") {
			if strings.TrimSpace(line) == "" {
				blank = len(out) > 0
				continue
			}
			if blank {
				out, blank = append(out, strings.TrimRight(b, " ")), false
			}
			for _, row := range Wrap(line, r.Width()-2, r.Width()-2) {
				out = append(out, b+style(row, p.Style))
			}
		}
	}
	return out
}

// Stamp is when, as short as it can be said.
func Stamp(at, now time.Time) string {
	at = at.Local()
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Local().Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return at.Format("15:04")
	case now.Sub(at) < 6*24*time.Hour:
		return at.Format("Mon 15:04")
	}
	return at.Format("Mon 2 Jan 15:04")
}

// style paints a row; bold spans were marked with the private marks bold0 and
// bold1 by Wrap.
func style(row, sgr string) string {
	var b strings.Builder
	for i, seg := range strings.Split(row, bold0) {
		if i > 0 {
			seg1, rest, ok := strings.Cut(seg, bold1)
			b.WriteString(term.Paint(seg1, term.Bold+join(sgr)))
			if ok {
				b.WriteString(paintOr(rest, sgr))
			}
			continue
		}
		b.WriteString(paintOr(seg, sgr))
	}
	return b.String()
}

func join(sgr string) string {
	if sgr == "" {
		return ""
	}
	return ";" + sgr
}

func paintOr(s, sgr string) string {
	if sgr == "" {
		return s
	}
	return term.Paint(s, sgr)
}

// Plain makes text safe to print: line feeds stay, a tab is spaces, every
// other control character (an escape sequence cannot start) is dropped.
func Plain(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(s)
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == '\ue000' || r == '\ue001') {
			return -1
		}
		return r
	}, s)
}
