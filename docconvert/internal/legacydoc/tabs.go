package legacydoc

import (
	"cmp"
	"encoding/binary"
	"slices"
)

type TabAlignment uint8

const (
	TabLeft TabAlignment = iota
	TabCenter
	TabRight
	TabDecimal
)

// TabStop is a custom paragraph tab measured in twips from the left margin.
type TabStop struct {
	Position  int16
	Alignment TabAlignment
}

type tabRemoval struct {
	position, tolerance int
}

type tabChange struct {
	remove []tabRemoval
	add    []TabStop
}

// readTabChange decodes PChgTabsPapx or PChgTabs, excluding the size byte.
func readTabChange(data []byte, close bool) (tabChange, bool) {
	stride := 2
	if close {
		stride = 4
	}
	if len(data) < 2 || data[0] > 64 {
		return tabChange{}, false
	}
	removed := int(data[0])
	offset := 1 + removed*stride
	if offset >= len(data) || data[offset] > 64 {
		return tabChange{}, false
	}
	added := int(data[offset])
	if offset+1+3*added != len(data) {
		return tabChange{}, false
	}
	value := func(b []byte) int16 { return int16(binary.LittleEndian.Uint16(b)) }
	var change tabChange
	for i := range removed {
		entry := tabRemoval{position: int(value(data[1+2*i:]))}
		if close {
			entry.tolerance = max(0, int(value(data[1+2*removed+2*i:])))
		}
		change.remove = append(change.remove, entry)
	}
	for i := range added {
		start := offset + 1
		kind := TabAlignment(data[start+2*added+i] & 7)
		if kind <= TabDecimal {
			change.add = append(change.add, TabStop{Position: value(data[start+2*i:]), Alignment: kind})
		}
	}
	return change, true
}

// extendedTabSize is the extended PChgTabs operand size, including its
// leading size byte. The two entry counts give the length in this variant.
func extendedTabSize(data []byte) int {
	if len(data) < 3 || data[1] > 64 {
		return 0
	}
	offset := 2 + 4*int(data[1])
	if offset >= len(data) || data[offset] > 64 {
		return 0
	}
	return offset + 1 + 3*int(data[offset])
}

func applyTabChanges(stops []TabStop, changes []tabChange) []TabStop {
	if len(changes) == 0 {
		return stops
	}
	byPosition := make(map[int16]TabStop, len(stops))
	for _, stop := range stops {
		byPosition[stop.Position] = stop
	}
	for _, change := range changes {
		for _, removed := range change.remove {
			for position := range byPosition {
				if d := int(position) - removed.position; d >= -removed.tolerance && d <= removed.tolerance {
					delete(byPosition, position)
				}
			}
		}
		for _, stop := range change.add {
			byPosition[stop.Position] = stop
		}
	}
	result := make([]TabStop, 0, len(byPosition))
	for _, stop := range byPosition {
		result = append(result, stop)
	}
	slices.SortFunc(result, func(a, b TabStop) int { return cmp.Compare(a.Position, b.Position) })
	return result
}
