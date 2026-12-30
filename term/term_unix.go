//go:build !windows

package term

import (
	"os"
	"os/signal"
	"syscall"
)

type sysState struct {
	winch chan os.Signal
}

// start reads the input with a blocking read in one goroutine, and waits for
// SIGWINCH in another: both sleep until something happens.
func (t *Term) start() error {
	t.sys.winch = make(chan os.Signal, 1)
	signal.Notify(t.sys.winch, syscall.SIGWINCH)
	go func() {
		for {
			select {
			case <-t.sys.winch:
				t.resized()
			case <-t.done:
				return
			}
		}
	}()
	go func() {
		var d Decoder
		var bu burster
		buf := make([]byte, 4096)
		for {
			n, err := t.in.Read(buf)
			burst := bu.arrived()
			if Trace && n > 0 {
				t.send(Event{Type: TraceEvent, Text: hexBytes(buf[:n])})
			}
			evs := d.Feed(buf[:n])
			mark(evs, burst)
			for _, e := range evs {
				t.send(e)
			}
			bu.handled()
			if err != nil {
				t.send(Event{Type: ClosedEvent})
				return
			}
		}
	}()
	return nil
}

// stop ends the resize goroutine. The reading goroutine stays in its read
// until the process ends (a terminal read cannot be cancelled).
func (t *Term) stop() { signal.Stop(t.sys.winch) }

// hexBytes says bytes the way a key dump shows them: "1b 5b 41".
func hexBytes(p []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(p)*3)
	for i, c := range p {
		if i > 0 {
			out = append(out, ' ')
		}
		out = append(out, digits[c>>4], digits[c&15])
	}
	return "bytes " + string(out)
}
