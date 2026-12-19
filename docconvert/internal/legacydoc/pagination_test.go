package legacydoc

import "testing"

func TestWordWidowControlInheritsAndAllowsDirectOverride(t *testing.T) {
	disabled := scanParaSprms([]byte{0x31, 0x24, 0}).pagination
	for _, test := range []struct {
		name   string
		direct []byte
		style  paragraphPagination
		want   bool
	}{
		{name: "enabled by default", want: true},
		{name: "disabled in style", style: disabled},
		{name: "direct formatting enables it", direct: []byte{0x31, 0x24, 1}, style: disabled, want: true},
		{name: "direct formatting disables it", direct: []byte{0x31, 0x24, 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := scanParaSprms(test.direct).pagination
			got.inherit(test.style)
			if got.widowControl() != test.want {
				t.Errorf("widow control = %t, want %t", got.widowControl(), test.want)
			}
		})
	}
}
