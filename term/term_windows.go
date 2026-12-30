//go:build windows

package term

import (
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

type sysState struct {
	conin   windows.Handle
	stop    windows.Handle // set when the terminal is closed, to wake the reader
	outMode uint32
	outCP   uint32
	haveOut bool
}

var procReadConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

const (
	keyEventType        = 0x0001
	windowBufferSizeEvt = 0x0004
	enableWindowInput   = 0x0008
	enableVTProcessing  = 0x0004
)

// inputRecord is INPUT_RECORD: an event type, and 16 bytes of event.
type inputRecord struct {
	EventType uint16
	_         uint16
	Event     [16]byte
}

// start sets the console up for virtual terminal input (x/term's raw mode did
// that) with window events, virtual terminal output and UTF-8, and starts the
// reader: it waits on the console handle (no polling), reads the input records
// with ReadConsoleInputW and decodes the characters as a terminal's bytes.
func (t *Term) start() error {
	t.sys.conin = windows.Handle(t.in.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(t.sys.conin, &mode); err != nil {
		return err
	}
	if err := windows.SetConsoleMode(t.sys.conin, mode|enableWindowInput); err != nil {
		return err
	}
	out := windows.Handle(t.out.Fd())
	if err := windows.GetConsoleMode(out, &t.sys.outMode); err == nil {
		t.sys.haveOut = true
		_ = windows.SetConsoleMode(out, t.sys.outMode|enableVTProcessing)
	}
	t.sys.outCP, _ = windows.GetConsoleOutputCP()
	_ = windows.SetConsoleOutputCP(65001)
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	t.sys.stop = stop
	go t.read()
	return nil
}

func (t *Term) stop() {
	_ = windows.SetEvent(t.sys.stop)
	if t.sys.haveOut {
		_ = windows.SetConsoleMode(windows.Handle(t.out.Fd()), t.sys.outMode)
	}
	if t.sys.outCP != 0 {
		_ = windows.SetConsoleOutputCP(t.sys.outCP)
	}
}

func (t *Term) read() {
	var d Decoder
	var bu burster
	recs := make([]inputRecord, 64)
	handles := []windows.Handle{t.sys.conin, t.sys.stop}
	var high uint16 // the first half of a surrogate pair
	for {
		w, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		if err != nil || w != windows.WAIT_OBJECT_0 {
			return // closed (or the wait failed)
		}
		burst := bu.arrived()
		var n uint32
		r, _, _ := procReadConsoleInput.Call(uintptr(t.sys.conin), uintptr(unsafe.Pointer(&recs[0])), uintptr(len(recs)), uintptr(unsafe.Pointer(&n)))
		if r == 0 {
			t.send(Event{Type: ClosedEvent})
			return
		}
		var chars []byte
		var evs []Event
		resized := false
		for _, rec := range recs[:n] {
			switch rec.EventType {
			case keyEventType:
				down := rec.Event[0] != 0 || rec.Event[1] != 0 || rec.Event[2] != 0 || rec.Event[3] != 0
				repeat := int(rec.Event[4]) | int(rec.Event[5])<<8
				u := uint16(rec.Event[10]) | uint16(rec.Event[11])<<8
				vk := uint16(rec.Event[6]) | uint16(rec.Event[7])<<8
				if Trace {
					t.send(Event{Type: TraceEvent, Text: keyRecord(rec.Event[:])})
				}
				if isCtrlEnterUp(down, vk, u) {
					// In VT input mode the key-down of Ctrl+Enter is a plain
					// line feed (as Ctrl+J), but the key-up stays native.
					evs = append(evs, d.Feed(chars)...)
					chars = chars[:0]
					evs = append(evs, Key(CodeEnter, ModCtrl))
					continue
				}
				if down && u == 0 {
					// a key with no character that the console did not turn into an
					// escape sequence: Page Up/Down, Home, End
					cs := uint32(rec.Event[12]) | uint32(rec.Event[13])<<8 | uint32(rec.Event[14])<<16 | uint32(rec.Event[15])<<24
					if ev, ok := vkKey(vk, cs); ok {
						evs = append(evs, d.Feed(chars)...)
						chars = chars[:0]
						evs = append(evs, ev)
						continue
					}
				}
				if !down || u == 0 {
					continue
				}
				if utf16.IsSurrogate(rune(u)) {
					if high == 0 && u < 0xdc00 {
						high = u
						continue
					}
					if high != 0 {
						r := utf16.DecodeRune(rune(high), rune(u))
						high = 0
						chars = utf8.AppendRune(chars, r)
						continue
					}
					continue
				}
				high = 0
				for i := 0; i < max(repeat, 1); i++ {
					chars = utf8.AppendRune(chars, rune(u))
				}
			case windowBufferSizeEvt:
				resized = true
			}
		}
		evs = append(evs, d.Feed(chars)...)
		mark(evs, burst)
		for _, e := range evs {
			t.send(e)
		}
		// a read of only key-up records handed nothing on: it must not make the next
		// key (the second Enter of Enter twice) look as if it came right after input
		if len(evs) > 0 {
			bu.handled()
		}
		if resized {
			t.resized()
		}
	}
}

// keyRecord says the fields of a KEY_EVENT_RECORD for a key dump: down or up,
// repeat count, virtual key, scan code, the character and the control key state
// (0x01 right alt, 0x02 left alt, 0x04 right ctrl, 0x08 left ctrl, 0x10 shift,
// 0x100 enhanced key).
func keyRecord(ev []byte) string {
	down := "up  "
	if ev[0] != 0 || ev[1] != 0 || ev[2] != 0 || ev[3] != 0 {
		down = "down"
	}
	u := uint16(ev[10]) | uint16(ev[11])<<8
	vk := uint16(ev[6]) | uint16(ev[7])<<8
	sc := uint16(ev[8]) | uint16(ev[9])<<8
	cs := uint32(ev[12]) | uint32(ev[13])<<8 | uint32(ev[14])<<16 | uint32(ev[15])<<24
	return fmt.Sprintf("KEY %s repeat=%d vk=0x%02X scan=0x%02X char=0x%04X ctrlstate=0x%03X",
		down, int(ev[4])|int(ev[5])<<8, vk, sc, u, cs)
}

// isCtrlEnterUp tells the key-up record of Ctrl+Enter: the Enter key (virtual
// key 0x0D) releasing with a line feed character, where a plain Enter would
// carry a carriage return and Ctrl+J has the J key.
func isCtrlEnterUp(down bool, vk, u uint16) bool {
	return !down && vk == 0x0D && u == 0x0A
}
