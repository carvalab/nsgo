package core

import (
	"maps"
	"slices"
)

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

// liveKey pairs a live cell's index and cached key during indexedDiff.
type liveKey struct {
	i int
	k any
}

// readKeyUntracked invokes key(i) without subscribing the running computation
// or allocating a closure.
func (ln *listNode) readKeyUntracked(key func(int) any, i int) any {
	rt := ln.owner.rt
	prev := rt.observer
	rt.observer = nil
	k := key(i)
	rt.observer = prev
	return k
}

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
		keys := ln.prevKeys
		if cap(keys) >= n {
			keys = keys[:n]
		} else {
			keys = make([]any, n)
		}
		for i := range keys {
			keys[i] = key(i)
		}
		if len(ln.keys) == old {
			if at, removed, inserted, ok := listSplice(ln.keys, keys); ok {
				var kept keptIndex
				kept, ln.keptIn, ln.keptBuf = listKeptInto(ln.keys, keys, at, removed, inserted, ln.keptIn, ln.keptBuf)
				t.spliceList(ln, at, removed, inserted, kept)
			}
		}
		clear(ln.keys)
		ln.prevKeys = ln.keys[:0]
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
		return ln.readKeyUntracked(key, i)
	}
	d := ln.indexedDiff(old, n, readKey)
	ln.applyIndexed(t, d, n, readKey)
	if n <= indexedFullLimit {
		keys := ln.prevKeys
		if cap(keys) >= n {
			keys = keys[:n]
		} else {
			keys = make([]any, n)
		}
		for i := range keys {
			keys[i] = key(i)
		}
		clear(ln.keys)
		ln.prevKeys = ln.keys[:0]
		ln.keys = keys
	} else {
		ln.keys = nil
		ln.prevKeys = nil
		ln.keptIn = nil
		ln.keptBuf = nil
	}
}

func (ln *listNode) indexedDiff(oldN, newN int, key func(int) any) *indexedDiff {
	setSplice := func(at, removed, inserted int) *indexedDiff {
		ln.diffBuf = indexedDiff{oldN: oldN, newN: newN, splice: true, at: at, removed: removed, inserted: inserted}
		return &ln.diffBuf
	}
	structural := func() *indexedDiff {
		common := min(oldN, newN)
		return setSplice(common, oldN-common, newN-common)
	}
	if oldN == 0 && newN == 0 {
		return nil
	}
	if oldN == 0 {
		return setSplice(0, 0, newN)
	}
	if newN == 0 {
		return setSplice(0, oldN, 0)
	}
	live := ln.liveBuf[:0]
	for _, c := range ln.byIndex {
		if i := c.index; i >= 0 && i < oldN && c.hasKey {
			live = append(live, liveKey{i, c.key})
		}
	}
	rawLive := live
	defer func() {
		clear(rawLive)
		ln.liveBuf = rawLive[:0]
	}()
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
				return setSplice(0, 0, delta)
			}
			pairs := ln.pairsBuf[:0]
			for _, l := range live {
				pairs = append(pairs, indexedPair{l.i, l.i + delta})
			}
			ln.pairsBuf = pairs
			ln.diffBuf = indexedDiff{oldN: oldN, newN: newN, pairs: pairs}
			return &ln.diffBuf
		}
	}
	// The window: the live span padded on both sides, and its shifted span
	// when the length changed, merged.
	lo, hi := live[0].i, live[len(live)-1].i
	type span struct{ lo, hi int }
	var rangeArr [2]span
	rangeArr[0] = span{max(lo-indexedWindowPad, 0), min(hi+indexedWindowPad+1, newN)}
	ranges := rangeArr[:1]
	if delta != 0 {
		slo := min(max(lo+delta-indexedWindowPad, 0), newN)
		shi := min(max(hi+delta+indexedWindowPad+1, 0), newN)
		if slo < shi {
			ranges = append(ranges, span{slo, shi})
		}
	}
	if len(ranges) == 2 && (ranges[1].lo < ranges[0].lo || (ranges[1].lo == ranges[0].lo && ranges[1].hi < ranges[0].hi)) {
		ranges[0], ranges[1] = ranges[1], ranges[0]
	}
	merged := ranges[:1]
	if len(ranges) == 2 {
		if ranges[1].lo <= merged[0].hi {
			merged[0].hi = max(merged[0].hi, ranges[1].hi)
		} else {
			merged = ranges
		}
	}
	wanted := ln.wantedBuf
	if wanted == nil {
		wanted = make(map[any]struct{}, len(live))
		ln.wantedBuf = wanted
	} else {
		clear(wanted)
	}
	for _, l := range live {
		wanted[l.k] = struct{}{}
	}
	firstPos := ln.firstKeyBuf
	if firstPos == nil {
		firstPos = make(map[any]int, len(live))
		ln.firstKeyBuf = firstPos
	} else {
		clear(firstPos)
	}
	dups := ln.dupKeyBuf
	if len(dups) > 0 {
		clear(dups)
	}
	for _, r := range merged {
		for j := r.lo; j < r.hi; j++ {
			k := key(j)
			if _, ok := wanted[k]; !ok {
				continue
			}
			if prev, exists := firstPos[k]; !exists {
				firstPos[k] = j
			} else {
				if dups == nil {
					dups = make(map[any][]int)
					ln.dupKeyBuf = dups
				}
				if prev >= 0 {
					dups[k] = append(dups[k][:0], prev, j)
					firstPos[k] = -1
				} else {
					dups[k] = append(dups[k], j)
				}
			}
		}
	}
	pairs := ln.pairsBuf[:0]
	for _, l := range live {
		if pos, exists := firstPos[l.k]; exists {
			if pos >= 0 {
				pairs = append(pairs, indexedPair{l.i, pos})
				delete(firstPos, l.k)
			} else if q := dups[l.k]; len(q) > 0 {
				pairs = append(pairs, indexedPair{l.i, q[0]})
				dups[l.k] = q[1:]
			}
		}
	}
	clear(wanted)
	clear(firstPos)
	if len(dups) > 0 {
		clear(dups)
	}
	ln.pairsBuf = pairs
	ln.diffBuf = indexedDiff{oldN: oldN, newN: newN, pairs: pairs}
	return &ln.diffBuf
}

// applyIndexed applies a large keyed list's change, as NSH's list effect
// does: a plain splice goes through spliceList, paired rows reorder the
// measurements sparsely (reorderIndexed), and the live cells move to their
// rows with their keys read again (moveCells).
func (ln *listNode) applyIndexed(t *Tree, d *indexedDiff, newN int, key func(int) any) {
	if d != nil && d.splice {
		t.spliceList(ln, d.at, d.removed, d.inserted, keptIndex{})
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
	next := ln.nextByIndex
	if next == nil {
		next = make(map[int]*listCell, len(cells))
	} else {
		clear(next)
	}
	taken := ln.takenBuf
	if taken == nil {
		taken = make(map[int]bool, len(cells))
		ln.takenBuf = taken
	} else {
		clear(taken)
	}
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
			ln.drop(c)
			continue
		}
		if to != i {
			c.index = to
			c.pos.index.Set(to)
		}
		next[to] = c
		if ln.spec.Key != nil {
			c.key, c.hasKey = ln.readKeyUntracked(key, to), true
		}
	}
	clear(taken)
	if s := &ln.owner.tree().focusStart; s.list == ln {
		s.row = placeAfter(s.row, min(s.row, newN), maps.Keys(cells), d.newIndex)
	}
	clear(cells)
	ln.nextByIndex = cells
	ln.byIndex = next
	ln.reordered = true
	ln.loadAt = -1
}

// reorderIndexed reorders the state's measurements as NSH's
// reorder_sparse does: only paired rows keep their measurements and place,
// every other row starts unmeasured as a new row does, and the first
// visible row that stayed among its neighbors keeps its place on screen.
func (s *listState) reorderIndexed(d *indexedDiff) {
	if d.oldN != s.count {
		s.spliceKept(0, s.count, d.newN, keptIndex{})
		return
	}
	s.pin = nil
	s.spliceRow = 0
	// The row to keep in place: the first visible row that stayed, as
	// NSH's reorder_anchor. Lists that are no chat, resting at their start, skip
	// reorder anchoring so top reorders show instead of drifting downward.
	anchor, moved, fromTop, anchored := 0, 0, Points(0), false
	if s.keepsVisibleRows() && s.count > 0 && s.viewport > 0 && (!s.parent || s.naturalOffset() > 0) && s.anchorsHere() {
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
	var sizes []Points
	if cap(s.freshBuf) >= d.newN {
		sizes = s.freshBuf[:d.newN]
	} else {
		sizes = make([]Points, d.newN)
	}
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
	s.freshBuf = s.sizes[:0]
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
