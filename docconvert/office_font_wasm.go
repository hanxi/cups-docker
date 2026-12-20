//go:build js && wasm

package docconvert

import "errors"

const (
	wordBoldFontPath   = "/cups-web-bold.ttf"
	wordItalicFontPath = "/cups-web-italic.ttf"
)

func openWordFont(_ []byte, path string) (string, func(), error) {
	if path == "" {
		return "", nil, errors.New("DOCX font must be available to the WASM filesystem")
	}
	return path, func() {}, nil
}
