// SPDX-License-Identifier: MIT

// Package winmetafile decodes Windows metafiles and emits searchable vector PDF.
// The Windows decoder and PDF drawing code are from inquire v0.25.0, with
// bundled fonts for consistent native and browser output. See LICENSE-inquire.txt.
package winmetafile

import (
	"encoding/binary"
	"errors"
	"image/color"
)

// Kind is a metafile's format.
type Kind string

const (
	WMF Kind = "wmf"
	EMF Kind = "emf"
)

// ErrFormat is data that is no metafile Decode reads.
var ErrFormat = errors.New("metafile: not a WMF or EMF file")

// Picture is a metafile as drawn: its size in points and what it draws
// in order, in points from its top left corner (y down).
type Picture struct {
	// W, H are the picture's size in points, from its header (WMF's
	// placeable header or EMF's frame).
	W, H float64
	// PlusOnly: an EMF whose drawing is in EMF+ records only (no EMF
	// records beside them), which are not played: it draws nothing.
	PlusOnly bool
	ops      []op
	// Skipped counts the records of each kind not played (by the
	// format's record type), for reports.
	Skipped map[int]int
}

// Empty: the picture draws nothing.
func (p *Picture) Empty() bool { return len(p.ops) == 0 }

// kindOf identifies the Windows metafile header.
func kindOf(data []byte) Kind {
	switch {
	case len(data) >= 44 && binary.LittleEndian.Uint32(data) == 1 && string(data[40:44]) == " EMF":
		return EMF
	case len(data) >= 22 && binary.LittleEndian.Uint32(data) == 0x9AC6CDD7:
		return WMF
	case len(data) >= 18 && (binary.LittleEndian.Uint16(data) == 1 || binary.LittleEndian.Uint16(data) == 2) &&
		binary.LittleEndian.Uint16(data[2:]) == 9 && (binary.LittleEndian.Uint16(data[4:]) == 0x100 ||
		binary.LittleEndian.Uint16(data[4:]) == 0x300):
		return WMF
	}
	return ""
}

// decode reads a WMF or EMF file, telling them by their headers. A
// file damaged after its header is read as far as it goes.
func decode(data []byte) (pic *Picture, err error) {
	defer func() {
		if recover() != nil {
			pic, err = nil, ErrFormat
		}
	}()
	switch kindOf(data) {
	case EMF:
		return decodeEMF(data)
	case WMF:
		return decodeWMF(data)
	}
	return nil, ErrFormat
}

// add appends an op, dropping one with no finite geometry.
func (p *Picture) add(o op) {
	if !o.finite() {
		return
	}
	p.ops = append(p.ops, o)
}

func (p *Picture) skip(kind int) {
	if p.Skipped == nil {
		p.Skipped = map[int]int{}
	}
	p.Skipped[kind]++
}

// rgb is an opaque colour.
func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }
