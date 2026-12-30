// Package spinner is a small terminal spinner. It has no goroutine and no timer of
// its own: a stopped spinner costs nothing, and a running one is a ticker the
// host selects on (C is nil while stopped, and a nil channel never fires).
//
//	sp := spinner.New(spinner.Sea)
//	sp.Start()                       // a turn begins
//	select {
//	case <-sp.C():                   // every 100 ms, only while running
//		sp.Tick()
//		// draw sp.Frame()
//	}
//	sp.Stop()                        // the turn ends: no more ticks
package spinner

import "time"

// The frames of the spinner: the sea stirring, or on a long-running
// loop a swell that rises and falls. A frame is two columns wide (a sign
// and a space), so nothing beside it moves.
var (
	Sea   = []string{"~ ", "≈ ", "≋ ", "≈ "}
	Swell = []string{"∙ ", "∘ ", "○ ", "◯ ", "○ ", "∘ "}
)

// Every is how often a running spinner ticks.
const Every = 100 * time.Millisecond

// Spinner is a set of frames and a ticker that exists only while it runs.
type Spinner struct {
	frames []string
	i      int
	t      *time.Ticker
}

// New makes a stopped spinner over frames (Sea when there are none).
func New(frames []string) *Spinner {
	if len(frames) == 0 {
		frames = Sea
	}
	return &Spinner{frames: frames}
}

// Start begins ticking, at the first frame. Starting a running spinner does nothing.
func (s *Spinner) Start() {
	if s.t == nil {
		s.i = 0
		s.t = time.NewTicker(Every)
	}
}

// Stop ends the ticking and frees the ticker. A tick that was already waiting
// is dropped.
func (s *Spinner) Stop() {
	if s.t != nil {
		s.t.Stop()
		s.t = nil
	}
}

// Running says whether the spinner ticks.
func (s *Spinner) Running() bool { return s.t != nil }

// C is the channel of ticks: nil while the spinner is stopped.
func (s *Spinner) C() <-chan time.Time {
	if s.t == nil {
		return nil
	}
	return s.t.C
}

// Tick moves to the next frame.
func (s *Spinner) Tick() { s.i = (s.i + 1) % len(s.frames) }

// Frame is the frame now ("" when stopped, so a view can add it unconditionally).
func (s *Spinner) Frame() string {
	if s.t == nil {
		return ""
	}
	return s.frames[s.i]
}
