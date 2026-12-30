package scroll

import (
	"github.com/havluma/carrier/input"
	"github.com/havluma/carrier/term"
)

// Show draws the program's region for one pass of its loop: the live rows as
// they are while the user follows the stream, and while the user looks back
// the held stream (Region.Hold) with Horizon as the line over the rows. lines
// are the region's rows (hint row, input box), the cursor is at (row, col) in
// them, h is the height of the terminal. Show remembers how many rows the
// stream's view has (for Do and Wheel), and writes nothing when nothing
// changed. Call it instead of Region.Draw, and put rows in the stream with
// both Pane.Add and Region.Print (Print waits while the stream is held).
func (p *Pane) Show(r *term.Region, lines []string, row, col, h int) {
	p.view = max(h-len(lines)-1, 0)
	r.Draw(lines, row, col) // remembered for Release while held
	if !p.Scrolled() {
		r.Release()
		return
	}
	over := append([]string{Horizon(p.unseen)}, lines...)
	r.Hold(p.Window(max(h-len(over), 0)), over, row+1, col, h)
}

// Do takes what the input box says the host should do (the Scroll actions)
// and moves the view. It says whether the view moved: then the program draws
// again. A page is the stream's view minus Overlap rows; the program that
// never called Show has no view and nothing moves.
func (p *Pane) Do(act input.Action) bool {
	if p.view <= 0 {
		return false
	}
	was, wasUnseen := p.off, p.unseen
	switch act {
	case input.ScrollUp:
		p.PageUp(p.view)
	case input.ScrollDown:
		p.PageDown(p.view)
	case input.ScrollTop:
		p.Top(p.view)
	case input.ScrollBottom:
		p.Bottom()
	}
	return p.off != was || p.unseen != wasUnseen
}

// Wheel takes a mouse event (the wheel turned; Region.Hold asks the terminal
// for it) and moves the view by Wheel rows a notch. It says whether the view moved.
func (p *Pane) Wheel(ev term.Event) bool {
	if ev.Type != term.MouseEvent || p.view <= 0 {
		return false
	}
	was := p.off
	if ev.Wheel < 0 {
		p.Up(Wheel, p.view)
	} else {
		p.Down(Wheel)
	}
	return p.off != was
}
