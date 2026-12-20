package winmetafile

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	pdf "github.com/F31/go-pdf"
)

func TestRenderWMFWithBundledFont(t *testing.T) {
	le := binary.LittleEndian
	record := func(kind uint16, body []byte) []byte {
		return append(le.AppendUint16(le.AppendUint32(nil, uint32(3+len(body)/2)), kind), body...)
	}
	wmf := make([]byte, 18)
	le.PutUint16(wmf, 1)
	le.PutUint16(wmf[2:], 9)
	le.PutUint16(wmf[4:], 0x300)
	le.PutUint16(wmf[10:], 1)
	le.PutUint32(wmf[12:], 28)
	wmf = append(wmf, record(0x020c, []byte{96, 0, 96, 0})...)
	font := make([]byte, 50)
	le.PutUint16(font, 65524) // -12 logical units
	le.PutUint16(font[8:], 400)
	copy(font[18:], "Arial")
	wmf = append(wmf, record(0x02fb, font)...)
	wmf = append(wmf, record(0x012d, []byte{0, 0})...)
	wmf = append(wmf, record(0x0412, []byte{1, 0, 1, 0, 1, 0, 2, 0})...) // Double horizontal viewport extent.
	wmf = append(wmf, record(0x0108, []byte{1, 0})...)
	wmf = append(wmf, record(0x020A, []byte{1, 0, 3, 0})...)
	wmf = append(wmf, record(0x0521, []byte{6, 0, 'J', 'a', 'n', ' ', '9', '3', 16, 0, 8, 0})...)
	wmf = append(wmf, record(0, nil)...)
	le.PutUint32(wmf[6:], uint32(len(wmf)/2))

	picture, err := decode(wmf)
	if err != nil {
		t.Fatal(err)
	}
	if len(picture.ops) != 1 || picture.ops[0].Text == nil {
		t.Fatal("expected one text operation")
	}
	label := picture.ops[0].Text
	if label.Origin.X != 12 || len(label.Advances) != 6 {
		t.Fatalf("viewport or character spacing missing: %+v", label)
	}
	if gap := label.Advances[3] - textWidth(label.Font, " ", label.Size); math.Abs(gap-6) > 1e-8 {
		t.Errorf("space received %.3f pt of extra spacing, want 6 pt", gap)
	}
	var output bytes.Buffer
	if err := RenderPDF(wmf, &output); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(output.Bytes(), []byte("+GoRegular")) {
		t.Fatal("PDF does not embed Go Regular")
	}
	doc, err := pdf.Open(t.Context(), bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Close()
	page, err := doc.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	value, err := page.Text(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if value.Text != "Jan 93" {
		t.Fatalf("chart label = %q", value.Text)
	}
	if bounds := value.Bounds; bounds.Y0 < 0 || bounds.Y1 > 26 {
		t.Fatalf("label is not near the top of the 72 pt page: %+v", bounds)
	}
}
