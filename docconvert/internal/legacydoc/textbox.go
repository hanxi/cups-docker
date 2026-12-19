package legacydoc

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
)

type DrawingTextBox struct {
	Paragraphs               []Block
	Left, Top, Right, Bottom float64
	Size                     float64
	Anchor                   uint32
	NoWrap                   bool
	FitToText                bool
}

type textBoxRange struct {
	start, end int
	id         uint32
	linked     bool
}

func (d *document) readTextBoxes(table []byte, storyStart int64, chars int) error {
	const fibTextBox = 0x25a
	if chars == 0 {
		return nil
	}
	if chars < 0 || storyStart < int64(len(d.text)) || storyStart+int64(chars) > 16<<20 || len(d.stream) < fibTextBox+8 {
		return fmt.Errorf("%w: Word textbox story bounds", ErrUnsupportedLayout)
	}
	le := binary.LittleEndian
	plc, err := slice(table, int(le.Uint32(d.stream[fibTextBox:])), int(le.Uint32(d.stream[fibTextBox+4:])), "PlcftxbxTxt")
	if err != nil {
		return err
	}
	const entrySize = 22
	if len(plc) < 4 || (len(plc)-4)%(4+entrySize) != 0 {
		return fmt.Errorf("%w: Word textbox table size", ErrUnsupportedLayout)
	}
	count := (len(plc) - 4) / (4 + entrySize)
	if count < 2 || count > 8192 {
		return fmt.Errorf("%w: Word textbox table entry count", ErrUnsupportedLayout)
	}
	if err := d.decode(len(d.text), int(storyStart)+chars-len(d.text)); err != nil {
		return err
	}
	d.textboxes = make([]textBoxRange, count-1) // The final record is reusable.
	for i := range d.textboxes {
		entry := plc[4*(count+1)+i*entrySize:][:entrySize]
		if le.Uint16(entry[8:]) != 0 { // Reusable FTXBXS does not describe a textbox.
			continue
		}
		start, end := le.Uint32(plc[i*4:]), le.Uint32(plc[(i+1)*4:])
		if start >= end || end > uint32(chars) || end-start > 1<<16 {
			return fmt.Errorf("%w: invalid Word textbox text range", ErrUnsupportedLayout)
		}
		d.textboxes[i] = textBoxRange{start: int(storyStart) + int(start), end: int(storyStart) + int(end),
			id: le.Uint32(entry[14:]), linked: le.Uint32(entry) != 1}
	}
	return nil
}

func (d *document) drawingTextBox(ctx context.Context, shape wordDrawingShape) (*DrawingTextBox, error) {
	id := int(shape.textID >> 16)
	if id < 1 || id > len(d.textboxes) || shape.textID&0xffff != 0 {
		return nil, fmt.Errorf("%w: linked or invalid Word textbox", ErrUnsupportedLayout)
	}
	span := d.textboxes[id-1]
	if span.id == 0 || span.id != shape.id || span.linked {
		return nil, fmt.Errorf("%w: unresolved or linked Word textbox", ErrUnsupportedLayout)
	}
	if d.text[span.end-1] != '\r' {
		return nil, fmt.Errorf("%w: Word textbox lacks its closing paragraph mark", ErrUnsupportedLayout)
	}
	// Discard the story guard while retaining line breaks inside the box.
	span.end--
	blocks, err := d.paragraphs(ctx, span.start, span.end, false, false)
	if err != nil {
		return nil, err
	}
	visible := false
	for _, block := range blocks {
		if !block.Image.Empty() || len(block.Cells) != 0 || len(block.Floating) != 0 || len(block.Notes) != 0 || block.PageBreakBefore {
			return nil, fmt.Errorf("%w: complex content in Word textbox", ErrUnsupportedLayout)
		}
		visible = visible || strings.TrimSpace(block.Text) != ""
	}
	if !visible {
		return nil, nil
	}
	text := shape.textBox
	if text.Anchor > 5 || shape.textFlow != 0 || shape.textDirection != 0 ||
		shape.textWrap > 2 ||
		min(text.Top, text.Bottom, text.Left, text.Right) < 0 {
		return nil, fmt.Errorf("%w: Word textbox text layout", ErrUnsupportedLayout)
	}
	text.Paragraphs = blocks
	text.NoWrap = shape.textWrap == 2
	text.Size = d.textBoxFontSize(span)
	return &text, nil
}

func (d *document) textBoxFontSize(span textBoxRange) float64 {
	const fallback = 10
	for cp := span.start; cp < span.end; cp++ {
		if d.text[cp] <= ' ' {
			continue
		}
		fc, ok := d.fcOf(cp)
		if !ok {
			break
		}
		le := binary.LittleEndian
		group := d.chpx(uint32(fc))
		size := float64(fallback)
		for len(group) >= 2 {
			sprm := le.Uint16(group)
			group = group[2:]
			length := [...]int{1, 1, 2, 4, 2, 2, 0, 3}[sprm>>13]
			if length == 0 && len(group) > 0 {
				length = 1 + int(group[0])
			}
			if length == 0 || length > len(group) {
				break
			}
			if sprm == 0x4a43 {
				size = float64(le.Uint16(group)) / 2
			}
			group = group[length:]
		}
		if size >= 1 && size <= 1638 {
			return size
		}
		break
	}
	return fallback
}
