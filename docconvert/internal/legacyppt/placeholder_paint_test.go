package legacyppt

import (
	"os"
	"testing"
)

func TestSampleShowTextPlaceholdersHaveNoUnrequestedPaint(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/SampleShow.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	var placeholders int
	for _, slide := range slides {
		for _, shape := range slide.Elements {
			if shape.Text == "" {
				continue
			}
			placeholders++
			if shape.Style.Stroked || shape.Style.Filled {
				t.Errorf("slide %d placeholder %q has unrequested paint: %+v", slide.Number, shape.Text, shape.Style)
			}
		}
	}
	if len(slides) != 2 || placeholders != 4 {
		t.Errorf("got %d slides and %d placeholders, want 2 and 4", len(slides), placeholders)
	}
}

func TestShapePaintMasterUsesNearestDefinitionAndLocalOverrides(t *testing.T) {
	d := deck{masterShapes: map[int][]shape{
		1: {{shapeID: 20, masterID: 10, flags: flagHaveMaster, strokeDefined: true, style: ShapeStyle{Stroked: true}}},
		2: {{shapeID: 10, fillDefined: true, strokeDefined: true}},
	}}
	shapes := []shape{
		{flags: flagHaveMaster, masterID: 20, style: ShapeStyle{Filled: true}},
		{flags: flagHaveMaster, masterID: 20, fillDefined: true, strokeDefined: true, style: ShapeStyle{Filled: true}},
		{masterID: 20, style: ShapeStyle{Filled: true}},
	}
	if err := d.inheritShapePaint(t.Context(), []record{{offset: 1}, {offset: 2}}, shapes); err != nil {
		t.Fatal(err)
	}
	if shapes[0].style.Filled || !shapes[0].style.Stroked {
		t.Errorf("wrong inherited fill and line: %+v", shapes[0].style)
	}
	for _, s := range shapes[1:] {
		if !s.style.Filled || s.style.Stroked {
			t.Errorf("explicit or unlinked paint changed: %+v", s.style)
		}
	}
}
