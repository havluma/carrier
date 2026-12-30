package term

import (
	"strings"
	"testing"
)

func keyFrame(text string) []string {
	return []string{
		"\x1b[2mhint row\x1b[0m",
		"\x1b[1;36m⚓ › \x1b[0m" + text,
	}
}

// One typed character must write a few bytes, not a frame.
func TestRegionOneCharWritesAFewBytes(t *testing.T) {
	rec := &recorder{s: newScreen(80, 10).at(2)}
	r := NewRegion(rec, 80)
	text := "hello wor"
	r.Draw(keyFrame(text), 1, 5+len(text))
	full := rec.n
	rec.n = 0
	r.Draw(keyFrame(text+"l"), 1, 5+len(text)+1)
	t.Logf("first frame %d bytes, one key %d bytes", full, rec.n)
	if rec.n > 24 || rec.n*3 > full {
		t.Errorf("one key wrote %d bytes (a frame is %d)", rec.n, full)
	}
	if got := rec.s.row(3); got != "⚓ › hello worl" && !strings.HasSuffix(got, "hello worl") {
		t.Errorf("row: %q", got)
	}
	// a change in the middle and a delete leave the screen right too
	for _, s := range []string{"hello Xorl", "hello Xor", "", "hi"} {
		r.Draw(keyFrame(s), 1, 5+len(s))
		if got := rec.s.row(3); !strings.HasSuffix(got, "› "+s) && !(s == "" && strings.HasSuffix(got, "›")) {
			t.Errorf("after %q the row is %q", s, got)
		}
	}
}
