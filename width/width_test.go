package width

import "testing"

func TestRuneAndString(t *testing.T) {
	cases := []struct {
		s string
		w int
	}{
		{"", 0}, {"abc", 3}, {"åäö", 3}, {"日本", 4}, {"⚓", 2}, {"e\u0301", 1},
		{"\x1b[1mhi\x1b[0m", 2}, {"\x1b]0;title\x07x", 1}, {"a\tb", 2}, {"👍", 2}, {"≈ ", 2},
	}
	for _, c := range cases {
		if got := String(c.s); got != c.w {
			t.Errorf("String(%q) = %d, want %d", c.s, got, c.w)
		}
	}
}

func TestClip(t *testing.T) {
	if got := Clip("hello", 3); got != "hel\x1b[0m" {
		t.Errorf("got %q", got)
	}
	if got := Clip("hello", 5); got != "hello" {
		t.Errorf("got %q", got)
	}
	if got := Clip("日本語", 5); got != "日本\x1b[0m" {
		t.Errorf("a wide character must not be split: %q", got)
	}
	if got := Clip("\x1b[31mred\x1b[0m", 2); got != "\x1b[31mre\x1b[0m" {
		t.Errorf("got %q", got)
	}
	if got := Clip("x", 0); got != "" {
		t.Errorf("got %q", got)
	}
}
