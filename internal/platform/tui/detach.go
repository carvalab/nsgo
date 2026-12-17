package tui

import "slices"

// detachBatch coalesces consecutive node removals per parent so a bulk
// unmount compacts each parent's children in one pass.
type detachBatch struct {
	parents []*view
	removed map[*view]map[*view]struct{}
}

// detachScans counts the child entries the batch pass visits, for tests.
var detachScans int

// add takes v out of its parent's children, to be compacted at flush.
func (b *detachBatch) add(v *view) {
	p := v.parent
	if p == nil {
		return
	}
	v.parent = nil
	if b.removed == nil {
		b.removed = map[*view]map[*view]struct{}{}
	}
	set := b.removed[p]
	if set == nil {
		set = map[*view]struct{}{}
		b.removed[p] = set
		b.parents = append(b.parents, p)
	}
	set[v] = struct{}{}
}

// flush drops queued children from each affected parent in one pass.
func (b *detachBatch) flush() {
	if len(b.parents) == 0 {
		return
	}
	for _, p := range b.parents {
		removed := b.removed[p]
		detachScans += len(p.children)
		p.children = slices.DeleteFunc(p.children, func(c *view) bool {
			_, ok := removed[c]
			return ok
		})
	}
	clear(b.removed)
	b.parents = b.parents[:0]
}
