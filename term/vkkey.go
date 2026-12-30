package term

// Virtual key codes of keys that carry no character (KEY_EVENT_RECORD).
const (
	vkPrior = 0x21 // Page Up
	vkNext  = 0x22 // Page Down
	vkEnd   = 0x23
	vkHome  = 0x24
)

// vkKey makes the event of a key-down record that carries no character: Page
// Up, Page Down, Home and End, with the modifiers of the control key state
// (0x01 right alt, 0x02 left alt, 0x04 right ctrl, 0x08 left ctrl, 0x10
// shift). In virtual terminal input mode the console turns these keys into
// escape sequences, which the Decoder reads; this is for a console that sends
// the bare record instead, so the keys work either way. It is pure, so it is
// tested on every system.
func vkKey(vk uint16, ctrlState uint32) (Event, bool) {
	var code Code
	switch vk {
	case vkPrior:
		code = CodePgUp
	case vkNext:
		code = CodePgDown
	case vkEnd:
		code = CodeEnd
	case vkHome:
		code = CodeHome
	default:
		return Event{}, false
	}
	var mod Mod
	if ctrlState&0x03 != 0 {
		mod |= ModAlt
	}
	if ctrlState&0x0c != 0 {
		mod |= ModCtrl
	}
	if ctrlState&0x10 != 0 {
		mod |= ModShift
	}
	return Key(code, mod), true
}
