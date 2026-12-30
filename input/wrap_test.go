package input

import (
	"strings"
	"testing"
)

// A long line that wraps over several rows (no line break in it) speaks with
// Enter twice like any other text: the rule looks at the text, not at rows.
func TestEnterTwiceSpeaksWrappedLine(t *testing.T) {
	b := twiceBox()
	long := strings.Repeat("a long line that wraps ", 6)
	long = strings.TrimSpace(long)
	typed(b, long)
	if lines, _, _ := b.Lines(40); len(lines) < 4 {
		t.Fatalf("the line should wrap over 3 rows: %d lines", len(lines)-1)
	}
	if act, _ := press(b, "enter"); act != None {
		t.Fatalf("the first Enter is a new line: %v", act)
	}
	b.Lines(40)
	act, text := press(b, "enter")
	if act != Send || text != long {
		t.Errorf("Enter twice speaks a wrapped line: %v %q", act, text)
	}
}
