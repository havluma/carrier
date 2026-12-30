package msg

// The voice of a vessel is a file, voice.log, only ever appended to: one line
// for each message, so a person can read it, grep it and tail it.
//
//	2026-11-18T23:40:12+01:00 [need from wick · disk] C: has 21G free of 237G; the owner should free space
//	2026-11-18T23:41:00+01:00 [learned from wick] the Go build cache grows about 1G a week
//	2026-11-18T23:42:30+01:00 [made from wick] "two lines\nof text"
//
// A line is the time (RFC 3339), the head line of the message (see Format) and
// then the text. The text is written as it is when it fits on the line; a text
// with a line break or another control character, or one that starts with a
// double quote, is written as a JSON string, so the line stays one line and
// reads back the same. A message of its own kind may be heard by anyone who
// reads the file: Parse, Terminal, Plain and JSON say it for the listener.
//
// Lines of the first voice.log format are read too:
//
//	2026-11-17T23:30:00+01:00 needs: the owner should free space on C:
//
// with the kinds needs (now need), asks (now ask), learned and made.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// Voice is one line of a voice file: a message and when it was said.
type Voice struct {
	Time time.Time
	Message
}

// FormatVoice is the voice line of m said at t: one line, no line break at the
// end.
func FormatVoice(t time.Time, m Message) string {
	line := t.Format(time.RFC3339) + " " + headLine(m)
	text := strings.TrimSpace(m.Text)
	switch {
	case text == "":
	case needsQuote(text):
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(text)
		line += " " + strings.TrimSuffix(b.String(), "\n")
	default:
		line += " " + text
	}
	return line
}

// needsQuote says whether a text must be written as a JSON string on a voice
// line.
func needsQuote(s string) bool {
	if s[0] == '"' {
		return true
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || r == '\u2028' || r == '\u2029' {
			return true
		}
	}
	return false
}

// legacyKinds are the kinds of the first voice.log format.
var legacyKinds = map[string]Kind{"needs": Need, "asks": Ask, "learned": Learned, "made": Made}

// ParseVoice reads one voice line back. ok is false for a line that is not one
// (an empty line, a line without a time or head, an unknown kind).
func ParseVoice(line string) (v Voice, ok bool) {
	line = strings.TrimSpace(line)
	ts, rest, found := strings.Cut(line, " ")
	if !found {
		return v, false
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return v, false
	}
	v.Time = t
	if strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			return v, false
		}
		m, isMsg := Parse(rest[:end+1])
		if !isMsg {
			return v, false
		}
		v.Message = m
		text := strings.TrimSpace(rest[end+1:])
		if strings.HasPrefix(text, `"`) {
			var s string
			if json.Unmarshal([]byte(text), &s) == nil {
				text = s
			}
		}
		v.Text = text
		return v, true
	}
	word, text, found := strings.Cut(rest, ":")
	kind, known := legacyKinds[word]
	if !found || !known {
		return v, false
	}
	v.Kind, v.Text = kind, strings.TrimSpace(text)
	return v, true
}

// AppendVoice adds one voice line to the file at path, which is made when it
// is not there. The line is written in one piece.
func AppendVoice(path string, t time.Time, m Message) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(FormatVoice(t, m) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// AppendWords adds a piece of what from says as it says it (Words, about: e.g. its turn)
// to the file at path: its text always a JSON string, so ParseVoice gives it back as it is
// (spaces and line breaks too), and the pieces in a row join to the words.
func AppendWords(path string, t time.Time, from, about, piece string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	q, _ := json.Marshal(piece)
	_, err = f.WriteString(FormatVoice(t, Message{Kind: Words, From: from, About: about}) + " " + string(q) + "\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// ReadVoice reads the voice lines in the file at path that come after byte
// offset, and says where to go on next time. Only whole lines are read: one
// that is still being written waits for its line break. A file that is smaller
// than offset has been replaced, so it is read from its start. Lines that are
// not voice lines are skipped. A file that is not there is no lines.
func ReadVoice(path string, offset int64) (lines []Voice, next int64, err error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, offset, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, offset, err
	}
	if offset < 0 || offset > st.Size() {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, offset, err
	}
	end := bytes.LastIndexByte(b, '\n') + 1
	for _, l := range strings.Split(string(b[:end]), "\n") {
		if v, ok := ParseVoice(l); ok {
			lines = append(lines, v)
		}
	}
	return lines, offset + int64(end), nil
}
