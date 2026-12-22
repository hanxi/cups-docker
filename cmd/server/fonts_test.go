//go:build !web_lite

package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"cups-web/frontend"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

func TestPrintFontMatchesSource(t *testing.T) {
	want, err := os.ReadFile("assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	font, err := readPrintFont(frontend.FS)
	if err != nil || !bytes.Equal(font, want) {
		t.Fatal("embedded fallback differs from the browser font")
	}
	face, err := sfnt.Parse(want)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "中文➔𠮟" {
		if glyph, err := face.GlyphIndex(nil, r); err != nil || glyph == 0 {
			t.Errorf("missing fallback glyph %U", r)
		}
	}
}

func TestReadPrintFont(t *testing.T) {
	const name = "dist/docconvert/NotoSansSC.ttf"
	assets := fstest.MapFS{name: {Data: goregular.TTF}}
	font, err := readPrintFont(assets)
	if err != nil || !bytes.Equal(font, goregular.TTF) {
		t.Fatalf("uncompressed font: %v", err)
	}
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	if _, err := w.Write(gobold.TTF); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	assets[name+".gz"] = &fstest.MapFile{Data: packed.Bytes()}
	font, err = readPrintFont(assets)
	if err != nil || !bytes.Equal(font, gobold.TTF) {
		t.Fatalf("packed font: %v", err)
	}
	packed.Truncate(packed.Len() - 1)
	assets[name+".gz"].Data = packed.Bytes()
	if _, err := readPrintFont(assets); err == nil {
		t.Fatal("accepted truncated gzip")
	}
}

func TestNativeDOCXFonts(t *testing.T) {
	uploads, system := t.TempDir(), t.TempDir()
	dir := filepath.Join(system, "truetype")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "system.ttf"), gobold.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	resolve := newFontCatalogs(uploads, []string{system}).resolver()
	if !bytes.Equal(resolve("go", "Bold"), gobold.TTF) {
		t.Fatal("missing system font")
	}
	if resolve("../system", "Regular") != nil {
		t.Fatal("unknown family must fall back")
	}
	if err := os.WriteFile(filepath.Join(uploads, "custom.ttf"), goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	resolve = newFontCatalogs(uploads, []string{system}).resolver()
	if !bytes.Equal(resolve("go", "Bold"), goregular.TTF) {
		t.Fatal("uploaded family must take precedence")
	}
}

func TestSystemPrintFont(t *testing.T) {
	path := filepath.Join(t.TempDir(), "system.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(systemPrintFont(path), goregular.TTF) {
		t.Fatal("cannot select a system TrueType font")
	}
	if err := os.WriteFile(path, []byte{0, 1, 0, 0}, 0600); err != nil {
		t.Fatal(err)
	}
	if systemPrintFont(path) != nil || systemPrintFont("relative.ttf") != nil {
		t.Fatal("invalid fallback should be ignored")
	}
}

func TestPrintFontPrefersUploadedChineseFace(t *testing.T) {
	t.Setenv("PRINT_FONT_PATH", "")
	dir := t.TempDir()
	data, err := os.ReadFile("assets/fonts/NotoSansSC.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "uploaded.ttf"), data, 0600); err != nil {
		t.Fatal(err)
	}
	catalogs := newFontCatalogs(dir, nil)
	if !bytes.Equal(catalogs.uploads().chineseFont(), data) {
		t.Fatal("uploaded Chinese font not recognized")
	}
}
