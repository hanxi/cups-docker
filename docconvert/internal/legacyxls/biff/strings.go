// Adapted from HoLu-Labs/fuzzy_dirstat/pagination v0.1.1 (MIT). See LICENSE-fuzzy-dirstat.

package biff

import (
	"encoding/binary"
	"fmt"
	"unicode/utf16"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/extraction"
)

// BIFF8 strings (XLUnicodeString) are a character count of lengthBytes
// bytes, a flags byte, and the characters: one byte each (the low byte of
// the UTF-16 code unit) when the high-byte flag is clear, UTF-16LE when it
// is set. Rich and extended strings carry formatting-run and phonetic
// blocks after the characters, whose sizes sit between the flags and the
// characters.
const (
	flagHighByte = 0x01
	flagExtSt    = 0x04
	flagRichSt   = 0x08
)

// unicodeString decodes one XLUnicodeString and returns it with the
// number of bytes it occupied. A truncated string yields what was there.
func unicodeString(data []byte, lengthBytes int) (string, int) {
	if len(data) < lengthBytes+1 {
		return "", len(data)
	}
	var cch int
	if lengthBytes == 1 {
		cch = int(data[0])
	} else {
		cch = int(binary.LittleEndian.Uint16(data))
	}
	flags := data[lengthBytes]
	p := lengthBytes + 1
	runs, ext := uint64(0), uint64(0)
	if flags&flagRichSt != 0 && p+2 <= len(data) {
		runs = uint64(binary.LittleEndian.Uint16(data[p:]))
		p += 2
	}
	if flags&flagExtSt != 0 && p+4 <= len(data) {
		ext = uint64(binary.LittleEndian.Uint32(data[p:]))
		p += 4
	}
	s, n := decodeChars(data[p:], cch, flags&flagHighByte != 0)
	p += n
	return s, p + int(min(uint64(len(data)-p), 4*runs+ext))
}

// decodeChars decodes cch characters in the flagged encoding and returns
// the string and the bytes consumed.
func decodeChars(data []byte, cch int, highByte bool) (string, int) {
	if highByte {
		n := min(2*cch, len(data)&^1)
		u := make([]uint16, n/2)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(data[2*i:])
		}
		return string(utf16.Decode(u)), n
	}
	n := min(cch, len(data))
	r := make([]rune, n)
	for i, b := range data[:n] {
		r[i] = rune(b)
	}
	return string(r), n
}

// parseSST decodes the shared string table from the SST record and the
// CONTINUE records that follow it. Character data may be cut at any record
// boundary, and the continuation restarts with its own flags byte, so the
// encoding can change mid-string; headers and the formatting and phonetic
// blocks continue as plain bytes.
//
// The header's unique-string count is an upper bound, not a promise: some
// writers store the number of string cells there too, so the table ends,
// on a string boundary, before the count is reached. The strings that are
// there are the table; a cell pointing past them is refused where the cell
// is read, so no string a cell uses goes missing unnoticed.
func parseSST(chunks [][]byte) ([]string, error) {
	cr := &chunkReader{chunks: chunks}
	for _, chunk := range chunks {
		cr.remaining += len(chunk)
	}
	head, ok := cr.bytes(8)
	if !ok {
		return nil, fmt.Errorf("%w: short SST record", extraction.ErrMalformedDocument)
	}
	count := int(binary.LittleEndian.Uint32(head[4:]))
	if count < 0 {
		return nil, fmt.Errorf("%w: SST claims %d strings", extraction.ErrMalformedDocument, count)
	}
	// Every string takes at least its 3-byte header.
	out := make([]string, 0, min(count, cr.remaining/3))
	for i := 0; i < count && cr.remaining > 0; i++ {
		h, ok := cr.bytes(3)
		if !ok {
			return nil, fmt.Errorf("%w: SST truncated at string %d of %d", extraction.ErrMalformedDocument, i, count)
		}
		cch := int(binary.LittleEndian.Uint16(h))
		flags := h[2]
		runs, ext := uint64(0), uint64(0)
		if flags&flagRichSt != 0 {
			b, ok := cr.bytes(2)
			if !ok {
				return nil, fmt.Errorf("%w: SST truncated at string %d", extraction.ErrMalformedDocument, i)
			}
			runs = uint64(binary.LittleEndian.Uint16(b))
		}
		if flags&flagExtSt != 0 {
			b, ok := cr.bytes(4)
			if !ok {
				return nil, fmt.Errorf("%w: SST truncated at string %d", extraction.ErrMalformedDocument, i)
			}
			ext = uint64(binary.LittleEndian.Uint32(b))
		}
		s, err := cr.chars(cch, flags&flagHighByte != 0)
		if err != nil {
			return nil, fmt.Errorf("%w: SST string %d: %v", extraction.ErrMalformedDocument, i, err)
		}
		extra := 4*runs + ext
		if extra > uint64(cr.remaining) {
			return nil, fmt.Errorf("%w: SST truncated after string %d", extraction.ErrMalformedDocument, i)
		}
		cr.bytes(int(extra))
		out = append(out, s)
	}
	return out, nil
}

// chunkReader reads across the SST record and its CONTINUE records.
type chunkReader struct {
	chunks             [][]byte
	ci, off, remaining int
}

func (cr *chunkReader) consume(n int) {
	cr.off += n
	cr.remaining -= n
}

// bytes reads n bytes that may straddle records.
func (cr *chunkReader) bytes(n int) ([]byte, bool) {
	if n < 0 || n > cr.remaining {
		return nil, false
	}
	out := make([]byte, 0, n)
	for len(out) < n {
		if cr.off >= len(cr.chunks[cr.ci]) {
			cr.ci++
			cr.off = 0
			continue
		}
		take := min(n-len(out), len(cr.chunks[cr.ci])-cr.off)
		out = append(out, cr.chunks[cr.ci][cr.off:cr.off+take]...)
		cr.consume(take)
	}
	return out, true
}

// chars reads cch characters; when they run into the next record, the
// record's leading byte says how the rest are encoded.
func (cr *chunkReader) chars(cch int, highByte bool) (string, error) {
	codeUnits := make([]uint16, 0, min(cch, cr.remaining))
	for cch > 0 {
		for cr.ci < len(cr.chunks) && cr.off >= len(cr.chunks[cr.ci]) {
			cr.ci++
			cr.off = 0
			if cr.ci < len(cr.chunks) && len(cr.chunks[cr.ci]) > 0 {
				highByte = cr.chunks[cr.ci][0]&flagHighByte != 0
				cr.consume(1)
			}
		}
		if cr.ci >= len(cr.chunks) {
			return "", fmt.Errorf("%d characters missing", cch)
		}
		avail := cr.chunks[cr.ci][cr.off:]
		var take int
		if highByte {
			take = min(cch, len(avail)/2)
			for i := range take {
				codeUnits = append(codeUnits, binary.LittleEndian.Uint16(avail[2*i:]))
			}
			cr.consume(2 * take)
		} else {
			take = min(cch, len(avail))
			for _, b := range avail[:take] {
				codeUnits = append(codeUnits, uint16(b))
			}
			cr.consume(take)
		}
		if take == 0 {
			// An odd trailing byte before a record boundary: the
			// continuation carries the character whole.
			cr.consume(len(avail))
		}
		cch -= take
	}
	return string(utf16.Decode(codeUnits)), nil
}

// byteString decodes a BIFF5 string: a count of lengthBytes bytes then
// that many bytes in the workbook's code page.
func (wb *workbook) byteString(data []byte, lengthBytes int) (string, int) {
	if len(data) < lengthBytes {
		return "", len(data)
	}
	var cch int
	if lengthBytes == 1 {
		cch = int(data[0])
	} else {
		cch = int(binary.LittleEndian.Uint16(data))
	}
	end := min(len(data), lengthBytes+cch)
	raw := data[lengthBytes:end]
	s, err := cfb.CodePageDecoder(wb.codePage).Bytes(raw)
	if err != nil {
		s = raw
	}
	return string(s), end
}
