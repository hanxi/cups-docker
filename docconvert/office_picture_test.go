package docconvert

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/goregular"
)

func TestOfficeLegacyPictureRemainsVectorWhenPlaced(t *testing.T) {
	const source = `
		0000 0000 0000 0064 0064 0011 02ff 0c00
		fffe 0000 0048 0000 0048 0000 0000 0000 0064 0064 0000 0000
		001a ffff 0000 0000
		0034 0000 0000 0064 0064
		00ff
	`
	pict, err := hex.DecodeString(strings.Join(strings.Fields(source), ""))
	if err != nil {
		t.Fatal(err)
	}
	blip := make([]byte, 16+34, 16+34+len(pict))
	header := blip[16:]
	binary.LittleEndian.PutUint32(header, uint32(len(pict)))
	binary.LittleEndian.PutUint32(header[28:], uint32(len(pict)))
	header[32], header[33] = 0xfe, 0xfe
	picture, err := officeart.DecodeBLIP(0xf01c, 0x542, append(blip, pict...))
	if err != nil {
		t.Fatal(err)
	}
	img, err := decodeOfficePicture(picture)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	c := NewOfficeConverter(goregular.TTF, "")
	layout, err := c.newLayout(ctx, make(map[OfficeWarning]bool))
	if err != nil {
		t.Fatal(err)
	}
	if err := layout.page(); err != nil {
		t.Fatal(err)
	}
	for _, x := range []float64{25, 125} {
		if err := layout.drawImage(img, x, 35, &gopdf.Rect{W: 50, H: 60}); err != nil {
			t.Fatal(err)
		}
	}
	var output bytes.Buffer
	if err := layout.write(&output); err != nil {
		t.Fatal(err)
	}
	d, err := pdf.Open(ctx, bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	list, err := p.DisplayList(ctx)
	if err != nil {
		t.Fatal(err)
	}
	images, err := p.Images(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 2 || len(images) != 0 || len(layout.vectorTemplates) != 1 {
		t.Fatalf("expected one vector form drawn twice, got %d drawing items and %d bitmap images", len(list.Items), len(images))
	}
}
