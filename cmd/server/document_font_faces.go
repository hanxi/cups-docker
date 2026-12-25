package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strings"
)

// Font files the renderer can consume. gopdf only draws TrueType outlines, so
// an OpenType/CFF face ("OTTO") is recognized — and reported — but never
// handed to the renderer.
const (
	sfntTrueType  = 0x00010000
	sfntAppleTrue = 0x74727565 // 'true'
	sfntOpenType  = 0x4F54544F // 'OTTO'
	sfntTTCF      = 0x74746366 // 'ttcf'
)

// documentFontFace is one face inside a font file: a plain .ttf/.otf holds
// exactly one, a .ttc holds several.
type documentFontFace struct {
	index    int
	families []string
	style    string
}

// fontFaceOffsets returns the absolute offset of every face's sfnt table.
func fontFaceOffsets(r io.ReaderAt, size int64) ([]int64, error) {
	var header [12]byte
	if _, err := r.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	magic := binary.BigEndian.Uint32(header[0:4])
	if magic != sfntTTCF {
		if magic != sfntTrueType && magic != sfntAppleTrue && magic != sfntOpenType {
			return nil, fmt.Errorf("unsupported font signature 0x%08X", magic)
		}
		return []int64{0}, nil
	}
	count := binary.BigEndian.Uint32(header[8:12])
	if count == 0 || count > 512 {
		return nil, fmt.Errorf("font collection declares %d faces", count)
	}
	table := make([]byte, count*4)
	if _, err := r.ReadAt(table, 12); err != nil {
		return nil, err
	}
	offsets := make([]int64, 0, count)
	for i := uint32(0); i < count; i++ {
		offset := int64(binary.BigEndian.Uint32(table[i*4 : (i+1)*4]))
		if offset < 0 || offset+12 > size {
			continue
		}
		offsets = append(offsets, offset)
	}
	if len(offsets) == 0 {
		return nil, fmt.Errorf("font collection has no usable face")
	}
	return offsets, nil
}

// documentFontFaces lists every face in a font file with its normalized
// family names and subfamily, so the resolver can match a document's
// (family, style) pair against any face of a collection.
func documentFontFaces(r io.ReaderAt, size int64) ([]documentFontFace, error) {
	offsets, err := fontFaceOffsets(r, size)
	if err != nil {
		return nil, err
	}
	faces := make([]documentFontFace, 0, len(offsets))
	for index, offset := range offsets {
		entry, err := parseSingleFontNameTable(r, size, offset)
		if err != nil {
			continue
		}
		var families []string
		for _, name := range []string{
			entry.familyZh, entry.familyEn, entry.preferredZh, entry.preferredEn,
			entry.fullNameZh, entry.fullNameEn, entry.postScript,
		} {
			normalized := strings.ToLower(strings.TrimSpace(name))
			if normalized != "" && !slices.Contains(families, normalized) {
				families = append(families, normalized)
			}
		}
		if len(families) == 0 {
			continue
		}
		style := entry.subfamily
		if style == "" {
			style = "Regular"
		}
		faces = append(faces, documentFontFace{index: index, families: families, style: style})
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("font file has no readable name table")
	}
	return faces, nil
}

// extractFontFace turns one face of a font collection into a standalone sfnt
// by rewriting the table directory offsets, as the OpenType specification's
// "Font Collections" section describes. Plain .ttf/.otf files pass through
// untouched. Faces with CFF outlines are rejected: gopdf renders TrueType
// outlines only.
func extractFontFace(data []byte, face int) ([]byte, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("font file too short (%d bytes)", len(data))
	}
	if binary.BigEndian.Uint32(data[0:4]) != sfntTTCF {
		if face != 0 {
			return nil, fmt.Errorf("face %d does not exist outside a collection", face)
		}
		if binary.BigEndian.Uint32(data[0:4]) == sfntOpenType {
			return nil, fmt.Errorf("OpenType/CFF outlines are not supported; use a TrueType face")
		}
		return data, nil
	}
	count := int(binary.BigEndian.Uint32(data[8:12]))
	if face < 0 || face >= count || 12+4*count > len(data) {
		return nil, fmt.Errorf("face %d out of range (%d faces)", face, count)
	}
	start := int(binary.BigEndian.Uint32(data[12+4*face : 16+4*face]))
	if start+12 > len(data) {
		return nil, fmt.Errorf("face %d offset %d out of range", face, start)
	}
	version := binary.BigEndian.Uint32(data[start:])
	if version == sfntOpenType {
		return nil, fmt.Errorf("face %d uses OpenType/CFF outlines; use a TrueType face", face)
	}
	if version != sfntTrueType && version != sfntAppleTrue {
		return nil, fmt.Errorf("face %d has unsupported sfnt version 0x%08X", face, version)
	}
	numTables := int(binary.BigEndian.Uint16(data[start+4:]))
	dirStart := start + 12
	if dirStart+numTables*16 > len(data) {
		return nil, fmt.Errorf("face %d table directory out of range", face)
	}
	type table struct {
		tag, checksum, offset, length uint32
	}
	tables := make([]table, numTables)
	total := 12 + numTables*16
	for i := range tables {
		record := data[dirStart+i*16 : dirStart+(i+1)*16]
		tables[i] = table{
			tag:      binary.BigEndian.Uint32(record[0:4]),
			checksum: binary.BigEndian.Uint32(record[4:8]),
			offset:   binary.BigEndian.Uint32(record[8:12]),
			length:   binary.BigEndian.Uint32(record[12:16]),
		}
		if int64(tables[i].offset)+int64(tables[i].length) > int64(len(data)) {
			return nil, fmt.Errorf("face %d table %d out of range", face, i)
		}
		total += int(tables[i].length)
		total += (4 - total%4) % 4
	}
	out := make([]byte, total)
	copy(out[0:12], data[start:start+12])
	cursor := 12 + numTables*16
	for i, t := range tables {
		record := out[12+i*16 : 12+(i+1)*16]
		binary.BigEndian.PutUint32(record[0:4], t.tag)
		binary.BigEndian.PutUint32(record[4:8], t.checksum)
		binary.BigEndian.PutUint32(record[8:12], uint32(cursor))
		binary.BigEndian.PutUint32(record[12:16], t.length)
		copy(out[cursor:], data[t.offset:t.offset+t.length])
		cursor += int(t.length)
		cursor += (4 - cursor%4) % 4
	}
	return out, nil
}
