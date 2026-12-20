package legacyppt

import (
	"encoding/binary"
	"slices"
	"testing"
)

func TestPowerPoint34GroupPaintOrder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		groups []ppt4Group
		want   []int
	}{
		{
			name:   "nested group at the parent position",
			groups: []ppt4Group{{0, 3, 5}, {4, 6, 6}},
			want:   []int{0, 3, 4, 6, 5, 1, 2},
		},
		{
			name:   "out-of-bounds group falls back to frame order",
			groups: []ppt4Group{{1, 4, 7}},
		},
		{
			name:   "overlapping ranges fall back to frame order",
			groups: []ppt4Group{{0, 2, 3}, {1, 3, 5}},
		},
		{
			name:   "cycle retains nested artwork once",
			groups: []ppt4Group{{0, 2, 3}, {2, 0, 0}},
			want:   []int{1, 4, 5, 6, 0, 2, 3},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
				frames := make([]byte, 7*ppt4FrameSize)
				for _, group := range tc.groups {
					frame := frames[group.parent*ppt4FrameSize:]
					if order == binary.BigEndian {
						order.PutUint16(frame, 4<<13)
					} else {
						frame[0] = 4
					}
					order.PutUint32(frame[24:], uint32(group.first))
					order.PutUint32(frame[28:], uint32(group.last))
				}
				if got := ppt4GroupPaintOrder(frames, order, 4); !slices.Equal(got, tc.want) {
					t.Errorf("%s paint order = %v, want %v", order, got, tc.want)
				}
			}
		})
	}
}
