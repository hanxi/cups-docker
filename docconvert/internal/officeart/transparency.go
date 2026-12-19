package officeart

import (
	"bytes"
	"fmt"
)

// MaskedVectorPage applies a grayscale luminosity mask to a vector group.
// Both groups use the same operators with separately supplied resources.
// Extra indirect objects begin at object 8.
func MaskedVectorPage(width, height float64, content *bytes.Buffer, colorResources, maskResources string, extraObjects ...string) []byte {
	form := func(space, resources string) string {
		return fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 %.8f %.8f] /Group << /S /Transparency /I true /CS /%s >> /Resources << %s >> /Length %d >>\nstream\n%sendstream",
			width, height, space, resources, content.Len(), content.Bytes())
	}
	const resources = "/ExtGState << /Opacity 7 0 R >> /XObject << /Color 5 0 R >>"
	const opacity = "<< /Type /ExtGState /SMask << /S /Luminosity /G 6 0 R /BC [0] >> >>"
	page := bytes.NewBufferString("q /Opacity gs /Color Do Q\n")
	return drawingPage(width, height, page, resources, nil,
		append([]string{form("DeviceRGB", colorResources), form("DeviceGray", maskResources), opacity}, extraObjects...)...)
}

// VectorPageWithOpacity applies alpha once to an isolated vector form, so
// overlapping fill and stroke of a silhouette do not compound its opacity.
func VectorPageWithOpacity(width, height, opacity float64, content *bytes.Buffer) []byte {
	if opacity == 1 {
		return VectorPage(width, height, content)
	}
	form := fmt.Sprintf("<< /Type /XObject /Subtype /Form /BBox [0 0 %.8f %.8f] /Group << /S /Transparency /I true /CS /DeviceRGB >> /Resources << >> /Length %d >>\nstream\n%sendstream",
		width, height, content.Len(), content.Bytes())
	state := fmt.Sprintf("<< /Type /ExtGState /ca %.8f /CA %.8f >>", opacity, opacity)
	page := bytes.NewBufferString("q /Opacity gs /Drawing Do Q\n")
	return drawingPage(width, height, page, "/ExtGState << /Opacity 6 0 R >> /XObject << /Drawing 5 0 R >>", nil, form, state)
}
