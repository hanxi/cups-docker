package legacydoc

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type picture struct {
	style         PictureStyle
	data          officeart.Picture
	width, height float64
}

func (d *document) pictureAt(cp int) (*picture, error) {
	const (
		sprmCPicLocation = 0x6A03
		sprmCFData       = 0x0806
		sprmCFOle2       = 0x080A
	)
	if d.word6 {
		return nil, ErrUnsupportedLayout
	}
	fc, ok := d.fcOf(cp)
	if !ok {
		return nil, ErrUnsupportedLayout
	}
	grpprl := d.chpx(uint32(fc))
	var offset uint32
	hasPosition := false
	for len(grpprl) >= 2 {
		property := binary.LittleEndian.Uint16(grpprl)
		operand := grpprl[2:]
		size := [...]int{1, 1, 2, 4, 2, 2, 0, 3}[property>>13]
		if size == 0 && len(operand) != 0 {
			size = 1 + int(operand[0])
		}
		if size == 0 || size > len(operand) {
			return nil, ErrUnsupportedLayout
		}
		switch property {
		case sprmCPicLocation:
			offset, hasPosition = binary.LittleEndian.Uint32(operand), true
		case sprmCFData, sprmCFOle2:
			if operand[0] != 0 {
				return nil, ErrUnsupportedLayout
			}
		}
		grpprl = operand[size:]
	}
	if !hasPosition || uint64(offset) >= uint64(len(d.data)) {
		return nil, ErrUnsupportedLayout
	}
	return readPicture(d.data[offset:])
}

func (d *document) chpx(fc uint32) []byte {
	properties, _ := d.chpxRun(fc)
	return properties
}

// chpxRun also reports the exclusive file offset of the run. Empty
// property lists still have a boundary in the FKP.
func (d *document) chpxRun(fc uint32) ([]byte, uint32) {
	pnSize := 4
	if d.word6 {
		pnSize = 2
	}
	if len(d.bteChpx) < 8+pnSize || (len(d.bteChpx)-4)%(4+pnSize) != 0 {
		return nil, 0
	}
	n := (len(d.bteChpx) - 4) / (4 + pnSize)
	page := sort.Search(n+1, func(i int) bool {
		return binary.LittleEndian.Uint32(d.bteChpx[i*4:]) > fc
	}) - 1
	if page < 0 || page >= n {
		return nil, 0
	}
	raw := d.bteChpx[(n+1)*4+page*pnSize:]
	number := uint32(binary.LittleEndian.Uint16(raw))
	if !d.word6 {
		number = binary.LittleEndian.Uint32(raw) & 0x3FFFFF
	}
	offset := uint64(number) * fkpSize
	if offset+fkpSize > uint64(len(d.stream)) {
		return nil, 0
	}
	return chpxOnFormattingPage(d.stream[offset:offset+fkpSize], fc)
}

func chpxOnFormattingPage(fkp []byte, fc uint32) ([]byte, uint32) {
	const fkpDataEnd = fkpSize - 1
	runs := int(fkp[fkpDataEnd])
	indexEnd := 4 * (runs + 1)
	if indexEnd+runs > fkpDataEnd {
		return nil, 0
	}
	run := sort.Search(runs+1, func(i int) bool {
		return binary.LittleEndian.Uint32(fkp[i*4:]) > fc
	}) - 1
	if run < 0 || run >= runs {
		return nil, 0
	}
	limit := binary.LittleEndian.Uint32(fkp[4*(run+1):])
	start := int(fkp[indexEnd+run]) * 2
	if start < indexEnd+runs || start >= fkpDataEnd {
		return nil, limit
	}
	end := start + 1 + int(fkp[start])
	if end > fkpDataEnd {
		return nil, limit
	}
	return fkp[start+1 : end], limit
}

func readPicture(data []byte) (*picture, error) {
	const (
		headerSize      = 68
		inlineShape     = 0x0064
		spContainer     = 0xF004
		fileStoreEntry  = 0xF007
		fileStoreHeader = 36
	)
	if len(data) < headerSize || binary.LittleEndian.Uint16(data[4:]) != headerSize ||
		binary.LittleEndian.Uint16(data[6:]) != inlineShape {
		return nil, fmt.Errorf("%w: picture header", ErrUnsupportedLayout)
	}
	size := binary.LittleEndian.Uint32(data)
	if size < headerSize || uint64(size) > uint64(len(data)) {
		return nil, fmt.Errorf("%w: picture size", ErrUnsupportedLayout)
	}
	width := float64(int16(binary.LittleEndian.Uint16(data[28:]))) * float64(binary.LittleEndian.Uint16(data[32:])) / 20000
	height := float64(int16(binary.LittleEndian.Uint16(data[30:]))) * float64(binary.LittleEndian.Uint16(data[34:])) / 20000
	if width <= 0 || height <= 0 || width > 1584 || height > 1584 {
		return nil, fmt.Errorf("%w: picture dimensions", ErrUnsupportedLayout)
	}
	kind, _, shapeBody, tail := pictureRecord(data[headerSize:size])
	if kind != spContainer {
		return nil, fmt.Errorf("%w: picture shape", ErrUnsupportedLayout)
	}
	_, shape, err := readWordDrawingShape(shapeBody)
	if err != nil {
		return nil, fmt.Errorf("Word inline picture geometry: %w", err)
	}
	if shape.invalidPictureEffects {
		return nil, fmt.Errorf("%w: invalid Word inline picture effects", ErrUnsupportedLayout)
	}
	kind, inst, body, rest := pictureRecord(tail)
	if kind == fileStoreEntry && len(body) >= fileStoreHeader {
		start := fileStoreHeader + int(body[33])
		if start >= len(body) {
			return nil, fmt.Errorf("%w: external picture", ErrUnsupportedLayout)
		}
		var remaining []byte
		kind, inst, body, remaining = pictureRecord(body[start:])
		if len(remaining) != 0 {
			return nil, ErrUnsupportedLayout
		}
	}
	if len(rest) != 0 {
		return nil, fmt.Errorf("%w: multiple picture records", ErrUnsupportedLayout)
	}
	payload, err := officeart.DecodeBLIP(kind, inst, body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupportedLayout, err)
	}
	return &picture{data: payload, width: width, height: height, style: shape.style}, nil
}

func pictureRecord(data []byte) (kind, instance uint16, body, rest []byte) {
	if len(data) < 8 {
		return 0, 0, nil, nil
	}
	size := binary.LittleEndian.Uint32(data[4:])
	if uint64(size) > uint64(len(data)-8) {
		return 0, 0, nil, nil
	}
	return binary.LittleEndian.Uint16(data[2:]), binary.LittleEndian.Uint16(data) >> 4, data[8 : 8+size], data[8+size:]
}
