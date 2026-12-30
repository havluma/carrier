package msg

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/havluma/carrier/width"
)

// Terminal says m calmly for a person at a terminal: the head line (the kind
// in colour when color is true), the text indented two columns and wrapped to
// width. Nothing is cut: a long line goes on to the next row (long words are
// broken in the middle), never "…". Control characters in the text are
// dropped, so what is said cannot move the cursor or paint the screen.
func Terminal(m Message, w int, color bool) string {
	w = max(w, 20)
	kind := m.Kind
	if !kind.Valid() {
		kind = Tell
	}
	rest := ""
	if f := fromTo(m); f != "" {
		rest += " from " + f
	}
	if a := oneLine(m.About); a != "" {
		rest += " · " + a
	}
	paint := func(code, s string) string {
		if !color || s == "" {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	head := wrapLine(string(kind)+rest, w, 2)
	for i, l := range head {
		if i == 0 {
			head[i] = paint(kindColor[kind], string(kind)) + paint("2", l[len(kind):])
		} else {
			head[i] = paint("2", l)
		}
	}
	out := head
	if t := strings.TrimSpace(clean(m.Text)); t != "" {
		for _, line := range strings.Split(t, "\n") {
			for _, l := range wrapLine(strings.TrimRightFunc(line, unicode.IsSpace), w-2, hanging(line)) {
				if l == "" {
					out = append(out, "")
				} else {
					out = append(out, "  "+l)
				}
			}
		}
	}
	return strings.Join(out, "\n")
}

var kindColor = map[Kind]string{
	Ask: "33", Tell: "36", Ripple: "34", Promise: "35", Done: "32", Unsure: "33;2",
	Need: "33", Learned: "35", Made: "32", Words: "2",
}

// Plain says m in plain English for a place that is not a terminal (a commit,
// a comment, a pull request): no signs, no colour.
func Plain(m Message) string {
	kind := m.Kind
	if !kind.Valid() {
		kind = Tell
	}
	head := plainKind[kind]
	if f := fromTo(m); f != "" {
		head += " from " + f
	}
	if a := oneLine(m.About); a != "" {
		head += " about " + a
	}
	if t := strings.TrimSpace(clean(m.Text)); t != "" {
		return head + ":\n" + t
	}
	return head + "."
}

var plainKind = map[Kind]string{
	Ask: "Question", Tell: "Note", Ripple: "Change", Promise: "Promise", Done: "Done", Unsure: "Not sure",
	Need: "Needs", Learned: "Learned", Made: "Made", Words: "Says",
}

type jsonMessage struct {
	Kind  Kind   `json:"kind"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	About string `json:"about,omitempty"`
	Text  string `json:"text,omitempty"`
}

// JSON says m for a program: one object {"kind","from","about","text"}
// (empty parts left out), on one line.
func JSON(m Message) []byte {
	kind := m.Kind
	if !kind.Valid() {
		kind = Tell
	}
	b, _ := json.Marshal(jsonMessage{Kind: kind, From: m.From, To: m.To, About: m.About, Text: m.Text})
	return b
}

// clean drops what could drive a terminal: control characters (a line break
// stays, a tab becomes spaces), CR as a line break.
func clean(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(s)
	return strings.Map(func(r rune) rune {
		if r != '\n' && (r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f)) {
			return -1
		}
		return r
	}, s)
}

// hanging is how far the rows after the first of a line are indented: under
// the text of a bullet or a numbered item, else as far as the line itself.
func hanging(line string) int {
	t := strings.TrimLeft(line, " ")
	n := len(line) - len(t)
	for _, p := range []string{"- ", "* ", "• "} {
		if strings.HasPrefix(t, p) {
			return n + width.String(p)
		}
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	if i > 0 && i <= 3 && (strings.HasPrefix(t[i:], ". ") || strings.HasPrefix(t[i:], ") ")) {
		return n + i + 2
	}
	return n
}

// wrapLine breaks one line (no line break in it) into rows of at most w
// columns, at spaces, a word longer than a row in the middle. The line's own
// leading spaces stay on its first row; the rows after it start with hang
// spaces. A line that fits is returned as it is.
func wrapLine(line string, w, hang int) []string {
	if width.String(line) <= w {
		return []string{line}
	}
	if hang >= w/2 {
		hang = 0
	}
	lead := len(line) - len(strings.TrimLeft(line, " "))
	if lead >= w/2 {
		lead = 0
	}
	var rows []string
	cur, cw, empty := strings.Repeat(" ", lead), lead, true
	push := func() {
		rows = append(rows, strings.TrimRight(cur, " "))
		cur, cw, empty = strings.Repeat(" ", hang), hang, true
	}
	for _, word := range strings.Fields(line) {
		ww := width.String(word)
		if !empty && cw+1+ww > w {
			push()
		}
		if empty && cw+ww <= w {
			cur += word
			cw += ww
			empty = false
			continue
		}
		if !empty {
			cur += " "
			cw++
		}
		for _, r := range word { // the word is longer than a row: break it
			rw := width.Rune(r)
			if cw+rw > w {
				push()
			}
			cur += string(r)
			cw += rw
			empty = false
		}
	}
	if !empty {
		rows = append(rows, cur)
	}
	return rows
}
