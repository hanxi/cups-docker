package main

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/hanxi/cups-web/docconvert/photopdf"
)

// 每张图片的编码大小上限（十进制 800KB），不是 PDF 或打印机内存上限。
const imageCompressionMaxBytes = photopdf.MaxEncodedBytes

// compressImageIfNeeded 在旋转/反色之后执行，避免后续 JPEG 重编码突破上限。
// 先降低质量，仍超限时缩小尺寸；任何失败都返回错误，不静默发送超限图片。
func compressImageIfNeeded(inputPath, tmpDir string) (string, image.Config, error) {
	f, err := os.Open(inputPath)
	if err != nil {
		return "", image.Config{}, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return "", image.Config{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", image.Config{}, errors.New("invalid image dimensions")
	}
	info, err := f.Stat()
	if err != nil {
		return "", image.Config{}, err
	}
	if !photopdf.NeedsCompression(info.Size(), cfg) {
		return inputPath, cfg, nil
	}
	if _, err := f.Seek(0, 0); err != nil {
		return "", image.Config{}, err
	}
	encoded, cfg, err := photopdf.Compress(f, cfg)
	if err != nil {
		return "", image.Config{}, err
	}
	seq := atomic.AddUint64(&downscaleSeq, 1)
	outPath := filepath.Join(tmpDir, "compressed_"+itoa(int(seq))+".jpg")
	if err := os.WriteFile(outPath, encoded, 0600); err != nil {
		_ = os.Remove(outPath)
		return "", image.Config{}, err
	}
	return outPath, cfg, nil
}
