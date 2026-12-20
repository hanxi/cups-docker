package photopdf

import "image"

// InvertRGBA inverts the color channels while preserving the alpha channel.
func InvertRGBA(img *image.RGBA) {
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = 255 - pix[i]
		pix[i+1] = 255 - pix[i+1]
		pix[i+2] = 255 - pix[i+2]
	}
}
