//go:build !web_lite

package main

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"cups-web/frontend"

	"github.com/hanxi/docconvert"
	"golang.org/x/image/font/sfnt"
)

// Share immutable metadata and the regular face until the administrator
// refreshes the font cache. Existing conversions keep their snapshot.
type nativeFontSet struct {
	fontCatalogs
	regular func() []byte
}

var nativeFonts *nativeFontSet
var printFontAssets fs.FS = frontend.FS

func currentFonts() *nativeFontSet {
	systemFontsMutex.Lock()
	defer systemFontsMutex.Unlock()
	if nativeFonts == nil {
		catalogs := newFontCatalogs(fontDir, systemFontDirectories())
		nativeFonts = &nativeFontSet{catalogs, sync.OnceValue(catalogs.printFont)}
	}
	return nativeFonts
}

func resetNativeFonts() { nativeFonts = nil }

func printFontBytes() []byte { return currentFonts().regular() }

func (fonts fontCatalogs) printFont() []byte {
	if path := os.Getenv("PRINT_FONT_PATH"); path != "" {
		if font := systemPrintFont(path); font != nil {
			return font
		}
		log.Print("PRINT_FONT_PATH is not a readable TrueType font, using embedded Noto Sans SC")
	} else {
		for _, catalog := range []func() nativeFontIndex{fonts.uploads, fonts.system} {
			if font := catalog().chineseFont(); font != nil {
				return font
			}
		}
	}
	font, err := readPrintFont(printFontAssets)
	if err != nil {
		panic("invalid embedded Noto Sans SC font: " + err.Error())
	}
	return font
}

// Avoid selecting a Latin-only face or a symbol subset as the default.
func (index nativeFontIndex) chineseFont() []byte {
	for _, family := range []string{"noto sans sc", "noto sans cjk sc", "source han sans sc", "microsoft yahei", "simsun", "simhei", "fangsong", "kaiti", "宋体", "黑体", "仿宋", "楷体"} {
		for _, face := range index[fontStyle{family, "Regular"}] {
			data := face.read()
			font, err := sfnt.Parse(data)
			if err != nil {
				continue
			}
			if supportsPrintText(font) {
				return data
			}
		}
	}
	return nil
}

func supportsPrintText(font *sfnt.Font) bool {
	for _, r := range "中文打印Aa0，。" {
		if glyph, err := font.GlyphIndex(nil, r); err != nil || glyph == 0 {
			return false
		}
	}
	return true
}

func readPrintFont(assets fs.FS) ([]byte, error) {
	const name = "dist/docconvert/NotoSansSC.ttf"
	file, err := assets.Open(name + ".gz")
	if errors.Is(err, fs.ErrNotExist) {
		// Vite development builds may still contain the uncompressed TTF.
		return fs.ReadFile(assets, name)
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	// Avoid repeated large allocations while inflating the trusted build asset.
	var font bytes.Buffer
	if info, err := file.Stat(); err == nil {
		font.Grow(2 * int(info.Size()))
	}
	_, err = font.ReadFrom(reader)
	return font.Bytes(), err
}

// An administrator may select a server-only fallback. Never add its path
// to the browser catalog or expose it through the static file server.
func systemPrintFont(path string) []byte {
	if !filepath.IsAbs(path) {
		return nil
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil
	}
	defer root.Close()
	data := readDocumentFont(root, filepath.Base(path))
	if _, _, err := docconvert.DOCXFontMetadata(data); err != nil {
		return nil
	}
	return data
}
