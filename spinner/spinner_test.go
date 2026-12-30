package spinner

import (
	"testing"
	"time"
)

func TestStoppedSpinnerCostsNothing(t *testing.T) {
	s := New(nil)
	if s.Running() || s.C() != nil || s.Frame() != "" {
		t.Error("a new spinner is stopped: no channel, no frame")
	}
	select {
	case <-s.C():
		t.Fatal("a stopped spinner must never tick")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestTicksOnlyWhileRunning(t *testing.T) {
	s := New([]string{"a ", "b ", "c "})
	s.Start()
	s.Start() // again: no second ticker
	if s.Frame() != "a " {
		t.Errorf("first frame %q", s.Frame())
	}
	ticks := 0
	deadline := time.After(Every*3 + Every/2)
loop:
	for {
		select {
		case <-s.C():
			s.Tick()
			ticks++
		case <-deadline:
			break loop
		}
	}
	if ticks < 2 || ticks > 4 {
		t.Errorf("%d ticks in 350 ms", ticks)
	}
	s.Stop()
	if s.C() != nil || s.Running() {
		t.Error("stopped")
	}
	select {
	case <-s.C():
		t.Fatal("tick after Stop")
	case <-time.After(Every * 2):
	}
	s.Stop() // twice is fine
}

func TestFramesGoRound(t *testing.T) {
	s := New(Swell)
	s.Start()
	defer s.Stop()
	seen := map[string]bool{}
	for i := 0; i < len(Swell)*2; i++ {
		seen[s.Frame()] = true
		s.Tick()
	}
	if len(seen) != 4 { // ∙ ∘ ○ ◯ (the swell rises and falls)
		t.Errorf("%d distinct frames: %v", len(seen), seen)
	}
	if s.i != 0 {
		t.Errorf("a whole number of rounds comes back to the start: %d", s.i)
	}
}

func TestStartRestartsAtTheFirstFrame(t *testing.T) {
	s := New(Sea)
	s.Start()
	s.Tick()
	s.Tick()
	s.Stop()
	s.Start()
	defer s.Stop()
	if s.Frame() != Sea[0] {
		t.Errorf("%q", s.Frame())
	}
}
