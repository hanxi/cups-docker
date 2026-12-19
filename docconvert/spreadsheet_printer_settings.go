package docconvert

import (
	"archive/zip"
	"context"
	"encoding/binary"
	"io"
)

// The worksheet's pageSetup can omit paperSize and refer to the printer's
// DEVMODE instead. Read only the public header and ignore driver-private data.
func worksheetPrinterPaper(ctx context.Context, files map[string]*zip.File, sheet, id string) *int {
	targets, err := packageRelationships(ctx, files, sheet)
	if err != nil {
		return nil
	}
	part := targets[id]
	switch part.kind {
	case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/printerSettings",
		"http://purl.oclc.org/ooxml/officeDocument/relationships/printerSettings":
	default:
		return nil
	}
	file := files[part.path]
	if file == nil {
		return nil
	}
	stream, err := file.Open()
	if err != nil {
		return nil
	}
	defer stream.Close()

	// The Windows DEVMODEW starts with a 32-character UTF-16 device name.
	// dmSize, dmDriverExtra, dmFields and dmPaperSize follow at these offsets.
	const dmPaperSize = 1 << 1
	var header [80]byte
	if _, err := io.ReadFull(contextReader{ctx, stream}, header[:]); err != nil {
		return nil
	}
	public := uint64(binary.LittleEndian.Uint16(header[68:70]))
	private := uint64(binary.LittleEndian.Uint16(header[70:72]))
	if public < uint64(len(header)) || public+private > file.UncompressedSize64 ||
		binary.LittleEndian.Uint32(header[72:76])&dmPaperSize == 0 {
		return nil
	}
	code := int(int16(binary.LittleEndian.Uint16(header[78:80])))
	if code <= 0 {
		return nil
	}
	if _, _, err := spreadsheetPaper(&code); err != nil {
		return nil
	}
	return &code
}
