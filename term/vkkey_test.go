package term

import "testing"

func TestVkKey(t *testing.T) {
	cases := []struct {
		vk   uint16
		cs   uint32
		want string
		ok   bool
	}{
		{0x21, 0x100, "pgup", true}, // enhanced key flag only
		{0x22, 0x100, "pgdown", true},
		{0x24, 0x108, "ctrl+home", true},
		{0x23, 0x104, "ctrl+end", true},
		{0x21, 0x110, "shift+pgup", true},
		{0x22, 0x102, "alt+pgdown", true},
		{0x41, 0, "", false},
		{0x0D, 0, "", false},
	}
	for _, c := range cases {
		ev, ok := vkKey(c.vk, c.cs)
		if ok != c.ok || (ok && ev.String() != c.want) {
			t.Errorf("vk 0x%02X cs 0x%03X: %q %v, want %q %v", c.vk, c.cs, ev.String(), ok, c.want, c.ok)
		}
	}
}
