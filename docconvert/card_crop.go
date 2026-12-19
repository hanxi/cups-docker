package docconvert

import (
	"image"
	"math"
)

// CardCropBounds detects the printable card area in an original photo.
func CardCropBounds(img image.Image) image.Rectangle {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w < 100 || h < 100 {
		return bounds
	}

	lum := make([][]uint8, h)
	for y := 0; y < h; y++ {
		lum[y] = make([]uint8, w)
		for x := 0; x < w; x++ {
			r, g, b, _ := img.At(x+bounds.Min.X, y+bounds.Min.Y).RGBA()
			lum[y][x] = uint8((r*299 + g*587 + b*114) / 1000 >> 8)
		}
	}

	rowSum := make([]float64, h)
	colSum := make([]float64, w)
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			gx := int(lum[y][x+1]) - int(lum[y][x-1])
			gy := int(lum[y+1][x]) - int(lum[y-1][x])
			mag := math.Sqrt(float64(gx*gx + gy*gy))
			rowSum[y] += mag
			colSum[x] += mag
		}
	}

	smoothK := max(w, h) / 40
	if smoothK < 3 {
		smoothK = 3
	}
	rowSmooth := smoothSlice(rowSum, smoothK)
	colSmooth := smoothSlice(colSum, smoothK)

	rowMax := sliceMax(rowSmooth)
	colMax := sliceMax(colSmooth)
	rowThresh := rowMax * 0.15
	colThresh := colMax * 0.15

	top, bottom := 0, h-1
	left, right := 0, w-1
	for top < h && rowSmooth[top] < rowThresh {
		top++
	}
	for bottom > 0 && rowSmooth[bottom] < rowThresh {
		bottom--
	}
	for left < w && colSmooth[left] < colThresh {
		left++
	}
	for right > 0 && colSmooth[right] < colThresh {
		right--
	}

	cropW := right - left
	cropH := bottom - top
	if cropW < w*3/10 || cropH < h*3/10 || cropW <= 0 || cropH <= 0 {
		return bounds
	}

	return image.Rect(left+bounds.Min.X, top+bounds.Min.Y, right+bounds.Min.X, bottom+bounds.Min.Y)
}

func smoothSlice(data []float64, k int) []float64 {
	n := len(data)
	out := make([]float64, n)
	half := k / 2
	for i := 0; i < n; i++ {
		sum := 0.0
		count := 0
		for j := i - half; j <= i+half; j++ {
			if j >= 0 && j < n {
				sum += data[j]
				count++
			}
		}
		out[i] = sum / float64(count)
	}
	return out
}

func sliceMax(data []float64) float64 {
	m := 0.0
	for _, v := range data {
		if v > m {
			m = v
		}
	}
	return m
}
