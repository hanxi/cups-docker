package docconvert

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	maxOFDRepairPackage = 256 << 20 // Match the OFD reader's package limit.
	maxOFDRepairXML     = 1 << 20
)

// repairOFDMetadata rewrites known producer-specific dates in an in-memory
// rendering copy. An empty result retains the original reader error.
func repairOFDMetadata(ctx context.Context, src io.ReaderAt, size int64) []byte {
	if ctx.Err() != nil || size > maxOFDRepairPackage {
		return nil
	}
	archive, err := zip.NewReader(src, size)
	if err != nil {
		return nil
	}
	var manifest *zip.File
	for _, file := range archive.File {
		if file.Name == "OFD.xml" {
			if manifest != nil || file.UncompressedSize64 > maxOFDRepairXML {
				return nil
			}
			manifest = file
		}
	}
	if manifest == nil {
		return nil
	}
	r, err := manifest.Open()
	if err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(contextReader{ctx, r}, maxOFDRepairXML+1))
	closeErr := r.Close()
	if err != nil || closeErr != nil || len(data) > maxOFDRepairXML {
		return nil
	}
	normalized := normalizeOFDManifestDates(data)
	if len(normalized) == 0 {
		return nil
	}

	var repaired ofdRepairBuffer
	out := zip.NewWriter(contextWriter{ctx, &repaired})
	for _, file := range archive.File {
		if file != manifest {
			if err := out.Copy(file); err != nil {
				return nil
			}
			continue
		}
		dst, err := out.Create(manifest.Name)
		if err != nil {
			return nil
		}
		if _, err := dst.Write(normalized); err != nil {
			return nil
		}
	}
	if err := out.Close(); err != nil {
		return nil
	}
	return repaired.Bytes()
}

type ofdRepairBuffer struct{ bytes.Buffer }

func (b *ofdRepairBuffer) Write(data []byte) (int, error) {
	if len(data) > maxOFDRepairPackage-b.Len() {
		return 0, errors.New("OFD rendering copy exceeds package size limit")
	}
	return b.Buffer.Write(data)
}

func normalizeOFDManifestDates(data []byte) []byte {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var names []xml.Name
	var out bytes.Buffer
	from := int64(0)
	for {
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch token := token.(type) {
		case xml.StartElement:
			name := token.Name
			if len(names) == 0 && (name.Local != "OFD" ||
				name.Space != "" && name.Space != "http://www.ofdspec.org/2016" && name.Space != "http://www.ofdspec.org") {
				return nil
			}
			if len(names) == 2 && names[1].Local == "DocBody" && name.Local == "Signatures" {
				return nil // Keep signature references tied to the original manifest.
			}
			if len(names) != 3 || names[1] != (xml.Name{Space: names[0].Space, Local: "DocBody"}) ||
				names[2] != (xml.Name{Space: names[0].Space, Local: "DocInfo"}) ||
				name.Space != names[0].Space || name.Local != "CreationDate" && name.Local != "ModDate" {
				names = append(names, name)
				continue
			}
			start := dec.InputOffset()
			var date string
			if err := dec.DecodeElement(&date, &token); err != nil {
				return nil
			}
			end := start + int64(bytes.LastIndexByte(data[start:dec.InputOffset()], '<'))
			if normalized := normalizeOFDDate(strings.TrimSpace(date)); normalized != "" && end >= start {
				out.Write(data[from:start])
				out.WriteString(normalized)
				from = end
			}
		case xml.EndElement:
			names = names[:len(names)-1]
		}
	}
	if out.Len() == 0 {
		return nil
	}
	out.Write(data[from:])
	return out.Bytes()
}

func normalizeOFDDate(date string) string {
	const local = "2006-01-02T15:04:05"
	if value, ok := strings.CutPrefix(date, "D:"); ok {
		if len(value) == 14 {
			if parsed, err := time.Parse("20060102150405", value); err == nil {
				return parsed.Format(local)
			}
		}
		if len(value) == 21 && value[17] == '\'' && value[20] == '\'' {
			value = value[:17] + value[18:20]
		}
		if parsed, err := time.Parse("20060102150405Z0700", value); err == nil {
			return parsed.Format(time.RFC3339)
		}
	} else if strings.Contains(date, "T") {
		if parsed, err := time.Parse("2006-1-2T15:4:5", date); err == nil {
			normalized := parsed.Format(local + ".999999999")
			if date != normalized {
				return normalized
			}
		}
	}
	return ""
}
