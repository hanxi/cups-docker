package docconvert

import (
	"bytes"
	"fmt"
	"io"
	"sort"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func (l *layout) queueWordBackground(image wordFloatingImage) {
	if l.wordBackgrounds == nil {
		l.wordBackgrounds = make(map[int][]wordFloatingImage)
	}
	page := l.pdf.GetNumberOfPages()
	l.wordBackgrounds[page] = append(l.wordBackgrounds[page], image)
}

// Drawing positions are only known once their anchors paginate. Render each
// background as a vector PDF form and paint it before the original page stream.
func (l *layout) writeWordBackgrounds(dst io.Writer) error {
	var body bytes.Buffer
	if _, err := l.pdf.WriteTo(contextWriter{l.ctx, &body}); err != nil {
		return err
	}
	conf := impositionConfig()
	document, err := api.ReadAndValidate(l.ctx, bytes.NewReader(body.Bytes()), conf)
	if err != nil {
		return err
	}
	artwork, err := newOfficeLayout(l.ctx, l.warnings, l.font)
	if err != nil {
		return err
	}
	artwork.fontData = l.fontData
	targets := make([]int, 0, len(l.wordBackgrounds))
	for number := 1; number <= document.PageCount; number++ {
		images := l.wordBackgrounds[number]
		if len(images) == 0 {
			continue
		}
		_, _, attrs, err := document.PageDict(l.ctx, number, false)
		if err != nil {
			return err
		}
		if attrs.MediaBox == nil {
			return fmt.Errorf("Word page %d has no media box", number)
		}
		artwork.width, artwork.height = attrs.MediaBox.Width(), attrs.MediaBox.Height()
		if err := artwork.page(); err != nil {
			return err
		}
		sort.SliceStable(images, func(i, j int) bool {
			a, b := images[i].picture, images[j].picture
			if a.Header != b.Header {
				return a.Header
			}
			return a.Order < b.Order
		})
		for _, image := range images {
			if err := artwork.drawWordFloatingPicture(image); err != nil {
				return fmt.Errorf("Word page %d background: %w", number, err)
			}
		}
		targets = append(targets, number)
	}
	var background bytes.Buffer
	if err := artwork.write(&background); err != nil {
		return err
	}
	sources, err := loadImpositionSources(l.ctx, document, []io.ReadSeeker{bytes.NewReader(background.Bytes())}, conf)
	if err != nil {
		return err
	}
	for index, number := range targets {
		form, err := sources[0].form(l.ctx, document, index+1)
		if err != nil {
			return fmt.Errorf("Word page %d background: %w", number, err)
		}
		page, _, attrs, err := document.PageDict(l.ctx, number, false)
		if err != nil {
			return err
		}
		if err := prependWordBackground(document, page, attrs.Resources, form.ref); err != nil {
			return fmt.Errorf("Word page %d background: %w", number, err)
		}
	}
	return api.WriteContext(l.ctx, document, contextWriter{l.ctx, dst})
}

func prependWordBackground(document *model.Context, page, inherited types.Dict, form types.IndirectRef) error {
	resources := types.NewDict()
	for key, value := range inherited {
		resources[key] = value
	}
	xobjects, err := document.DereferenceDict(resources["XObject"])
	if err != nil {
		return err
	}
	// Resources can be shared by pages. Only update this page's copy.
	objects := types.NewDict()
	for key, value := range xobjects {
		objects[key] = value
	}
	name := "WordBackground"
	for n := 1; objects[name] != nil; n++ {
		name = fmt.Sprintf("WordBackground%d", n)
	}
	objects[name] = form
	resources["XObject"] = objects
	page.Update("Resources", resources)
	return wrapPDFContentWithSuffix(document, page, page["Contents"], "q /"+name+" Do Q\n", "")
}
