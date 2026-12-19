package docconvert

import (
	_ "embed"
	"encoding/xml"
	"fmt"
	"strings"
	"sync"
)

// Adapted from the MIT-licensed pptx-ts table-style catalog captured from PowerPoint.
// https://github.com/shbernal/pptx-ts/blob/41dc7b2cecb104b2bed5fdd5c355d65d4e0b6a06/src/gen/pres/builtin-table-styles.ts
//
//go:embed assets/pptx-table-styles.xml
var pptTableStyleCatalog []byte

// Parse once on the first reference to a style missing from its presentation.
// Expanding the accent variants here keeps ordinary table rendering independent
// of the catalog and lets embedded styles and built-in styles use the same code.
var pptBuiltinTableStyles = sync.OnceValues(func() (map[string]*pptTableStyle, error) {
	var catalog struct {
		Families []struct {
			Index int    `xml:"index,attr"`
			Body  string `xml:",innerxml"`
		} `xml:"family"`
		Styles []struct {
			ID      string `xml:"id,attr"`
			Family  int    `xml:"family,attr"`
			Accent0 string `xml:"accent0,attr"`
			Accent1 string `xml:"accent1,attr"`
		} `xml:"style"`
	}
	if err := xml.Unmarshal(pptTableStyleCatalog, &catalog); err != nil {
		return nil, fmt.Errorf("load built-in PowerPoint table styles: %w", err)
	}
	families := make(map[int]string, len(catalog.Families))
	for _, family := range catalog.Families {
		families[family.Index] = family.Body
	}
	result := make(map[string]*pptTableStyle, len(catalog.Styles))
	for _, variant := range catalog.Styles {
		id := strings.ToUpper(variant.ID)
		body, found := families[variant.Family]
		if _, duplicate := result[id]; !found || id == "" || duplicate {
			return nil, fmt.Errorf("invalid built-in PowerPoint table style %q", variant.ID)
		}
		body = strings.NewReplacer("$0", variant.Accent0, "$1", variant.Accent1).Replace(body)
		style := &pptTableStyle{ID: id}
		if err := xml.Unmarshal([]byte(`<tblStyle xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">`+body+`</tblStyle>`), style); err != nil {
			return nil, fmt.Errorf("load built-in PowerPoint table style %q: %w", variant.ID, err)
		}
		result[id] = style
	}
	return result, nil
})
