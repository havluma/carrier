package msg

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/width"
)

func TestFormatParseRoundTrip(t *testing.T) {
	for _, m := range []Message{
		{Kind: Ripple, From: "Gullcove (backend/issue-150)", About: "atoll start images", Text: "the image endpoint now returns a list"},
		{Kind: Ask, From: "the harbor", Text: "which branch?\nand why?"},
		{Kind: Done, About: "promise 2 kept"},
		{Kind: Unsure},
		{Kind: Promise, From: "x", About: "y"},
	} {
		s := Format(m)
		got, ok := Parse(s)
		if !ok || got != m {
			t.Errorf("Parse(Format(%+v)) = %+v, %v; text %q", m, got, ok, s)
		}
	}
}

func TestFormatShape(t *testing.T) {
	m := Message{Kind: Ripple, From: "Gullcove", About: "atoll start", Text: "  hi  "}
	if got, want := Format(m), "[ripple from Gullcove · atoll start]\nhi"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := Format(Message{Kind: "nonsense", Text: "x"}); got != "[tell]\nx" {
		t.Errorf("unknown kind: %q", got)
	}
}

func TestFormatKeepsHeadOneLine(t *testing.T) {
	m := Message{Kind: Tell, From: "a [b]\nc · d", About: "x]\ny"}
	got, ok := Parse(Format(m))
	if !ok || got.From != "a 'b' c - d" || got.About != "x' y" {
		t.Errorf("got %+v ok=%v", got, ok)
	}
}

func TestParsePlainText(t *testing.T) {
	for _, s := range []string{"just words", "[nonsense from x]\ntext", "[ask foo]\ntext", "[ask from x", " [ask]\nx", "[ask] trailing", "[]"} {
		m, ok := Parse(s)
		if ok || m.Kind != Tell || m.Text != s {
			t.Errorf("Parse(%q) = %+v, %v; want plain tell", s, m, ok)
		}
	}
}

func TestParseVariants(t *testing.T) {
	cases := map[string]Message{
		"[ask]":                            {Kind: Ask},
		"[tell from me]\r\nhello\r\n":      {Kind: Tell, From: "me", Text: "hello"},
		"[done · all green]":               {Kind: Done, About: "all green"},
		"[unsure from a · b · c]\n\n\nx\n": {Kind: Unsure, From: "a", About: "b · c", Text: "x"},
	}
	for s, want := range cases {
		got, ok := Parse(s)
		if !ok || got != want {
			t.Errorf("Parse(%q) = %+v, %v; want %+v", s, got, ok, want)
		}
	}
}

func TestTerminalWrapsAndNeverCuts(t *testing.T) {
	text := "This is a rather long sentence that has to be wrapped to the width of the terminal without losing a single word at all."
	out := Terminal(Message{Kind: Tell, From: "the harbor", About: "a test", Text: text}, 40, false)
	if strings.Contains(out, "…") {
		t.Fatalf("truncated: %q", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if width.String(l) > 40 {
			t.Errorf("row too wide (%d): %q", width.String(l), l)
		}
	}
	lines := strings.Split(out, "\n")
	if lines[0] != "tell from the harbor · a test" {
		t.Errorf("head: %q", lines[0])
	}
	if got := strings.Join(strings.Fields(strings.Join(lines[1:], " ")), " "); got != text {
		t.Errorf("words lost or changed:\n%q\n%q", got, text)
	}
	for _, l := range lines[1:] {
		if !strings.HasPrefix(l, "  ") {
			t.Errorf("text is not indented: %q", l)
		}
	}
}

func TestTerminalLongWordsAndWideText(t *testing.T) {
	long := strings.Repeat("x", 95)
	out := Terminal(Message{Kind: Ask, Text: long + " 日本語日本語日本語日本語日本語日本語日本語日本語日本語日本語日本語"}, 30, false)
	var all strings.Builder
	for _, l := range strings.Split(out, "\n")[1:] {
		if width.String(l) > 30 {
			t.Errorf("row too wide: %q", l)
		}
		all.WriteString(strings.TrimSpace(l))
	}
	if !strings.HasPrefix(all.String(), long) || !strings.HasSuffix(all.String(), "日本語日本語") {
		t.Errorf("content lost: %q", all.String())
	}
}

func TestTerminalBulletsHangAndBlankLinesStay(t *testing.T) {
	text := "Plan:\n\n- first thing that is rather long and needs a second row to be said in full\n1. second"
	out := strings.Split(Terminal(Message{Kind: Tell, Text: text}, 36, false), "\n")
	want := []string{"tell", "  Plan:", "", "  - first thing that is rather long", "    and needs a second row to be", "    said in full", "  1. second"}
	if strings.Join(out, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(out, "\n"), strings.Join(want, "\n"))
	}
}

func TestTerminalColorAndSafety(t *testing.T) {
	m := Message{Kind: Done, From: "x", Text: "ok\x1b[2J\x1b]0;evil\x07 fine\ttab"}
	out := Terminal(m, 60, true)
	if !strings.Contains(out, "\x1b[32mdone\x1b[0m") {
		t.Errorf("no colour: %q", out)
	}
	body := out[strings.Index(out, "\n"):]
	if strings.Contains(body, "\x1b") || strings.Contains(body, "\x07") {
		t.Errorf("control characters got through: %q", body)
	}
	if plain := Terminal(m, 60, false); strings.Contains(plain, "\x1b") {
		t.Errorf("colour when not asked: %q", plain)
	}
	if width.String(strings.Split(out, "\n")[0]) != len("done from x") {
		t.Errorf("colour counted in width")
	}
}

func TestPlain(t *testing.T) {
	cases := []struct {
		m    Message
		want string
	}{
		{Message{Kind: Ask, From: "Gullcove", About: "images", Text: "which size?"}, "Question from Gullcove about images:\nwhich size?"},
		{Message{Kind: Done, About: "the import"}, "Done about the import."},
		{Message{Kind: Unsure, Text: "no idea"}, "Not sure:\nno idea"},
		{Message{Kind: Ripple, From: "a"}, "Change from a."},
	}
	for _, c := range cases {
		if got := Plain(c.m); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
	if strings.ContainsAny(Plain(Message{Kind: Tell, From: "x", About: "y", Text: "z"}), "[]·") {
		t.Error("signs in plain text")
	}
}

func TestJSON(t *testing.T) {
	b := JSON(Message{Kind: Promise, From: "a", Text: "line1\nline2 \"q\""})
	if strings.Contains(string(b), "\n") {
		t.Errorf("not one line: %s", b)
	}
	var back map[string]string
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back["kind"] != "promise" || back["from"] != "a" || back["text"] != "line1\nline2 \"q\"" {
		t.Errorf("got %v", back)
	}
	if _, has := back["about"]; has {
		t.Errorf("empty about is left out: %s", b)
	}
}

func TestToSaysWhoItIsSaidTo(t *testing.T) {
	m := Message{Kind: Ask, From: "Wick", To: "harbor", About: "disk", Text: "may I free C:?"}
	if got := Format(m); got != "[ask from Wick \u2192 harbor \u00b7 disk]\nmay I free C:?" {
		t.Errorf("Format = %q", got)
	}
	back, ok := Parse(Format(m))
	if !ok || back != m {
		t.Errorf("round trip: %+v ok=%v", back, ok)
	}
	if got := Format(Message{Kind: Tell, To: "captain", Text: "hi"}); got != "[tell from ? \u2192 captain]\nhi" {
		t.Errorf("no sender: %q", got)
	}
	if back, _ := Parse("[tell from ? \u2192 captain]\nhi"); back.From != "" || back.To != "captain" {
		t.Errorf("no sender back: %+v", back)
	}
	// an arrow inside a name cannot make a second one
	if got := Format(Message{Kind: Tell, From: "a\u2192b", To: "c"}); got != "[tell from a-b \u2192 c]" {
		t.Errorf("arrow in a name: %q", got)
	}
	// without To nothing changed
	if got := Format(Message{Kind: Tell, From: "Wick"}); got != "[tell from Wick]" {
		t.Errorf("no To: %q", got)
	}
	if !strings.Contains(Terminal(m, 60, false), "from Wick \u2192 harbor") || !strings.Contains(Plain(m), "from Wick \u2192 harbor") || !strings.Contains(string(JSON(m)), `"to":"harbor"`) {
		t.Errorf("not said for every listener: %q %q %s", Terminal(m, 60, false), Plain(m), JSON(m))
	}
	v, ok := ParseVoice(FormatVoice(time.Unix(0, 0), m))
	if !ok || v.Message != m {
		t.Errorf("voice line: %+v ok=%v", v, ok)
	}
}
