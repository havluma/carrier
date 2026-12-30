package input

import (
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

// Action is what the host has to do after a key.
type Action uint8

// The actions.
const (
	None         Action = iota
	Send                // the text in the box was sent (it comes with the action); the box is empty again
	Cancel              // Ctrl+C while the host is busy: stop what runs
	Quit                // Ctrl+C in an empty box: leave
	ScrollUp            // PgUp: the host scrolls what it shows
	ScrollDown          // PgDn
	ScrollTop           // Ctrl+Home: the start of the stream (KeyMap.TextEnds off)
	ScrollBottom        // Ctrl+End, or End in an empty box: back to the live end of the stream
)

const maxDrafts = 50

// Box is the input box. The host feeds it terminal events with Handle, and
// draws what Lines gives (a hint row above the box rows) in a term.Region.
//
// Keys: Enter speaks (in an empty box it does nothing, so a habit of Enter
// twice sends no empty message). Alt+Enter is a new line in every terminal;
// Shift+Enter and Ctrl+Enter are too where the terminal tells them from Enter.
// (Keys.Send "ctrl+enter" brings back the old way: Enter is a new line and
// Enter on an empty last line speaks.) A
// paste is text and never sends, whatever line breaks it has: neither a
// bracketed paste nor Enters that arrive in a burst (a paste without brackets).
// Esc clears the box (the selection, in an empty box), Ctrl+Z undoes and Ctrl+Y
// redoes (typing goes in word-sized steps; see undo.go).
// Arrows move in the text, Shift selects, Ctrl+Left/Right jump by word,
// Home/End go to the row's start/end (Ctrl+Shift+Home/End select to the text's), Ctrl+Home/End and End in an empty box go to the host (the stream's start and live end; Keys.TextEnds gives Ctrl+Home/End back to the text), Ctrl+A
// selects all, Ctrl+C/X/V copy, cut, paste (through the Copy and Paste
// functions), Tab/Shift+Tab complete a name (through Complete), Ctrl+S keeps
// the text as a draft and Ctrl+D brings the drafts back, Up/Down at the edge
// and Ctrl+Up/Down walk what was sent before, PgUp/PgDn go to the host (scroll).
type Box struct {
	Prompt      string // before the first row (may be styled); default "› "
	Placeholder string // shown dim in an empty box
	KeysHint    string // the hint row when nothing else is to say; default lists the main keys
	BusyText    string // the hint row while Busy and no names to show
	MaxRows     int    // the most rows the box grows to; default 6
	Keys        KeyMap // which key sends; the zero value is DefaultKeys

	// AllowEmpty lets an empty box be sent (Send comes with empty text, and it does
	// not go in the history): for a question whose answer may be "take the suggestion".
	AllowEmpty bool

	Busy bool   // the host is working: Ctrl+C cancels, and the hint row shows Spin
	Spin string // the spinner's frame now (the host sets it on each tick)

	// Complete gives the names that can complete the word before the cursor
	// (those that start with prefix; the box keeps their order). Asked once per
	// key, so keep it quick. Nil: no completion.
	Complete func(prefix string) []string
	// Copy puts text on the clipboard; Paste gets what is on it. Both are
	// called on the host's loop: keep them quick (or leave them nil: the box
	// says there is no clipboard, and a terminal's own paste still works).
	Copy  func(text string) error
	Paste func() (string, error)

	ed      *editor
	hist    []string
	histAt  int // an index in hist, or len(hist): the text being written
	draft   string
	drafts  []string
	cyc     *cycle
	cands   []string
	flash   string
	changed bool
	undo    []state // the box before each step, oldest first
	redo    []state // what Ctrl+Z took away, for Ctrl+Y
	run     run     // the typing that may take one more key into its step
	undone  bool    // this key was an undo or redo
}

// NewBox makes an empty box.
func NewBox() *Box { return &Box{ed: newEditor()} }

var errNoClipboard = errors.New("no clipboard here")

// Value is the text in the box.
func (b *Box) Value() string { return b.ed.Value() }

// SetValue puts text in the box, the cursor at its end.
func (b *Box) SetValue(s string) {
	before := b.snap()
	b.ed.SetValue(clean(s))
	b.cyc, b.changed = nil, true
	if string(before.text) != b.ed.Value() {
		b.edited(before, term.Event{}, false)
	}
}

// Insert types text at the cursor (over a selection), as a paste would.
func (b *Box) Insert(s string) {
	before := b.snap()
	b.ed.insert(clean(s))
	b.cyc, b.changed = nil, true
	if string(before.text) != b.ed.Value() {
		b.edited(before, term.Event{}, false)
	}
	b.refresh()
}

// Say shows a line in the hint row until the next key.
func (b *Box) Say(s string) { b.flash = s }

// Changed says whether the box's text or drafts changed since it was last
// asked (so the host knows when to save them).
func (b *Box) Changed() bool { c := b.changed; b.changed = false; return c }

// History is what was sent, oldest first.
func (b *Box) History() []string { return append([]string(nil), b.hist...) }

// SetHistory sets what was sent before (oldest first).
func (b *Box) SetHistory(h []string) { b.hist, b.histAt = append([]string(nil), h...), len(h) }

// Drafts are the texts put aside with Ctrl+S, oldest first.
func (b *Box) Drafts() []string { return append([]string(nil), b.drafts...) }

// Handle takes one terminal event. For Send the text that was sent comes
// with it.
func (b *Box) Handle(ev term.Event) (Action, string) {
	b.flash = ""
	was, hadSel, nd := b.snap(), b.ed.hasSel(), len(b.drafts)
	b.undone = false
	act, text := b.handle(ev)
	moved := string(was.text) != b.ed.Value()
	switch {
	case act == Send:
		b.forget()
	case moved && !b.undone:
		b.edited(was, ev, hadSel)
	case !b.undone:
		b.run = run{} // a move or a key that changed nothing ends the typing that went on
	}
	if moved || b.ed.pos != was.pos || len(b.drafts) != nd {
		b.changed = true
	}
	b.refresh()
	return act, text
}

func (b *Box) handle(ev term.Event) (Action, string) {
	e := b.ed
	switch ev.Type {
	case term.PasteEvent:
		b.cyc = nil
		e.insert(clean(ev.Text))
		return None, ""
	case term.KeyEvent:
	default:
		return None, ""
	}
	s := ev.String()
	if s == b.Keys.send() && !(ev.Burst && ev.Code == term.CodeEnter) {
		if s == "enter" && !b.AllowEmpty && strings.TrimFunc(e.Value(), isBlank) == "" {
			return None, "" // Enter in an empty box: nothing to say, no flash
		}
		return b.send()
	}
	if s != "tab" && s != "shift+tab" {
		b.cyc = nil
	}
	ext := strings.HasPrefix(s, "shift+") || strings.HasPrefix(s, "ctrl+shift+")
	switch s {
	case "ctrl+c": // copy; else cancel what runs; else keep the text away; else leave
		switch {
		case e.hasSel():
			b.copy(false)
		case b.Busy:
			return Cancel, ""
		case strings.TrimSpace(e.Value()) != "":
			b.keepDraft()
		default:
			return Quit, ""
		}
	case "ctrl+x":
		if !e.hasSel() {
			b.flash = "nothing selected: Shift+arrows select"
			break
		}
		b.copy(true)
	case "ctrl+v":
		b.paste()
	case "enter":
		return b.enter(ev.Burst)
	case "shift+enter", "alt+enter", "ctrl+enter":
		e.insert("\n")
	case "pgup":
		return ScrollUp, ""
	case "pgdown":
		return ScrollDown, ""
	case "ctrl+home":
		if !b.Keys.TextEnds {
			return ScrollTop, ""
		}
		e.goTo(0, false)
	case "ctrl+end":
		if !b.Keys.TextEnds {
			return ScrollBottom, ""
		}
		e.goTo(len(e.text), false)
	case "ctrl+s":
		b.keepDraft()
	case "ctrl+d":
		b.nextDraft()
	case "tab", "shift+tab":
		b.tab(map[string]int{"tab": 1, "shift+tab": -1}[s])
	case "esc": // clears the box; in an empty box only the selection
		b.clear()
	case "ctrl+z":
		b.undone = true
		b.back()
	case "ctrl+y":
		b.undone = true
		b.again()
	case "ctrl+a":
		e.sel, e.pos = 0, len(e.text)
	case "up", "shift+up", "down", "shift+down":
		d := 1
		if strings.HasSuffix(s, "up") {
			d = -1
		}
		// at the edge a typed text stays put; an empty box (or a sent text
		// already brought back) goes on through the history
		if !e.vert(d, ext) && (e.Value() == "" || b.histAt != len(b.hist)) {
			b.walk(d)
		}
	case "ctrl+up", "ctrl+down":
		d := 1
		if s == "ctrl+up" {
			d = -1
		}
		if (d < 0 && e.firstRow()) || (d > 0 && e.lastRow()) {
			b.walk(d)
		} else {
			e.vert(d, false)
		}
	case "left", "shift+left", "right", "shift+right":
		d := 1
		if strings.HasSuffix(s, "left") {
			d = -1
		}
		lo, hi := e.selection()
		switch {
		case !ext && e.hasSel() && d < 0:
			e.goTo(lo, false)
		case !ext && e.hasSel():
			e.goTo(hi, false)
		default:
			e.goTo(e.pos+d, ext)
		}
	case "ctrl+left", "ctrl+shift+left":
		e.goTo(e.wordLeft(), ext)
	case "ctrl+right", "ctrl+shift+right":
		e.goTo(e.wordRight(), ext)
	case "end":
		if e.Value() == "" {
			return ScrollBottom, "" // nothing to move in: End follows the stream
		}
		e.goTo(e.rowStartEnd(true), false)
	case "home", "shift+home", "shift+end":
		e.goTo(e.rowStartEnd(strings.HasSuffix(s, "end")), ext)
	case "ctrl+shift+home":
		e.goTo(0, ext)
	case "ctrl+shift+end":
		e.goTo(len(e.text), ext)
	case "backspace":
		e.del(true)
	case "delete":
		e.del(false)
	default:
		if ev.Code == term.CodeRune && ev.Mod&(term.ModCtrl|term.ModAlt) == 0 {
			e.insert(clean(string(ev.Rune)))
		}
	}
	return None, ""
}

// enter is a plain Enter: a new line; on an empty last line (the cursor at the
// end, a line break before it) it speaks, unless it came in a burst, which is
// a paste; in an empty box it does nothing.
func (b *Box) enter(burst bool) (Action, string) {
	e := b.ed
	if strings.TrimFunc(e.Value(), isBlank) == "" {
		if b.AllowEmpty && !burst && b.Keys.twice() {
			return b.send() // a question that takes an empty answer
		}
		return None, ""
	}
	if b.Keys.twice() && !burst && !e.hasSel() && onlyBlankAfter(e.text, e.pos) && emptyLast(e.text) {
		return b.send()
	}
	e.insert("\n")
	return None, ""
}

// emptyLast says that text ends in a line break and a line with only blanks
// and invisible characters.
func emptyLast(text []rune) bool {
	for i := len(text) - 1; i >= 0; i-- {
		if text[i] == '\n' {
			return true
		}
		if !isBlank(text[i]) {
			return false
		}
	}
	return false
}

// isBlank is a space or an invisible character: unicode.IsSpace (tab, CR, NBSP,
// ...) and the format characters (category Cf: zero-width space, joiners, ...).
func isBlank(r rune) bool {
	return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r)
}

// onlyBlankAfter says that nothing but blanks and invisible characters follow pos
// (a line break is real: the cursor before one is in the middle of the text).
func onlyBlankAfter(text []rune, pos int) bool {
	for _, r := range text[pos:] {
		if r == '\n' || !isBlank(r) {
			return false
		}
	}
	return true
}

// send takes the text out of the box and into the history.
func (b *Box) send() (Action, string) {
	text := strings.TrimFunc(b.ed.Value(), isBlank)
	if text == "" && b.AllowEmpty {
		b.ed.Reset()
		return Send, ""
	}
	if text == "" {
		b.flash = "nothing to send"
		return None, ""
	}
	if n := len(b.hist); n == 0 || b.hist[n-1] != text {
		b.hist = append(b.hist, text)
	}
	b.histAt, b.draft = len(b.hist), ""
	b.ed.Reset()
	return Send, text
}

func (b *Box) copy(cut bool) {
	if b.Copy == nil {
		b.flash = errNoClipboard.Error()
		return
	}
	if err := b.Copy(b.ed.selected()); err != nil {
		b.flash = "could not copy: " + err.Error()
		return
	}
	if cut {
		b.ed.del(true)
		b.flash = "cut"
	} else {
		b.flash = "copied"
	}
}

func (b *Box) paste() {
	if b.Paste == nil {
		b.flash = errNoClipboard.Error()
		return
	}
	t, err := b.Paste()
	if err != nil {
		b.flash = "paste: " + err.Error()
		return
	}
	b.ed.insert(clean(t))
}

// ---- history ----

// walk moves through what was sent before; false: nothing to walk to.
func (b *Box) walk(d int) bool {
	at := b.histAt + d
	if at < 0 || at > len(b.hist) || at == b.histAt {
		return false
	}
	switch {
	case b.histAt == len(b.hist):
		b.draft = b.ed.Value()
	case b.ed.Value() != b.hist[b.histAt]:
		b.addDraft(b.ed.Value()) // an old message that was changed is not thrown away
	}
	b.histAt = at
	if at == len(b.hist) {
		b.ed.SetValue(b.draft)
	} else {
		b.ed.SetValue(b.hist[at])
	}
	return true
}

// ---- drafts ----

func (b *Box) addDraft(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	b.drafts = append(b.drafts, text)
	if over := len(b.drafts) - maxDrafts; over > 0 {
		b.drafts = b.drafts[over:]
	}
}

// keepDraft puts the box aside as a draft and clears it.
func (b *Box) keepDraft() {
	if strings.TrimSpace(b.ed.Value()) == "" {
		b.flash = "nothing to keep"
		return
	}
	b.addDraft(b.ed.Value())
	b.ed.Reset()
	b.histAt, b.draft = len(b.hist), ""
	b.flash = "kept as a draft (" + plural(len(b.drafts)) + "): Ctrl+D brings it back"
}

// nextDraft brings back the latest draft; again, the one before. What is in
// the box goes to the far end of the drafts, so they go round and nothing is lost.
func (b *Box) nextDraft() {
	if len(b.drafts) == 0 {
		b.flash = "no drafts: Ctrl+S keeps the box as one"
		return
	}
	if cur := b.ed.Value(); strings.TrimSpace(cur) != "" {
		b.drafts = append([]string{cur}, b.drafts...)
	}
	last := len(b.drafts) - 1
	b.ed.SetValue(b.drafts[last])
	b.drafts = b.drafts[:last]
	b.flash = "a draft is back (" + plural(len(b.drafts)) + " more): Ctrl+D for the next"
}

func plural(n int) string {
	if n == 1 {
		return "1 draft"
	}
	return strconv.Itoa(n) + " drafts"
}

// ---- completion ----

// refresh asks for the names to show while a name of two letters or more is
// typed (and no Tab is going round).
func (b *Box) refresh() {
	b.cands = nil
	if b.Complete == nil || b.cyc != nil {
		return
	}
	if _, p := b.ed.token(); len([]rune(p)) >= 2 {
		b.cands = dedup(b.Complete(p))
	}
}

func dedup(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range in {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// tab completes the name before the cursor, or goes on to the next
// (d = 1) or previous (d = -1) candidate. It says what happened when nothing did.
func (b *Box) tab(d int) {
	c, e := b.cyc, b.ed
	if c == nil {
		if b.Complete == nil {
			b.flash = "no names to complete here"
			return
		}
		from, prefix := e.token()
		if prefix == "" {
			b.flash = "Tab completes a name: type its first letters"
			return
		}
		cands := dedup(b.Complete(prefix))
		if len(cands) == 0 {
			b.flash = "nothing starts with “" + prefix + "”"
			return
		}
		c = &cycle{from: from, to: e.pos, cands: cands, at: -1}
		b.cyc = c
	}
	c.at = (c.at + d + len(c.cands)) % len(c.cands)
	e.replace(c.from, c.to, c.cands[c.at])
	c.to = c.from + len([]rune(c.cands[c.at]))
}

// candidateLine shows what Tab would give (the one chosen is marked).
func (b *Box) candidateLine() string {
	cands, at := b.cands, -1
	if c := b.cyc; c != nil {
		cands, at = c.cands, c.at
	}
	if len(cands) == 0 {
		return ""
	}
	parts := make([]string, len(cands))
	for i, c := range cands {
		parts[i] = c
		if i == at {
			parts[i] = term.Paint(c, term.Reverse)
		}
	}
	return term.Paint("Tab ›", term.Yellow) + " " + strings.Join(parts, term.Paint(" · ", term.Dim))
}

// ---- the look ----

// hint is the one row above the box: what just happened, else (while busy)
// the spinner with the names Tab can give or what Ctrl+C does, else the names
// Tab can give, else what a selection can do, else the keys.
func (b *Box) hint() string {
	cand := b.candidateLine()
	switch {
	case b.flash != "":
		return term.Paint(b.flash, term.Yellow)
	case b.Busy:
		if cand == "" {
			cand = term.Paint(or(b.BusyText, "working… · Ctrl+C stops"), term.Dim)
		}
		return term.Paint(b.Spin, term.Cyan) + cand
	case cand != "":
		return cand
	case b.ed.hasSel():
		return term.Paint("Ctrl+C copy · Ctrl+X cut · type to replace", term.Dim)
	}
	k := b.KeysHint
	if k == "" {
		k = b.Keys.hint(b.Complete != nil)
	}
	if n := len(b.drafts); n > 0 {
		k += " (" + plural(n) + ")"
	}
	return term.Paint(k, term.Dim)
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Lines is what to draw for a terminal w columns wide: the hint row, then the
// rows of the box (at most MaxRows, scrolled to keep the cursor in sight).
// row and col say where the cursor is among the lines. Give them to
// (*term.Region).Draw.
func (b *Box) Lines(w int) (lines []string, row, col int) {
	w = max(w, 12)
	prompt := or(b.Prompt, "› ")
	pw := width.String(prompt)
	e := b.ed
	e.w = max(8, w-pw-1)
	rows := e.rows()
	h := min(len(rows), or0(b.MaxRows, 6))
	top := e.scroll(rows, h)
	lo, hi := e.selection()
	pad := strings.Repeat(" ", pw)

	lines = []string{b.hint()}
	for i := top; i < top+h; i++ {
		var sb strings.Builder
		if i == 0 {
			sb.WriteString(prompt)
		} else {
			sb.WriteString(pad)
		}
		if len(e.text) == 0 {
			sb.WriteString(term.Paint(b.Placeholder, term.Dim))
		}
		in := false
		for k := rows[i][0]; k < rows[i][1]; k++ {
			if sel := k >= lo && k < hi; sel != in {
				if sel {
					sb.WriteString("\x1b[" + term.Selection + "m")
				} else {
					sb.WriteString("\x1b[0m")
				}
				in = sel
			}
			sb.WriteRune(e.text[k])
		}
		if in {
			sb.WriteString("\x1b[0m")
		}
		lines = append(lines, sb.String())
	}
	cur := e.rowOf(rows)
	return lines, 1 + cur - top, pw + e.cols(rows[cur][0], e.pos)
}

func or0(n, def int) int {
	if n <= 0 {
		return def
	}
	return n
}
