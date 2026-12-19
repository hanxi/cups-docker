package legacydoc

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/HoLu-Labs/fuzzy_dirstat/pagination/cfb"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

var ErrUnsupportedLayout = errors.New("unsupported legacy Word print feature")

type Block struct {
	Text                    string
	Floating                []FloatingPicture
	Notes                   []NoteRef
	Alignment               string
	AfterSpacing            float64
	LineSpacing             LineSpacing
	PageBreakBefore         bool
	ColumnBreak             bool
	Cells                   [][]Block
	CellEdges               []int
	Image                   officeart.Picture
	ImageWidth, ImageHeight float64
	ImageStyle              PictureStyle
}

// Each table level has its own row and current cell. A row at the next
// level is appended to the parent cell in source order.
type wordTableLevel struct {
	cells   [][]Block
	content []Block
}

// Read returns the printable sections of a binary Word document.
func Read(ctx context.Context, data []byte) ([]Section, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	container, err := cfb.Open(data)
	if err != nil {
		return nil, err
	}
	doc, err := parse(ctx, container, 64<<20)
	if err != nil {
		return nil, err
	}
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
	var tables []wordTableLevel
	appendCellParagraph := func(level *wordTableLevel) {
		level.content = append(level.content, Block{Text: text.String(), Alignment: props.alignment,
			AfterSpacing: float64(props.spacing.after) / 20, LineSpacing: props.spacing.line})
		text.Reset()
	}
	closeCell := func(level *wordTableLevel) error {
		if len(level.cells) >= 63 {
			return fmt.Errorf("%w: Word table row exceeds 63 cells", ErrUnsupportedLayout)
		}
		if text.Len() != 0 || len(level.content) == 0 {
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
	appendParagraph := func() {
		result = append(result, Block{Text: text.String(), Floating: floating, Notes: notes, Alignment: props.alignment,
			AfterSpacing: float64(props.spacing.after) / 20, LineSpacing: props.spacing.line, PageBreakBefore: pageBreak})
		text.Reset()
		notes = nil
		floating = nil
		pageBreak = false
		paragraphStart = true
		paragraphHasPicture = false
	}
	for i := start; i < end; i++ {
		ch := d.text[i]
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if paragraphStart {
			props, _ = d.paraPropsAt(i)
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
			pageBreak = pageBreak || props.pageBreakBefore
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
				marker := rune(0)
				if header && skipped == 1 {
					var err error
					marker, err = pageField(d.text[field.codeStart:i])
					if err != nil {
						return nil, err
					}
				}
				if marker != 0 {
					text.WriteRune(marker) // Keep suppressing the cached result.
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
				if text.Len() > 0 {
					appendCellParagraph(level)
				}
				level.content = append(level.content, image)
				continue
			}
			if text.Len() != 0 || len(notes) != 0 {
				appendParagraph()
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
			if !columns || len(tables) != 0 {
				return nil, fmt.Errorf("%w: column break outside the body of a multicolumn section", ErrUnsupportedLayout)
			}
			if text.Len() > 0 || len(notes) > 0 || len(floating) > 0 || pageBreak {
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
			} else if paragraphHasPicture && text.Len() == 0 && len(notes) == 0 {
				paragraphStart = true
				paragraphHasPicture = false
			} else {
				appendParagraph()
			}
		case '\v':
			text.WriteByte('\n')
		case '\f':
			if len(tables) != 0 {
				return nil, ErrUnsupportedLayout
			}
			if text.Len() > 0 || len(notes) != 0 || len(floating) != 0 || pageBreak {
				appendParagraph()
			}
			pageBreak = true
			paragraphStart = true
		case '\t':
			text.WriteString("    ")
		default:
			if ch >= 0x20 {
				text.WriteRune(ch)
			}
		}
	}
	for _, level := range tables {
		if len(level.cells) != 0 || len(level.content) != 0 || text.Len() != 0 {
			return nil, fmt.Errorf("%w: unfinished Word table at the end of the story", ErrUnsupportedLayout)
		}
	}
	if text.Len() > 0 || len(notes) != 0 || len(floating) != 0 || pageBreak {
		appendParagraph()
	}
	return result, nil
}
