package docconvert

import (
	"bytes"
	"compress/gzip"
	"context"
	_ "embed"
	"io"
	"strings"
	"sync"
	"unicode"

	"github.com/zc310/ofd/pkg/reader"
	"golang.org/x/image/font/sfnt"
)

//go:embed assets/AR-PL-UKai-CN-GB2312.ttf.gz
var ofdKaiFontGzip []byte

type ofdKaiFont struct {
	bytes   []byte
	metrics *sfnt.Font
}

var loadOFDKaiFont = sync.OnceValues(func() (ofdKaiFont, error) {
	compressed, err := gzip.NewReader(bytes.NewReader(ofdKaiFontGzip))
	if err != nil {
		return ofdKaiFont{}, err
	}
	defer compressed.Close()
	program, err := io.ReadAll(compressed)
	if err != nil {
		return ofdKaiFont{}, err
	}
	metrics, err := sfnt.Parse(program)
	return ofdKaiFont{bytes: program, metrics: metrics}, err
})

func useOFDKaiFallback(ctx context.Context, doc *reader.Reader) error {
	fonts, err := doc.FontList()
	if err != nil {
		return nil
	}
	missingKai := make(map[reader.FontRef]bool)
	for _, font := range fonts {
		if !font.Embedded && (isOFDKaiName(font.Family) || isOFDKaiName(font.Name)) {
			missingKai[reader.FontRef{Scope: font.Scope, TemplateID: font.TemplateID, ID: font.ID}] = true
		}
	}
	if len(missingKai) == 0 {
		return nil
	}

	fallback, err := loadOFDKaiFont()
	if err != nil {
		return err
	}
	// The reader picks a fallback for a text object as a whole. Retain the
	// caller's general font when the Kai subset lacks any glyph in its scope.
	for page := 0; page < doc.PageCount(); page++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		runs, err := doc.Text(page)
		if err != nil {
			return nil
		}
		var buffer sfnt.Buffer
		for _, run := range runs {
			if !missingKai[reader.FontRef{Scope: run.Scope, TemplateID: run.TemplateID, ID: run.Font}] {
				continue
			}
			for _, char := range run.Text {
				glyph, err := fallback.metrics.GlyphIndex(&buffer, char)
				if err != nil || glyph == 0 && !unicode.IsSpace(char) {
					return nil
				}
			}
		}
	}
	// The reader recognizes KaiTi as an alias for the Simplified Chinese
	// Kai family and prefers a named match over the generic fallback.
	return registerOFDFallback(doc, "KaiTi", fallback.bytes)
}

var ofdKaiNameSeparators = strings.NewReplacer(" ", "", "_", "", "-", "")

func isOFDKaiName(name string) bool {
	switch ofdKaiNameSeparators.Replace(strings.ToLower(strings.TrimSpace(name))) {
	case "楷体", "楷体gb2312", "simkai", "kaiti", "kaishu", "kaitigb2312", "方正楷体", "方正楷体gbk":
		return true
	default:
		return false
	}
}
