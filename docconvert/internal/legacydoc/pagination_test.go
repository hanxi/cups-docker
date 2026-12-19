package legacydoc

import "testing"

func TestWordWidowControlInheritsAndAllowsDirectOverride(t *testing.T) {
	disabled, err := scanParaSprms([]byte{0x31, 0x24, 0}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		direct []byte
		style  paragraphPagination
		want   bool
	}{
		{name: "enabled by default", want: true},
		{name: "disabled in style", style: disabled.pagination},
		{name: "direct formatting enables it", direct: []byte{0x31, 0x24, 1}, style: disabled.pagination, want: true},
		{name: "direct formatting disables it", direct: []byte{0x31, 0x24, 0}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := scanParaSprms(test.direct, nil)
			if err != nil {
				t.Fatal(err)
			}
			got.pagination.inherit(test.style)
			if got.pagination.widowControl() != test.want {
				t.Errorf("widow control = %t, want %t", got.pagination.widowControl(), test.want)
			}
		})
	}
}
