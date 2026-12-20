package main

import (
	"errors"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"math"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/hanxi/cups-web/docconvert/photopdf"
	"github.com/phpdave11/gofpdf"
	"golang.org/x/image/draw"

	"cups-web/internal/ipp"
)

const pdfPageMarginMM = 10.0

// 显式图片压缩和证件拼版使用的尺寸/编码策略。
// 普通照片关闭压缩时不使用该尺寸上限；3000px 不代表 A4/A3 的 300ppi。
const (
	imageDownscaleMaxEdge = 3000
	imageDownscaleJPEGQ   = 85
)

// downscaleSeq 为每个下采样输出文件分配一个进程内单调递增序号，彻底规避同目录文件名碰撞。
// 使用 atomic 保证并发安全（不同请求可能并发处理）。
var downscaleSeq uint64

// downscaleImageIfNeeded 在必要时把图片下采样到长边 imageDownscaleMaxEdge 以内并以 JPEG 写出。
// 返回值：
//   - outPath：可供 gofpdf 读取的图片路径（当未缩放时为原 inputPath；已缩放时为 tmpDir 下的新 JPEG）
//   - cfg：最终用于布局计算的尺寸信息（Width/Height 已反映缩放结果）
//   - err：任何 I/O / 解码 / 编码错误
//
// 规则：
//  1. 只有长边严格大于阈值时才执行缩放；小图原样返回，避免二次有损编码。
//  2. 为了统一输出格式（减小 PDF 体积、避免 gofpdf 对 PNG 透明度的处理分支），缩放后一律编码为 JPEG。
//     JPEG 不支持透明通道，因此在绘制前先把目标画布整体填白，再把源图用 draw.Over 合成上去，
//     这样带 alpha 的 PNG 也能得到"白底 + 前景"的正确打印效果，而不是黑底。
//  3. 缩放算法使用 CatmullRom（质量 / 性能 折中），比 draw.ApproxBiLinear 锐利，比 draw.BiLinear 清晰。
func downscaleImageIfNeeded(inputPath string, tmpDir string) (string, image.Config, error) {
	// 先读尺寸，避免对小图做无谓的整图解码
	f, err := os.Open(inputPath)
	if err != nil {
		return "", image.Config{}, err
	}
	cfg, _, err := image.DecodeConfig(f)
	_ = f.Close()
	if err != nil {
		return "", image.Config{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", image.Config{}, errors.New("invalid image dimensions")
	}

	longEdge := cfg.Width
	if cfg.Height > longEdge {
		longEdge = cfg.Height
	}
	if longEdge <= imageDownscaleMaxEdge {
		// 尺寸够小，直接沿用原图，不做任何转码
		return inputPath, cfg, nil
	}

	// 需要缩放：先整图解码，再按比例缩到目标尺寸
	srcFile, err := os.Open(inputPath)
	if err != nil {
		return "", image.Config{}, err
	}
	srcImg, _, err := image.Decode(srcFile)
	_ = srcFile.Close()
	if err != nil {
		return "", image.Config{}, err
	}

	scale := float64(imageDownscaleMaxEdge) / float64(longEdge)
	dstW := int(math.Round(float64(cfg.Width) * scale))
	dstH := int(math.Round(float64(cfg.Height) * scale))
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}

	// 目标画布先整体填白：这样 PNG 透明区域在 JPEG 输出里会表现为白色，符合打印预期。
	dstImg := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	draw.Draw(dstImg, dstImg.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	// 再把缩放后的源图以 Over 模式叠加到白底上，透明像素透出白色
	draw.CatmullRom.Scale(dstImg, dstImg.Bounds(), srcImg, srcImg.Bounds(), draw.Over, nil)

	seq := atomic.AddUint64(&downscaleSeq, 1)
	outPath := filepath.Join(tmpDir, "downscaled_"+itoa(int(seq))+".jpg")
	outFile, err := os.Create(outPath)
	if err != nil {
		return "", image.Config{}, err
	}
	if err := jpeg.Encode(outFile, dstImg, &jpeg.Options{Quality: imageDownscaleJPEGQ}); err != nil {
		_ = outFile.Close()
		_ = os.Remove(outPath)
		return "", image.Config{}, err
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(outPath)
		return "", image.Config{}, err
	}

	log.Printf("downscaleImage: %s %dx%d -> %dx%d (jpeg q=%d)",
		filepath.Base(inputPath), cfg.Width, cfg.Height, dstW, dstH, imageDownscaleJPEGQ)

	// 返回更新后的尺寸，供上层布局计算使用
	newCfg := image.Config{Width: dstW, Height: dstH, ColorModel: cfg.ColorModel}
	return outPath, newCfg, nil
}

// applyImageTransforms 使用无损 PNG 保存显式像素变换，无变换时返回原文件。
// 照片排版的旋转由 PDF 矩阵承担，此处只为反色处理像素，不损失 JPEG 编码质量。
func applyImageTransforms(inputPath string, tmpDir string, quarters int, invert bool) (string, image.Config, error) {
	quarters = ((quarters % 4) + 4) % 4
	if quarters == 0 && !invert {
		f, err := os.Open(inputPath)
		if err != nil {
			return "", image.Config{}, err
		}
		cfg, _, err := image.DecodeConfig(f)
		_ = f.Close()
		return inputPath, cfg, err
	}

	srcFile, err := os.Open(inputPath)
	if err != nil {
		return "", image.Config{}, err
	}
	src, _, err := image.Decode(srcFile)
	_ = srcFile.Close()
	if err != nil {
		return "", image.Config{}, err
	}
	sb := src.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, sb.Dx(), sb.Dy()))
	draw.Draw(rgba, rgba.Bounds(), src, sb.Min, draw.Src)

	if invert {
		photopdf.InvertRGBA(rgba)
	}
	out := rgba
	if quarters != 0 {
		out = rotateRGBA(rgba, quarters)
	}

	ob := out.Bounds()
	seq := atomic.AddUint64(&downscaleSeq, 1)
	outPath := filepath.Join(tmpDir, "xform_"+itoa(int(seq))+".png")
	outFile, err := os.Create(outPath)
	if err != nil {
		return "", image.Config{}, err
	}
	if err := png.Encode(outFile, out); err != nil {
		_ = outFile.Close()
		_ = os.Remove(outPath)
		return "", image.Config{}, err
	}
	if err := outFile.Close(); err != nil {
		_ = os.Remove(outPath)
		return "", image.Config{}, err
	}
	return outPath, image.Config{Width: ob.Dx(), Height: ob.Dy()}, nil
}

// rotateRGBA 对 RGBA 图像做正交旋转（quarters 个 90°顺时针）。
// quarters: 1=90°CW, 2=180°, 3=270°CW(=90°CCW)。
// 用像素字节搬移实现，无插值、无损；90°/270° 时输出宽高互换。
func rotateRGBA(src *image.RGBA, quarters int) *image.RGBA {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	var dst *image.RGBA
	if quarters == 1 || quarters == 3 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	sstride := src.Stride
	dstride := dst.Stride
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch quarters {
			case 1: // 90° CW
				dx = h - 1 - y
				dy = x
			case 2: // 180°
				dx = w - 1 - x
				dy = h - 1 - y
			case 3: // 270° CW
				dx = y
				dy = w - 1 - x
			}
			si := y*sstride + x*4
			di := dy*dstride + dx*4
			dst.Pix[di] = src.Pix[si]
			dst.Pix[di+1] = src.Pix[si+1]
			dst.Pix[di+2] = src.Pix[si+2]
			dst.Pix[di+3] = src.Pix[si+3]
		}
	}
	return dst
}

// paperSizeToGofpdf 将纸张大小名称映射到 gofpdf 参数
// 返回：gofpdf 认识的标准名称（或空字符串表示自定义）、自定义尺寸（如果是自定义纸张）
func paperSizeToGofpdf(size string) (string, gofpdf.SizeType) {
	if w, h, ok := ipp.ParsePaperDimensions(size); ok {
		return "", gofpdf.SizeType{Wd: w, Ht: h}
	}
	return photopdf.StandardPaper(size)
}

// getOrientationCode 将方向字符串转换为 gofpdf 方向代码
func getOrientationCode(orientation string) string {
	if orientation == "landscape" {
		return "L"
	}
	// 默认纵向
	return "P"
}

type imagePDFOptions struct {
	PhotoDateWatermark bool
	PhotoDates         []string
	Borderless         bool
	PrintScaling       string
}

func convertImageToPDF(inputPath string, orientation string, paperSize string, invert bool, compress bool, options ...imagePDFOptions) (string, func(), error) {
	return convertImagePathsToPDF([]string{inputPath}, orientation, paperSize, nil, invert, 1, compress, options...)
}

// convertImagesMultiToPDF 将多张图片合并为单个 PDF。
// 每张图片占据一页,按等比例缩放居中绘制,页面大小与方向由 orientation / paperSize 决定。
// perPage 支持把多张图片排到同一页(issue #37,类 WinXP 打印图片向导):
//
//	1(默认) → 每张一页
//	2/4/6/9 → 每页对应张数,按行优先的等分网格居中
//
// 非法或 <=1 的 perPage 一律按 1 处理。
// 调用方负责在使用完输出 PDF 后调用返回的 cleanup 清理临时目录。
func convertImagesMultiToPDF(fileHeaders []*multipart.FileHeader, orientation string, paperSize string, rotations []int, invert bool, perPage int, compress bool, options ...imagePDFOptions) (string, func(), error) {
	if len(fileHeaders) == 0 {
		return "", nil, errors.New("no image files provided")
	}
	tmpDir, err := os.MkdirTemp("", "photo-inputs-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmpDir)
	paths := make([]string, 0, len(fileHeaders))
	for idx, fh := range fileHeaders {
		src, err := fh.Open()
		if err != nil {
			return "", nil, err
		}
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		path := filepath.Join(tmpDir, "img_"+itoa(idx)+ext)
		dst, err := os.Create(path)
		if err != nil {
			src.Close()
			return "", nil, err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr := dst.Close()
		src.Close()
		if copyErr != nil {
			return "", nil, copyErr
		}
		if closeErr != nil {
			return "", nil, closeErr
		}
		paths = append(paths, path)
	}
	return convertImagePathsToPDF(paths, orientation, paperSize, rotations, invert, perPage, compress, options...)
}

// Both preview and printing use original paths and the same photo layout.
func convertImagePathsToPDF(paths []string, orientation, paperSize string, rotations []int, invert bool, perPage int, compress bool, options ...imagePDFOptions) (string, func(), error) {
	var layout imagePDFOptions
	if len(options) > 0 {
		layout = options[0]
	}
	if len(paths) == 0 {
		return "", nil, errors.New("no image files provided")
	}
	tmpDir, err := os.MkdirTemp("", "convert-imgs-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(tmpDir) }
	size := portraitPhotoPaperSize(paperSize)
	doc, err := photopdf.New(photopdf.Options{
		WidthMM: size.Wd, HeightMM: size.Ht, Orientation: orientation, PerPage: perPage,
		Borderless: layout.Borderless, Fill: layout.PrintScaling == "fill", Font: printFontBytes(),
	})
	if err != nil {
		cleanup()
		return "", nil, err
	}
	for idx, path := range paths {
		date := resolvedPhotoDate(path, layout.PhotoDateWatermark, layout.PhotoDates, idx)
		finalPath, _, err := applyImageTransforms(path, tmpDir, 0, invert)
		if err == nil && compress {
			finalPath, _, err = compressImageIfNeeded(finalPath, tmpDir)
		}
		if err != nil {
			cleanup()
			return "", nil, err
		}
		rotation := 0
		if idx < len(rotations) {
			rotation = rotations[idx]
		}
		if err := addPhotoPath(doc, finalPath, rotation, date); err != nil {
			cleanup()
			return "", nil, err
		}
	}
	outPath := filepath.Join(tmpDir, "images.pdf")
	output, err := os.Create(outPath)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	if err := errors.Join(doc.Output(output), output.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return outPath, cleanup, nil
}

func addPhotoPath(doc *photopdf.Document, path string, rotation int, date string) error {
	input, err := os.Open(path)
	if err != nil {
		return err
	}
	defer input.Close()
	cfg, format, err := image.DecodeConfig(input)
	if err != nil {
		return err
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return doc.Add(input, cfg, format, rotation, date)
}

// itoa 是一个小助手，避免再引入 strconv 仅为了格式化索引
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
