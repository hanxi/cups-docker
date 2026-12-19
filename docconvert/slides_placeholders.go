package docconvert

import (
	"archive/zip"
	"context"
)

type pptParagraphStyle struct {
	Level     int         `xml:"lvl,attr"`
	Alignment string      `xml:"algn,attr"`
	Left      *int64      `xml:"marL,attr"`
	Right     *int64      `xml:"marR,attr"`
	Indent    *int64      `xml:"indent,attr"`
	Default   pptRunStyle `xml:"defRPr"`
	Bullet    *struct {
		Char string `xml:"char,attr"`
	} `xml:"buChar"`
	NoBullet      *struct{}          `xml:"buNone"`
	Numbered      *pptNumberedBullet `xml:"buAutoNum"`
	PictureBullet *pptPictureBullet  `xml:"buBlip"`
	SizePercent   *struct {
		Value string `xml:"val,attr"`
	} `xml:"buSzPct"`
	SizePoints *struct {
		Value int `xml:"val,attr"`
	} `xml:"buSzPts"`
	SizeText   *struct{} `xml:"buSzTx"`
	BulletFont *struct {
		Typeface string `xml:"typeface,attr"`
	} `xml:"buFont"`
	BulletFontText *struct{} `xml:"buFontTx"`
}

func (style pptParagraphStyle) hasBulletChoice() bool {
	return style.Bullet != nil || style.NoBullet != nil || style.Numbered != nil || style.PictureBullet != nil
}

// inherit fills individual properties so a higher-priority paragraph can
// change its indentation or text style independently of the bullet choice.
func (style *pptParagraphStyle) inherit(base pptParagraphStyle) {
	if !style.hasBulletChoice() {
		style.Bullet, style.NoBullet = base.Bullet, base.NoBullet
		style.Numbered, style.PictureBullet = base.Numbered, base.PictureBullet
	}
	if style.SizePoints == nil && style.SizePercent == nil && style.SizeText == nil {
		style.SizePoints, style.SizePercent, style.SizeText = base.SizePoints, base.SizePercent, base.SizeText
	}
	if style.BulletFont == nil && style.BulletFontText == nil {
		style.BulletFont, style.BulletFontText = base.BulletFont, base.BulletFontText
	}
	if style.Alignment == "" {
		style.Alignment = base.Alignment
	}
	if style.Left == nil {
		style.Left = base.Left
	}
	if style.Right == nil {
		style.Right = base.Right
	}
	if style.Indent == nil {
		style.Indent = base.Indent
	}
	if style.Default.Size == 0 {
		style.Default.Size = base.Default.Size
	}
	if style.Default.Bold == nil {
		style.Default.Bold = base.Default.Bold
	}
	if style.Default.Italic == nil {
		style.Default.Italic = base.Default.Italic
	}
	if !style.Default.Fill.defined() {
		style.Default.Fill = base.Default.Fill
	}
}

type pptListStyle struct {
	Default pptParagraphStyle `xml:"defPPr"`
	First   pptParagraphStyle `xml:"lvl1pPr"`
	Second  pptParagraphStyle `xml:"lvl2pPr"`
	Third   pptParagraphStyle `xml:"lvl3pPr"`
	Fourth  pptParagraphStyle `xml:"lvl4pPr"`
	Fifth   pptParagraphStyle `xml:"lvl5pPr"`
	Sixth   pptParagraphStyle `xml:"lvl6pPr"`
	Seventh pptParagraphStyle `xml:"lvl7pPr"`
	Eighth  pptParagraphStyle `xml:"lvl8pPr"`
	Ninth   pptParagraphStyle `xml:"lvl9pPr"`
}

func (list *pptListStyle) paragraph(level int) pptParagraphStyle {
	levels := [...]pptParagraphStyle{list.First, list.Second, list.Third, list.Fourth,
		list.Fifth, list.Sixth, list.Seventh, list.Eighth, list.Ninth}
	style := levels[max(0, min(level, len(levels)-1))]
	style.inherit(list.Default)
	return style
}

type pptPlaceholder struct {
	Index uint32 `xml:"idx,attr"`
	Type  string `xml:"type,attr"`
}

func (placeholder *pptPlaceholder) masterType() string {
	switch placeholder.Type {
	case "title", "ctrTitle":
		return "title"
	case "dt", "hdr", "ftr", "sldNum":
		return placeholder.Type
	default:
		return "body"
	}
}

type pptPlaceholderShape struct {
	Placeholder *pptPlaceholder `xml:"nvSpPr>nvPr>ph"`
	Transform   *pptTransform   `xml:"spPr>xfrm"`
	ListStyle   pptListStyle    `xml:"txBody>lstStyle"`
}

type pptPlaceholderStyles struct {
	layout map[uint32]pptPlaceholderShape
	master map[string]pptPlaceholderShape
	title  pptListStyle
	body   pptListStyle
	other  pptListStyle
}

func loadPPTPlaceholderStyles(ctx context.Context, files map[string]*zip.File, slide map[string]packageTarget) (pptPlaceholderStyles, error) {
	var result pptPlaceholderStyles
	layoutName, err := pptRelationshipPart(slide, "slideLayout")
	if err != nil || layoutName == "" {
		return result, err
	}
	var layout struct {
		Shapes []pptPlaceholderShape `xml:"cSld>spTree>sp"`
	}
	if err := readPPTPart(ctx, files, layoutName, &layout); err != nil {
		return result, err
	}
	rels, err := packageRelationships(ctx, files, layoutName)
	if err != nil {
		return result, err
	}
	layoutPictureFiles := pptPictureFiles(files, rels)
	result.layout = make(map[uint32]pptPlaceholderShape)
	for _, shape := range layout.Shapes {
		if shape.Placeholder != nil {
			shape.ListStyle.bindPictures(layoutPictureFiles)
			result.layout[shape.Placeholder.Index] = shape
		}
	}
	masterName, err := pptRelationshipPart(rels, "slideMaster")
	if err != nil || masterName == "" {
		return result, err
	}
	var master struct {
		Shapes []pptPlaceholderShape `xml:"cSld>spTree>sp"`
		Title  pptListStyle          `xml:"txStyles>titleStyle"`
		Body   pptListStyle          `xml:"txStyles>bodyStyle"`
		Other  pptListStyle          `xml:"txStyles>otherStyle"`
	}
	if err := readPPTPart(ctx, files, masterName, &master); err != nil {
		return result, err
	}
	rels, err = packageRelationships(ctx, files, masterName)
	if err != nil {
		return result, err
	}
	masterPictureFiles := pptPictureFiles(files, rels)
	master.Title.bindPictures(masterPictureFiles)
	master.Body.bindPictures(masterPictureFiles)
	master.Other.bindPictures(masterPictureFiles)
	result.title, result.body, result.other = master.Title, master.Body, master.Other
	result.master = make(map[string]pptPlaceholderShape)
	for _, shape := range master.Shapes {
		if shape.Placeholder != nil {
			shape.ListStyle.bindPictures(masterPictureFiles)
			result.master[shape.Placeholder.masterType()] = shape
		}
	}
	return result, nil
}

func (styles *pptPlaceholderStyles) apply(shape *pptShape) bool {
	var layout, master pptPlaceholderShape
	var masterStyle pptListStyle
	styled := false
	if placeholder := shape.Placeholder; placeholder != nil {
		layout = styles.layout[placeholder.Index]
		if layout.Placeholder != nil {
			placeholder = layout.Placeholder
		}
		kind := placeholder.masterType()
		master = styles.master[kind]
		switch kind {
		case "title":
			masterStyle = styles.title
		case "body":
			masterStyle = styles.body
		default:
			masterStyle = styles.other
		}
		if shape.Transform == nil {
			shape.Transform = layout.Transform
			if shape.Transform == nil {
				shape.Transform = master.Transform
			}
		}
		styled = layout.Placeholder != nil || master.Placeholder != nil
	}
	for i := range shape.Lines {
		style := &shape.Lines[i].Style
		level := style.Level
		style.inherit(shape.ListStyle.paragraph(level))
		style.inherit(layout.ListStyle.paragraph(level))
		style.inherit(master.ListStyle.paragraph(level))
		style.inherit(masterStyle.paragraph(level))
		styled = styled || style.hasBulletChoice() || style.Left != nil || style.Right != nil || style.Indent != nil
	}
	return styled && len(shape.Lines) != 0
}
