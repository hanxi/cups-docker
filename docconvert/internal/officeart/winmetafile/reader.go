// SPDX-License-Identifier: MIT

package winmetafile

import (
	"encoding/binary"
	"math"
	"unicode/utf16"
)

// reader reads little-endian values from a record, giving zeros past its
// end (and noting it: bad).
type reader struct {
	b   []byte
	off int
	bad bool
}

func (r *reader) left() int { return len(r.b) - r.off }

func (r *reader) take(n int) []byte {
	if n < 0 || r.off+n > len(r.b) || r.off+n < r.off {
		r.bad = true
		r.off = len(r.b)
		return nil
	}
	b := r.b[r.off : r.off+n]
	r.off += n
	return b
}

func (r *reader) u8() uint8 {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() uint16 {
	if b := r.take(2); b != nil {
		return binary.LittleEndian.Uint16(b)
	}
	return 0
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (r *reader) i16() int16   { return int16(r.u16()) }
func (r *reader) i32() int32   { return int32(r.u32()) }
func (r *reader) f32() float32 { return math.Float32frombits(r.u32()) }
func (r *reader) skip(n int)   { r.take(n) }

// utf16s reads n UTF-16 code units.
func (r *reader) utf16s(n int) string {
	if n < 0 || n*2 > r.left() {
		r.bad = true
		r.off = len(r.b)
		return ""
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = r.u16()
	}
	return string(utf16.Decode(u))
}

// count reads a count of items each at least size bytes, 0 if the
// record cannot hold that many.
func (r *reader) count(n uint32, size int) int {
	if size < 1 {
		size = 1
	}
	if int64(n)*int64(size) > int64(r.left()) {
		r.bad = true
		return 0
	}
	return int(n)
}
