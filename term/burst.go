package term

import "time"

// Trace, when set before Open, makes the terminal also send a TraceEvent for
// everything it reads, before the keys it makes of it: the bytes (Unix) or the
// fields of each key record (Windows). It is for finding out what a terminal
// really sends (carrier-demo -keys); leave it off otherwise.
var Trace bool

// burstGap is how soon after the last input was handled more input still
// counts as one burst. A hand does not type two keys in 20 ms, a paste does.
const burstGap = 20 * time.Millisecond

// burster tells a burst: several keys read at once, or a read that comes right
// after the last one was handled (the rest of a paste). It has no timer: it only
// looks at the clock when something was read.
type burster struct{ idle time.Time }

// arrived says whether input that was just read follows the last so closely
// that it is part of a burst.
func (b *burster) arrived() bool { return time.Since(b.idle) < burstGap }

// handled notes that what was read has been handed on.
func (b *burster) handled() { b.idle = time.Now() }

// mark sets Burst on the keys of one read, when the read was a burst or holds
// more than one event.
func mark(evs []Event, burst bool) {
	if !burst && len(evs) < 2 {
		return
	}
	for i := range evs {
		if evs[i].Type == KeyEvent {
			evs[i].Burst = true
		}
	}
}
