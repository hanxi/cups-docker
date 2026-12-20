//go:build !js

package docconvert

import "os"

const (
	wordBoldFontPath   = ""
	wordItalicFontPath = ""
)

func openWordFont(font []byte, path string) (string, func(), error) {
	if path != "" {
		return path, func() {}, nil
	}
	file, err := os.CreateTemp("", "cups-web-office-*.ttf")
	if err != nil {
		return "", nil, err
	}
	name := file.Name()
	cleanup := func() { _ = os.Remove(name) }
	_, writeErr := file.Write(font)
	closeErr := file.Close()
	if writeErr != nil {
		cleanup()
		return "", nil, writeErr
	}
	if closeErr != nil {
		cleanup()
		return "", nil, closeErr
	}
	return name, cleanup, nil
}
