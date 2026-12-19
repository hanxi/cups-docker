package legacydoc

import (
	"errors"
	"testing"
)

func TestWordTextBoxBaselineAnchors(t *testing.T) {
	d := document{
		text:      []rune("Label\r"),
		textboxes: []textBoxRange{{start: 0, end: 6, id: 1035}},
	}
	shape := wordDrawingShape{id: 1035, textID: 1 << 16, textWrap: 2}
	for i, want := range []uint32{0, 2, 3, 5} {
		shape.textBox.Anchor = uint32(6 + i)
		box, err := d.drawingTextBox(t.Context(), shape)
		if err != nil {
			t.Fatal(err)
		}
		if box == nil || box.Anchor != want || !box.NoWrap ||
			len(box.Paragraphs) != 1 || box.Paragraphs[0].Text != "Label" {
			t.Errorf("anchor %d: expected anchor %d and label, got %+v", shape.textBox.Anchor, want, box)
		}
	}
	shape.textBox.Anchor = 10
	if _, err := d.drawingTextBox(t.Context(), shape); !errors.Is(err, ErrUnsupportedLayout) {
		t.Errorf("invalid anchor returned %v", err)
	}
}
