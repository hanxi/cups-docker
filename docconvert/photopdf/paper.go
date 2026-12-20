package photopdf

import "github.com/phpdave11/gofpdf"

// StandardPaper returns the stock paper name and physical dimensions in millimeters.
func StandardPaper(size string) (string, gofpdf.SizeType) {
	// Match gofpdf's standard page boxes, expressed in millimeters.
	const pointInMM = 25.4 / 72
	switch size {
	case "A5":
		return "A5", gofpdf.SizeType{Wd: 420.94 * pointInMM, Ht: 595.28 * pointInMM}
	case "A3":
		return "A3", gofpdf.SizeType{Wd: 841.89 * pointInMM, Ht: 1190.55 * pointInMM}
	case "A2":
		return "A2", gofpdf.SizeType{Wd: 1190.55 * pointInMM, Ht: 1683.78 * pointInMM}
	case "A1":
		return "A1", gofpdf.SizeType{Wd: 1683.78 * pointInMM, Ht: 2383.94 * pointInMM}
	case "Letter":
		return "Letter", gofpdf.SizeType{Wd: 612 * pointInMM, Ht: 792 * pointInMM}
	case "Legal":
		return "Legal", gofpdf.SizeType{Wd: 612 * pointInMM, Ht: 1008 * pointInMM}
	case "5inch":
		// 89×127 mm
		return "", gofpdf.SizeType{Wd: 89, Ht: 127}
	case "6inch":
		// 102×152 mm
		return "", gofpdf.SizeType{Wd: 102, Ht: 152}
	case "7inch":
		// 127×178 mm
		return "", gofpdf.SizeType{Wd: 127, Ht: 178}
	case "8inch":
		// 152×203 mm
		return "", gofpdf.SizeType{Wd: 152, Ht: 203}
	case "10inch":
		// 203×254 mm
		return "", gofpdf.SizeType{Wd: 203, Ht: 254}
	default:
		// 默认使用 A4
		return "A4", gofpdf.SizeType{Wd: 595.28 * pointInMM, Ht: 841.89 * pointInMM}
	}
}
