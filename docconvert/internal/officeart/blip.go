package officeart

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/metafile"
	"github.com/hanxi/cups-web/docconvert/internal/officeart/winmetafile"
)

var ErrUnsupportedImage = errors.New("unsupported OfficeArt image")

// Picture is either a browser-decodable raster image or an internally generated
// single-page PDF form containing vector artwork.
type Picture struct {
	Raster []byte
	Vector []byte
}

func (p Picture) Empty() bool { return len(p.Raster) == 0 && len(p.Vector) == 0 }

const maxMetafileBytes = 8 << 20

// DecodeWindowsMetafile converts a standalone DrawingML image part to a PDF form.
func DecodeWindowsMetafile(ctx context.Context, data []byte) (Picture, error) {
	if len(data) > maxMetafileBytes {
		return Picture{}, ErrUnsupportedImage
	}
	if err := ctx.Err(); err != nil {
		return Picture{}, err
	}
	switch metafile.KindOf(data) {
	case metafile.EMF:
		page, err := renderMetafilePDF(data)
		return Picture{Vector: page}, err
	case metafile.WMF:
		return DecodePowerPointWMF(ctx, data)
	default:
		return Picture{}, ErrUnsupportedImage
	}
}

func DecodeBLIP(kind, instance uint16, body []byte) (Picture, error) {
	var signature []byte
	switch kind {
	case 0xF01A, 0xF01B, 0xF01C: // EMF, WMF, or Macintosh PICT
		pdf, err := decodeVectorBLIP(kind, instance, body)
		return Picture{Vector: pdf}, err
	case 0xF01D, 0xF02A: // JPEG
		signature = []byte{0xff, 0xd8, 0xff}
	case 0xF01E: // PNG
		signature = []byte("\x89PNG\r\n\x1a\n")
	case 0xF01F: // Packed DIB, commonly used for PowerPoint's two-color patterns.
		return decodeDIBBLIP(instance, body)
	default:
		return Picture{}, fmt.Errorf("%w: image type 0x%04x", ErrUnsupportedImage, kind)
	}
	// BLIP data follows one or two 16-byte UIDs and a one-byte tag.
	for _, start := range []int{17, 33} {
		if start < len(body) && bytes.HasPrefix(body[start:], signature) {
			return Picture{Raster: body[start:]}, nil
		}
	}
	return Picture{}, errors.New("invalid picture content")
}

func decodeDIBBLIP(instance uint16, body []byte) (Picture, error) {
	start := 17
	switch instance {
	case 0x7a8:
	case 0x7a9:
		start = 33
	default:
		return Picture{}, fmt.Errorf("%w: DIB instance 0x%x", ErrUnsupportedImage, instance)
	}
	if len(body) < start+40 {
		return Picture{}, errors.New("truncated OfficeArt DIB")
	}
	dib := body[start:]
	le := binary.LittleEndian
	header := le.Uint32(dib)
	if (header != 40 && header != 108 && header != 124) || le.Uint32(dib[16:]) != 0 {
		return Picture{}, fmt.Errorf("%w: OfficeArt DIB header or compression", ErrUnsupportedImage)
	}
	bits := le.Uint16(dib[14:])
	var palette uint32
	switch bits {
	case 1, 2, 4, 8:
		palette = le.Uint32(dib[32:])
		if palette == 0 {
			palette = 1 << bits
		}
		if palette > 1<<bits {
			return Picture{}, errors.New("invalid OfficeArt DIB palette")
		}
	case 24, 32:
	default:
		return Picture{}, fmt.Errorf("%w: OfficeArt DIB with %d bits per pixel", ErrUnsupportedImage, bits)
	}
	offset := header + 4*palette
	if uint64(offset) >= uint64(len(dib)) {
		return Picture{}, errors.New("truncated OfficeArt DIB pixels")
	}
	bmp := make([]byte, 14, 14+len(dib))
	copy(bmp, "BM")
	le.PutUint32(bmp[2:], uint32(14+len(dib)))
	le.PutUint32(bmp[10:], 14+offset)
	return Picture{Raster: append(bmp, dib...)}, nil
}

func decodeVectorBLIP(kind, instance uint16, body []byte) ([]byte, error) {
	uidLength := 16
	if instance&1 != 0 {
		uidLength = 32
	}
	if len(body) < uidLength {
		return nil, errors.New("truncated metafile identifier")
	}
	payload, tail, err := metafilePayload(body[uidLength:])
	if err != nil {
		return nil, err
	}
	if kind != 0xf01c {
		return metafilePDF(payload)
	}
	page, err := pictPDF(payload)
	if err == nil || !errors.Is(err, ErrUnsupportedImage) || len(tail) < 2 {
		return page, err
	}
	// Some Mac Office PICT BLIPs also store a Windows rendering. Its
	// signature precedes a second metafile header without the BLIP UIDs.
	var format metafile.Kind
	switch binary.LittleEndian.Uint16(tail) {
	case 0x0216:
		format = metafile.WMF
	case 0x03d4:
		format = metafile.EMF
	default:
		return nil, err
	}
	alternate, rest, decodeErr := metafilePayload(tail[2:])
	if decodeErr != nil || len(rest) != 0 || metafile.KindOf(alternate) != format {
		return nil, err
	}
	page, alternateErr := metafilePDF(alternate)
	if alternateErr != nil {
		return nil, fmt.Errorf("%w; embedded Windows rendering: %w", err, alternateErr)
	}
	return page, nil
}

func metafilePayload(data []byte) ([]byte, []byte, error) {
	const headerSize = 34
	if len(data) < headerSize {
		return nil, nil, errors.New("truncated metafile header")
	}
	header := data[:headerSize]
	rawSize := uint64(binary.LittleEndian.Uint32(header))
	compressedSize := uint64(binary.LittleEndian.Uint32(header[28:]))
	payload := data[headerSize:]
	if rawSize < 1 || rawSize > maxMetafileBytes ||
		compressedSize == 0 || compressedSize > uint64(len(payload)) || header[33] != 0xfe {
		return nil, nil, errors.New("invalid or oversized metafile payload")
	}
	payload, rest := payload[:compressedSize], payload[compressedSize:]
	switch header[32] {
	case 0:
		z, err := zlib.NewReader(bytes.NewReader(payload))
		if err != nil {
			return nil, nil, err
		}
		payload, err = io.ReadAll(io.LimitReader(z, int64(rawSize)+1))
		_ = z.Close()
		if err != nil {
			return nil, nil, err
		}
	case 0xfe:
	default:
		return nil, nil, fmt.Errorf("%w: metafile compression 0x%02x", ErrUnsupportedImage, header[32])
	}
	if uint64(len(payload)) != rawSize {
		return nil, nil, errors.New("incorrect metafile expanded length")
	}
	return payload, rest, nil
}

func metafilePDF(data []byte) ([]byte, error) {
	pdf, err := renderMetafilePDF(data)
	if errors.Is(err, ErrUnsupportedImage) && metafile.KindOf(data) == metafile.WMF {
		return windowsMetafilePDF(context.Background(), data)
	}
	return pdf, err
}

func renderMetafilePDF(data []byte) ([]byte, error) {
	if kind := metafile.KindOf(data); kind == metafile.EMF || kind == metafile.WMF {
		var shared bytes.Buffer
		if err := winmetafile.RenderPDF(data, &shared); err == nil {
			return shared.Bytes(), nil
		}
	}
	picture, err := metafile.Decode(data)
	if err != nil {
		return nil, err
	}
	if picture.Empty() || picture.PlusOnly || len(picture.Skipped) != 0 || len(picture.Unsupported) != 0 {
		return nil, fmt.Errorf("%w: unsupported metafile records", ErrUnsupportedImage)
	}
	width, height := picture.Bounds()
	if !(width > 0 && height > 0 && width <= 3200 && height <= 3200 && width*height <= 1_920_000) {
		return nil, errors.New("metafile bounds exceed the render budget")
	}
	doc := canvas.NewDocSize(width, height)
	doc.AddPage()
	picture.Draw(doc, 0, 0, width, height)
	var output bytes.Buffer
	if err := doc.Output(&output); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
