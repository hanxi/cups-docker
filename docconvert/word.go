// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"

	docx "github.com/bobyeoh/docx2pdf-go"
	"github.com/go-fonts/dejavu/dejavusansbold"
	"github.com/go-fonts/dejavu/dejavusansoblique"
	"golang.org/x/image/font/sfnt"
)

func renderDOCX(ctx context.Context, src io.ReaderAt, size int64, files map[string]*zip.File, dst io.Writer, font []byte, fontPath string, fallbackFont []byte, fallbackPath string, warnings map[OfficeWarning]bool) error {
	face, err := sfnt.Parse(font)
	if err != nil {
		return fmt.Errorf("load application font: %w", err)
	}
	fallbackFace, err := sfnt.Parse(fallbackFont)
	if err != nil {
		return fmt.Errorf("load application fallback font: %w", err)
	}
	for name, file := range files {
		switch {
		case strings.HasPrefix(name, "word/media/"):
			if err := checkWordImage(ctx, file); err != nil {
				return err
			}
		case name == "word/document.xml" ||
			(strings.HasPrefix(name, "word/") && strings.HasSuffix(name, ".xml") &&
				(strings.HasPrefix(name, "word/header") || strings.HasPrefix(name, "word/footer") ||
					name == "word/footnotes.xml" || name == "word/endnotes.xml")):
			if err := checkWordXML(ctx, file, face, fallbackFace, warnings); err != nil {
				return err
			}
		}
	}
	name, closeFont, err := openWordFont(font, fontPath)
	if err != nil {
		return err
	}
	defer closeFont()
	fallbackName, closeFallback, err := openWordFont(fallbackFont, fallbackPath)
	if err != nil {
		return fmt.Errorf("open DOCX fallback font: %w", err)
	}
	defer closeFallback()
	boldName, closeBold, err := openWordFont(dejavusansbold.TTF, wordBoldFontPath)
	if err != nil {
		return fmt.Errorf("open DOCX bold font: %w", err)
	}
	defer closeBold()
	italicName, closeItalic, err := openWordFont(dejavusansoblique.TTF, wordItalicFontPath)
	if err != nil {
		return fmt.Errorf("open DOCX italic font: %w", err)
	}
	defer closeItalic()

	return docx.ConvertReaderContext(ctx, src, size, contextWriter{ctx, dst}, docx.Options{
		FontRegular:  name,
		FontBold:     boldName,
		FontItalic:   italicName,
		FontFallback: name,
		FontSymbol:   fallbackName,
	})
}

func checkWordImage(ctx context.Context, file *zip.File) error {
	data, err := readFile(ctx, file, 32<<20)
	if err != nil {
		return err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil && (cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16000 || cfg.Height > 16000 ||
		cfg.Width > 16_000_000/cfg.Height) {
		return ErrOfficeImageTooLarge
	}
	return nil
}

func checkWordXML(ctx context.Context, file *zip.File, font, fallback *sfnt.Font, warnings map[OfficeWarning]bool) error {
	r, err := file.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	decoder := xml.NewDecoder(contextReader{ctx, r})
	var scratch sfnt.Buffer
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "anchor", "chart", "object", "pict":
			warnings[OfficeLayoutChanged] = true
		case "cols":
			for _, attr := range start.Attr {
				if attr.Name.Local == "num" && attr.Value != "1" {
					warnings[OfficeLayoutChanged] = true
				}
			}
		case "t":
			var value string
			if err := decoder.DecodeElement(&value, &start); err != nil {
				return err
			}
			if warnings[OfficeMissingGlyphs] {
				continue
			}
			for _, r := range value {
				glyph, err := font.GlyphIndex(&scratch, r)
				if err != nil || glyph == 0 {
					glyph, err = fallback.GlyphIndex(&scratch, r)
					if err != nil || glyph == 0 {
						warnings[OfficeMissingGlyphs] = true
						break
					}
				}
			}
		}
	}
}
