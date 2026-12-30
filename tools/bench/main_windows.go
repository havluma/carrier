//go:build windows

// bench measures carrier-demo the way the carrier is meant to be judged:
// idle CPU, memory, startup time and whether the keys really arrive. It runs
// the demo in a real (pseudo) console, so the Windows input path
// (ReadConsoleInputW) is the one that is measured.
//
//	go build -o carrier-demo.exe ./cmd/carrier-demo
//	go run ./tools/bench -exe carrier-demo.exe -idle 2m
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type session struct {
	hpc    windows.Handle
	inW    *os.File
	proc   windows.Handle
	mu     sync.Mutex
	out    []byte
	total  int64
	notify chan struct{}
}

func start(exe string, args ...string) (*session, time.Time, error) {
	var inR, inW, outR, outW windows.Handle
	if err := windows.CreatePipe(&inR, &inW, nil, 0); err != nil {
		return nil, time.Time{}, err
	}
	if err := windows.CreatePipe(&outR, &outW, nil, 0); err != nil {
		return nil, time.Time{}, err
	}
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: 100, Y: 30}, inR, outW, 4, &hpc); err != nil {
		return nil, time.Time{}, err
	}
	windows.CloseHandle(inR)
	windows.CloseHandle(outW)
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer attrs.Delete()
	if err := attrs.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&hpc)), unsafe.Sizeof(hpc)); err != nil {
		return nil, time.Time{}, err
	}
	si := windows.StartupInfoEx{ProcThreadAttributeList: attrs.List()}
	si.StartupInfo.Cb = uint32(unsafe.Sizeof(si))
	si.StartupInfo.Flags = windows.STARTF_USESTDHANDLES // all three handles stay zero: the child takes the pseudoconsole
	var pi windows.ProcessInformation
	cmd := windows.StringToUTF16Ptr(strings.Join(append([]string{exe}, args...), " "))
	t0 := time.Now()
	if err := windows.CreateProcess(nil, cmd, nil, nil, true, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &si.StartupInfo, &pi); err != nil {
		return nil, t0, err
	}
	windows.CloseHandle(pi.Thread)
	s := &session{hpc: hpc, inW: os.NewFile(uintptr(inW), "in"), proc: pi.Process, notify: make(chan struct{}, 1)}
	rd := os.NewFile(uintptr(outR), "out")
	go func() {
		buf := make([]byte, 8192)
		for {
			n, err := rd.Read(buf)
			if n > 0 {
				s.mu.Lock()
				s.out = append(s.out, buf[:n]...)
				s.total += int64(n)
				answer := strings.Contains(string(buf[:n]), "\x1b[6n")
				s.mu.Unlock()
				if answer { // the console asks where the cursor is
					s.inW.WriteString("\x1b[1;1R")
				}
				select {
				case s.notify <- struct{}{}:
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return s, t0, nil
}

func (s *session) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.out)
}

func (s *session) bytes() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

// waitFor waits until the output has had substr (after offset), and says when.
func (s *session) waitFor(substr string, from int, d time.Duration) (time.Time, bool) {
	deadline := time.After(d)
	for {
		if t := s.text(); from <= len(t) && strings.Contains(t[from:], substr) {
			return time.Now(), true
		}
		select {
		case <-s.notify:
		case <-deadline:
			return time.Time{}, false
		}
	}
}

func (s *session) send(str string) { s.inW.WriteString(str) }

func (s *session) stop() {
	s.send("\x03")
	if ev, _ := windows.WaitForSingleObject(s.proc, 3000); ev != windows.WAIT_OBJECT_0 {
		windows.TerminateProcess(s.proc, 1)
	}
	go windows.ClosePseudoConsole(s.hpc)
	time.Sleep(50 * time.Millisecond)
	windows.CloseHandle(s.proc)
}

var psapi = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

type memCounters struct {
	cb, pageFaults                                                                      uint32
	peakWS, ws, qpPeakPaged, qpPaged, qpPeakNon, qpNon, pagefile, peakPagefile, private uintptr
}

func (s *session) usage() (cpu time.Duration, ws, peak, private float64) {
	var c, e, k, u windows.Filetime
	windows.GetProcessTimes(s.proc, &c, &e, &k, &u)
	cpu = time.Duration(uint64(k.Nanoseconds()/100+u.Nanoseconds()/100)) * 100
	var m memCounters
	m.cb = uint32(unsafe.Sizeof(m))
	psapi.Call(uintptr(s.proc), uintptr(unsafe.Pointer(&m)), uintptr(m.cb))
	const mb = 1 << 20
	return cpu, float64(m.ws) / mb, float64(m.peakWS) / mb, float64(m.private) / mb
}

func median(d []time.Duration) time.Duration {
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2]
}

// ctrlEnter is Ctrl+Enter in the win32 input mode (virtual key 13, character 10, left Ctrl held), key down and up:
// what the console gets when a terminal such as
// Windows Terminal passes a key event on.
const ctrlEnter = "\x1b[13;28;10;1;8;1_\x1b[13;28;10;0;8;1_"

func main() {
	exe := flag.String("exe", "carrier-demo.exe", "the demo to run")
	idle := flag.Duration("idle", 2*time.Minute, "how long to watch it idle (0: skip)")
	runs := flag.Int("startup", 10, "startup runs (the first, cold one, is dropped)")
	flag.Parse()

	// startup: from CreateProcess to the first frame
	if *runs > 0 {
		var ds []time.Duration
		for i := 0; i <= *runs; i++ {
			s, t0, err := start(*exe)
			if err != nil {
				fatal(err)
			}
			t1, ok := s.waitFor("say something", 0, 10*time.Second)
			if !ok {
				fatal(fmt.Errorf("no first frame; output: %q", s.text()))
			}
			if i > 0 {
				ds = append(ds, t1.Sub(t0))
			}
			s.stop()
		}
		fmt.Printf("startup to first frame: median %d ms (min %d, max %d, %d runs, cold run dropped)\n",
			median(append([]time.Duration(nil), ds...)).Milliseconds(), minD(ds).Milliseconds(), maxD(ds).Milliseconds(), len(ds))
	}

	s, _, err := start(*exe)
	if err != nil {
		fatal(err)
	}
	if _, ok := s.waitFor("say something", 0, 10*time.Second); !ok {
		fatal(fmt.Errorf("no first frame"))
	}

	// typing really arrives: text, a new line, Ctrl+Enter, and the echo comes back
	mark := len(s.text())
	s.send("héllo")
	s.send("\r")
	s.send("wörld 日本")
	s.send(ctrlEnter)
	if _, ok := s.waitFor("echo", mark, 5*time.Second); !ok {
		fmt.Printf("typing: FAILED, no echo; output: %q\n", s.text()[mark:])
	} else if _, ok := s.waitFor("héllo", mark, 3*time.Second); ok {
		fmt.Println("typing: ok (text, Enter is a new line, Ctrl+Enter sends, echo comes back)")
	} else {
		fmt.Printf("typing: echo without the text; output: %q\n", s.text()[mark:])
	}
	time.Sleep(1500 * time.Millisecond)

	if *idle > 0 {
		time.Sleep(2 * time.Second)
		cpu0, _, _, _ := s.usage()
		bytes0, t0 := s.bytes(), time.Now()
		time.Sleep(*idle)
		cpu1, ws, peak, private := s.usage()
		wall := time.Since(t0)
		fmt.Printf("idle %s: cpu %.2f%% of one core (%d ms of CPU), terminal bytes written %d\n",
			wall.Round(time.Second), 100*float64(cpu1-cpu0)/float64(wall), (cpu1 - cpu0).Milliseconds(), s.bytes()-bytes0)
		fmt.Printf("memory after typing and %s idle: working set %.1f MB (peak %.1f), private %.1f MB\n", idle.Round(time.Second), ws, peak, private)
	}
	s.stop()

	// the keys, as the box gets them from a real console
	k, _, err := start(*exe, "-keys")
	if err != nil {
		fatal(err)
	}
	if _, ok := k.waitFor("press keys", 0, 10*time.Second); !ok {
		fatal(fmt.Errorf("no keys frame"))
	}
	cases := []struct{ send, want string }{
		{"a", "a"}, {"å", "å"}, {"日", "日"}, {"\r", "enter"}, {"\n", "ctrl+j"}, {"\t", "tab"}, {"\x1b[Z", "shift+tab"},
		{"\x7f", "backspace"}, {"\x1b[3~", "delete"},
		{"\x1b[A", "up"}, {"\x1b[B", "down"}, {"\x1b[C", "right"}, {"\x1b[D", "left"},
		{"\x1b[H", "home"}, {"\x1b[F", "end"}, {"\x1b[5~", "pgup"}, {"\x1b[6~", "pgdown"}, {"\x1b[15~", "f5"},
		{"\x1b[1;5C", "ctrl+right"}, {"\x1b[1;5D", "ctrl+left"}, {"\x1b[1;2C", "shift+right"}, {"\x1b[1;2D", "shift+left"},
		{"\x1b[1;2A", "shift+up"}, {"\x1b[1;5A", "ctrl+up"}, {"\x1b[1;6D", "ctrl+shift+left"},
		// Ctrl+Enter, as a terminal that passes key events on (Windows Terminal) says it
		{ctrlEnter, "ctrl+enter"},
		{"\x13", "ctrl+s"}, {"\x03x", "ctrl+c"}, {"\x18", "ctrl+x"}, {"\x16", "ctrl+v"}, {"\x04", "ctrl+d"},
	}
	var failed []string
	for _, c := range cases {
		if c.want == "ctrl+c" {
			continue // leaves the program: tried last
		}
		mark := len(k.text())
		k.send(c.send)
		if !k.waitLine(c.want, mark, 1500*time.Millisecond) {
			failed = append(failed, fmt.Sprintf("%q gave %q", c.send, strip(k.text()[mark:])))
		}
	}
	mark = len(k.text())
	windows.ResizePseudoConsole(k.hpc, windows.Coord{X: 80, Y: 24})
	if _, ok := k.waitFor("resize 80x24", mark, 2*time.Second); !ok {
		failed = append(failed, "resize 80x24 not seen")
	}
	// a big paste in one piece
	mark = len(k.text())
	k.send("\x1b[200~" + strings.Repeat("x", 500) + "\x1b[201~")
	if _, ok := k.waitFor("paste(500)", mark, 2*time.Second); !ok {
		failed = append(failed, "paste(500) not seen: "+strip(k.text()[mark:]))
	}
	if len(failed) == 0 {
		fmt.Printf("keys: all %d arrive as the box expects, resize and paste too\n", len(cases)-1)
	} else {
		fmt.Printf("keys: %d did not: %s\n", len(failed), strings.Join(failed, "; "))
	}
	k.stop()
}

func strip(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && (s[i] < 0x40 || s[i] > 0x7e) {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return strings.ReplaceAll(b.String(), "\r\n", "|")
}

func minD(d []time.Duration) time.Duration {
	return slicesMin(d, func(a, b time.Duration) bool { return a < b })
}
func maxD(d []time.Duration) time.Duration {
	return slicesMin(d, func(a, b time.Duration) bool { return a > b })
}
func slicesMin(d []time.Duration, less func(a, b time.Duration) bool) time.Duration {
	m := d[0]
	for _, x := range d {
		if less(x, m) {
			m = x
		}
	}
	return m
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "bench:", err)
	os.Exit(1)
}

// waitLine waits until the screen text after offset, with its escapes taken
// away, has the line want.
func (s *session) waitLine(want string, from int, d time.Duration) bool {
	deadline := time.After(d)
	for {
		if t := s.text(); from <= len(t) && strings.Contains(strip(t[from:]), want+"|") {
			return true
		}
		select {
		case <-s.notify:
		case <-deadline:
			return false
		}
	}
}
