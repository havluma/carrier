// Package width measures text on a terminal: how many columns a character,
// a string (ANSI escape sequences count for nothing) takes, and a cut of a
// string to a width. It is small on purpose: the common wide ranges (CJK,
// emoji) and the zero-width marks, no full Unicode tables.
package width

import "strings"

// Rune is the number of columns r takes: 0 for control characters and
// combining marks, 2 for wide characters (CJK, most emoji), else 1.
func Rune(r rune) int {
	switch {
	case r < 0x20 || (r >= 0x7f && r < 0xa0):
		return 0
	case r < 0x300:
		return 1
	case inRanges(r, zero):
		return 0
	case r >= 0x1100 && inRanges(r, wide):
		return 2
	}
	return 1
}

// String is the number of columns s takes; escape sequences are not counted.
func String(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if k := escLen(s[i:]); k > 0 {
			i += k
			continue
		}
		r, size := decode(s[i:])
		n += Rune(r)
		i += size
	}
	return n
}

// Clip cuts s to at most w columns, keeping the escape sequences it passes
// (so styling still closes). When it cut something it ends with a reset.
func Clip(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := 0
	var b strings.Builder
	for i := 0; i < len(s); {
		if k := escLen(s[i:]); k > 0 {
			b.WriteString(s[i : i+k])
			i += k
			continue
		}
		r, size := decode(s[i:])
		if n+Rune(r) > w {
			b.WriteString("\x1b[0m")
			return b.String()
		}
		n += Rune(r)
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

// escLen is the length of the escape sequence s starts with (0: none).
// It knows CSI (ESC [ ... final), OSC (ESC ] ... BEL or ESC \) and two-byte
// escapes.
func escLen(s string) int {
	if len(s) < 2 || s[0] != 0x1b {
		return 0
	}
	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
		return len(s)
	case ']':
		for i := 2; i < len(s); i++ {
			if s[i] == 7 {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == 0x5c {
				return i + 2
			}
		}
		return len(s)
	}
	return 2
}

func decode(s string) (rune, int) {
	for i, r := range s {
		if i == 0 {
			size := len(string(r))
			if r == 0xfffd && !strings.HasPrefix(s, "\xef\xbf\xbd") {
				size = 1 // a broken byte
			}
			return r, size
		}
	}
	return 0, 1
}

type span struct{ lo, hi rune }

func inRanges(r rune, t []span) bool {
	for _, s := range t {
		if r < s.lo {
			return false
		}
		if r <= s.hi {
			return true
		}
	}
	return false
}

// zero: combining marks, joiners, variation selectors (sorted).
var zero = []span{
	{0x0300, 0x036f}, {0x0483, 0x0489}, {0x0591, 0x05bd}, {0x0610, 0x061a},
	{0x064b, 0x065f}, {0x1ab0, 0x1aff}, {0x1dc0, 0x1dff}, {0x200b, 0x200f},
	{0x202a, 0x202e}, {0x2060, 0x2064}, {0x20d0, 0x20ff}, {0xfe00, 0xfe0f},
	{0xfe20, 0xfe2f}, {0xfeff, 0xfeff}, {0xe0100, 0xe01ef},
}

// wide: two columns (sorted).
var wide = []span{
	{0x1100, 0x115f}, {0x231a, 0x231b}, {0x23e9, 0x23ec}, {0x23f0, 0x23f0},
	{0x23f3, 0x23f3}, {0x25fd, 0x25fe}, {0x2614, 0x2615}, {0x2648, 0x2653},
	{0x267f, 0x267f}, {0x2693, 0x2693}, {0x26a1, 0x26a1}, {0x26aa, 0x26ab},
	{0x26bd, 0x26be}, {0x26c4, 0x26c5}, {0x26ce, 0x26ce}, {0x26d4, 0x26d4},
	{0x26ea, 0x26ea}, {0x26f2, 0x26f3}, {0x26f5, 0x26f5}, {0x26fa, 0x26fa},
	{0x26fd, 0x26fd}, {0x2705, 0x2705}, {0x270a, 0x270b}, {0x2728, 0x2728},
	{0x274c, 0x274c}, {0x274e, 0x274e}, {0x2753, 0x2755}, {0x2757, 0x2757},
	{0x2795, 0x2797}, {0x27b0, 0x27b0}, {0x27bf, 0x27bf}, {0x2b1b, 0x2b1c},
	{0x2b50, 0x2b50}, {0x2b55, 0x2b55}, {0x2e80, 0x303e}, {0x3041, 0x33ff},
	{0x3400, 0x4dbf}, {0x4e00, 0xa4cf}, {0xa960, 0xa97f}, {0xac00, 0xd7a3},
	{0xf900, 0xfaff}, {0xfe30, 0xfe6f}, {0xff00, 0xff60}, {0xffe0, 0xffe6},
	{0x1f004, 0x1f004}, {0x1f0cf, 0x1f0cf}, {0x1f18e, 0x1f18e}, {0x1f191, 0x1f19a},
	{0x1f200, 0x1f2ff}, {0x1f300, 0x1f64f}, {0x1f680, 0x1f6ff}, {0x1f7e0, 0x1f7eb},
	{0x1f900, 0x1f9ff}, {0x1fa70, 0x1faff}, {0x20000, 0x3fffd},
}
