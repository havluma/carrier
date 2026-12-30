//go:build windows

package term

import "testing"

func TestIsCtrlEnterUp(t *testing.T) {
	cases := []struct {
		name   string
		down   bool
		vk, u  uint16
		expect bool
	}{
		{"ctrl+enter up", false, 0x0D, 0x0A, true},
		{"ctrl+enter down", true, 0x0D, 0x0A, false},
		{"enter up", false, 0x0D, 0x0D, false},
		{"ctrl+j up", false, 0x4A, 0x0A, false},
		{"other up", false, 0x41, 'a', false},
	}
	for _, c := range cases {
		if got := isCtrlEnterUp(c.down, c.vk, c.u); got != c.expect {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
