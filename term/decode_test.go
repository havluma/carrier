package term

import (
	"strings"
	"testing"
)

func names(evs []Event) string {
	var s []string
	for _, e := range evs {
		s = append(s, e.String())
	}
	return strings.Join(s, " ")
}

func TestDecodeKeys(t *testing.T) {
	cases := []struct{ in, want string }{
		{"a", "a"},
		{"Hi!", "H i !"},
		{"åö", "å ö"},
		{"日", "日"},
		{"👍", "👍"},
		{" ", "space"},
		{"\r", "enter"},
		{"\n", "ctrl+j"},
		{"\t", "tab"},
		{"\x1b[Z", "shift+tab"},
		{"\x7f", "backspace"},
		{"\x08", "backspace"},
		{"\x1b[3~", "delete"},
		{"\x1b[A\x1b[B\x1b[C\x1b[D", "up down right left"},
		{"\x1bOA\x1bOD", "up left"},
		{"\x1b[H\x1b[F", "home end"},
		{"\x1b[1~\x1b[4~\x1b[7~\x1b[8~", "home end home end"},
		{"\x1b[5~\x1b[6~", "pgup pgdown"},
		{"\x1b[2~", "insert"},
		{"\x1b[1;5C", "ctrl+right"},
		{"\x1b[1;5D", "ctrl+left"},
		{"\x1b[1;2C\x1b[1;2D\x1b[1;2A\x1b[1;2B", "shift+right shift+left shift+up shift+down"},
		{"\x1b[1;6D", "ctrl+shift+left"},
		{"\x1b[1;5A", "ctrl+up"},
		{"\x1b[1;5H\x1b[1;6F", "ctrl+home ctrl+shift+end"},
		{"\x1b[15~", "f5"},
		{"\x1b[11~\x1b[12~\x1b[13~\x1b[14~", "f1 f2 f3 f4"},
		{"\x1bOP\x1bOS", "f1 f4"},
		{"\x1b[17~\x1b[21~\x1b[23~\x1b[24~", "f6 f10 f11 f12"},
		{"\x1b[15;2~", "shift+f5"},
		{"\x01\x03\x13\x16\x18\x04", "ctrl+a ctrl+c ctrl+s ctrl+v ctrl+x ctrl+d"},
		{"\x1b\r", "alt+enter"},
		{"\x1bx", "alt+x"},
		{"\x1b", "esc"},
		{"\x1b\x1b[A", "esc up"},
		{"\x00", "ctrl+space"},
		{"\x1b[I\x1b[O", ""},  // focus: not used
		{"\x1b[<0;10;5M", ""}, // a mouse report: not used
		{"\xff\xfeA", "A"},    // broken bytes
	}
	for _, c := range cases {
		var d Decoder
		if got := names(d.Feed([]byte(c.in))); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDecodeKeyStructs(t *testing.T) {
	var d Decoder
	got := d.Feed([]byte("\x1b[1;5C"))
	if len(got) != 1 || got[0] != Key(CodeRight, ModCtrl) {
		t.Errorf("got %+v", got)
	}
	got = d.Feed([]byte("\n"))
	if len(got) != 1 || got[0] != Rune('j', ModCtrl) {
		t.Errorf("Ctrl+J must not be Enter: %+v", got)
	}
}

func TestDecodeSplitInput(t *testing.T) {
	var d Decoder
	var all []Event
	for _, part := range []string{"\x1b", "[1;", "5", "C", "\xe6", "\x97\xa5", "\x1b[1", "5~"} {
		all = append(all, d.Feed([]byte(part))...)
	}
	// the first lone ESC is the Esc key: a terminal sends a sequence whole
	if got := names(all); got != "esc [ 1 ; 5 C 日 f5" {
		t.Errorf("got %q", got)
	}
	var d2 Decoder
	all = nil
	for _, part := range []string{"\x1b[1;", "5C", "\xe6", "\x97", "\xa5", "\x1b[1", "5~"} {
		all = append(all, d2.Feed([]byte(part))...)
	}
	if got := names(all); got != "ctrl+right 日 f5" {
		t.Errorf("got %q", got)
	}
}

func TestDecodePaste(t *testing.T) {
	var d Decoder
	got := d.Feed([]byte("a\x1b[200~hello\nworld\x1b[201~b"))
	if len(got) != 3 || got[1].Type != PasteEvent || got[1].Text != "hello\nworld" || got[0].Rune != 'a' || got[2].Rune != 'b' {
		t.Errorf("got %+v", got)
	}
	// a paste that comes in pieces, with the end mark cut in two
	d = Decoder{}
	var all []Event
	for _, p := range []string{"\x1b[200~one ", "two\x1b[20", "1~", "x"} {
		all = append(all, d.Feed([]byte(p))...)
	}
	if len(all) != 2 || all[0].Text != "one two" || all[1].Rune != 'x' {
		t.Errorf("got %+v", all)
	}
	// keys inside a paste are text, not keys
	d = Decoder{}
	got = d.Feed([]byte("\x1b[200~\x1b[A\r\x1b[201~"))
	if len(got) != 1 || got[0].Text != "\x1b[A\r" {
		t.Errorf("got %+v", got)
	}
}

func TestEventString(t *testing.T) {
	cases := map[string]Event{
		"ctrl+alt+shift+left": Key(CodeLeft, ModCtrl|ModAlt|ModShift),
		"f12":                 F(12, 0),
		"paste(3)":            {Type: PasteEvent, Text: "åäö"},
		"resize 80x24":        {Type: ResizeEvent, W: 80, H: 24},
	}
	for want, e := range cases {
		if e.String() != want {
			t.Errorf("got %q, want %q", e.String(), want)
		}
	}
}

func FuzzDecoder(f *testing.F) {
	for _, s := range []string{"\x1b[1;5C", "\x1b[200~x", "\x1b", "\xe6\x97", "\x1bO", "\x1b[999999999999;;;~"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, p []byte) {
		var d Decoder
		d.Feed(p)
		d.Feed(p)
	})
}

func TestDecodePageKeysAndWheel(t *testing.T) {
	var d Decoder
	got := func(s string) string {
		var out []string
		for _, e := range d.Feed([]byte(s)) {
			out = append(out, e.String())
		}
		return strings.Join(out, ",")
	}
	cases := map[string]string{
		"\x1b[5~":        "pgup",
		"\x1b[6~":        "pgdown",
		"\x1b[5;5~":      "ctrl+pgup",
		"\x1b[1;5H":      "ctrl+home",
		"\x1b[1;5F":      "ctrl+end",
		"\x1b[F":         "end",
		"\x1b[<64;10;5M": "wheel up",
		"\x1b[<65;10;5M": "wheel down",
		"\x1b[<68;10;5M": "wheel up",     // with Shift
		"\x1b[<0;10;5M":  "",             // a click
		"\x1b[<0;10;5m":  "",             // its release
		"\x1b[<64;10;5m": "",             // a wheel never has a release
		"\x1b[<65;1;1Mx": "wheel down,x", // and the next key is not lost
	}
	for in, want := range cases {
		if g := got(in); g != want {
			t.Errorf("%q: %q, want %q", in, g, want)
		}
	}
	// a sequence that arrives in two pieces
	if g := got("\x1b[<6"); g != "" {
		t.Errorf("half: %q", g)
	}
	if g := got("4;3;3M"); g != "wheel up" {
		t.Errorf("rest: %q", g)
	}
}
