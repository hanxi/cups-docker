package officeart

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// DecodePowerPointWMF renders the raw Windows metafile stored in a
// binary PowerPoint picture slot, including its source pixels and vector paths.
func DecodePowerPointWMF(ctx context.Context, data []byte) (Picture, error) {
	pdf, err := windowsMetafilePDF(ctx, data)
	return Picture{Vector: pdf}, err
}

func windowsMetafilePDF(ctx context.Context, data []byte) ([]byte, error) {
	data, interpolate, err := prepareWindowsMetafile(data)
	if err != nil {
		return nil, err
	}
	pdf, err := renderMetafilePDF(data)
	if err == nil && interpolate {
		return interpolateWMFPDF(ctx, pdf)
	}
	return pdf, err
}

const (
	wmfPlaceableKey   = 0x9ac6cdd7
	wmfHeaderBytes    = 18
	wmfPlaceableBytes = 22
	wmfSetRelAbs      = 0x0105
	wmfSetStretchMode = 0x0107
	wmfSaveDC         = 0x001e
	wmfRestoreDC      = 0x0127
	wmfColorOnColor   = 3
	wmfHalftone       = 4
)

func prepareWindowsMetafile(data []byte) ([]byte, bool, error) {
	le := binary.LittleEndian
	header := 0
	if len(data) >= wmfPlaceableBytes && le.Uint32(data) == wmfPlaceableKey {
		header = wmfPlaceableBytes
	}
	if len(data) < header+wmfHeaderBytes || len(data) > maxMetafileBytes ||
		(le.Uint16(data[header:]) != 1 && le.Uint16(data[header:]) != 2) || le.Uint16(data[header+2:]) != 9 {
		return nil, false, fmt.Errorf("%w: WMF header", ErrUnsupportedImage)
	}
	size := uint64(le.Uint32(data[header+6:])) * 2
	if size < wmfHeaderBytes || size > uint64(len(data)-header) {
		return nil, false, fmt.Errorf("%w: WMF size", ErrUnsupportedImage)
	}
	data = data[:header+int(size)]
	var savedModes []uint16
	mode := uint16(0)
	interpolate, otherBitmap := false, false
	maxRecord := uint32(0)
	var filtered []byte
	for at := header + wmfHeaderBytes; at < len(data); {
		if len(data)-at < 6 {
			return nil, false, fmt.Errorf("%w: truncated WMF record header", ErrUnsupportedImage)
		}
		words := le.Uint32(data[at:])
		n := uint64(words) * 2
		if n < 6 || n > uint64(len(data)-at) {
			return nil, false, fmt.Errorf("%w: invalid WMF record size", ErrUnsupportedImage)
		}
		end := at + int(n)
		record := data[at:end]
		op := le.Uint16(record[4:])
		switch op {
		case wmfSetRelAbs:
			// MS-WMF marks this legacy state record undefined and ignored.
		case wmfSetStretchMode:
			if len(record) != 8 && len(record) != 10 {
				return nil, false, fmt.Errorf("%w: WMF bitmap stretch mode record", ErrUnsupportedImage)
			}
			mode = le.Uint16(record[6:])
			if mode < 1 || mode > wmfHalftone {
				return nil, false, fmt.Errorf("%w: WMF bitmap stretch mode %d", ErrUnsupportedImage, mode)
			}
		case wmfSaveDC:
			if len(savedModes) < 4096 {
				savedModes = append(savedModes, mode)
			}
		case wmfRestoreDC:
			if len(record) < 8 {
				return nil, false, fmt.Errorf("%w: truncated WMF device context restore", ErrUnsupportedImage)
			}
			level := int(int16(le.Uint16(record[6:])))
			i := len(savedModes) + level
			if level > 0 {
				i = level - 1
			}
			if i >= 0 && i < len(savedModes) {
				mode, savedModes = savedModes[i], savedModes[:i]
			}
		case 0x0b23, 0x0b41, 0x0f43: // STRETCHBLT, DIBSTRETCHBLT, STRETCHDIB.
			switch mode {
			case 0, wmfColorOnColor:
				otherBitmap = true
			case wmfHalftone:
				interpolate = true
			default:
				return nil, false, fmt.Errorf("%w: WMF bitmap stretch mode %d", ErrUnsupportedImage, mode)
			}
		case 0x0922, 0x0940, 0x0d33: // BITBLT, DIBBITBLT, SETDIBTODEV.
			otherBitmap = true
		}
		if op == wmfSetRelAbs || op == wmfSetStretchMode {
			if filtered == nil {
				filtered = append(make([]byte, 0, len(data)-len(record)), data[:at]...)
			}
		} else {
			maxRecord = max(maxRecord, words)
			if filtered != nil {
				filtered = append(filtered, record...)
			}
		}
		at = end
		if op == 0 {
			break
		}
	}
	// PDF interpolation is an image property. The renderer shares images
	// across draws, so applying it to a mixed file would change some draws.
	if interpolate && otherBitmap {
		return nil, false, fmt.Errorf("%w: mixed WMF bitmap interpolation", ErrUnsupportedImage)
	}
	if filtered != nil {
		le.PutUint32(filtered[header+6:], uint32((len(filtered)-header)/2))
		le.PutUint32(filtered[header+12:], maxRecord)
		data = filtered
	}
	return data, interpolate, nil
}

func interpolateWMFPDF(ctx context.Context, pdf []byte) ([]byte, error) {
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	conf.WriteXRefStream, conf.WriteObjectStream = false, false
	doc, err := api.ReadValidateAndOptimize(ctx, bytes.NewReader(pdf), conf, nil)
	if err != nil {
		return nil, err
	}
	for _, entry := range doc.Table {
		if stream, ok := entry.Object.(types.StreamDict); ok {
			if subtype := stream.Dict.NameEntry("Subtype"); subtype != nil && *subtype == "Image" {
				stream.Dict.Update("Interpolate", types.Boolean(true))
				entry.Object = stream
			}
		}
	}
	var output bytes.Buffer
	if err := api.WriteContext(ctx, doc, &output); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
