package winmetafile

import (
	"errors"
	"strings"
	"sync"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/LaPingvino/inquire/canvas"
	"github.com/LaPingvino/inquire/pdfw"
)

var ErrUnsupported = errors.New("Windows metafile uses artwork or glyphs the bundled renderer cannot represent")

func loadFace(data []byte) func() *pdfw.FontFile {
	return sync.OnceValue(func() *pdfw.FontFile {
		face, _ := canvas.FaceFile(data)
		return face
	})
}

var defaultFaces = [...]func() *pdfw.FontFile{
	loadFace(goregular.TTF), loadFace(gobold.TTF), loadFace(goitalic.TTF), loadFace(gobolditalic.TTF),
	loadFace(gomono.TTF), loadFace(gomonobold.TTF), loadFace(gomonoitalic.TTF), loadFace(gomonobolditalic.TTF),
}

func (f fontSpec) face() *pdfw.FontFile {
	family := strings.ToLower(f.Family)
	variant := 0
	if strings.Contains(family, "mono") || strings.Contains(family, "courier") || strings.Contains(family, "consol") {
		variant = 4
	}
	if f.bold() {
		variant |= 1
	}
	if f.Italic {
		variant |= 2
	}
	return defaultFaces[variant]()
}
