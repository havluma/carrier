// carrier-demo is a tiny chat loop that echoes what you send, to try the
// carrier's terminal layer: the input box at the bottom of the screen, the
// messages above it as ordinary scrolling output, the spinner while the
// "turn" runs (and only then).
//
//	carrier-demo                  the chat
//	carrier-demo -drafts f.json   keep the box and the drafts in a file
//	carrier-demo -keys            show what the terminal sends, raw and as keys
//	carrier-demo -keys -log f     the same, also written to the file f
//
// Copy and cut go to a clipboard inside the program (the demo has no system
// clipboard); the terminal's own paste works as usual.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/havluma/carrier/input"
	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/scroll"
	"github.com/havluma/carrier/spinner"
	"github.com/havluma/carrier/term"
)

func main() {
	keys := flag.Bool("keys", false, "show what the terminal sends: the raw bytes or key records, then the key it makes")
	keylog := flag.String("log", "", "with -keys: also write the lines to this file")
	drafts := flag.String("drafts", "", "keep the box and the drafts in this file")
	delay := flag.Duration("delay", 700*time.Millisecond, "how long the echo \"thinks\"")
	flag.Parse()

	term.Trace = *keys
	t, err := term.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "carrier-demo needs a terminal:", err)
		os.Exit(1)
	}
	defer t.Close()
	if *keys {
		showKeys(t, *keylog)
		return
	}
	chat(t, *drafts, *delay)
}

// showKeys prints every event as a line, and (before the keys) the raw input
// they were made of: on Windows the fields of each key record (down or up,
// virtual key, character, control key state), elsewhere the bytes. Ctrl+C
// leaves. With a file, the lines are written there too.
func showKeys(t *term.Term, file string) {
	var log *os.File
	if file != "" {
		f, err := os.OpenFile(file, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, "carrier-demo: cannot write", file+":", err)
		} else {
			log = f
			defer f.Close()
		}
	}
	w, _ := t.Size()
	r := term.NewRegion(t, w)
	r.Draw([]string{term.Paint("keys: press keys (Enter, Ctrl+Enter, Shift+Enter ...), Ctrl+C leaves", term.Dim)}, 0, 0)
	defer r.Close()
	for e := range t.Events() {
		switch {
		case e.Type == term.ResizeEvent:
			r.SetWidth(e.W)
		case e.Type == term.ClosedEvent:
			return
		case e.String() == "ctrl+c":
			return
		}
		line := e.String()
		switch {
		case e.Type == term.TraceEvent:
			line = term.Paint("  raw ", term.Dim) + line
		case e.Burst:
			line += term.Paint("  (burst)", term.Dim)
		}
		r.Print(line)
		if log != nil {
			fmt.Fprintln(log, time.Now().Format("15:04:05.000"), strings.TrimSpace(plain(line)))
		}
	}
}

// plain takes the styling out of a line.
func plain(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			continue
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

func chat(t *term.Term, draftsFile string, delay time.Duration) {
	w, h := t.Size()
	region := term.NewRegion(t, w)
	defer region.Close()
	var pane scroll.Pane // the rows said, so PgUp/PgDn/Ctrl+Home/Ctrl+End/the wheel can page back

	var clip string
	box := input.NewBox()
	box.Prompt = term.Paint("› ", term.Bold+";"+term.Cyan)
	box.Placeholder = "say something…"
	box.BusyText = "the echo is thinking… · Ctrl+C stops"
	box.Complete = func(prefix string) []string {
		var out []string
		for _, n := range []string{"carrier", "echo", "message", "stream", "vessel"} {
			if strings.HasPrefix(n, strings.ToLower(prefix)) {
				out = append(out, n)
			}
		}
		return out
	}
	box.Copy = func(s string) error { clip = s; return nil }
	box.Paste = func() (string, error) { return clip, nil }

	var saved input.Saved
	if draftsFile != "" {
		if s, ok := input.Load(draftsFile); ok {
			box.Restore(s)
			saved = s
		}
	}

	say := func(m msg.Message) {
		text := msg.Terminal(m, max(w-1, 20), true)
		pane.Add(strings.Split(strings.TrimSuffix(text, "\n"), "\n"))
		region.Print(text)
	}
	say(msg.Message{Kind: msg.Tell, From: "carrier-demo", About: "hello",
		Text: "I echo what you send. Enter sends; Alt+Enter is a new line (Shift+Enter too where the terminal tells it). Shift+arrows select, Ctrl+C/X/V copy, cut, paste, Tab completes a name (try “ha”), Ctrl+S keeps a draft, Ctrl+D brings it back, Ctrl+C in an empty box leaves."})

	sp := spinner.New(spinner.Swell)
	var pending []string
	var reply, save <-chan time.Time // nil: nothing is waiting, nothing runs

	for {
		lines, row, col := box.Lines(w)
		pane.Show(region, lines, row, col, h)
		select {
		case e := <-t.Events():
			switch e.Type {
			case term.ResizeEvent:
				w, h = e.W, e.H
				pane.Bottom() // the rows kept were wrapped for the old width
				region.SetWidth(w)
				continue
			case term.MouseEvent:
				pane.Wheel(e)
				continue
			case term.ClosedEvent:
				return
			}
			act, text := box.Handle(e)
			switch act {
			case input.Quit:
				flush(box, draftsFile, &saved)
				return
			case input.Send:
				say(msg.Message{Kind: msg.Tell, From: "you", Text: text})
				pending = append(pending, text)
				if reply == nil {
					box.Busy = true
					sp.Start()
					box.Spin = sp.Frame()
					reply = time.After(delay)
				}
			case input.ScrollUp, input.ScrollDown, input.ScrollTop, input.ScrollBottom:
				pane.Do(act)
			case input.Cancel:
				pending, reply, box.Busy = nil, nil, false
				sp.Stop()
				box.Spin = ""
				box.Say("stopped")
			}
			if draftsFile != "" && box.Changed() && save == nil {
				save = time.After(600 * time.Millisecond) // a key never waits for the disk
			}
		case <-sp.C():
			sp.Tick()
			box.Spin = sp.Frame()
		case <-reply:
			say(msg.Message{Kind: msg.Tell, From: "echo", Text: strings.Join(pending, "\n\n")})
			pending, reply, box.Busy = nil, nil, false
			sp.Stop()
			box.Spin = ""
		case <-save:
			save = nil
			flush(box, draftsFile, &saved)
		}
	}
}

func flush(box *input.Box, file string, saved *input.Saved) {
	if file == "" {
		return
	}
	if s := box.Saved(); !s.Equal(*saved) {
		if input.Save(file, s) == nil {
			*saved = s
		}
	}
}
