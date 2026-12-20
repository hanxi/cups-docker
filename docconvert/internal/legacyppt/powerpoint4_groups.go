package legacyppt

import (
	"cmp"
	"encoding/binary"
	"slices"
)

type ppt4Group struct {
	parent, first, last int
}

// Early PowerPoint stores each group at its position in the paint order and
// references an inclusive range of child frames. Child coordinates are
// already slide-relative, including in nested groups.
func ppt4GroupPaintOrder(frames []byte, order binary.ByteOrder, version uint32) []int {
	count := len(frames) / ppt4FrameSize
	var groups []ppt4Group
	for i := range count {
		frame := frames[i*ppt4FrameSize : (i+1)*ppt4FrameSize]
		kind, _ := ppt4FramePaintKind(frame, order, version)
		if kind != 4 {
			continue
		}
		first, last := order.Uint32(frame[24:]), order.Uint32(frame[28:])
		if first > last || last >= uint32(count) || first <= uint32(i) && uint32(i) <= last {
			continue
		}
		groups = append(groups, ppt4Group{parent: i, first: int(first), last: int(last)})
	}
	if len(groups) == 0 {
		return nil
	}

	slices.SortFunc(groups, func(a, b ppt4Group) int { return cmp.Compare(a.first, b.first) })
	children := make([]ppt4Group, count)
	owned := make([]bool, count)
	valid := 0
	for i := 0; i < len(groups); {
		j, last := i+1, groups[i].last
		for j < len(groups) && groups[j].first <= last {
			last = max(last, groups[j].last)
			j++
		}
		// A frame cannot belong to two groups. Keep conflicting ranges in
		// their original order instead of guessing which group owns them.
		if j == i+1 {
			group := groups[i]
			children[group.parent] = group
			for frame := group.first; frame <= group.last; frame++ {
				owned[frame] = true
			}
			valid++
		}
		i = j
	}
	if valid == 0 {
		return nil
	}

	paint := make([]int, 0, count)
	seen := make([]bool, count)
	pending := make([]int, 0)
	visit := func(root int) {
		pending = append(pending, root)
		for len(pending) != 0 {
			i := pending[len(pending)-1]
			pending = pending[:len(pending)-1]
			if seen[i] {
				continue
			}
			seen[i] = true
			paint = append(paint, i)
			group := children[i]
			if group != (ppt4Group{}) {
				for child := group.last; child >= group.first; child-- {
					pending = append(pending, child)
				}
			}
		}
	}
	for i, child := range owned {
		if !child {
			visit(i)
		}
	}
	// If malformed groups form a cycle with no root, retain all their
	// artwork once. The visited set also guards nested cycles.
	for i, painted := range seen {
		if !painted {
			visit(i)
		}
	}
	return paint
}
