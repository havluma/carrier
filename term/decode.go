package term

import (
	"bytes"
	"unicode/utf8"
)

// Decoder turns the bytes a terminal sends (virtual terminal input: plain
// characters, control characters and escape sequences) into key events. It
// keeps what is not complete yet (half a character, half a sequence, a paste
// still coming) until the next Feed.
//
// A lone ESC at the end of what was fed is the Esc key: the terminal sends
// a sequence in one piece, so there is no timer waiting to see.
type Decoder struct {
	buf     []byte
	pasting bool
	paste   []byte
}

var pasteEnd = []byte("\x1b[201~")

// Feed decodes p (together with what was left over) into events.
func (d *Decoder) Feed(p []byte) []Event {
	d.buf = append(d.buf, p...)
	var out []Event
	for len(d.buf) > 0 {
		if d.pasting {
			i := bytes.Index(d.buf, pasteEnd)
			if i < 0 {
				// keep a possible start of the end mark, the rest is text
				keep := min(len(pasteEnd)-1, len(d.buf))
				d.paste = append(d.paste, d.buf[:len(d.buf)-keep]...)
				d.buf = append(d.buf[:0], d.buf[len(d.buf)-keep:]...)
				return out
			}
			d.paste = append(d.paste, d.buf[:i]...)
			out = append(out, Event{Type: PasteEvent, Text: string(bytes.ToValidUTF8(d.paste, nil))})
			d.paste, d.pasting = nil, false
			d.buf = d.buf[i+len(pasteEnd):]
			continue
		}
		ev, n, ok := d.one()
		if !ok {
			break // not complete: wait for more
		}
		d.buf = d.buf[n:]
		if ev.Type != 0 {
			out = append(out, ev)
		}
	}
	if len(d.buf) == 0 {
		d.buf = nil
	}
	return out
}

// one decodes the first thing in d.buf: the event (Type 0: nothing to say),
// the bytes it took, and whether it was complete.
func (d *Decoder) one() (Event, int, bool) {
	b := d.buf
	switch c := b[0]; {
	case c == 0x1b:
		return d.escape()
	case c == '\r':
		return Key(CodeEnter, 0), 1, true
	case c == '\n':
		return Rune('j', ModCtrl), 1, true
	case c == '\t':
		return Key(CodeTab, 0), 1, true
	case c == 0x08 || c == 0x7f:
		return Key(CodeBackspace, 0), 1, true
	case c == 0:
		return Rune(' ', ModCtrl), 1, true
	case c < 0x20:
		if c <= 0x1a {
			return Rune(rune('a'+c-1), ModCtrl), 1, true
		}
		return Event{}, 1, true // Ctrl+\ ] ^ _ : not used
	}
	if !utf8.FullRune(b) {
		return Event{}, 0, false
	}
	r, n := utf8.DecodeRune(b)
	if r == utf8.RuneError && n <= 1 {
		return Event{}, 1, true // a broken byte
	}
	return Rune(r, 0), n, true
}

func (d *Decoder) escape() (Event, int, bool) {
	b := d.buf
	if len(b) == 1 {
		return Key(CodeEsc, 0), 1, true
	}
	switch b[1] {
	case '[':
		return d.csi()
	case 'O':
		if len(b) < 3 {
			return Event{}, 0, false
		}
		return ss3(b[2]), 3, true
	case 0x1b:
		return Key(CodeEsc, 0), 1, true // Esc, and another sequence after it
	}
	// Alt + a key: ESC then the key
	rest := &Decoder{buf: b[1:]}
	ev, n, ok := rest.one()
	if !ok {
		return Event{}, 0, false
	}
	if ev.Type == KeyEvent {
		ev.Mod |= ModAlt
	}
	return ev, n + 1, true
}

// csi decodes ESC [ params final.
func (d *Decoder) csi() (Event, int, bool) {
	b := d.buf
	i := 2
	for i < len(b) && b[i] >= 0x20 && b[i] <= 0x3f {
		i++
	}
	if i >= len(b) {
		if len(b) > 32 {
			return Event{}, len(b), true // nonsense: let it go
		}
		return Event{}, 0, false
	}
	final, params := b[i], b[2:i]
	n := i + 1
	if len(params) > 0 && params[0] == '<' { // SGR mouse: ESC [ < button ; x ; y M (press) or m (release)
		if final == 'M' {
			if nums := splitNums(params); len(nums) > 0 && nums[0]&64 != 0 && nums[0]&3 < 2 {
				return Event{Type: MouseEvent, Wheel: 2*(nums[0]&3) - 1}, n, true
			}
		}
		return Event{}, n, true // a click, a drag, a release: not used
	}
	nums := splitNums(params)
	mod := Mod(0)
	if len(nums) > 1 && nums[1] > 1 {
		mod = Mod(nums[1]-1) & (ModShift | ModAlt | ModCtrl)
	}
	first := 0
	if len(nums) > 0 {
		first = nums[0]
	}
	switch final {
	case 'A', 'B', 'C', 'D', 'H', 'F':
		return Key(map[byte]Code{'A': CodeUp, 'B': CodeDown, 'C': CodeRight, 'D': CodeLeft, 'H': CodeHome, 'F': CodeEnd}[final], mod), n, true
	case 'Z':
		return Key(CodeTab, ModShift), n, true
	case 'P', 'Q', 'R', 'S':
		return Key(CodeF1+Code(final-'P'), mod), n, true
	case '~':
		switch first {
		case 1, 7:
			return Key(CodeHome, mod), n, true
		case 2:
			return Key(CodeInsert, mod), n, true
		case 3:
			return Key(CodeDelete, mod), n, true
		case 4, 8:
			return Key(CodeEnd, mod), n, true
		case 5:
			return Key(CodePgUp, mod), n, true
		case 6:
			return Key(CodePgDown, mod), n, true
		case 11, 12, 13, 14, 15:
			return Key(CodeF1+Code(first-11), mod), n, true
		case 17, 18, 19, 20, 21:
			return Key(CodeF1+5+Code(first-17), mod), n, true
		case 23, 24:
			return Key(CodeF1+10+Code(first-23), mod), n, true
		case 200:
			d.pasting = true
			return Event{}, n, true
		}
	}
	return Event{}, n, true // a sequence we do not use (focus, mouse, replies)
}

func ss3(c byte) Event {
	switch c {
	case 'A':
		return Key(CodeUp, 0)
	case 'B':
		return Key(CodeDown, 0)
	case 'C':
		return Key(CodeRight, 0)
	case 'D':
		return Key(CodeLeft, 0)
	case 'H':
		return Key(CodeHome, 0)
	case 'F':
		return Key(CodeEnd, 0)
	case 'P', 'Q', 'R', 'S':
		return Key(CodeF1+Code(c-'P'), 0)
	}
	return Event{}
}

func splitNums(p []byte) []int {
	var out []int
	cur, has := 0, false
	for _, c := range p {
		switch {
		case c >= '0' && c <= '9':
			cur, has = min(cur*10+int(c-'0'), 1<<20), true
		case c == ';':
			out = append(out, cur)
			cur, has = 0, false
		}
	}
	if has || len(out) > 0 {
		out = append(out, cur)
	}
	return out
}
