package msg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 18, 23, 40, 12, 0, time.FixedZone("", 3600))

func TestVoiceLineShape(t *testing.T) {
	m := Message{Kind: Need, From: "wick", About: "disk", Text: "C: has 21G free"}
	want := "2026-11-18T23:40:12+01:00 [need from wick · disk] C: has 21G free"
	if got := FormatVoice(t0, m); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := FormatVoice(t0, Message{Kind: Made, From: "wick", Text: "a\nb"}); !strings.HasSuffix(got, `[made from wick] "a\nb"`) {
		t.Errorf("multi-line text: %q", got)
	}
	if got := FormatVoice(t0, Message{Kind: Learned}); got != "2026-11-18T23:40:12+01:00 [learned]" {
		t.Errorf("no text: %q", got)
	}
}

func TestVoiceRoundTrip(t *testing.T) {
	for _, m := range []Message{
		{Kind: Need, From: "wick", About: "disk", Text: "C: has 21G free"},
		{Kind: Learned, From: "wick", Text: "two lines\nand a \"quote\" and a \\ and <b>&</b>"},
		{Kind: Made, From: "harbor", Text: `"starts with a quote" and more`},
		{Kind: Ask, From: "x", Text: "tab\there, bell\x07, 日本語"},
		{Kind: Made, From: "wick"},
		{Kind: Tell, Text: "plain"},
	} {
		line := FormatVoice(t0, m)
		if strings.Contains(line, "\n") {
			t.Fatalf("not one line: %q", line)
		}
		v, ok := ParseVoice(line)
		if !ok || v.Message != m || !v.Time.Equal(t0) {
			t.Errorf("ParseVoice(%q) = %+v, %v; want %+v", line, v, ok, m)
		}
	}
}

func TestParseVoiceLegacyAndNoise(t *testing.T) {
	v, ok := ParseVoice("2026-11-17T23:30:00+01:00 needs: the owner should free space on C:")
	if !ok || v.Kind != Need || v.Text != "the owner should free space on C:" || v.From != "" {
		t.Errorf("legacy: %+v %v", v, ok)
	}
	if v, ok := ParseVoice("2026-11-17T23:30:00Z asks: why?\r\n"); !ok || v.Kind != Ask || v.Text != "why?" {
		t.Errorf("legacy asks: %+v %v", v, ok)
	}
	for _, s := range []string{"", "no time here", "2026-11-17T23:30:00Z", "2026-11-17T23:30:00Z shouts: hi", "2026-11-17T23:30:00Z [nonsense] x", "2026-11-17T23:30:00Z [made x", "yesterday [made] x"} {
		if _, ok := ParseVoice(s); ok {
			t.Errorf("%q should not be a voice line", s)
		}
	}
	if v, ok := ParseVoice(`2026-11-17T23:30:00Z [made] "not json`); !ok || v.Text != `"not json` {
		t.Errorf("a quote that is no JSON stays as written: %+v %v", v, ok)
	}
}

func TestAppendAndReadVoice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voice.log")
	if lines, next, err := ReadVoice(path, 0); err != nil || len(lines) != 0 || next != 0 {
		t.Fatalf("missing file: %v %d %v", lines, next, err)
	}
	if err := AppendVoice(path, t0, Message{Kind: Made, From: "wick", Text: "one"}); err != nil {
		t.Fatal(err)
	}
	lines, next, err := ReadVoice(path, 0)
	if err != nil || len(lines) != 1 || lines[0].Text != "one" {
		t.Fatalf("first read: %+v %v", lines, err)
	}
	// a half-written line waits for its line break
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("2026-11-18T23:41:00+01:00 [need from wick] hal")
	f.Close()
	if lines, n, _ := ReadVoice(path, next); len(lines) != 0 || n != next {
		t.Errorf("half line was read: %+v %d", lines, n)
	}
	f, _ = os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("f\ngarbage\n")
	f.Close()
	lines, next2, _ := ReadVoice(path, next)
	if len(lines) != 1 || lines[0].Text != "half" || lines[0].Kind != Need {
		t.Errorf("second read: %+v", lines)
	}
	if lines, n, _ := ReadVoice(path, next2); len(lines) != 0 || n != next2 {
		t.Errorf("nothing new: %+v %d", lines, n)
	}
	// replaced by a smaller file: read from the start
	os.WriteFile(path, []byte(FormatVoice(t0, Message{Kind: Made, Text: "x"})+"\n"), 0o644)
	if lines, _, _ := ReadVoice(path, next2); len(lines) != 1 {
		t.Errorf("replaced file: %+v", lines)
	}
}

func TestVoiceKindsSaidForEveryListener(t *testing.T) {
	for _, k := range []Kind{Need, Learned, Made, Words} {
		m := Message{Kind: k, From: "wick", Text: "x"}
		if !k.Valid() || Plain(m) == "" || !strings.HasPrefix(Terminal(m, 40, false), string(k)) || kindColor[k] == "" {
			t.Errorf("kind %s is not said everywhere", k)
		}
		if got, ok := Parse(Format(m)); !ok || got != m {
			t.Errorf("Parse(Format) of %s: %+v %v", k, got, ok)
		}
	}
}

func TestAppendWordsReadsBackAsIs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "voice.log")
	pieces := []string{"Hello, I am ", "here.\n\n", "  <b>next</b>\n"}
	for _, p := range pieces {
		if err := AppendWords(path, time.Now(), "harbor", "t1", p); err != nil {
			t.Fatal(err)
		}
	}
	lines, _, _ := ReadVoice(path, 0)
	var got string
	for _, l := range lines {
		if l.Kind != Words || l.From != "harbor" || l.About != "t1" {
			t.Errorf("line %+v", l)
		}
		got += l.Text
	}
	if got != strings.Join(pieces, "") {
		t.Errorf("words = %q", got)
	}
}
