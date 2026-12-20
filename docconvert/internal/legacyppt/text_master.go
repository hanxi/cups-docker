package legacyppt

import "encoding/binary"

type masterTextLevel struct {
	paragraph paragraphRun
	character characterProperties
}

type masterTextKinds map[uint32][]masterTextLevel

type slideTextStyles struct {
	document []masterTextLevel
	master   masterTextKinds
}

func (p paragraphRun) withDefaults(base paragraphRun) paragraphRun {
	if p.mask&(1<<11) == 0 {
		p.align = base.align
	}
	if p.mask&(1<<12) == 0 {
		p.lineSpacing = base.lineSpacing
	}
	if p.mask&(1<<13) == 0 {
		p.before = base.before
	}
	if p.mask&(1<<14) == 0 {
		p.after = base.after
	}
	if p.mask&(1<<8) == 0 {
		p.left = base.left
	}
	if p.mask&(1<<10) == 0 {
		p.first = base.first
	}
	if p.mask&(1<<7) == 0 {
		p.bulletChar = base.bulletChar
	}
	if p.mask&(1<<4) == 0 {
		p.bulletFont = base.bulletFont
	}
	if p.mask&(1<<6) == 0 {
		p.bulletSize = base.bulletSize
	}
	if !p.bulletColor.set {
		p.bulletColor = base.bulletColor
	}
	if p.mask&(1<<15) == 0 {
		p.defaultTab = base.defaultTab
	}
	if p.tabStops == nil {
		p.tabStops = base.tabStops
	}
	p.bulletFlags = p.bulletFlags&uint16(p.mask&0xf) | base.bulletFlags&^uint16(p.mask&0xf)
	p.mask |= base.mask
	return p
}

func (s slideTextStyles) level(kind uint32, level uint16) masterTextLevel {
	var result masterTextLevel
	apply := func(levels []masterTextLevel) {
		if len(levels) != 0 {
			l := levels[min(int(level), len(levels)-1)]
			result.paragraph = l.paragraph.withDefaults(result.paragraph)
			result.character = l.character.withDefaults(result.character)
		}
	}
	apply(s.document)
	switch kind {
	case txCenterTitle:
		apply(s.master[txTitle])
	case txCenterBody, txHalfBody, txQuarterBody:
		apply(s.master[txBody])
	}
	apply(s.master[kind])
	return result
}

func readMasterTextStyle(atom record, fonts map[uint16]string) []masterTextLevel {
	r := textStyleReader{data: atom.body}
	count := int(r.u16())
	if count == 0 || count > 5 {
		return nil
	}
	levels := make([]masterTextLevel, count)
	var seen [5]bool
	for i := range levels {
		index := i
		if atom.instance >= txCenterBody {
			index = int(r.u16())
		}
		if index >= count || seen[index] {
			return nil
		}
		seen[index] = true
		levels[index] = masterTextLevel{r.paragraphProperties(), r.characterProperties(fonts)}
	}
	if r.bad || len(r.data) != 0 {
		return nil
	}
	for i := 1; i < len(levels); i++ {
		l, previous := &levels[i], levels[i-1]
		l.paragraph = l.paragraph.withDefaults(previous.paragraph)
		l.character = l.character.withDefaults(previous.character)
	}
	return levels
}

func (d *deck) slideTextMaster(slide record) slideTextStyles {
	styles := slideTextStyles{document: d.documentTextStyle}
	// A title master is a SlideContainer referencing a MainMasterContainer.
	// Bound the lookup for damaged files with cyclical references.
	for depth := 0; depth < 8; depth++ {
		atom, ok := find(slide, rtSlideAtom)
		if !ok || len(atom.body) < 16 {
			break
		}
		id := binary.LittleEndian.Uint32(atom.body[12:])
		master, ok := d.master(id)
		if id == 0 || !ok {
			break
		}
		if master.typ == rtMainMaster {
			styles.master = d.masterTextStyles[id]
			if styles.master == nil {
				styles.master = make(masterTextKinds)
				for _, atom := range children(master) {
					if atom.typ == rtTextMasterStyle {
						if levels := readMasterTextStyle(atom, d.fontNames); len(levels) != 0 {
							styles.master[uint32(atom.instance)] = levels
						}
					}
				}
				d.masterTextStyles[id] = styles.master
			}
			break
		}
		slide = master
	}
	return styles
}
