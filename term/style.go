package term

// Styling is plain SGR (select graphic rendition) codes, written as text: the
// terminal does the rest. Paint(s, Bold) wraps s so that the style ends with s.

// Some codes to give Paint; join several with ";" ("1;36").
const (
	Bold      = "1"
	Dim       = "2"
	Reverse   = "7"
	Red       = "31"
	Green     = "32"
	Yellow    = "33"
	Blue      = "34"
	Magenta   = "35"
	Cyan      = "36"
	Selection = "44;97" // white on blue: the selected text of an input box
)

// Paint wraps s in an SGR code and a reset.
func Paint(s, sgr string) string {
	if s == "" || sgr == "" {
		return s
	}
	return "\x1b[" + sgr + "m" + s + "\x1b[0m"
}
