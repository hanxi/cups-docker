package legacyppt

import (
	"bytes"
	"context"
	"encoding/binary"
	"strings"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"golang.org/x/text/encoding/charmap"
)

func (d *ppt2Deck) readStyleTables(ctx context.Context, document []byte) []byte {
	const zoneTableOffset = 120
	zone := func(slot int) []byte {
		offset := zoneTableOffset + slot*2
		if offset+2 > len(document) {
			return nil
		}
		id := binary.LittleEndian.Uint16(document[offset:])
		if id == 0 || id == 0xffff {
			return nil
		}
		data, _ := d.zone(int(id))
		return data
	}
	if menu := zone(3); len(menu) >= 43 {
		data, _ := d.zone(int(binary.LittleEndian.Uint16(menu[4:])))
		if len(data) >= ppt4ColorSize {
			count := int(binary.LittleEndian.Uint16(data[6:])) + 1
			if count <= 256 && (count+1)*ppt4ColorSize <= len(data) {
				d.users = ppt4UserColors(data[:(count+1)*ppt4ColorSize], binary.LittleEndian)
			}
		}
	}
	d.fonts = ppt2FontNames(zone(7))
	d.picture = d.pictureReader(ctx, zone(0))
	return zone(2)
}

func (d *ppt2Deck) pictureReader(ctx context.Context, table []byte) func(uint16) officeart.Picture {
	le := binary.LittleEndian
	pictures := make(map[uint16]officeart.Picture)
	var vectorBytes int
	return func(number uint16) officeart.Picture {
		if cached, ok := pictures[number]; ok {
			return cached
		}
		id, ok := ppt2TableZone(table, int(number))
		if !ok || vectorBytes >= maxStreamBytes || ctx.Err() != nil {
			return officeart.Picture{}
		}
		definition, _ := d.zone(id)
		if len(definition) < 28 || le.Uint16(definition[12:]) != 2 {
			return officeart.Picture{}
		}
		data, _ := d.zone(int(le.Uint16(definition[14:])))
		picture, err := officeart.DecodePowerPointWMF(ctx, data)
		if err != nil || len(picture.Vector) > maxStreamBytes-vectorBytes {
			picture = officeart.Picture{}
		}
		vectorBytes += len(picture.Vector)
		pictures[number] = picture
		return picture
	}
}

func ppt2TableZone(table []byte, slot int) (int, bool) {
	const header, stride = 16, 4
	le := binary.LittleEndian
	if len(table) < header || le.Uint16(table) != 0x8001 || le.Uint16(table[10:]) != 2 ||
		slot < 0 || slot >= int(le.Uint16(table[4:])) || slot >= (len(table)-header)/stride {
		return 0, false
	}
	entry := table[header+slot*stride:]
	id := le.Uint16(entry[2:])
	return int(id), le.Uint16(entry) != 0 && id != 0xffff
}

func (d *ppt2Deck) palette(table []byte, scheme int) []byte {
	const colorOffset = 25
	le := binary.LittleEndian
	id, ok := ppt2TableZone(table, scheme)
	if !ok {
		return d.users
	}
	colors, _ := d.zone(id)
	if len(colors) < colorOffset+8*ppt4ColorSize || le.Uint16(colors[23:]) != 7 {
		return d.users
	}
	palette := make([]byte, max(len(d.users), 8*4))
	copy(palette, d.users)
	for i := range 8 {
		ppt4SetColor(palette[i*4:], colors[colorOffset+i*ppt4ColorSize:], le)
	}
	return palette
}

func ppt2FontNames(table []byte) []ppt4Font {
	const header, stride = 16, 52
	le := binary.LittleEndian
	if len(table) < header || le.Uint16(table) != 0x8001 || le.Uint16(table[10:]) != stride-2 {
		return nil
	}
	count := int(le.Uint16(table[4:]))
	if count > ppt2MaxZones || count > (len(table)-header)/stride {
		return nil
	}
	fonts := make([]ppt4Font, count)
	for i := range fonts {
		record := table[header+i*stride : header+(i+1)*stride]
		if le.Uint16(record) != 0 {
			label, _, _ := bytes.Cut(record[20:], []byte{0})
			if name, err := charmap.Windows1252.NewDecoder().Bytes(label); err == nil {
				fonts[i].name = strings.TrimSpace(string(name))
			}
		}
	}
	return fonts
}

func ppt2Line(id, arrow byte, width, dx, dy float64) *LineStyle {
	line := &LineStyle{
		Bands: compoundBands[0], Horizontal: dy == 0, Vertical: dx == 0,
		ReverseX: dx < 0, ReverseY: dy < 0,
	}
	switch id {
	case 7:
		line.Bands = compoundBands[1]
	case 8:
		line.Bands = compoundBands[3]
	case 9:
		line.Bands = compoundBands[2]
	case 10:
		line.Bands = []StrokeBand{{-5.0 / 12, 1.0 / 6}, {0, 1.0 / 3}, {5.0 / 12, 1.0 / 6}}
	}
	base := max(2, width)
	head := Arrowhead{Kind: TriangleArrowhead, Width: 5 / base, Length: 7.5 / base}
	if arrow == 1 || arrow == 2 {
		line.End = head
	}
	if arrow == 2 {
		line.Start = head
	}
	return line
}
