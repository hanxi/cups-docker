// Adapted from hanxi/pdf-workbench (MIT). See LICENSE-PDF-Workbench.

package docconvert

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hanxi/cups-web/docconvert/internal/legacydoc"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
	"github.com/signintech/gopdf"
	_ "golang.org/x/image/bmp"
	"golang.org/x/image/font/sfnt"
)

const (
	pageWidth  = 595.28
	pageHeight = 841.89
	margin     = 42
	maxPages   = 1000
)

type layout struct {
	ctx                      context.Context
	pdf                      gopdf.GoPdf
	font                     *gopdf.FontContainer
	fontData                 []byte
	fontMetrics              *sfnt.Font
	width                    float64
	height                   float64
	left, right, top, bottom float64
	y                        float64
	fontSize                 float64
	fontFamily               string
	wordFonts                map[string]bool
	glyphFallbacks           map[rune]cachedGlyphFallback
	widths                   map[rune]float64
	warnings                 map[OfficeWarning]bool
	beforePage               func() error
	wordPictureBands         []wordPictureBand
	wordBackgrounds          map[int][]wordFloatingImage
	afterPage                func() error
	pageNoteHeight           float64
	vectorTemplates          map[[32]byte]vectorTemplate
	vectorBytes              int
	pptPictures              *pptPictureCache
}

type cachedGlyphFallback struct {
	font      legacydoc.FontFace
	supported bool
}

func (c *OfficeConverter) newLayout(ctx context.Context, warnings map[OfficeWarning]bool) (*layout, error) {
	font, err := c.loadFont()
	if err != nil {
		return nil, err
	}
	l, err := newOfficeLayout(ctx, warnings, font)
	if err == nil {
		l.fontData = c.font
	}
	return l, err
}

func newOfficeLayout(ctx context.Context, warnings map[OfficeWarning]bool, font *gopdf.FontContainer) (*layout, error) {
	l := &layout{ctx: ctx, font: font, width: pageWidth, height: pageHeight, left: margin, right: margin, top: margin, bottom: margin, warnings: warnings, widths: make(map[rune]float64)}
	l.pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: l.width, H: l.height}})
	l.pdf.SetCompressLevel(flate.BestSpeed)
	if err := l.pdf.AddTTFFontFromFontContainer("workbench", font); err != nil {
		return nil, err
	}
	return l, nil
}

func (l *layout) page() error {
	if err := l.ctx.Err(); err != nil {
		return err
	}
	if l.pdf.GetNumberOfPages() >= maxPages {
		return ErrOfficeTooLarge
	}
	size := l.fontSize
	if l.beforePage != nil && l.pdf.GetNumberOfPages() != 0 {
		if err := l.beforePage(); err != nil {
			return err
		}
	}
	l.pdf.AddPageWithOption(gopdf.PageOption{PageSize: &gopdf.Rect{W: l.width, H: l.height}})
	// GoPdf needs a content stream even for intentionally blank Office pages.
	l.pdf.SetLineWidth(1)
	l.y = l.top
	if l.afterPage != nil {
		if err := l.afterPage(); err != nil {
			return err
		}
	}
	if size > 0 {
		return l.setFont(size)
	}
	return nil
}

func (l *layout) ensureSpace(height float64) error {
	l.skipWordPictures(height, false)
	return l.ensurePageSpace(height)
}

func (l *layout) ensurePageSpace(height float64) error {
	for l.pdf.GetNumberOfPages() == 0 || l.y+height+l.pageNoteHeight > l.height-l.bottom {
		if err := l.page(); err != nil {
			return err
		}
		if l.afterPage == nil {
			break
		}
		if l.y+height > l.height-l.bottom {
			return errors.New("Word content does not fit between the header and footer")
		}
	}
	return l.ctx.Err()
}

func (l *layout) setFont(size float64) error {
	return l.setTextFont("workbench", size)
}

func (l *layout) setTextFont(family string, size float64) error {
	if size == l.fontSize && family == l.fontFamily {
		return nil
	}
	if err := l.pdf.SetFont(family, "", size); err != nil {
		return err
	}
	l.fontSize, l.fontFamily = size, family
	clear(l.widths)
	return nil
}

func (l *layout) lines(text string, size, width float64) ([]string, error) {
	if err := l.setFont(size); err != nil {
		return nil, err
	}
	if len(text) > maxText {
		return nil, ErrOfficeTooLarge
	}
	text = l.printableOfficeText(text)
	spans, err := l.wrapOfficeLines(text, width, nil)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(spans))
	for _, span := range spans {
		lines = append(lines, text[span.start:span.end])
	}
	return lines, nil
}

func (l *layout) printableOfficeText(text string) string {
	return l.printableOfficeTextWithTabs(text, false)
}

func (l *layout) printableOfficeTextWithTabs(text string, keepTabs bool) string {
	return l.printableOfficeTextWithFallbackTabs(text, keepTabs, false)
}

func (l *layout) printableOfficeTextWithFallbackTabs(text string, keepTabs, allowFontFallback bool) string {
	var missing bool
	text = strings.Map(func(r rune) rune {
		if r == '\t' {
			if keepTabs {
				return r
			}
			return ' '
		}
		if r == '\n' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		ok, _ := l.pdf.IsCurrFontContainGlyph(r)
		if !ok {
			supported := false
			if allowFontFallback {
				_, supported = l.officeGlyphFallback(r)
			}
			if !supported {
				missing = true
				return '□'
			}
		}
		return r
	}, text)
	if missing && l.warnings != nil {
		l.warnings[OfficeMissingGlyphs] = true
	}
	return text
}

// officeGlyphFallback reports a bundled font that can draw a rune missing
// from the document's primary font. Keep the PDF text searchable instead of
// replacing a supported symbol with a square.
func (l *layout) officeGlyphFallback(r rune) (legacydoc.FontFace, bool) {
	if unicode.IsControl(r) {
		return legacydoc.DefaultFont, false
	}
	if fallback, ok := l.glyphFallbacks[r]; ok {
		return fallback.font, fallback.supported
	}
	previousFamily, previousSize := l.fontFamily, l.fontSize
	if previousFamily == "" {
		if err := l.setFont(max(1, previousSize)); err != nil {
			return legacydoc.DefaultFont, false
		}
		previousFamily, previousSize = l.fontFamily, l.fontSize
	}
	for _, face := range []legacydoc.FontFace{legacydoc.DejaVuSans, legacydoc.NotoSansGothic} {
		if err := l.setWordFont(face, max(1, previousSize)); err != nil {
			continue
		}
		ok, _ := l.pdf.IsCurrFontContainGlyph(r)
		if ok {
			_ = l.setTextFont(previousFamily, previousSize)
			if l.glyphFallbacks == nil {
				l.glyphFallbacks = make(map[rune]cachedGlyphFallback)
			}
			l.glyphFallbacks[r] = cachedGlyphFallback{font: face, supported: true}
			return face, true
		}
	}
	_ = l.setTextFont(previousFamily, previousSize)
	if l.glyphFallbacks == nil {
		l.glyphFallbacks = make(map[rune]cachedGlyphFallback)
	}
	l.glyphFallbacks[r] = cachedGlyphFallback{}
	return legacydoc.DefaultFont, false
}

type officeLine struct{ start, end int }

// atoms maps the start of a note marker to its end, so wrapping cannot split it.
func (l *layout) wrapOfficeLines(text string, width float64, atoms map[int]int) ([]officeLine, error) {
	return l.wrapOfficeLinesWithFirstWidth(text, width, width, atoms)
}

func (l *layout) wrapOfficeLinesWithFirstWidth(text string, width, firstWidth float64, atoms map[int]int) ([]officeLine, error) {
	return wrapOfficeLineSpans(l.ctx, text, width, firstWidth, func(line string, available float64, start int) (int, bool, error) {
		return l.officeLineEnd(line, available, start, atoms)
	})
}

func wrapOfficeLineSpans(ctx context.Context, text string, width, firstWidth float64, fit func(string, float64, int) (int, bool, error)) ([]officeLine, error) {
	var lines []officeLine
	offset := 0
	for line := range strings.SplitSeq(text, "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if line == "" {
			lines = append(lines, officeLine{offset, offset})
		}
		lineStart := offset
		offset += len(line) + 1
		for len(line) > 0 {
			available := width
			if len(lines) == 0 {
				available = firstWidth
			}
			end, _, err := fit(line, available, lineStart)
			if err != nil {
				return nil, err
			}
			lines = append(lines, officeLine{lineStart, lineStart + end})
			if end < len(line) {
				next := strings.TrimLeft(line[end:], " ")
				lineStart += len(line) - len(next)
				line = next
				continue
			}
			line = ""
		}
		if len(lines) > maxPages*120 {
			return nil, ErrOfficeTooLarge
		}
	}
	return lines, nil
}

// officeLineEnd fits one fragment and reports when an unbroken word had to split.
func (l *layout) officeLineEnd(line string, width float64, lineStart int, atoms map[int]int) (int, bool, error) {
	return fitOfficeLine(line, width, lineStart, atoms, func(_ int, fragment string, r rune, _ float64) (float64, error) {
		if r == 0 {
			return l.pdf.MeasureTextWidth(fragment)
		}
		return l.officeGlyphWidth(r)
	})
}

func (l *layout) officeGlyphWidth(r rune) (float64, error) {
	if cached, ok := l.widths[r]; ok {
		return cached, nil
	}
	advance, err := l.pdf.MeasureTextWidth(string(r))
	if err == nil {
		l.widths[r] = advance
	}
	return advance, err
}

func fitOfficeLine(line string, width float64, lineStart int, atoms map[int]int, measure func(int, string, rune, float64) (float64, error)) (int, bool, error) {
	var measured float64
	lastSpace := -1
	end := len(line)
	forced := false
	for i := 0; i < len(line); {
		r, size := utf8.DecodeRuneInString(line[i:])
		if end, ok := atoms[lineStart+i]; ok {
			size = end - lineStart - i
			r = 0 // Spaces inside a marker cannot be line break opportunities.
		}
		advance, err := measure(lineStart+i, line[i:i+size], r, measured)
		if err != nil {
			return 0, false, err
		}
		if i > 0 && measured+advance > width {
			end = i
			forced = r != ' ' && r != '\t'
			if lastSpace > 0 && r != '\t' {
				end = lastSpace
				forced = false
			}
			break
		}
		measured += advance
		if r == ' ' || r == '\t' {
			lastSpace = i
		}
		i += size
	}
	return end, forced, nil
}

func (l *layout) line(text string, x, y, height float64) error {
	if text == "" {
		return nil
	}
	l.pdf.SetXY(x, y)
	return l.pdf.CellWithOption(&gopdf.Rect{H: height}, text, gopdf.CellOption{Align: gopdf.Left | gopdf.Middle})
}

func (l *layout) paragraph(text string, size, indent float64) error {
	return l.paragraphAligned(text, size, indent, "")
}

func (l *layout) paragraphAligned(text string, size, indent float64, align string) error {
	return l.paragraphAlignedWithHeight(text, size, indent, align, size*1.45)
}

func (l *layout) paragraphAlignedWithHeight(text string, size, indent float64, align string, lineHeight float64) error {
	width := l.width - l.left - l.right - indent
	lines, err := l.lines(text, size, width)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if err := l.ensureSpace(lineHeight); err != nil {
			return err
		}
		x := l.left + indent
		if align == "center" || align == "right" {
			lineWidth, err := l.pdf.MeasureTextWidth(line)
			if err != nil {
				return err
			}
			offset := max(0, width-lineWidth)
			if align == "center" {
				offset /= 2
			}
			x += offset
		}
		if err := l.line(line, x, l.y, lineHeight); err != nil {
			return err
		}
		l.y += lineHeight
	}
	return nil
}

type localImage struct {
	image.Image
	png    []byte
	vector []byte
}

func decodeOfficePicture(picture officeart.Picture) (localImage, error) {
	if len(picture.Vector) != 0 {
		return localImage{vector: picture.Vector}, nil
	}
	return decodeLocalImage(picture.Raster)
}

func decodeLocalImage(data []byte) (localImage, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return localImage{}, ErrInvalidOfficeImage
	}
	if cfg.Width > 16000 || cfg.Height > 16000 || cfg.Width > 16_000_000/cfg.Height {
		return localImage{}, ErrOfficeImageTooLarge
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return localImage{}, ErrInvalidOfficeImage
	}
	result := localImage{Image: img}
	if format == "png" && reusableRGBPNG(data) {
		result.png = data
	}
	return result, nil
}

// gopdf can embed the IDAT stream directly for a plain 8-bit RGB PNG.
// Its reader expects nonempty IDAT chunks and does not handle interlacing.
func reusableRGBPNG(data []byte) bool {
	const ihdrEnd = 33 // PNG signature and complete IHDR chunk.
	if len(data) < ihdrEnd || data[24] != 8 || data[25] != 2 || data[28] != 0 {
		return false
	}
	for chunks := data[ihdrEnd:]; len(chunks) >= 12; {
		if string(chunks[4:8]) == "IEND" {
			return true
		}
		n := binary.BigEndian.Uint32(chunks[:4])
		if n == 0 || n > uint32(len(chunks)-12) || string(chunks[4:8]) != "IDAT" {
			return false
		}
		chunks = chunks[12+int(n):]
	}
	return false
}

type vectorTemplate struct {
	id int
	// gofpdi keys stream imports by this pointer's address. Keep it live
	// for the layout so another page cannot reuse its cache key.
	source *io.ReadSeeker
}

func (l *layout) drawImage(img localImage, x, y float64, rect *gopdf.Rect) error {
	if err := l.ctx.Err(); err != nil {
		return err
	}
	if len(img.vector) != 0 {
		if l.vectorTemplates == nil {
			l.vectorTemplates = make(map[[32]byte]vectorTemplate)
		}
		key := sha256.Sum256(img.vector)
		template, ok := l.vectorTemplates[key]
		if !ok {
			if len(img.vector) > 128<<20-l.vectorBytes {
				return ErrOfficeTooLarge
			}
			var source io.ReadSeeker = bytes.NewReader(img.vector)
			template = vectorTemplate{id: l.pdf.ImportPageStream(&source, 1, "/MediaBox"), source: &source}
			l.vectorTemplates[key] = template
			l.vectorBytes += len(img.vector)
		}
		l.pdf.UseImportedTemplate(template.id, x, y, rect.W, rect.H)
		return nil
	}
	if img.png != nil {
		holder, err := gopdf.ImageHolderByBytes(img.png)
		if err != nil {
			return err
		}
		return l.pdf.ImageByHolder(holder, x, y, rect)
	}
	// Normalize JPEG pixels to 8-bit RGB for gopdf's PNG image path.
	switch img.Image.(type) {
	case *image.YCbCr, *image.CMYK:
		rgb := image.NewRGBA(img.Bounds())
		draw.Draw(rgb, rgb.Bounds(), img.Image, img.Bounds().Min, draw.Src)
		img.Image = rgb
	}
	return l.pdf.ImageFrom(img.Image, x, y, rect)
}

func (l *layout) write(dst io.Writer) error {
	if l.pdf.GetNumberOfPages() == 0 {
		if err := l.page(); err != nil {
			return err
		}
	}
	if len(l.wordBackgrounds) > 0 {
		return l.writeWordBackgrounds(dst)
	}
	_, err := l.pdf.WriteTo(contextWriter{l.ctx, dst})
	return err
}
