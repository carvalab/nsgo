package core

import "slices"

// indexedFullLimit is how many rows a keyed list diffs in full: up to it
// the core reads every row's key and diffs them (listSplice and listKept),
// as NSH's list does (INDEXED_FULL_LIMIT). A larger list reads only its
// live cells' keys, as NSH's key_at list does.
const indexedFullLimit = 4096

// indexedWindowPad is how many rows on each side of the live cells' span
// (and of its shifted span) a larger list probes to pair its live rows
// when neither fast path matched, as NSH's list does (INDEXED_WINDOW_PAD).
const indexedWindowPad = 256

// indexedPair is one row paired by key: its old index and its new one.
type indexedPair struct{ old, new int }

// indexedDiff is how a large keyed list's rows changed, the way NSH's
// ListDiff carries it: the rows paired by key (sorted by old index), or a
// plain splice when no live row paired.
type indexedDiff struct {
	oldN, newN            int
	pairs                 []indexedPair
	splice                bool
	at, removed, inserted int
}

// spliceDiff is a diff of rows changed by position: rows before at stay,
// removed rows at at are replaced by inserted rows, rows past them shift.
func spliceDiff(oldN, newN, at, removed, inserted int) *indexedDiff {
	return &indexedDiff{oldN: oldN, newN: newN, splice: true, at: at, removed: removed, inserted: inserted}
}

// newIndex reports where the diff took old row: its new index, or false
// when the diff paired no row there.
func (d *indexedDiff) newIndex(old int) (int, bool) {
	if d == nil || d.splice {
		return 0, false
	}
	lo, hi := 0, len(d.pairs)
	for lo < hi {
		mid := (lo + hi) / 2
		switch {
		case d.pairs[mid].old < old:
			lo = mid + 1
		case d.pairs[mid].old > old:
			hi = mid
		default:
			return d.pairs[mid].new, true
		}
	}
	return 0, false
}

// stayed reports where old row went when it kept its place among its
// neighbors, as NSH's ListDiff::stayed: a neighbor on one side is still
// beside it, or neither neighbor is still in the list.
func (d *indexedDiff) stayed(old int) (int, bool) {
	to, ok := d.newIndex(old)
	if !ok {
		return 0, false
	}
	before, beforeOK := d.newIndex(old - 1)
	after, afterOK := d.newIndex(old + 1)
	if (beforeOK && before == to-1) || (afterOK && after == to+1) || (!beforeOK && !afterOK) {
		return to, true
	}
	return 0, false
}

// syncKeys reports how the list's rows changed to the guard effect: rows
// up to indexedFullLimit are keyed in full and diffed as before, a larger
// list is diffed by its live cells' keys (indexedDiff and applyIndexed).
func (ln *listNode) syncKeys(t *Tree, old, n int, key func(int) any) {
	if old <= indexedFullLimit && n <= indexedFullLimit {
		keys := make([]any, n)
		for i := range keys {
			keys[i] = key(i)
		}
		if len(ln.keys) == old {
			if at, removed, inserted, ok := listSplice(ln.keys, keys); ok {
				t.spliceList(ln, at, removed, inserted, listKept(ln.keys, keys, at, removed, inserted))
			}
		}
		ln.keys = keys
		return
	}
	// The tracked key of row 0 keeps a list whose Count does not change (a
	// fixed-size sort) subscribed to its rows, as NSH's first_key does. The
	// other keys the diff compares are read untracked.
	var first any
	if n > 0 {
		first = key(0)
	}
	readKey := func(i int) any {
		if i == 0 && n > 0 {
			return first
		}
		return Untracked(ln.owner, func() any { return key(i) })
	}
	d := ln.indexedDiff(old, n, readKey)
	ln.applyIndexed(t, d, n, readKey)
	if n <= indexedFullLimit {
		keys := make([]any, n)
		for i := range keys {
			keys[i] = key(i)
		}
		ln.keys = keys
	} else {
		ln.keys = nil
	}
}

// indexedDiff diffs a large keyed list by its live cells' keys, as NSH's
// diff_indexed_live does. Each cell remembers the key of the row it shows,
// so the old keys are at hand without a snapshot, and key reads only where
// a comparison or a probe needs one:
//
//   - no rows before: rows inserted (a mount);
//   - no rows now: rows removed;
//   - no live row: rows spliced by position;
//   - fast path 1: every live row stayed at its exact index;
//   - fast path 2: every live row shifted by newN - oldN (a plain splice at
//     0 when they start at row 0 and rows were added, else the live pairs);
//   - else a window of indexedWindowPad rows around the live span (and the
//     shifted span) is probed and the live rows pair, in key order, with
//     the rows found there.
func (ln *listNode) indexedDiff(oldN, newN int, key func(int) any) *indexedDiff {
	type liveKey struct {
		i int
		k any
	}
	structural := func() *indexedDiff {
		common := min(oldN, newN)
		return spliceDiff(oldN, newN, common, oldN-common, newN-common)
	}
	if oldN == 0 && newN == 0 {
		return nil
	}
	if oldN == 0 {
		return spliceDiff(oldN, newN, 0, 0, newN)
	}
	if newN == 0 {
		return spliceDiff(oldN, newN, 0, oldN, 0)
	}
	var live []liveKey
	for _, c := range ln.byIndex {
		if i := c.index; i >= 0 && i < oldN && c.hasKey {
			live = append(live, liveKey{i, c.key})
		}
	}
	slices.SortFunc(live, func(a, b liveKey) int { return a.i - b.i })
	live = slices.CompactFunc(live, func(a, b liveKey) bool { return a.i == b.i })
	if len(live) == 0 {
		return structural()
	}
	stays := true
	for _, l := range live {
		if l.i >= newN || key(l.i) != l.k {
			stays = false
			break
		}
	}
	if stays {
		if oldN == newN {
			return nil
		}
		return structural()
	}
	delta := newN - oldN
	if delta != 0 {
		shifted := true
		for _, l := range live {
			if to := l.i + delta; to < 0 || to >= newN || key(to) != l.k {
				shifted = false
				break
			}
		}
		if shifted {
			if live[0].i == 0 && delta > 0 {
				return spliceDiff(oldN, newN, 0, 0, delta)
			}
			d := &indexedDiff{oldN: oldN, newN: newN}
			for _, l := range live {
				d.pairs = append(d.pairs, indexedPair{l.i, l.i + delta})
			}
			return d
		}
	}
	// The window: the live span padded on both sides, and its shifted span
	// when the length changed, merged.
	lo, hi := live[0].i, live[len(live)-1].i
	type span struct{ lo, hi int }
	ranges := []span{{max(lo-indexedWindowPad, 0), min(hi+indexedWindowPad+1, newN)}}
	if delta != 0 {
		slo := min(max(lo+delta-indexedWindowPad, 0), newN)
		shi := min(max(hi+delta+indexedWindowPad+1, 0), newN)
		if slo < shi {
			ranges = append(ranges, span{slo, shi})
		}
	}
	slices.SortFunc(ranges, func(a, b span) int {
		if a.lo != b.lo {
			return a.lo - b.lo
		}
		return a.hi - b.hi
	})
	merged := ranges[:1]
	for _, r := range ranges[1:] {
		if last := &merged[len(merged)-1]; r.lo <= last.hi {
			last.hi = max(last.hi, r.hi)
		} else {
			merged = append(merged, r)
		}
	}
	wanted := make(map[any]struct{}, len(live))
	for _, l := range live {
		wanted[l.k] = struct{}{}
	}
	newByKey := map[any][]int{}
	for _, r := range merged {
		for j := r.lo; j < r.hi; j++ {
			k := key(j)
			if _, ok := wanted[k]; ok {
				newByKey[k] = append(newByKey[k], j)
			}
		}
	}
	d := &indexedDiff{oldN: oldN, newN: newN}
	for _, l := range live {
		if q := newByKey[l.k]; len(q) > 0 {
			d.pairs = append(d.pairs, indexedPair{l.i, q[0]})
			newByKey[l.k] = q[1:]
		}
	}
	return d
}

// applyIndexed applies a large keyed list's change, as NSH's list effect
// does: a plain splice goes through spliceList, paired rows reorder the
// measurements sparsely (reorderIndexed), and the live cells move to their
// rows with their keys read again (moveCells).
func (ln *listNode) applyIndexed(t *Tree, d *indexedDiff, newN int, key func(int) any) {
	if d != nil && d.splice {
		t.spliceList(ln, d.at, d.removed, d.inserted, nil)
		return
	}
	if d != nil {
		ln.st.reorderIndexed(d)
	}
	ln.moveCells(d, newN, key)
}

// moveCells moves the live cells to the rows they pair with, as NSH's
// move_rows does: a cell whose row paired goes to its new index; one whose
// row went keeps its index, showing the row now there, unless another cell
// took that index; a cell at or past the new count is let go. Every
// surviving cell takes its row's key again, untracked.
func (ln *listNode) moveCells(d *indexedDiff, newN int, key func(int) any) {
	cells := ln.byIndex
	next := make(map[int]*listCell, len(cells))
	taken := make(map[int]bool, len(cells))
	for i := range cells {
		if to, ok := d.newIndex(i); ok && to >= 0 && to < newN {
			taken[to] = true
		}
	}
	for i, c := range cells {
		to, ok := d.newIndex(i)
		if !ok && i < newN && !taken[i] {
			to, ok = i, true
		}
		if !ok || to < 0 || to >= newN {
			ln.spare(c)
			continue
		}
		if to != i {
			c.index = to
			c.pos.index.Set(to)
		}
		next[to] = c
		if ln.spec.Key != nil {
			c.key, c.hasKey = Untracked(ln.owner, func() any { return key(to) }), true
		}
	}
	ln.byIndex = next
	ln.loadAt = -1
}

// reorderIndexed reorders the state's measurements as NSH's
// reorder_sparse does: only paired rows keep their measurements and place,
// every other row starts unmeasured as a new row does, and the first
// visible row that stayed among its neighbors keeps its place on screen.
func (s *listState) reorderIndexed(d *indexedDiff) {
	if d.oldN != s.count {
		s.splice(0, s.count, d.newN, nil)
		return
	}
	s.pin = nil
	s.spliceRow = 0
	// The row to keep in place: the first visible row that stayed, as
	// NSH's reorder_anchor.
	anchor, moved, fromTop, anchored := 0, 0, Points(0), false
	if s.keepsVisibleRows() && s.count > 0 && s.viewport > 0 && (!s.parent || s.offset > 0) {
		top := s.naturalOffset()
		bottom := top + s.viewport
		row := s.rows.find(max(top-s.blocks().body, 0))
		for i := min(row*s.columns, s.count-1); i < s.count && s.itemAt(i) < bottom; i++ {
			if to, ok := d.stayed(i); ok {
				anchor, moved, fromTop, anchored = i, to, s.itemAt(i)-top, true
				break
			}
		}
	}
	naturalBefore := s.naturalOffset()
	sizes := make([]Points, d.newN)
	for i := range sizes {
		sizes[i] = nan
	}
	for i, size := range s.sizes {
		if isNaN(size) {
			continue
		}
		if to, ok := d.newIndex(i); ok && to >= 0 && to < d.newN {
			sizes[to] = size
		}
	}
	s.sizes = sizes
	s.count = d.newN
	s.rebuild()
	if anchored {
		if !s.inverted && fromTop > 0 && moved > anchor {
			s.spliceRow = s.rowOf(moved) + 1
		}
		if s.inverted {
			// anchorEnd brings the natural offset back to what it was;
			// the visible rows need it moved as far as they did.
			dd := max(s.itemAt(moved)-fromTop, 0) - naturalBefore
			s.offset -= dd
			s.spliceAnchor -= dd
		} else {
			dd := s.itemAt(moved) - fromTop - s.naturalOffset()
			s.offset += dd
			s.spliceAnchor += dd
		}
	}
}
