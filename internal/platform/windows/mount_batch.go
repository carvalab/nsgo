//go:build windows

package windows

import (
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// unparentBatch coalesces consecutive view removals per parent so a bulk
// unmount compacts each parent's children in one pass.
type unparentBatch struct {
	parents []*view
	removed map[*view]map[*view]struct{}
}

// detachScans counts the child entries the batch pass visits, for tests.
var detachScans int

// unparentLater takes v out of its parent's children at the next flush.
func (w *window) unparentLater(v *view) {
	p := v.parent
	if p == nil {
		return
	}
	v.parent = nil
	b := &w.pendingUnparents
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

// flushUnparents drops queued children from each affected parent in one pass.
func (w *window) flushUnparents() {
	b := &w.pendingUnparents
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

// deleteView applies a view's Delete item.
func (w *window) deleteView(v *view, lb *layoutBatch) {
	w.animator.Forget(v.id)
	w.forgetElements(v)
	isModal := v.kind == driver.KindModal
	id := v.id
	// A delete animation reads sibling positions: settle pending removals first.
	if lb != nil && lb.anim.Delete != nil {
		w.flushUnparents()
	}
	if !w.leave(v, lb) {
		w.unparentLater(v)
		w.destroy(v)
		if isModal && w.engine != nil {
			w.engine.Dispatch(driver.Event{Kind: driver.EventModalDismissed, ID: id})
		}
	}
}
