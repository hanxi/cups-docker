package docconvert

import (
	"archive/zip"
	"bytes"
	"errors"
	"path"
	"strings"

	pdf "github.com/F31/go-pdf"
	"github.com/hanxi/cups-web/docconvert/internal/officeart"
)

type pptPictureBullet struct {
	Blip struct {
		Embed string `xml:"embed,attr"`
	} `xml:"blip"`
	file *zip.File
}

type pptPictureLookup func(string) *zip.File

func pptPictureFiles(files map[string]*zip.File, targets map[string]packageTarget) pptPictureLookup {
	return func(id string) *zip.File {
		target := targets[id]
		switch target.kind {
		case "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
			"http://purl.oclc.org/ooxml/officeDocument/relationships/image":
			return files[target.path]
		}
		return nil
	}
}

func (style *pptParagraphStyle) bindPicture(find pptPictureLookup) {
	if b := style.PictureBullet; b != nil && b.Blip.Embed != "" {
		b.file = find(b.Blip.Embed)
	}
}

func (list *pptListStyle) bindPictures(find pptPictureLookup) {
	for _, style := range [...]*pptParagraphStyle{&list.Default, &list.First, &list.Second,
		&list.Third, &list.Fourth, &list.Fifth, &list.Sixth, &list.Seventh, &list.Eighth, &list.Ninth} {
		style.bindPicture(find)
	}
}

type pptBulletImage struct {
	image  localImage
	aspect float64
}

type pptPictureCache struct {
	byFile map[*zip.File]pptBulletImage
	bytes  int
}

func (l *layout) pptPictureBullet(b *pptPictureBullet) (pptBulletImage, error) {
	if b.file == nil {
		l.warnings[OfficeExternalImages] = true
		return pptBulletImage{}, nil
	}
	if l.pptPictures == nil {
		l.pptPictures = &pptPictureCache{byFile: make(map[*zip.File]pptBulletImage)}
	}
	cache := l.pptPictures
	if picture, ok := cache.byFile[b.file]; ok {
		return picture, nil
	}
	picture, size, err := l.loadPPTBulletImage(b.file)
	if err != nil {
		if errors.Is(err, ErrInvalidOfficeImage) || errors.Is(err, officeart.ErrUnsupportedImage) {
			l.warnings[OfficeLayoutChanged] = true
			cache.byFile[b.file] = pptBulletImage{}
			return pptBulletImage{}, nil
		}
		return pptBulletImage{}, err
	}
	if size > 128<<20-cache.bytes {
		return pptBulletImage{}, ErrOfficeTooLarge
	}
	cache.byFile[b.file] = picture
	cache.bytes += size
	return picture, nil
}

func (l *layout) loadPPTBulletImage(file *zip.File) (pptBulletImage, int, error) {
	data, err := readFile(l.ctx, file, 8<<20)
	if err != nil {
		return pptBulletImage{}, 0, err
	}
	switch strings.ToLower(path.Ext(file.Name)) {
	case ".emf", ".wmf":
		vector, err := officeart.DecodeWindowsMetafile(l.ctx, data)
		if err != nil {
			return pptBulletImage{}, 0, err
		}
		doc, err := pdf.Open(l.ctx, bytes.NewReader(vector.Vector), int64(len(vector.Vector)))
		if err != nil {
			return pptBulletImage{}, 0, err
		}
		defer doc.Close()
		page, err := doc.Page(0)
		if err != nil {
			return pptBulletImage{}, 0, err
		}
		w, h := page.Size()
		if w <= 0 || h <= 0 {
			return pptBulletImage{}, 0, ErrInvalidOfficeImage
		}
		return pptBulletImage{image: localImage{vector: vector.Vector}, aspect: w / h}, len(vector.Vector), nil
	default:
		img, err := decodeLocalImage(data)
		if err != nil {
			return pptBulletImage{}, 0, err
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		return pptBulletImage{image: img, aspect: float64(w) / float64(h)}, 8*w*h + len(img.png), nil
	}
}
