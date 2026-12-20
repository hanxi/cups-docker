package legacyppt

import (
	"bytes"
	"os"
	"testing"
)

func TestWindowsPowerPoint4KeepsMetafilesOnSlidesAndMaster(t *testing.T) {
	data, err := os.ReadFile("../../testdata/legacy/PowerPoint4.pp40.ppt")
	if err != nil {
		t.Fatal(err)
	}
	slides, err := Read(t.Context(), data)
	if err != nil {
		t.Fatal(err)
	}
	if len(slides) != 87 {
		t.Fatalf("got %d slides, want 87", len(slides))
	}
	for _, set := range []struct {
		name     string
		elements []Element
		top      []float64
		height   []float64
	}{
		{"first slide", slides[0].Elements, []float64{0, 138}, []float64{31.75, 142.75}},
		{"master", slides[1].MasterElements, []float64{0}, []float64{69}},
	} {
		t.Run(set.name, func(t *testing.T) {
			var images []Element
			for _, element := range set.elements {
				if !element.Image.Empty() {
					images = append(images, element)
				}
			}
			if len(images) != len(set.top) {
				t.Fatalf("got %d metafiles, want %d", len(images), len(set.top))
			}
			for i, image := range images {
				if !bytes.HasPrefix(image.Image.Vector, []byte("%PDF")) || len(image.Image.Raster) != 0 {
					t.Fatalf("frame %d did not produce a PDF drawing", i)
				}
				if image.Width != 721 || image.Height != set.height[i] || image.Transform.X != 0 || image.Transform.Y != set.top[i] {
					t.Errorf("frame %d: (%.3f, %.3f) %.3f × %.3f", i, image.Transform.X, image.Transform.Y, image.Width, image.Height)
				}
			}
		})
	}
}
