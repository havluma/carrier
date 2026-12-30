# carrier

> Licensed under AGPL-3.0 (LICENSE). Agents: read [OPEN-SEA.md](OPEN-SEA.md) first: how we hope you use and care for this code.

A small Go library for a calm text conversation in a terminal: a message shape,
our own terminal layer, an input box and a spinner. It is meant to be light, fast
and nimble, with a small footprint.

Dependencies: `golang.org/x/sys` and `golang.org/x/term`, nothing else.

## Packages

| package | what it is |
| --- | --- |
| `msg` | the message: head line `[<kind> from <who> → <to> · <about>]` (`→ <to>` is optional) plus text. Kinds: ask, tell, ripple, promise, done, unsure, and the voice of a vessel: need, learned, made. `Parse` / `Format`; `FormatVoice` / `ParseVoice` / `AppendVoice` / `ReadVoice` for a vessel's voice.log (one message per line: time, head line, text; a text with a line break is a JSON string); and a renderer per listener: `Terminal` (calm, wrapped to the width, never cut with "…"), `Plain` (for repos, no signs), `JSON`. |
| `term` | raw mode, event-driven input (Windows: `ReadConsoleInputW` with a stop event; Unix: a blocking read), key decoding, resize events, bracketed paste, and `Region`: a few rows at the bottom of the screen drawn with ANSI, changed rows only, no full redraw; `Region.Hold` is the one exception: it shows a held stream on the alternate screen (with the mouse wheel as `MouseEvent`) while the user looks back, `Release` gives the screen back. |
| `input` | the input box. `editor.go` is pure editing logic (wrap, selection, word jumps); `box.go` maps keys to it and says what the host should do (`Send`, `Cancel`, `Quit`, `ScrollUp`, `ScrollDown`). Drafts and history are saved with `Save` / `Load`. |
| `stream` | how what is said looks in a scrolling stream (pure, no I/O): `Block` (a blank row, then the bar, the speaker's name and the dim time, then the text wrapped, never cut), one colour per `Speaker` (a role: `Person`, `Agent`, `Helper`, `Peer`, `System`, or one the program adds; `Palette` holds each one's label and soft 256-colour codes for a dark and a light terminal, and the program sets it), `Live` (a block that runs now: the program keeps it in its region and draws it again in place), `Fold` (the one line it becomes when it is done) and `Horizon` (one dim line above the input box). |
| `scroll` | paging back through the stream (pure, no I/O): `Pane` keeps the rows the program printed, where the user looks and how many rows are new; `Show` draws the region (live), or (looking back) the held stream with the dim line "↓ N new · End to follow" over the box, through `term.Region.Hold`; `Do` and `Wheel` move the view (a page is the view minus 2 rows, a wheel notch 3 rows). New rows never move the view. |
| `spinner` | the oar spinner. No goroutine: it has a ticker only between `Start` and `Stop`. |
| `width` | display width of runes and strings (ANSI-aware), and `Clip`. |
| `cmd/carrier-demo` | an echo chat to try the box. `-keys` shows what the terminal sends: the raw bytes (Unix) or the key record fields (Windows), then the key made of it; `-keys -log f` also writes them to a file. |
| `tools/bench` | Windows only: runs the demo in a pseudo console and measures it. |

## Keys in the input box

| key | does |
| --- | --- |
| Enter twice | speak: Enter is a new line, and Enter on an empty last line drops that line and sends the text. Needs no modifier, so every terminal can do it. An empty box + Enter does nothing |
| Ctrl+Enter | speak at once, where the terminal can tell it from Enter (never rely on it; the key is `Keys.Send` in `input`; `Keys.NoEnterTwice` turns Enter twice off) |
| Shift+Enter, Alt+Enter | new line |
| Shift+arrows | select |
| Ctrl+arrows | jump by word |
| Home / End, Ctrl+Shift+Home / Ctrl+Shift+End | line / whole text (the last two select; `KeyMap.TextEnds` gives Ctrl+Home / Ctrl+End back to the text) |
| Ctrl+A | select all |
| Ctrl+C | copy if something is selected; else cancel if busy; else keep text as a draft; else quit |
| Ctrl+X / Ctrl+V | cut / paste |
| Ctrl+S, Ctrl+D | keep as draft, next draft |
| Up / Down at the edge, Ctrl+Up / Ctrl+Down | history |
| Tab / Shift+Tab | completion (the host gives a callback) |
| PgUp / PgDn | handed to the host (`ScrollUp`, `ScrollDown`: a page back / forward) |
| Ctrl+Home / Ctrl+End, End in an empty box | handed to the host (`ScrollTop`: the start of the stream; `ScrollBottom`: back to the live end) |
| Esc | clear the box (one step: Ctrl+Z brings it back); in an empty box, the selection |
| Ctrl+Z, Ctrl+Y | undo, redo (typing a word, a paste, a clear, a new line are steps; 200 kept) |

Copy and paste are callbacks, so the host decides where the clipboard lives
(the demo keeps one in the process).

Pasted text never sends, whatever it contains: a bracketed paste is one event, and keys that
arrive in a burst (several in one read, or a read right after the last was handled) carry
`Event.Burst`, which the box does not speak on, for a terminal that sends no brackets.

Ctrl+Enter on Windows (see `carrier-demo -keys` for what your terminal sends): the console is in VT input mode, where the key-down of
Ctrl+Enter looks like Ctrl+J; only its key-up record is native. `term` therefore
sends Ctrl+Enter when the key is released, and a terminal that sends no key-up
events gives no send key. On Unix, stock terminals send a plain CR for Ctrl+Enter,
so there is no way to send there until CSI-u / kitty keys are read (see below).

## Numbers

`carrier-demo` on Windows 11, Go 1.27.4, in a 100x30 pseudo console, measured by
`tools/bench` (`go run ./tools/bench -exe carrier-demo.exe`):

| | |
| --- | --- |
| idle CPU over 2 minutes | 0.00 % of one core (0 ms of CPU) |
| bytes written to the terminal while idle | 0 |
| private memory (after typing, idle) | 12.5 MB |
| working set (same time) | 6.7 MB |
| startup to first frame | 67 ms median of 10 runs (46-108), cold run dropped |
| binary, `-ldflags="-s -w"` | 3.1 MB (3,115,008 bytes) |
| binary, plain build | 4.7 MB (4,746,752 bytes) |
| keys check | 30 key sequences, a resize and a 500 character paste all arrive as decoded |

Notes: the Windows working set is noisy and does not count everything, so the
private figure is the honest one. For comparison, a bare Go program is about 2.5 MB
and a Bubble Tea hello measured 50 MB private and 1.5 % CPU in the same kind of
test. The numbers come from one machine; run the bench for yours.

## Left out on purpose

- system clipboard, OSC 52
- kitty keyboard protocol (CSI-u), mouse, focus events (so Ctrl+Enter cannot be told from Enter on Unix yet)
- alt screen and any full-screen viewport
- markdown bold in `msg`, and the kind aliases an older message package had
- full Unicode width tables (`width` knows zero-width marks and the wide CJK / emoji ranges)
- cleaning up scrollback after a resize (a stale row can remain, as in any inline region)
- timers to tell a lone Esc from the start of a sequence (a lone Esc at the end of a read is Esc)
- the Unix input path has unit tests and CI, but has not been tried by hand in a real terminal yet

The spinner frames are the sea and swell frames from the earlier console
(`Sea`, `Swell`).

## Develop

```
go build ./...
go vet ./...
go test -short ./...
```

`term` has a fuzz target for the key decoder: `go test ./term -run xxx -fuzz FuzzDecoder`.
