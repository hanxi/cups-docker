package legacyppt

import (
	"context"
	"encoding/binary"

	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

func ppt4MacPictureReader(ctx context.Context, table []byte, zone func(uint32) []byte) func(uint16) officeart.Picture {
	const (
		header = 18
		stride = 6
	)
	if len(table) < header || binary.BigEndian.Uint16(table[12:]) != 4 {
		return nil
	}
	count := int(binary.BigEndian.Uint16(table[6:]))
	if count > (len(table)-header)/stride {
		return nil
	}
	pictures := make(map[uint16]officeart.Picture)
	var vectorBytes int
	return func(number uint16) officeart.Picture {
		if image, seen := pictures[number]; seen {
			return image
		}
		if int(number) >= count || vectorBytes >= maxStreamBytes {
			return officeart.Picture{}
		}
		entry := table[header+int(number)*stride:]
		if binary.BigEndian.Uint16(entry) == 0 {
			return officeart.Picture{}
		}
		definition := zone(binary.BigEndian.Uint32(entry[2:]))
		if len(definition) < 24 {
			return officeart.Picture{}
		}
		content := zone(binary.BigEndian.Uint32(definition[20:]))
		if len(content) != 60 || (string(content[2:6]) != "PICT" && string(content[2:6]) != "BPCT") {
			return officeart.Picture{}
		}
		encoded := zone(binary.BigEndian.Uint32(content[10:]))
		image, err := officeart.DecodePICT(ctx, encoded)
		if err != nil || len(image.Vector) > maxStreamBytes-vectorBytes {
			pictures[number] = officeart.Picture{}
			return officeart.Picture{}
		}
		vectorBytes += len(image.Vector)
		pictures[number] = image
		return image
	}
}
