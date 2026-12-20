package legacyppt

import (
	"context"
	"encoding/binary"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

func ppt4PictureReader(ctx context.Context, table []byte, zone func(uint32) []byte, order binary.ByteOrder, version uint32) func(uint16) officeart.Picture {
	const stride = 6
	mac := order == binary.BigEndian
	header, countOffset := 18, 6
	contentLength, dataOffset := 60, 18
	if mac {
		dataOffset = 10
		if version == 3 {
			contentLength = 50
		}
	} else if version == 3 {
		header, countOffset, contentLength, dataOffset = 16, 4, 48, 16
	}
	if len(table) < header || order.Uint16(table[countOffset+6:]) != 4 {
		return nil
	}
	count := int(order.Uint16(table[countOffset:]))
	if count > ppt4MaxZones || count > (len(table)-header)/stride {
		return nil
	}
	pictures := make(map[uint16]officeart.Picture)
	var vectorBytes int
	return func(number uint16) officeart.Picture {
		if image, seen := pictures[number]; seen {
			return image
		}
		if int(number) >= count || vectorBytes >= maxStreamBytes || ctx.Err() != nil {
			return officeart.Picture{}
		}
		entry := table[header+int(number)*stride:]
		if order.Uint16(entry) == 0 {
			return officeart.Picture{}
		}
		definition := zone(order.Uint32(entry[2:]))
		if len(definition) < 24 {
			return officeart.Picture{}
		}
		content := zone(order.Uint32(definition[20:]))
		if len(content) != contentLength {
			return officeart.Picture{}
		}
		var image officeart.Picture
		var err error
		if mac {
			if kind := string(content[2:6]); kind != "PICT" && kind != "BPCT" {
				return officeart.Picture{}
			}
			image, err = officeart.DecodePICT(ctx, zone(order.Uint32(content[dataOffset:])))
		} else {
			id := int16(order.Uint16(content[dataOffset:]))
			if id < 0 {
				return officeart.Picture{}
			}
			image, err = officeart.DecodePowerPointWMF(ctx, zone(uint32(id)))
		}
		if err != nil || len(image.Vector) > maxStreamBytes-vectorBytes {
			pictures[number] = officeart.Picture{}
			return officeart.Picture{}
		}
		vectorBytes += len(image.Vector)
		pictures[number] = image
		return image
	}
}
