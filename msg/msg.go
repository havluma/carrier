// Package msg is the one small shape of what is said between everyone (people,
// agents, programs): a typed head line, then the text as
// it was written.
//
//	[ripple from Gullcove (backend/issue-150) · atoll start images]
//	the image endpoint now returns a list
//
// The kinds are few: ask (a question), tell (news or an answer), ripple (a
// change a sibling depends on), promise (a shape a sibling may build on, and
// whether it was kept or broken), done (a report of finished work) and unsure
// (an honest "I don't know", not a failure). A vessel speaks in three more,
// its voice: need (what it needs, and from whom), learned (a lesson, a rate,
// something it now knows) and made (what it did). A vessel's voice.log is
// these messages, one line each (see voice.go).
//
// The same message is said in the right words for the listener: Terminal (a
// calm view, wrapped to the width), Plain (plain English for a repo) and JSON
// (for programs). Format is the shape itself, for the ones that carry it on.
package msg

import "strings"

// Kind is what sort of message it is.
type Kind string

// The kinds of message.
const (
	Ask     Kind = "ask"
	Tell    Kind = "tell"
	Ripple  Kind = "ripple"
	Promise Kind = "promise"
	Done    Kind = "done"
	Unsure  Kind = "unsure"

	// The voice of a vessel.
	Need    Kind = "need"
	Learned Kind = "learned"
	Made    Kind = "made"
	// Words is a piece of what a vessel says as it says it (a stream): the pieces in a row
	// from one vessel, joined as they are, are its words.
	Words Kind = "words"
)

// Kinds are the kinds, in the order they are listed.
var Kinds = []Kind{Ask, Tell, Ripple, Promise, Done, Unsure, Need, Learned, Made, Words}

// Valid says whether k is one of the kinds.
func (k Kind) Valid() bool {
	for _, x := range Kinds {
		if k == x {
			return true
		}
	}
	return false
}

// Message is one message.
type Message struct {
	Kind  Kind   // one of Kinds
	From  string // who says it ("ada", "the build")
	To    string // who it is said to (may be empty: said to whoever listens)
	About string // what it is about, in a few words
	Text  string
}

// Format is the message as it is carried: the head line, then the text.
// Brackets and line breaks in From and About are made harmless (a bracket
// would end the head line).
func Format(m Message) string {
	head := headLine(m)
	if t := strings.TrimSpace(m.Text); t != "" {
		return head + "\n" + t
	}
	return head
}

// headLine is the head line of m: [kind from who · about].
func headLine(m Message) string {
	kind := m.Kind
	if !kind.Valid() {
		kind = Tell
	}
	head := "[" + string(kind)
	if f := fromTo(m); f != "" {
		head += " from " + f
	}
	if a := oneLine(m.About); a != "" {
		head += " · " + a
	}
	return head + "]"
}

// Arrow is what stands between the sender and the one it is said to in a head
// line: [ask from ada → bob · about].
const Arrow = "→"

// fromTo is who says it, and to whom when that is known ("ada → bob"),
// in one line without brackets.
func fromTo(m Message) string {
	clear := func(s string) string {
		return oneLine(strings.ReplaceAll(strings.ReplaceAll(s, "·", "-"), Arrow, "-"))
	}
	f, to := clear(m.From), clear(m.To)
	if to == "" {
		return f
	}
	if f == "" {
		f = "?"
	}
	return f + " " + Arrow + " " + to
}

// String is Format.
func (m Message) String() string { return Format(m) }

// Parse reads a message back. When s has no head line it is plain text, a
// tell, and ok is false.
func Parse(s string) (m Message, ok bool) {
	plain := Message{Kind: Tell, Text: s}
	line, rest, _ := strings.Cut(s, "\n")
	line = strings.TrimSuffix(line, "\r")
	if len(line) < 3 || line[0] != '[' || line[len(line)-1] != ']' {
		return plain, false
	}
	inner := line[1 : len(line)-1]
	if strings.ContainsAny(inner, "[]") {
		return plain, false
	}
	word, tail, _ := strings.Cut(inner, " ")
	m.Kind = Kind(word)
	if !m.Kind.Valid() {
		return plain, false
	}
	if tail != "" {
		tail = " " + tail // so " from " and " · " look the same at the start
	}
	if t, found := strings.CutPrefix(tail, " from "); found {
		who, about, hasAbout := strings.Cut(t, "·")
		from, to, hasTo := strings.Cut(who, Arrow)
		m.From = strings.TrimSpace(from)
		if hasTo {
			m.To = strings.TrimSpace(to)
			if m.From == "?" {
				m.From = ""
			}
		}
		if hasAbout {
			m.About = strings.TrimSpace(about)
		}
	} else if t, found := strings.CutPrefix(tail, " · "); found {
		m.About = strings.TrimSpace(t)
	} else if tail != "" {
		return plain, false
	}
	m.Text = strings.TrimSpace(rest)
	return m, true
}

// oneLine keeps a head part to one line without brackets.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t':
			return ' '
		case '[', ']':
			return '\''
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
