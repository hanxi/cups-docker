package legacydoc

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

var ErrUnsupportedLayout = errors.New("unsupported legacy Word print feature")

type Block struct {
	Text                     string
	Floating                 []FloatingPicture
	Notes                    []NoteRef
	Alignment                string
	BeforeSpacing            float64
	AfterSpacing             float64
	SeparateParagraphSpacing bool
	FontSize                 float64
	FontSizes                []FontSizeRun
	Tabs                     []TabStop
	DefaultTab               float64 // Points between automatic tab stops.
	LeftIndent, FirstIndent  float64 // Points from the left margin.
	RightIndent              float64 // Points from the right margin.
	TopRule, BottomRule      ParagraphRule
	LineSpacing              LineSpacing
	SingleLineHeightScale    float64 // Zero when the source font metrics are unavailable.
	PageBreakBefore          bool
	KeepLines                bool
	KeepWithNext             bool
	WidowControl             bool
	ColumnBreak              bool
	Cells                    [][]Block
	CellEdges                []int
	Image                    officeart.Picture
	ImageWidth, ImageHeight  float64
	ImageStyle               PictureStyle
}

// LineHeight computes the advance at a resolved line size using the source's
// single-line metrics when both the face and its script are known.
func (b Block) LineHeight(size, fallback float64) float64 {
	scale := b.SingleLineHeightScale
	if scale == 0 {
		scale = fallback
	}
	return b.LineSpacing.Height(size, size*scale)
}

// FontSizeRun ends at a UTF-8 byte offset in Block.Text. Zero size and
// DefaultFont use the layout's defaults for the story.
type FontSizeRun struct {
	End              int
	Size             float64
	Face             FontFace
	Foreground       color.NRGBA // Unset uses the default text color.
	IgnoreLineHeight bool
}

// Each table level has its own row and current cell. A row at the next
// level is appended to the parent cell in source order.
type wordTableLevel struct {
	cells   [][]Block
	content []Block
}

// Read returns the printable sections of a binary Word document.
func Read(ctx context.Context, data []byte) ([]Section, error) {
	return ReadNamed(ctx, data, "")
}

// ReadNamed refreshes base-name FILENAME fields for a named input.
func ReadNamed(ctx context.Context, data []byte, filename string) ([]Section, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) >= 2 {
		switch binary.LittleEndian.Uint16(data) {
		case flatWord1Signature, flatWord2Signature:
			return readFlatWord(ctx, data, filename)
		}
	}
	container, err := cfb.Open(data)
	if err != nil {
		return nil, err
	}
	doc, err := parse(ctx, container, 64<<20)
	if err != nil {
		return nil, err
	}
	doc.filename = printableFileBase(filename)
	ranges := doc.sections
	if len(ranges) == 0 {
		ranges = []sectionRange{{end: doc.ccpText, page: defaultSection()}}
	}
	if err := doc.readNotes(ctx, ranges); err != nil {
		return nil, err
	}
	sections := make([]Section, 0, len(ranges))
	skipLeading := false
	for i, span := range ranges {
		end := span.end
		if i+1 < len(ranges) {
			next := ranges[i+1].page
			// Some LibreOffice exports duplicate the section at CP zero.
			// Read its header slots before discarding the empty body.
			if i == 0 && end == 0 && len(span.page.Columns) > 1 && next.Break == 0 &&
				slices.Equal(span.page.Columns, next.Columns) {
				sections = append(sections, span.page)
				skipLeading = true
				continue
			}
			if end <= span.start || doc.text[end-1] != '\f' {
				return nil, ErrUnsupportedLayout
			}
			end-- // a section break is handled using the next section's properties
		}
		blocks, err := doc.paragraphs(ctx, span.start, end, false, len(span.page.Columns) > 1)
		if err != nil {
			return nil, err
		}
		page := span.page
		page.Blocks = blocks
		// DopBase.copts60, fNoColumnBalance.
		page.NoColumnBalance = len(doc.noteDop) > 8 && doc.noteDop[8]&0x20 != 0
		sections = append(sections, page)
	}
	if err := doc.readHeaders(ctx, sections); err != nil {
		return nil, err
	}
	if skipLeading {
		sections = sections[1:]
	}
	return sections, nil
}

func (d *document) paragraphs(ctx context.Context, start, end int, header, columns bool) ([]Block, error) {
	// Dop2000.Copts supersedes the older additive paragraph spacing.
	// Its second DWORD includes fDontUseHTMLParagraphAutoSpacing.
	separateSpacing := len(d.noteDop) < 516 || d.noteDop[512]&4 != 0
	defaultTab := 36.0
	tabOffset := 10
	if d.flatWord1 {
		tabOffset = 24
	}
	if len(d.noteDop) >= tabOffset+2 {
		if twips := binary.LittleEndian.Uint16(d.noteDop[tabOffset:]); twips > 0 {
			defaultTab = float64(twips) / 20
		}
	}
	preserveTabs := header || d.flatParagraphStyles != nil
	var result []Block
	var text strings.Builder
	var notes []NoteRef
	var floating []FloatingPicture
	type fieldState struct {
		codeStart   int
		instruction bool
		hasResult   bool
	}
	var fields []fieldState
	skipped := 0
	pageBreak := false
	paragraphStart := true
	paragraphHasPicture := false
	var props paraProps
	var marker string
	var listLevel wordListLevel
	var tables []wordTableLevel
	var sizes []FontSizeRun
	var character wordCharacterProperties
	var endOfRun int
	var singleLineScale float64
	var face FontFace
	var runSeen bool
	cp := start
	resolveCharacter := func(i int) (wordCharacterProperties, int) {
		font := props.font
		if font == 0 {
			font = d.defaultFont
		}
		return d.characterRunAt(i, wordCharacterProperties{size: props.fontSize, font: font, emphasis: props.emphasis, foreground: props.foreground})
	}
	appendRun := func(content string, size float64, face FontFace, foreground color.NRGBA, ignoreLineHeight bool) {
		text.WriteString(content)
		if n := len(sizes); n != 0 && sizes[n-1].Size == size && sizes[n-1].Face == face && sizes[n-1].Foreground == foreground && sizes[n-1].IgnoreLineHeight == ignoreLineHeight {
			sizes[n-1].End = text.Len()
		} else {
			sizes = append(sizes, FontSizeRun{End: text.Len(), Size: size, Face: face, Foreground: foreground, IgnoreLineHeight: ignoreLineHeight})
		}
	}
	putText := func(i int, content string) {
		if !runSeen || i >= endOfRun {
			character, endOfRun = resolveCharacter(i)
			face = d.characterFace(character)
			scale := d.fontLineHeightScale(character.font)
			if !runSeen {
				singleLineScale = scale
				runSeen = true
			} else if singleLineScale != scale {
				singleLineScale = -1
			}
		}
		appendRun(content, float64(character.size)/2, face, character.foreground, false)
	}
	takeText := func(block Block) Block {
		block.Text = text.String()
		block.LeftIndent = float64(props.leftIndent) / 20
		block.FirstIndent = float64(int(props.leftIndent)+int(props.firstLineIndent)) / 20
		block.RightIndent = float64(props.rightIndent) / 20
		block.TopRule, block.BottomRule = props.topRule, props.bottomRule
		if preserveTabs && strings.ContainsRune(block.Text, '\t') {
			block.Tabs, block.DefaultTab = props.tabs, defaultTab
		}
		block.SeparateParagraphSpacing = separateSpacing
		block.KeepLines = props.pagination.value&keepParagraphLines != 0
		block.KeepWithNext = props.pagination.value&keepWithFollowingParagraph != 0
		block.WidowControl = props.pagination.widowControl()
		block.FontSize = float64(props.fontSize) / 2
		if len(sizes) == 0 && d.text[cp] == '\r' {
			// The paragraph mark carries the font for a blank line.
			mark, _ := resolveCharacter(cp)
			singleLineScale = d.fontLineHeightScale(mark.font)
			if mark.size != 0 {
				block.FontSize = float64(mark.size) / 2
			}
		}
		if singleLineScale > 0 && strings.IndexFunc(block.Text, func(r rune) bool {
			return r > 127 && unicode.IsLetter(r) && !unicode.In(r, unicode.Latin)
		}) < 0 {
			block.SingleLineHeightScale = singleLineScale
		}
		singleLineScale, runSeen = 0, false
		switch len(sizes) {
		case 0:
		case 1:
			if !sizes[0].IgnoreLineHeight {
				block.FontSize = sizes[0].Size
			}
			if sizes[0].Face != DefaultFont || sizes[0].Foreground.A != 0 || sizes[0].IgnoreLineHeight ||
				block.LeftIndent != 0 || block.FirstIndent != 0 || block.RightIndent != 0 {
				block.FontSizes = sizes
				sizes = nil
			}
		default:
			block.FontSizes = sizes
			sizes = nil
		}
		if marker != "" {
			d.applyListMarker(&block, marker, listLevel, props, defaultTab)
			marker = ""
		}
		text.Reset()
		sizes = sizes[:0]
		return block
	}
	appendCellParagraph := func(level *wordTableLevel) {
		level.content = append(level.content, takeText(Block{Alignment: props.alignment,
			BeforeSpacing: float64(props.spacing.before) / 20,
			AfterSpacing:  float64(props.spacing.after) / 20, LineSpacing: props.spacing.line}))
	}
	closeCell := func(level *wordTableLevel) error {
		if len(level.cells) >= 63 {
			return fmt.Errorf("%w: Word table row exceeds 63 cells", ErrUnsupportedLayout)
		}
		if text.Len() != 0 || marker != "" || len(level.content) == 0 {
			appendCellParagraph(level)
		}
		level.cells = append(level.cells, level.content)
		level.content = nil
		return nil
	}
	closeRow := func(depth int) error {
		level := &tables[depth-1]
		if len(level.cells) == 0 || len(props.cellEdges) != len(level.cells)+1 || text.Len() != 0 || len(level.content) != 0 {
			return fmt.Errorf("%w: incomplete Word table row at depth %d", ErrUnsupportedLayout, depth)
		}
		row := Block{Cells: level.cells, CellEdges: props.cellEdges}
		if depth == 1 {
			row.PageBreakBefore = pageBreak
			result = append(result, row)
			pageBreak = false
		} else {
			parent := &tables[depth-2]
			parent.content = append(parent.content, row)
		}
		level.cells = nil
		return nil
	}
	lastParagraph := -1
	var previousRules paragraphRules
	word6Container := d.word6 && d.flatParagraphStyles == nil
	appendParagraph := func() {
		block := takeText(Block{Floating: floating, Notes: notes, Alignment: props.alignment,
			BeforeSpacing: float64(props.spacing.before) / 20,
			AfterSpacing:  float64(props.spacing.after) / 20, LineSpacing: props.spacing.line, PageBreakBefore: pageBreak})
		if word6Container && lastParagraph >= 0 && lastParagraph == len(result)-1 && !block.PageBreakBefore &&
			props.paragraphRules.continues(previousRules) {
			previous := &result[lastParagraph]
			if !previous.ColumnBreak && previous.LeftIndent == block.LeftIndent && previous.RightIndent == block.RightIndent {
				// Consecutive paragraphs in the same border share only the outer lines.
				previous.BottomRule, block.TopRule = ParagraphRule{}, ParagraphRule{}
			}
		}
		lastParagraph, previousRules = len(result), props.paragraphRules
		result = append(result, block)
		notes = nil
		floating = nil
		pageBreak = false
		paragraphStart = true
		paragraphHasPicture = false
	}
	for i := start; i < end; i++ {
		cp = i
		ch := d.text[i]
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if d.flatParagraphStyles != nil && ch == '\n' && i > start && d.text[i-1] == '\r' {
			continue // Word 1/2 encodes one paragraph mark as CRLF.
		}
		if paragraphStart {
			var err error
			props, err = d.paraPropsAt(i)
			if err != nil {
				return nil, fmt.Errorf("Word paragraph at CP %d: %w", i, err)
			}
			if !header && i < d.ccpText && !props.rowEnd && !props.innerRowEnd {
				marker, listLevel, err = d.listMarker(props.list)
				if err != nil {
					return nil, fmt.Errorf("Word paragraph at CP %d: %w", i, err)
				}
			}
			endOfRun = i
			if props.tableDepth == 0 && (props.inTable || props.rowEnd) {
				props.tableDepth = 1
			}
			if props.tableDepth < 0 || props.tableDepth > 63 ||
				props.tableDepth < 2 && (props.innerCellEnd || props.innerRowEnd) {
				return nil, fmt.Errorf("%w: invalid Word table depth %d", ErrUnsupportedLayout, props.tableDepth)
			}
			depth := int(props.tableDepth)
			for len(tables) > depth {
				last := tables[len(tables)-1]
				if len(last.cells) != 0 || len(last.content) != 0 {
					return nil, fmt.Errorf("%w: unfinished Word table at depth %d", ErrUnsupportedLayout, len(tables))
				}
				tables = tables[:len(tables)-1]
			}
			for len(tables) < depth {
				tables = append(tables, wordTableLevel{})
			}
			pageBreak = pageBreak || props.pagination.value&startParagraphOnNewPage != 0
			paragraphStart = false
		}
		if note := d.notes[i]; note != nil {
			if skipped != 0 || len(tables) != 0 {
				return nil, fmt.Errorf("%w: note reference in a field instruction or table", ErrUnsupportedLayout)
			}
			notes = append(notes, NoteRef{Offset: text.Len(), Note: note})
			continue
		}
		switch ch {
		case 0x13:
			fields = append(fields, fieldState{codeStart: i + 1, instruction: true})
			skipped++
			continue
		case 0x14, 0x15:
			n := len(fields)
			if n == 0 {
				continue
			}
			field := &fields[n-1]
			if field.instruction && !field.hasResult {
				value := ""
				if skipped == 1 {
					var err error
					value, err = d.printableField(d.text[field.codeStart:i], header)
					if err != nil {
						return nil, err
					}
					if value == "" && ch == 0x15 && d.flatParagraphStyles != nil {
						chp, _ := resolveCharacter(i)
						symbol, size, ignoreHeight := flatWordSymbol(d.text[field.codeStart:i], d.fontName(chp.font))
						if symbol != 0 {
							if size == 0 {
								size = float64(chp.size) / 2
							}
							appendRun(string(symbol), size, DefaultFont, chp.foreground, ignoreHeight)
						}
					}
				}
				if value != "" {
					putText(i, value) // Keep suppressing the cached result.
				} else if ch == 0x14 {
					skipped--
					field.instruction = false
				}
			}
			field.hasResult = ch == 0x14
			if ch == 0x15 {
				if field.instruction {
					skipped--
				}
				fields = fields[:n-1]
			}
			continue
		}

		if skipped != 0 {
			continue
		}
		switch ch {
		case 0x01:
			if len(floating) != 0 {
				return nil, fmt.Errorf("%w: Word floating and inline pictures share a paragraph", ErrUnsupportedLayout)
			}
			img, err := d.pictureAt(i)
			if err != nil {
				return nil, fmt.Errorf("Word inline picture at CP %d: %w", i, err)
			}
			image := Block{Image: img.data, ImageWidth: img.width, ImageHeight: img.height, ImageStyle: img.style, Alignment: props.alignment}
			if len(tables) != 0 {
				level := &tables[len(tables)-1]
				if text.Len() > 0 || marker != "" {
					appendCellParagraph(level)
				}
				level.content = append(level.content, image)
				continue
			}
			if text.Len() != 0 || marker != "" || len(notes) != 0 {
				numbered := marker != ""
				appendParagraph()
				if numbered {
					paragraphStart = false // The next run is still part of the numbered paragraph.
				}
			}
			image.PageBreakBefore = pageBreak
			result = append(result, image)
			pageBreak = false
			paragraphHasPicture = true

		case 0x08:
			picture, ok := d.floating[i]
			if !ok || picture.Header != header || len(tables) != 0 || paragraphHasPicture {
				return nil, fmt.Errorf("%w: Word floating drawing at CP %d", ErrUnsupportedLayout, i)
			}
			floating = append(floating, picture)
		case 0x0e:
			if len(tables) != 0 {
				putText(i, "\n")
				continue
			}
			if !columns {
				if text.Len() > 0 || marker != "" || len(notes) > 0 || len(floating) > 0 || pageBreak {
					appendParagraph()
				}
				pageBreak = true
				paragraphStart = true
				continue
			}
			if text.Len() > 0 || marker != "" || len(notes) > 0 || len(floating) > 0 || pageBreak {
				appendParagraph()
			}
			result = append(result, Block{ColumnBreak: true})
			paragraphStart = true
		case 0x07:
			if len(tables) != 1 {
				return nil, fmt.Errorf("%w: Word cell marker at depth %d", ErrUnsupportedLayout, len(tables))
			}
			if props.rowEnd {
				if err := closeRow(1); err != nil {
					return nil, err
				}
			} else {
				if err := closeCell(&tables[0]); err != nil {
					return nil, err
				}
			}
			paragraphStart = true
		case '\r':
			if depth := len(tables); depth != 0 {
				level := &tables[depth-1]
				switch {
				case props.innerRowEnd:
					if err := closeRow(depth); err != nil {
						return nil, err
					}
				case props.innerCellEnd:
					if err := closeCell(level); err != nil {
						return nil, err
					}
				default:
					appendCellParagraph(level)
				}
				paragraphStart = true
			} else if paragraphHasPicture && text.Len() == 0 && marker == "" && len(notes) == 0 {
				paragraphStart = true
				paragraphHasPicture = false
			} else {
				appendParagraph()
			}
		case '\v':
			putText(i, "\n")
		case '\f':
			if len(tables) != 0 {
				return nil, ErrUnsupportedLayout
			}
			if text.Len() > 0 || marker != "" || len(notes) != 0 || len(floating) != 0 || pageBreak {
				appendParagraph()
			}
			pageBreak = true
			paragraphStart = true
		case '\t':
			if preserveTabs {
				putText(i, "\t")
			} else {
				putText(i, "    ")
			}
		default:
			if ch >= 0x20 {
				putText(i, string(ch))
			}
		}
	}
	for _, level := range tables {
		if len(level.cells) != 0 || len(level.content) != 0 || text.Len() != 0 {
			return nil, fmt.Errorf("%w: unfinished Word table at the end of the story", ErrUnsupportedLayout)
		}
	}
	if text.Len() > 0 || marker != "" || len(notes) != 0 || len(floating) != 0 || pageBreak {
		appendParagraph()
	}
	return result, nil
}

func printableFileBase(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

func (d *document) printableField(code []rune, header bool) (string, error) {
	if d.filename != "" {
		fields := strings.Fields(string(code))
		if len(fields) > 0 && strings.EqualFold(fields[0], "FILENAME") {
			for mods := fields[1:]; len(mods) > 0; mods = mods[2:] {
				if len(mods) < 2 || mods[0] != "\\*" ||
					!strings.EqualFold(mods[1], "MERGEFORMAT") && !strings.EqualFold(mods[1], "CHARFORMAT") {
					return "", nil // Keep cached values for other switches, including full paths.
				}
			}
			return d.filename, nil
		}
	}
	if header {
		marker, err := pageField(code)
		if marker != 0 {
			return string(marker), err
		}
		return "", err
	}
	return "", nil
}
