package input

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
)

// press feeds keys named like the terminal says them ("ctrl+left", "ctrl+enter").
func press(b *Box, keys ...string) (Action, string) {
	var act Action
	var text string
	for _, k := range keys {
		act, text = b.Handle(ev(k))
	}
	return act, text
}

var named = map[string]term.Code{
	"enter": term.CodeEnter, "tab": term.CodeTab, "backspace": term.CodeBackspace, "delete": term.CodeDelete,
	"esc": term.CodeEsc, "up": term.CodeUp, "down": term.CodeDown, "left": term.CodeLeft, "right": term.CodeRight,
	"home": term.CodeHome, "end": term.CodeEnd, "pgup": term.CodePgUp, "pgdown": term.CodePgDown,
}

func ev(s string) term.Event {
	var mod term.Mod
	for {
		switch {
		case strings.HasPrefix(s, "ctrl+") && len(s) > 5:
			mod |= term.ModCtrl
			s = s[5:]
		case strings.HasPrefix(s, "shift+") && len(s) > 6:
			mod |= term.ModShift
			s = s[6:]
		case strings.HasPrefix(s, "alt+") && len(s) > 4:
			mod |= term.ModAlt
			s = s[4:]
		default:
			if s == "f5" {
				return term.F(5, mod)
			}
			if c, ok := named[s]; ok {
				return term.Key(c, mod)
			}
			if s == "space" {
				return term.Rune(' ', mod)
			}
			return term.Rune([]rune(s)[0], mod)
		}
	}
}

func typed(b *Box, s string) {
	for _, r := range s {
		b.Handle(term.Rune(r, 0))
	}
}

func TestMovingSelectingAndReplacing(t *testing.T) {
	b := NewBox()
	b.Keys.TextEnds = true // Ctrl+Home goes to the start of the text
	typed(b, "alpha beta gamma")
	press(b, "ctrl+left")
	if b.ed.pos != 11 {
		t.Errorf("word jump: pos %d", b.ed.pos)
	}
	press(b, "ctrl+shift+left")
	if got := b.ed.selected(); got != "beta " {
		t.Errorf("selected %q", got)
	}
	typed(b, "X") // typing replaces the selection
	if got := b.Value(); got != "alpha Xgamma" {
		t.Errorf("replaced: %q", got)
	}
	press(b, "home", "shift+left") // nothing before the start
	if b.ed.hasSel() {
		t.Error("selected before the start")
	}
	press(b, "end", "shift+left", "shift+left")
	if b.ed.selected() != "ma" {
		t.Errorf("shift+arrows: %q", b.ed.selected())
	}
	press(b, "left") // a plain arrow leaves the selection at its start
	if b.ed.hasSel() || b.ed.pos != 10 {
		t.Errorf("left: pos %d sel %v", b.ed.pos, b.ed.hasSel())
	}
	press(b, "ctrl+a")
	if b.ed.selected() != b.Value() {
		t.Error("ctrl+a selects all")
	}
	press(b, "esc")
	if b.ed.hasSel() {
		t.Error("esc clears the selection")
	}
	press(b, "ctrl+home")
	if b.ed.pos != 0 {
		t.Error("ctrl+home")
	}
	press(b, "ctrl+shift+end")
	if b.ed.selected() != b.Value() {
		t.Error("ctrl+shift+end")
	}
	press(b, "delete")
	if b.Value() != "" {
		t.Errorf("delete removes the selection: %q", b.Value())
	}
}

func TestClipboard(t *testing.T) {
	b := NewBox()
	var clip string
	b.Copy = func(s string) error { clip = s; return nil }
	b.Paste = func() (string, error) { return clip + "\tpasted\r\n", nil }
	typed(b, "hello world")
	press(b, "ctrl+shift+left")
	press(b, "ctrl+c")
	if clip != "world" || b.Value() != "hello world" {
		t.Errorf("copy: %q %q", clip, b.Value())
	}
	press(b, "ctrl+x")
	if b.Value() != "hello " {
		t.Errorf("cut: %q", b.Value())
	}
	press(b, "ctrl+v")
	if b.Value() != "hello world    pasted\n" {
		t.Errorf("paste: %q", b.Value())
	}
	b.Handle(term.Event{Type: term.PasteEvent, Text: "A\x1b[31mB"})
	if !strings.HasSuffix(b.Value(), "A[31mB") {
		t.Errorf("a pasted escape must not get in: %q", b.Value())
	}
}

func TestClipboardFailuresLoseNothing(t *testing.T) {
	b := NewBox() // no clipboard
	typed(b, "keep me")
	press(b, "shift+left", "ctrl+x")
	if b.Value() != "keep me" || !strings.Contains(b.hint(), "no clipboard") {
		t.Errorf("cut without a clipboard must not delete: %q", b.Value())
	}
	b.Copy = func(string) error { return errors.New("denied") }
	press(b, "ctrl+x")
	if b.Value() != "keep me" || !strings.Contains(b.hint(), "denied") {
		t.Errorf("a failed cut keeps the text: %q", b.Value())
	}
	b.Paste = func() (string, error) { return "", errors.New("empty") }
	press(b, "ctrl+v")
	if !strings.Contains(b.hint(), "empty") {
		t.Error("paste error is said")
	}
	press(b, "ctrl+a", "ctrl+x")
	if b.Value() != "keep me" {
		t.Error("nothing lost")
	}
}

func TestCtrlC(t *testing.T) {
	b := NewBox()
	if act, _ := press(b, "ctrl+c"); act != Quit {
		t.Errorf("empty box: %v", act)
	}
	typed(b, "unsent")
	if act, _ := press(b, "ctrl+c"); act != None || b.Value() != "" || len(b.Drafts()) != 1 {
		t.Errorf("a typed text is kept as a draft: %v %q %v", act, b.Value(), b.Drafts())
	}
	b.Busy = true
	if act, _ := press(b, "ctrl+c"); act != Cancel {
		t.Errorf("busy: %v", act)
	}
}

func TestPgUpPgDownGoToTheHost(t *testing.T) {
	b := NewBox()
	if act, _ := press(b, "pgup"); act != ScrollUp {
		t.Error(act)
	}
	if act, _ := press(b, "pgdown"); act != ScrollDown {
		t.Error(act)
	}
}

func TestUpDownMoveInTextThenWalkHistory(t *testing.T) {
	b := NewBox()
	for _, s := range []string{"first", "second"} {
		typed(b, s)
		press(b, "enter")
	}
	press(b, "up")
	if b.Value() != "second" {
		t.Fatalf("up from empty: %q", b.Value())
	}
	press(b, "up")
	if b.Value() != "first" {
		t.Fatalf("up again: %q", b.Value())
	}
	press(b, "up")
	if b.Value() != "first" {
		t.Errorf("at the oldest: %q", b.Value())
	}
	press(b, "down", "down")
	if b.Value() != "" {
		t.Errorf("down to the empty box: %q", b.Value())
	}
	// a typed text stays put at the edge
	typed(b, "draft")
	press(b, "up", "down")
	if b.Value() != "draft" {
		t.Errorf("typed text must stay: %q", b.Value())
	}
	// ctrl+up walks from a typed text and brings it back
	press(b, "ctrl+up")
	if b.Value() != "second" {
		t.Errorf("ctrl+up: %q", b.Value())
	}
	press(b, "ctrl+down")
	if b.Value() != "draft" {
		t.Errorf("the text that was being written comes back: %q", b.Value())
	}
}

func TestChangedOldMessageIsNotThrownAway(t *testing.T) {
	b := NewBox()
	typed(b, "old")
	press(b, "enter", "up")
	typed(b, "er")
	press(b, "ctrl+down")
	if got := b.Drafts(); len(got) != 1 || got[0] != "older" {
		t.Errorf("drafts %v", got)
	}
}

func TestHistoryDoesNotRepeatTheLastText(t *testing.T) {
	b := NewBox()
	for i := 0; i < 3; i++ {
		typed(b, "same")
		press(b, "enter")
	}
	if len(b.History()) != 1 {
		t.Errorf("%v", b.History())
	}
}

func TestDrafts(t *testing.T) {
	b := NewBox()
	typed(b, "one")
	press(b, "ctrl+s")
	typed(b, "two")
	press(b, "ctrl+s")
	if b.Value() != "" || len(b.Drafts()) != 2 {
		t.Fatalf("%q %v", b.Value(), b.Drafts())
	}
	press(b, "ctrl+d")
	if b.Value() != "two" {
		t.Errorf("latest first: %q", b.Value())
	}
	press(b, "ctrl+d") // the box goes to the far end, the older comes
	if b.Value() != "one" || len(b.Drafts()) != 1 || b.Drafts()[0] != "two" {
		t.Errorf("round: %q %v", b.Value(), b.Drafts())
	}
	b = NewBox()
	press(b, "ctrl+d")
	if !strings.Contains(b.hint(), "no drafts") {
		t.Error("no drafts is said")
	}
	press(b, "ctrl+s")
	if !strings.Contains(b.hint(), "nothing to keep") {
		t.Error("empty keep is said")
	}
}

func TestDraftsAreCapped(t *testing.T) {
	b := NewBox()
	for i := 0; i < maxDrafts+5; i++ {
		typed(b, "d")
		press(b, "ctrl+s")
	}
	if len(b.Drafts()) != maxDrafts {
		t.Errorf("%d drafts", len(b.Drafts()))
	}
}

func TestTabCompletion(t *testing.T) {
	b := NewBox()
	all := []string{"Gullcove", "Gull", "Gulf", "harbor", "Gull"}
	b.Complete = func(prefix string) []string {
		var out []string
		for _, n := range all {
			if strings.HasPrefix(strings.ToLower(n), strings.ToLower(prefix)) {
				out = append(out, n)
			}
		}
		return out
	}
	typed(b, "tell gu")
	if !strings.Contains(b.hint(), "Gullcove") {
		t.Errorf("the names are shown while typing: %q", b.hint())
	}
	press(b, "tab")
	if b.Value() != "tell Gullcove" {
		t.Errorf("first: %q", b.Value())
	}
	press(b, "tab")
	if b.Value() != "tell Gull" {
		t.Errorf("second: %q", b.Value())
	}
	press(b, "tab", "tab") // Gulf, then round to Gullcove
	if b.Value() != "tell Gullcove" {
		t.Errorf("round: %q", b.Value())
	}
	press(b, "shift+tab")
	if b.Value() != "tell Gulf" {
		t.Errorf("shift+tab goes back: %q", b.Value())
	}
	typed(b, " ha")
	press(b, "tab")
	if b.Value() != "tell Gulf harbor" {
		t.Errorf("a new word starts a new round: %q", b.Value())
	}
	typed(b, " zz")
	press(b, "tab")
	if !strings.Contains(b.hint(), "nothing starts with") || b.Value() != "tell Gulf harbor zz" {
		t.Errorf("%q %q", b.hint(), b.Value())
	}
	b.SetValue("")
	press(b, "tab")
	if !strings.Contains(b.hint(), "Tab completes a name") {
		t.Errorf("%q", b.hint())
	}
	b.Complete = nil
	press(b, "tab")
	if !strings.Contains(b.hint(), "no names") {
		t.Errorf("%q", b.hint())
	}
}

func TestWhatIsTypedKeepsOnlyRunesWithoutCtrlOrAlt(t *testing.T) {
	b := NewBox()
	b.Handle(term.Rune('a', 0))
	b.Handle(term.Rune('b', term.ModAlt))
	b.Handle(term.Rune('q', term.ModCtrl))
	b.Handle(term.Rune('å', 0))
	b.Handle(term.Rune(' ', 0))
	b.Handle(term.Event{Type: term.ResizeEvent, W: 10, H: 5})
	if b.Value() != "aå " {
		t.Errorf("%q", b.Value())
	}
}

func TestLinesAndCursor(t *testing.T) {
	b := NewBox()
	b.Prompt = "> "
	b.Placeholder = "say it"
	lines, row, col := b.Lines(40)
	if len(lines) != 2 || row != 1 || col != 2 || !strings.Contains(lines[1], "say it") {
		t.Errorf("empty: %q row %d col %d", lines, row, col)
	}
	typed(b, "hi")
	press(b, "alt+enter")
	typed(b, "wörld")
	lines, row, col = b.Lines(40)
	if len(lines) != 3 || row != 2 || col != 2+5 {
		t.Errorf("%q row %d col %d", lines, row, col)
	}
	if lines[1] != "> hi" || lines[2] != "  wörld" {
		t.Errorf("rows: %q", lines)
	}
	press(b, "up")
	if _, row, col = b.Lines(40); row != 1 || col != 2+2 {
		t.Errorf("after up: row %d col %d", row, col)
	}
}

func TestLinesWrapToTheWidthAndScroll(t *testing.T) {
	b := NewBox()
	b.Keys.TextEnds = true
	b.Prompt = "> "
	b.MaxRows = 3
	typed(b, strings.Repeat("abcdefgh ", 10)) // 90 characters in a box of 20
	lines, row, col := b.Lines(20)
	if len(lines) != 4 { // hint + 3
		t.Fatalf("%d rows: %q", len(lines), lines)
	}
	if row != 3 || col > 19 {
		t.Errorf("cursor row %d col %d must stay on the screen, on the last row", row, col)
	}
	press(b, "ctrl+home")
	lines, row, col = b.Lines(20)
	if row != 1 || col != 2 || !strings.HasPrefix(lines[1], "> abcdefgh") {
		t.Errorf("scrolled back: row %d col %d %q", row, col, lines[1])
	}
}

func TestSelectionIsShownAndEnds(t *testing.T) {
	b := NewBox()
	b.Prompt = "> "
	typed(b, "abcd")
	press(b, "shift+left", "shift+left")
	lines, _, _ := b.Lines(30)
	if !strings.Contains(lines[1], "ab\x1b[44;97mcd\x1b[0m") {
		t.Errorf("%q", lines[1])
	}
	if !strings.Contains(lines[0], "Ctrl+C copy") {
		t.Errorf("hint: %q", lines[0])
	}
}

func TestHintRowOrder(t *testing.T) {
	b := NewBox()
	if h := b.hint(); !strings.Contains(h, "Enter speaks · Alt+Enter new line") {
		t.Errorf("%q", h)
	}
	b.Busy, b.Spin = true, "≈ "
	if h := b.hint(); !strings.Contains(h, "≈ ") || !strings.Contains(h, "Ctrl+C stops") {
		t.Errorf("%q", h)
	}
	b.Say("flash")
	if h := b.hint(); !strings.Contains(h, "flash") || strings.Contains(h, "stops") {
		t.Errorf("a flash wins: %q", h)
	}
	b.Handle(term.Rune('x', 0))
	if strings.Contains(b.hint(), "flash") {
		t.Error("a key clears the flash")
	}
}

func TestChangedSaysWhenToSave(t *testing.T) {
	b := NewBox()
	if b.Changed() {
		t.Error("new box")
	}
	typed(b, "x")
	if !b.Changed() || b.Changed() {
		t.Error("Changed is true once after a change")
	}
	press(b, "pgup", "ctrl+y") // nothing to redo
	if b.Changed() {
		t.Error("keys that change nothing")
	}
	press(b, "left")
	if !b.Changed() {
		t.Error("the cursor moved")
	}
}

func TestSaveAndRestore(t *testing.T) {
	b := NewBox()
	typed(b, "kept")
	press(b, "ctrl+s")
	typed(b, "in the box")
	press(b, "left", "left")
	path := filepath.Join(t.TempDir(), "sub", "box.json")
	s := b.Saved()
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, ok := Load(path)
	if !ok || !got.Equal(s) {
		t.Fatalf("loaded %+v ok=%v", got, ok)
	}
	b2 := NewBox()
	b2.Restore(got)
	if b2.Value() != "in the box" || b2.ed.pos != len("in the box")-2 || len(b2.Drafts()) != 1 {
		t.Errorf("%q %d %v", b2.Value(), b2.ed.pos, b2.Drafts())
	}
	if _, ok := Load(filepath.Join(t.TempDir(), "none.json")); ok {
		t.Error("no file")
	}
	if got.Equal(Saved{Box: "x"}) {
		t.Error("Equal")
	}
}

func TestAllowEmpty(t *testing.T) {
	b := NewBox()
	b.AllowEmpty = true
	if act, text := press(b, "enter"); act != Send || text != "" {
		t.Errorf("an empty box may be sent: %v %q", act, text)
	}
	if act, text := press(b, "enter"); act != Send || text != "" {
		t.Errorf("Enter in an empty box takes the suggestion: %v %q", act, text)
	}
	if len(b.History()) != 0 {
		t.Errorf("an empty text is not history: %q", b.History())
	}
	typed(b, "x")
	if act, text := press(b, "enter"); act != Send || text != "x" || len(b.History()) != 1 {
		t.Errorf("a text still goes as before: %v %q %q", act, text, b.History())
	}
}

func TestScrollKeysGoToTheHost(t *testing.T) {
	b := NewBox()
	for _, c := range []struct {
		name string
		want Action
	}{
		{"pgup", ScrollUp}, {"pgdown", ScrollDown},
		{"ctrl+home", ScrollTop}, {"ctrl+end", ScrollBottom},
		{"end", ScrollBottom}, // the box is empty
	} {
		if act, _ := press(b, c.name); act != c.want {
			t.Errorf("%s: %v, want %v", c.name, act, c.want)
		}
	}
	// Up and Down stay with the box: they never scroll the stream
	for _, n := range []string{"up", "down"} {
		if act, _ := press(b, n); act != None {
			t.Errorf("%s: %v", n, act)
		}
	}
	// with text in the box End is the box's, Home too
	typed(b, "some words")
	press(b, "home")
	if act, _ := press(b, "end"); act != None || b.ed.pos != len("some words") {
		t.Errorf("End in a box with text: %v pos %d", act, b.ed.pos)
	}
	press(b, "ctrl+shift+home") // selecting to the start of the text stays the box's
	if b.ed.selected() != "some words" {
		t.Errorf("%q", b.ed.selected())
	}
	// Ctrl+Home goes to the host also with text in the box
	if act, _ := press(b, "ctrl+home"); act != ScrollTop {
		t.Errorf("ctrl+home with text: %v", act)
	}
}

func TestTextEndsKeepsCtrlHomeEndInTheText(t *testing.T) {
	b := NewBox()
	b.Keys.TextEnds = true
	typed(b, "abc def")
	if act, _ := press(b, "ctrl+home"); act != None || b.ed.pos != 0 {
		t.Errorf("ctrl+home: %v pos %d", act, b.ed.pos)
	}
	if act, _ := press(b, "ctrl+end"); act != None || b.ed.pos != 7 {
		t.Errorf("ctrl+end: %v pos %d", act, b.ed.pos)
	}
	b.SetValue("")
	if act, _ := press(b, "end"); act != ScrollBottom {
		t.Errorf("End in an empty box: %v", act)
	}
}
