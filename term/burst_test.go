package term

import (
	"testing"
	"time"
)

func TestMarkBurst(t *testing.T) {
	var d Decoder
	one := d.Feed([]byte("\r"))
	mark(one, false)
	if one[0].Burst {
		t.Error("a lone Enter, typed after a pause, is not a burst")
	}
	one = d.Feed([]byte("\r"))
	mark(one, true)
	if !one[0].Burst {
		t.Error("an Enter right after other input is a burst")
	}
	many := d.Feed([]byte("a\r\r"))
	mark(many, false)
	for _, e := range many {
		if !e.Burst {
			t.Errorf("%s came with others in one read: a burst", e)
		}
	}
	paste := d.Feed([]byte("\x1b[200~a\r\rb\x1b[201~"))
	mark(paste, false)
	if len(paste) != 1 || paste[0].Burst {
		t.Errorf("a bracketed paste is one event: %v", paste)
	}
}

func TestBursterGap(t *testing.T) {
	var b burster
	if b.arrived() {
		t.Error("nothing was handled yet")
	}
	b.handled()
	if !b.arrived() {
		t.Error("input right after the last is a burst")
	}
	time.Sleep(burstGap + 10*time.Millisecond)
	if b.arrived() {
		t.Error("after a pause it is not")
	}
}
