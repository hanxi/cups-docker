package docconvert

import "testing"

func TestPPTXTableBuiltInCatalogAndStylePriority(t *testing.T) {
	const mediumAccent1 = "{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}"
	const mediumAccent3 = "{F5AB1C69-6EDB-4FF4-983F-18BD219EF322}"
	catalog, err := pptBuiltinTableStyles()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(catalog); got != 74 {
		t.Fatalf("catalog contains %d styles, want 74", got)
	}
	for _, sample := range []struct {
		id, accent string
	}{
		{mediumAccent1, "accent1"},
		{mediumAccent3, "accent3"},
	} {
		style, err := (pptTableStyleList{}).forTable(pptTableProperties{ID: sample.id})
		if err != nil || style == nil {
			t.Fatalf("could not resolve %s: %v", sample.id, err)
		}
		fill := style.FirstRow.Cell.Fill
		if fill == nil || fill.Solid == nil || fill.Solid.Scheme == nil || fill.Solid.Scheme.Value != sample.accent {
			t.Errorf("style %s did not apply header theme color %s", sample.id, sample.accent)
		}
	}

	embedded := pptTableStyle{ID: mediumAccent1}
	styles := pptTableStyleList{Styles: []pptTableStyle{embedded}}
	explicit := &pptTableStyle{}
	for _, sample := range []struct {
		props pptTableProperties
		want  *pptTableStyle
	}{
		{pptTableProperties{ID: mediumAccent1}, &styles.Styles[0]},
		{pptTableProperties{ID: mediumAccent1, Style: explicit}, explicit},
		{pptTableProperties{ID: "{00000000-0000-0000-0000-000000000000}"}, nil},
		{pptTableProperties{}, nil},
	} {
		if actual, err := styles.forTable(sample.props); err != nil || actual != sample.want {
			t.Errorf("unexpected result for %q: got %p, want %p, error %v", sample.props.ID, actual, sample.want, err)
		}
	}
}
