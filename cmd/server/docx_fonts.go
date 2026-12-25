//go:build !web_lite

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"github.com/hanxi/docconvert"
)

func systemFontDirectories() []string {
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("WINDIR"); dir != "" {
			return []string{filepath.Join(dir, "Fonts")}
		}
		return nil
	case "darwin":
		return []string{"/Library/Fonts", "/System/Library/Fonts"}
	default:
		return []string{"/usr/local/share/fonts", "/usr/share/fonts"}
	}
}

type nativeFont struct {
	dir string
	documentFontEntry
}

type nativeFontIndex map[fontStyle][]nativeFont
type fontStyle struct{ family, style string }

func (index nativeFontIndex) addDirectory(dir string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return
	}
	defer root.Close()
	entries, _ := documentFontCatalog(root)
	for _, entry := range entries {
		for _, family := range entry.Families {
			key := fontStyle{family, docconvert.DOCXFontStyle(entry.Style)}
			index[key] = append(index[key], nativeFont{dir, entry})
		}
	}
}

func (face nativeFont) read() []byte {
	root, err := os.OpenRoot(face.dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	return readDocumentFontFace(root, face.Name, face.Face)
}

// Keep system fonts out of the browser's shared upload catalog. Each conversion
// has its own byte budget and reads only the faces requested by the renderer.
type fontCatalogs struct {
	uploads, system func() nativeFontIndex
	// uploadDir is where on-demand catalog fonts land, so a substitute can be
	// read by file name without waiting for the index to be rebuilt.
	uploadDir string
}

func newFontCatalogs(uploadDir string, systemDirs []string) fontCatalogs {
	uploads := sync.OnceValue(func() nativeFontIndex {
		index := make(nativeFontIndex)
		index.addDirectory(uploadDir)
		return index
	})
	system := sync.OnceValue(func() nativeFontIndex {
		fonts := make(nativeFontIndex)
		for _, dir := range systemDirs {
			_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && entry.IsDir() {
					fonts.addDirectory(path)
				}
				return nil
			})
		}
		return fonts
	})
	return fontCatalogs{uploads, system, uploadDir}
}

func (fonts fontCatalogs) resolver() docconvert.DOCXFontResolver {
	cache := make(map[string][]byte)
	remaining := docconvert.MaxDOCXFontBytes
	return func(family, style string) []byte {
		for _, catalog := range []func() nativeFontIndex{fonts.uploads, fonts.system} {
			for _, variant := range []string{style, "Regular"} {
				for _, face := range catalog()[fontStyle{family, variant}] {
					key := filepath.Join(face.dir, face.Name) + "#" + strconv.Itoa(face.Face)
					if data, ok := cache[key]; ok {
						return data
					}
					if face.Size > int64(remaining) {
						continue
					}
					data := face.read()
					if len(data) > 0 && len(data) <= remaining {
						remaining -= len(data)
						cache[key] = data
						return data
					}
				}
				if variant == "Regular" {
					break
				}
			}
		}
		return fonts.installedSubstitute(family, cache, &remaining)
	}
}

// installedSubstitute lets an open-source face the user installed on demand
// stand in for a commercial family the document asked for. Without it,
// installing 霞鹜新致宋 would leave a document asking for 宋体 still reported as
// missing, and the print dialog would keep offering the same download.
func (fonts fontCatalogs) installedSubstitute(family string, cache map[string][]byte, remaining *int) []byte {
	entry, ok := catalogSubstitute(family)
	if !ok || !catalogFontIn(fonts.uploadDir, entry) {
		return nil
	}
	key := filepath.Join(fonts.uploadDir, entry.FileName) + "#0"
	if data, ok := cache[key]; ok {
		return data
	}
	root, err := os.OpenRoot(fonts.uploadDir)
	if err != nil {
		return nil
	}
	defer root.Close()
	data := readDocumentFontFace(root, entry.FileName, 0)
	if len(data) == 0 || len(data) > *remaining {
		return nil
	}
	*remaining -= len(data)
	cache[key] = data
	return data
}
