package stream

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/width"
)

func TestWrapNeverCuts(t *testing.T) {
	line := "Quiet. Two islands are ready and one of them has a very long answer that has to go on to the next row, and the next"
	rows := Wrap(line, 30, 30)
	if len(rows) < 4 {
		t.Fatalf("rows = %d: %q", len(rows), rows)
	}
	for _, r := range rows {
		if width.String(r) > 30 {
			t.Errorf("row too wide: %q", r)
		}
		if strings.Contains(r, "…") {
			t.Errorf("a row is cut: %q", r)
		}
	}
	if got := strings.Join(strings.Fields(strings.Join(rows, " ")), " "); got != line {
		t.Errorf("words lost or changed:\n%q\n%q", got, line)
	}
}

func TestWrapHangingIndentAndLongWords(t *testing.T) {
	rows := Wrap("- Goldholm stopped on an error; I looked at the log", 24, 24)
	for i, r := range rows {
		if i > 0 && !strings.HasPrefix(r, "  ") {
			t.Errorf("row %d does not hang under the text: %q", i, r)
		}
	}
	url := "https://example.com/" + strings.Repeat("a", 60)
	rows = Wrap(url, 20, 20)
	for _, r := range rows {
		if width.String(r) > 20 {
			t.Errorf("a long word is not broken: %q", r)
		}
	}
	if strings.Join(rows, "") != url {
		t.Errorf("a broken word lost something: %q", rows)
	}
	if rows := Wrap("日本語日本語日本語日本語", 10, 10); len(rows) < 3 || width.String(rows[0]) > 10 {
		t.Errorf("wide characters: %q", rows)
	}
}

func TestBoldMarks(t *testing.T) {
	if got := Wrap("**Cruciblestad** has green checks", 40, 40); len(got) != 1 || got[0] != bold0+"Cruciblestad"+bold1+" has green checks" {
		t.Errorf("bold = %q", got)
	}
	if got := Wrap("2**3 stays", 40, 40); got[0] != "2**3 stays" {
		t.Errorf("an open ** is text: %q", got)
	}
	r := style(bold0+"Wick"+bold1+" landed", "")
	if !strings.Contains(r, "\x1b[1mWick\x1b[0m") || strings.Contains(r, bold0) {
		t.Errorf("style = %q", r)
	}
}

func TestPlainDropsEscapes(t *testing.T) {
	if got := Plain("a\x1b[31mred\x1b[0m\tb\r\nc\ue000"); strings.ContainsRune(got, 0x1b) || strings.Contains(got, "\ue000") || !strings.Contains(got, "a[31mred[0m    b\nc") {
		t.Errorf("Plain = %q", got)
	}
}

func TestBlockHasBarBlankLineNameAndTime(t *testing.T) {
	now := time.Date(2026, 11, 18, 14, 30, 0, 0, time.Local)
	r := Renderer{W: 60}
	rows := r.Block(Agent, "", now, now, Part{Text: "First line of the answer which is long enough to wrap over more rows than one\n\nSecond paragraph"})
	if rows[0] != "" {
		t.Errorf("a block starts with a blank row: %q", rows[0])
	}
	head := rows[1]
	if !strings.Contains(head, Bar) || !strings.Contains(head, "agent") || !strings.HasSuffix(head, "\x1b[2m14:30\x1b[0m") {
		t.Errorf("the head row has no bar, name or dim time: %q", head)
	}
	if got := width.String(head); got != 2+len("agent")+2+5 {
		t.Errorf("head width %d: %q", got, head)
	}
	for _, row := range rows[1:] {
		if !strings.Contains(row, Bar) {
			t.Errorf("a row without the bar: %q", row)
		}
		if width.String(row) > 59 {
			t.Errorf("row too wide: %q", row)
		}
	}
	if strings.Contains(strings.Join(rows[2:], "\n"), "14:30") || strings.Contains(strings.Join(rows[2:], "\n"), "agent") {
		t.Error("name or time is on more than the first row")
	}
	found := false // a blank line inside is a row with the bar only
	for _, row := range rows {
		if width.String(row) == 1 && strings.Contains(row, Bar) {
			found = true
		}
	}
	if !found {
		t.Errorf("no bar-only row between the paragraphs: %q", rows)
	}
	if more := r.More(Agent, Part{Text: "and more"}); len(more) != 1 || strings.Contains(more[0], ":") {
		t.Errorf("more of an open block has no blank row or head: %q", more)
	}
	if got := r.Block(Person, "Ada", now, now, Part{Text: "  \n "}); got != nil {
		t.Errorf("a block that says nothing is nothing: %q", got)
	}
}

func TestBlockNameOfItsOwn(t *testing.T) {
	now := time.Now()
	r := Renderer{W: 60}
	rows := r.Block(Peer, "Gullcove (#148)", now, now, Part{Text: "x"})
	if !strings.Contains(rows[1], "Gullcove (#148)") || strings.Contains(rows[1], "island") {
		t.Errorf("head = %q", rows[1])
	}
	long := strings.Repeat("n", 200)
	if w := width.String(r.Block(Peer, long, now, now, Part{Text: "x"})[1]); w > 59 {
		t.Errorf("a long name overflows the row: %d", w)
	}
}

func TestSpeakersHaveTheirOwnColours(t *testing.T) {
	seen := map[string]Speaker{}
	for _, s := range Roles {
		for _, light := range []bool{false, true} {
			c := s.Colour(light)
			if !strings.HasPrefix(c, "38;5;") {
				t.Errorf("speaker %d colour %q", s, c)
			}
			key := c + map[bool]string{false: "d", true: "l"}[light]
			if other, ok := seen[key]; ok {
				t.Errorf("speakers %d and %d share the colour %s", s, other, c)
			}
			seen[key] = s
		}
		if s.Label() == "" {
			t.Errorf("speaker %d has no label", s)
		}
		if s.Colour(false) == s.Colour(true) {
			t.Errorf("speaker %d has one colour for dark and light terminals", s)
		}
	}
	if Speaker(0).Colour(false) != "" {
		t.Error("no speaker, no colour")
	}
}

func TestStamp(t *testing.T) {
	now := time.Date(2026, 11, 18, 14, 30, 0, 0, time.Local)
	if got := Stamp(now.Add(-time.Hour), now); got != "13:30" {
		t.Errorf("today = %q", got)
	}
	if got := Stamp(now.Add(-48*time.Hour), now); got != "Mon 14:30" {
		t.Errorf("this week = %q", got)
	}
	if got := Stamp(now.Add(-20*24*time.Hour), now); got != "Thu 29 Oct 14:30" {
		t.Errorf("long ago = %q", got)
	}
}
