package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/sfnt"
)

// buildTTC wraps a plain sfnt in a collection whose faces all share the same
// table data, which is enough to exercise offset rewriting and face indexing.
func buildTTC(t *testing.T, font []byte, faces int) []byte {
	t.Helper()
	numTables := int(binary.BigEndian.Uint16(font[4:6]))
	headerSize := 12 + 4*faces
	out := make([]byte, headerSize)
	copy(out[0:4], "ttcf")
	binary.BigEndian.PutUint32(out[4:], 1)
	binary.BigEndian.PutUint32(out[8:], uint32(faces))
	for i := 0; i < faces; i++ {
		binary.BigEndian.PutUint32(out[12+4*i:], uint32(headerSize))
	}
	sfntData := make([]byte, len(font))
	copy(sfntData, font)
	for i := 0; i < numTables; i++ {
		record := 12 + i*16
		offset := binary.BigEndian.Uint32(sfntData[record+8:])
		binary.BigEndian.PutUint32(sfntData[record+8:], offset+uint32(headerSize))
	}
	return append(out, sfntData...)
}

func TestExtractFontFaceFromCollection(t *testing.T) {
	collection := buildTTC(t, goregular.TTF, 2)

	for _, face := range []int{0, 1} {
		extracted, err := extractFontFace(collection, face)
		if err != nil {
			t.Fatalf("face %d: %v", face, err)
		}
		parsed, err := sfnt.Parse(extracted)
		if err != nil {
			t.Fatalf("face %d does not parse as sfnt: %v", face, err)
		}
		name, err := parsed.Name(nil, sfnt.NameIDFamily)
		if err != nil || name == "" {
			t.Fatalf("face %d family = %q, %v", face, name, err)
		}
	}
	if _, err := extractFontFace(collection, 2); err == nil {
		t.Error("face 2 of a two-face collection must fail")
	}
}

func TestExtractFontFacePassesPlainFontThrough(t *testing.T) {
	extracted, err := extractFontFace(goregular.TTF, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(extracted, goregular.TTF) {
		t.Error("a plain TrueType file must be returned unchanged")
	}
	if _, err := extractFontFace(goregular.TTF, 1); err == nil {
		t.Error("face 1 outside a collection must fail")
	}
}

func TestExtractFontFaceRejectsCFFOutlines(t *testing.T) {
	cff := append([]byte("OTTO"), make([]byte, 32)...)
	if _, err := extractFontFace(cff, 0); err == nil {
		t.Error("OpenType/CFF faces must be rejected")
	}
}

func TestDocumentFontFacesListsEveryCollectionFace(t *testing.T) {
	collection := buildTTC(t, goregular.TTF, 3)
	faces, err := documentFontFaces(bytes.NewReader(collection), int64(len(collection)))
	if err != nil {
		t.Fatal(err)
	}
	if len(faces) != 3 {
		t.Fatalf("faces = %d, want 3", len(faces))
	}
	for i, face := range faces {
		if face.index != i {
			t.Errorf("face %d reports index %d", i, face.index)
		}
		if len(face.families) == 0 {
			t.Errorf("face %d has no family names", i)
		}
	}
}

func TestVerifyCatalogFontRejectsNonFonts(t *testing.T) {
	if _, err := verifyCatalogFont([]byte("not a font at all")); err == nil {
		t.Error("arbitrary bytes must not pass verification")
	}
	families, err := verifyCatalogFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	if len(families) == 0 {
		t.Error("verified font reported no families")
	}
}
