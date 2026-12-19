package legacyppt

import (
	"context"
	"encoding/binary"
	"fmt"
)

const (
	ppt95Root         = 3
	ppt95DocumentAtom = 1001
	ppt95SlideFlags   = 1005
	ppt95Environment  = 1010
	ppt95Scheme       = 1012
	ppt95List         = 2000
	ppt95Objects      = 3000
	ppt95Group        = 3001
	ppt95Format       = 3005
	ppt95Shape        = 3008
	ppt95Geometry     = 3009
	ppt95Placeholder  = 3010
	ppt95Line         = 3014
	ppt95LineAtom     = 3015
	ppt95Freeform     = 3016
	ppt95FreeformAtom = 3017
	ppt95Points       = 3035
	ppt95Text         = 4001
	ppt95PictureLink  = 4014
	ppt95MasterList   = 11
	ppt95SlideList    = 10
)

// PowerPoint 95 uses a single tree of 16-byte records inside the compound
// file. It predates the OfficeArt format and the incremental edit directory.
type ppt95Record struct {
	kind, tag uint32
	data      []byte
}

func isPowerPoint95(stream []byte) bool {
	le := binary.LittleEndian
	return len(stream) >= 24 && le.Uint32(stream) == ppt95Root &&
		le.Uint32(stream[4:]) == 0xffff && le.Uint32(stream[16:]) == rtDocument &&
		le.Uint32(stream[20:]) == 0xffff
}

func ppt95Records(data []byte) ([]ppt95Record, error) {
	var records []ppt95Record
	for len(data) != 0 {
		if len(data) < 16 {
			return nil, malformed("truncated PowerPoint 95 record header")
		}
		if len(records) == 50_000 {
			return nil, fmt.Errorf("%w: PowerPoint 95 record budget exceeded", ErrUnsupportedLayout)
		}
		le := binary.LittleEndian
		size := le.Uint32(data[8:])
		if uint64(size) > uint64(len(data)-16) {
			return nil, malformed("truncated PowerPoint 95 record %d", le.Uint32(data))
		}
		end := 16 + int(size)
		records = append(records, ppt95Record{kind: le.Uint32(data), tag: le.Uint32(data[12:]), data: data[16:end]})
		data = data[end:]
	}
	return records, nil
}

func ppt95Find(records []ppt95Record, kind uint32) []byte {
	for _, record := range records {
		if record.kind == kind {
			return record.data
		}
	}
	return nil
}

func ppt95Int(data []byte, offset int) int32 {
	return int32(binary.LittleEndian.Uint32(data[offset:]))
}

type ppt95Page struct {
	id, masterID uint32
	parts        []ppt95Record
	flags        []byte
}

func parsePPT95Page(data []byte) (ppt95Page, error) {
	parts, err := ppt95Records(data)
	if err != nil {
		return ppt95Page{}, err
	}
	atom := ppt95Find(parts, rtSlideAtom)
	flags := ppt95Find(parts, ppt95SlideFlags)
	if len(atom) < 8 || flags != nil && len(flags) < 21 {
		return ppt95Page{}, malformed("missing or incomplete PowerPoint 95 slide metadata")
	}
	return ppt95Page{id: binary.LittleEndian.Uint32(atom), masterID: binary.LittleEndian.Uint32(atom[4:]), parts: parts, flags: flags}, nil
}

func (p ppt95Page) followsMaster(index int) bool {
	return p.flags == nil || p.flags[index] != 0
}

func readPowerPoint95(ctx context.Context, stream []byte) ([]Slide, error) {
	top, err := ppt95Records(stream)
	if err != nil {
		return nil, err
	}
	root, err := ppt95Records(ppt95Find(top, ppt95Root))
	if err != nil {
		return nil, err
	}
	document, err := ppt95Records(ppt95Find(root, rtDocument))
	if err != nil {
		return nil, err
	}
	atom := ppt95Find(document, ppt95DocumentAtom)
	if len(atom) < 36 {
		return nil, malformed("missing PowerPoint 95 DocumentAtom")
	}
	width := float64(ppt95Int(atom, 0)) * pointsPerMasterUnit
	height := float64(ppt95Int(atom, 4)) * pointsPerMasterUnit
	count := ppt95Int(atom, 32)
	if width < 36 || width > 3000 || height < 36 || height > 3000 || count < 1 || count > 1000 {
		return nil, malformed("invalid PowerPoint 95 slide size or count")
	}
	deck, err := newPPT95Artwork(width, height, ppt95Find(document, ppt95Environment))
	if err != nil {
		return nil, err
	}
	masters := make(map[uint32]ppt95Page)
	pages := make([]ppt95Page, 0, count)
	for _, record := range document {
		if record.kind != ppt95List || record.tag != ppt95SlideList && record.tag != ppt95MasterList {
			continue
		}
		items, err := ppt95Records(record.data)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.kind != rtSlide && (record.tag != ppt95MasterList || item.kind != rtMainMaster) {
				continue
			}
			page, err := parsePPT95Page(item.data)
			if err != nil {
				return nil, err
			}
			if record.tag == ppt95MasterList {
				if _, exists := masters[page.id]; exists || len(masters) >= 256 {
					return nil, malformed("invalid or excessive PowerPoint 95 master IDs")
				}
				masters[page.id] = page
			} else {
				if len(pages) == int(count) {
					return nil, malformed("extra PowerPoint 95 slides")
				}
				pages = append(pages, page)
			}
		}
	}
	if len(pages) != int(count) {
		return nil, malformed("PowerPoint 95 declares %d slides but contains %d", count, len(pages))
	}
	slides := make([]Slide, 0, count)
	for index, page := range pages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		master, ok := masters[page.masterID]
		if page.masterID != 0 && !ok {
			return nil, malformed("PowerPoint 95 slide %d refers to missing master %d", index+1, page.masterID)
		}
		slide, err := deck.slide(ctx, index+1, page, master)
		if err != nil {
			return nil, fmt.Errorf("PowerPoint 95 slide %d: %w", index+1, err)
		}
		slides = append(slides, slide)
	}
	return slides, nil
}
