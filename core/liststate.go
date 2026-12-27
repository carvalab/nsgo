package core

import (
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// scrollOwnership tracks whether a user gesture owns the scroll of a
// non-inverted own-viewport list that follows its end.
type scrollOwnership uint8

const (
	ownershipIdle scrollOwnership = iota
	ownershipDragging
	ownershipSettling
)

// settleQuiet is how long ownershipSettling waits without motion before
// returning to ownershipIdle in case a platform never delivers ScrollEnd.
const settleQuiet = 500 * time.Millisecond

// listState is a list's bookkeeping, as NSH's ListState: item sizes, row
// offsets, the window, anchoring, sticky rows, viewability and pinned
// scroll targets. The tree feeds it measurements and scroll offsets and
// applies what it decides to the cells.
//
// Positions run along the main axis in natural coordinates: from the
// start of the content (padding, header, rows, footer). An inverted list
// lays the same content out from the end (item 0 at the bottom) and keeps
// its distance from the end as content changes. So does a horizontal list
// right to left, whose item 0 is at the right (setMirrored); it is no chat,
// and keeps its visible rows as one left to right does.
type listState struct {
	count     int
	estimated Points
	columns   int
	// sizes are the items' measured main-axis sizes; NaN until measured.
	sizes []Points
	// freshBuf is a scratch buffer reused by spliceKept to avoid allocating a
	// temporary sizes slice on every splice.
	freshBuf []Points
	// rows holds each row's size (its largest item) plus the gap after it.
	rows   fenwick
	extras [3]listExtra
	// The content's padding along the main axis, across it, and the gaps
	// between rows and between columns.
	padStart, padEnd     Points
	crossStart, crossEnd Points
	gap, crossGap        Points
	horizontal, inverted bool
	// mirrored: a horizontal list right to left, which swaps the end item 0
	// is at (setMirrored).
	mirrored bool
	// endAligned rests the list at its end (ListAlignEnd): content
	// shorter than the viewport sits at its end, after lead.
	endAligned bool
	// followEnd is AutoscrollToBottomThreshold, or negative when the
	// list does not follow its end.
	followEnd Points
	// animateFollowEnd animates large follow-end jumps (>= viewport/4)
	// on non-inverted lists.
	animateFollowEnd bool
	// followAnim is active while an animated follow-end jump is in flight;
	// followAnimCommit is the commit that started it (tentative while that
	// commit is still measuring rows), followTarget is the last destination
	// sent, and followProgress is the furthest offset reached so moving
	// backwards cancels the motion.
	followAnim       bool
	followAnimCommit int
	followTarget     Points
	followProgress   Points
	// followCommit accumulates a single commit's follow-end growth across
	// updateList passes so an appended row whose estimate is below the
	// threshold but measures at or above it animates as one jump.
	followCommit       int
	followCommitStart  Points
	followCommitOffset Points
	followCommitBy     Points
	followCommitActive bool
	// resized tracks a viewport or cross-axis resize so AnimateFollowEnd
	// follows reflowed rows at once rather than animating after layout settles.
	resized       bool
	resizedCommit int
	crossSize     Points
	hasCross      bool
	// ownership tracks an active drag or settling release on an end-following
	// list so anchorEndStep pauses while a gesture owns the scroll.
	ownership    scrollOwnership
	settleSince  time.Time
	sticky       []int // sorted
	stickyOffset Points
	stickyNode   uint32 // the animated node stickyOffset follows, if any
	viewability  ViewabilityConfig
	// offset is the main-axis scroll offset in content coordinates;
	// viewport the viewport's length; inset the scroll view's leading and
	// trailing content insets.
	offset, viewport Points
	inset            [2]Points
	// anchoredEnd is contentLen - viewport when the offset was last
	// anchored to the end (inverted lists and followEnd); NaN before.
	anchoredEnd  Points
	spliceAnchor Points
	// The retained row (one-based) can be below the viewport's start
	// after a splice there. Rows inserted ahead of it may straddle that
	// start but must still keep it in place until the next scroll.
	spliceRow int
	pin       *listPin
	// moved is set once the user or a scroll command moved the list.
	moved bool
	// lead is the last scroll step reported, in natural coordinates:
	// positive towards the end. Paced binding binds ahead of it first.
	lead Points
	// prefetched is the item range (inclusive) OnPrefetch last covered;
	// hasPrefetched is cleared when items change non-append or columns change.
	prefetched    [2]int
	hasPrefetched bool
	// loadsAtStart: the list has OnLoadMoreAtStart, so an inverted one
	// keeps its visible rows in place while scrolled away from its start,
	// where the pages it loads arrive (keepsVisibleRows).
	loadsAtStart bool
	// parent: virtualized against the view around the list; outerStart
	// is where the list's content starts in that view's content (NaN
	// until placed), limits the list offsets the view scrolls to.
	parent     bool
	outerStart Points
	limits     [2]Points
}

// listExtra is a header, footer or empty cell's presence and size.
type listExtra struct {
	present bool
	size    Points
}

const (
	extraHeader = iota
	extraFooter
	extraEmpty
)

// listBlocks are where the blocks of a list's content start, in natural
// coordinates, and its total length.
type listBlocks struct{ header, body, footer, total Points }

// listPin is a scroll command's target, kept after the command so the
// list follows it as estimated sizes become real ones.
type listPin struct {
	end          bool // ScrollToEnd; else ScrollToIndex
	nearest      bool // RevealIndex: the least scroll that shows the row
	index        int
	viewPosition float32
	viewOffset   Points
	at           Points // the offset last sent for it
	// animating: an animated scroll the platform has not landed yet; the
	// pin follows by retargeting it.
	animating bool
}

// pinSlack is how far a reported offset may be from a pinned one and
// still count as the same: platforms round offsets to pixels.
const pinSlack Points = 1

// stickyRange is a sticky cell's travel in scroll offsets: from start it
// moves with the offset, as far as end.
type stickyRange = driver.StickyCell

var nan = Points(math.NaN())

func isNaN(p Points) bool { return p != p }

func newListState() listState {
	return listState{estimated: 50, columns: 1, followEnd: -1, anchoredEnd: nan, outerStart: nan}
}

// --- Geometry ---

func (s *listState) effective(i int) Points {
	if v := s.sizes[i]; !isNaN(v) {
		return v
	}
	return s.estimated
}

func (s *listState) rowCount() int   { return (s.count + s.columns - 1) / s.columns }
func (s *listState) rowOf(i int) int { return i / s.columns }
func (s *listState) columnOf(i int) int {
	return i % s.columns
}

// rowSize is row r's size: its largest item.
func (s *listState) rowSize(r int) Points {
	var m Points
	for i := r * s.columns; i < min((r+1)*s.columns, len(s.sizes)); i++ {
		m = max(m, s.effective(i))
	}
	return m
}

func (s *listState) rebuild() {
	n := s.rowCount()
	if cap(s.rows.vals) >= n {
		s.rows.vals = s.rows.vals[:n]
	} else {
		s.rows.vals = make([]Points, n)
	}
	for r := range s.rows.vals {
		s.rows.vals[r] = s.rowSize(r) + s.gap
	}
	s.rows.build()
}

// itemsLen is the rows' length without the gap after the last.
func (s *listState) itemsLen() Points {
	if s.count == 0 {
		return 0
	}
	return s.rows.sum(s.rowCount()) - s.gap
}

func (s *listState) blocks() listBlocks {
	at, any := s.padStart, false
	place := func(present bool, size Points) Points {
		if !present {
			return at
		}
		if any {
			at += s.gap
		}
		any = true
		here := at
		at += size
		return here
	}
	var b listBlocks
	b.header = place(s.extras[extraHeader].present, s.extras[extraHeader].size)
	if s.count > 0 {
		b.body = place(true, s.itemsLen())
	} else {
		b.body = place(s.extras[extraEmpty].present, s.extras[extraEmpty].size)
	}
	b.footer = place(s.extras[extraFooter].present, s.extras[extraFooter].size)
	b.total = at + s.padEnd
	return b
}

// contentLen is the content's length along the main axis; an inverted
// list fills what the content insets leave of its viewport so short content
// sits between them, and an end-aligned list fills its viewport.
func (s *listState) contentLen() Points {
	total := s.blocks().total
	if s.endAligned {
		return max(total, s.viewport)
	}
	if (s.inverted || s.chat()) && !s.parent {
		return max(total, max(s.viewport-s.inset[0]-s.inset[1], 0))
	}
	return total
}

// ownEnd is the end offset of a list in its own scroll view: the content's
// end plus the trailing inset at the viewport's end, clamped at the negative
// leading inset for content too short to scroll.
func (s *listState) ownEnd() Points {
	return max(s.contentLen()+s.inset[1]-s.viewport, -s.inset[0])
}

// lead is the room before the content of an end-aligned list shorter
// than its viewport.
func (s *listState) leadRoom() Points {
	if !s.endAligned {
		return 0
	}
	return max(s.viewport-s.blocks().total, 0)
}

// toContent is the content coordinate of a span at natural position at.
func (s *listState) toContent(at, size Points) Points {
	if s.inverted {
		return s.contentLen() - s.leadRoom() - at - size
	}
	return at + s.leadRoom()
}

// setMirrored says whether the list runs right to left along its axis: its
// items start at the other end. A list already shown keeps its first visible
// item.
func (s *listState) setMirrored(mirrored bool) {
	if mirrored == s.mirrored {
		return
	}
	if s.viewport > 0 && s.pin == nil {
		if i, _, ok := s.position(); ok {
			s.pin = &listPin{index: i}
		}
	}
	s.cancelFollowAnim()
	s.mirrored, s.inverted = mirrored, !s.inverted
	s.anchoredEnd, s.spliceRow = nan, 0
}

// chat reports whether the list is List.Inverted, whichever end that puts
// item 0 at: it keeps showing item 0 while at it.
func (s *listState) chat() bool { return s.inverted != s.mirrored }

// naturalOffset is the viewport's start in natural coordinates. For an
// inverted list that has been anchored, s.offset is relative to
// s.anchoredEnd until anchorEnd reconciles contentLen changes, so
// anchoredEnd - inset[1] - offset stays invariant across uncommitted content
// changes and equals -inset[1] at rest.
func (s *listState) naturalOffset() Points {
	if s.inverted {
		if !isNaN(s.anchoredEnd) {
			return s.anchoredEnd - s.inset[1] - s.offset - s.leadRoom()
		}
		return s.contentLen() - s.offset - s.viewport - s.leadRoom()
	}
	return s.offset - s.leadRoom()
}

// position is the item the viewport starts in, from the side item 0 is
// on, and how far past its start the viewport starts: index 0 and a
// negative offset in a header before it; false without items.
func (s *listState) position() (index int, offset Points, ok bool) {
	if s.count == 0 {
		return 0, 0, false
	}
	at := s.naturalOffset()
	if body := s.blocks().body; at < body {
		return 0, at - body, true
	}
	first, _, ok := s.itemsIn(at, at)
	if !ok {
		first = s.count - 1
	}
	return first, at - s.itemAt(first), true
}

// itemAt is item i's natural position: its row's start.
func (s *listState) itemAt(i int) Points {
	return s.blocks().body + s.rows.sum(s.rowOf(i))
}

func (s *listState) rowExtent(i int) Points { return s.rowSize(s.rowOf(i)) }

// column is where column col starts across the list and its width, for
// a list cross long.
func (s *listState) column(cross Points, col int) (Points, Points) {
	n := Points(s.columns)
	w := max((cross-s.crossStart-s.crossEnd-s.crossGap*(n-1))/n, 0)
	return s.crossStart + Points(col)*(w+s.crossGap), w
}

// fullWidth is the span of the header, footer and empty cell across.
func (s *listState) fullWidth(cross Points) (Points, Points) {
	return s.crossStart, max(cross-s.crossStart-s.crossEnd, 0)
}

// --- Updates ---

func (s *listState) setCount(count int) {
	if count == s.count {
		return
	}
	if count < s.count {
		s.hasPrefetched = false
	}
	if count < len(s.sizes) {
		s.sizes = s.sizes[:count]
	}
	for len(s.sizes) < count {
		s.sizes = append(s.sizes, nan)
	}
	s.count = count
	s.rebuild()
}

func (s *listState) setColumns(n int) {
	n = max(n, 1)
	if n != s.columns {
		s.columns = n
		s.spliceRow = 0
		s.hasPrefetched = false
		for i := range s.sizes {
			s.sizes[i] = nan
		}
		s.rebuild()
	}
}

func (s *listState) setSticky(indices []int) {
	sticky := slices.Clone(indices)
	slices.Sort(sticky)
	s.sticky = slices.Compact(sticky)
}

// splice replaces removed items at at by inserted new ones; kept maps the replaced items that come back among the inserted ones to their new indices (listKept). Measurements follow the items that stay, and when the change is above the first visible item, or that item stays, the visible content keeps its place (spliceAnchor).
func (s *listState) splice(at, removed, inserted int, kept map[int]int) {
	if len(kept) == 0 {
		s.spliceKept(at, removed, inserted, keptIndex{})
		return
	}
	clampedAt := min(at, s.count)
	clampedRemoved := min(removed, s.count-clampedAt)
	to := make([]int32, clampedRemoved)
	count := 0
	for from, dst := range kept {
		if from >= clampedAt && from < clampedAt+clampedRemoved {
			to[from-clampedAt] = int32(dst + 1)
			count++
		}
	}
	s.spliceKept(at, removed, inserted, keptIndex{at: clampedAt, to: to, count: count})
}

func (s *listState) spliceKept(at, removed, inserted int, kept keptIndex) {
	at = min(at, s.count)
	removed = min(removed, s.count-at)
	if removed == 0 && inserted == 0 {
		return
	}
	// Rows replaced or moved: the lookahead starts over. A pure append at
	// the end leaves the rows it named where they were.
	if removed != 0 || at != s.count {
		s.hasPrefetched = false
	}
	replaced := s.endAligned && removed == s.count && kept.count == 0 && inserted > 0
	s.pin = nil
	s.spliceRow = 0
	// The first visible item that kept its place among its neighbors, and
	// where it is in the viewport. Lists that are no chat, resting at
	// their start (naturalOffset at -startInset, within pinSlack), skip
	// splice anchoring so top reorders or prepends show instead of drifting
	// downward, unless they load earlier rows (anchorsHere). A chat at its
	// start (item 0 in view at the bottom) keeps its distance from the end
	// instead, so what arrives there shows. In its parent's viewport, only
	// while the list's start is scrolled past.
	oldCount := s.count
	newIndex := func(i int) (int, bool) {
		if i < 0 || i >= oldCount {
			return 0, false
		}
		if i < at {
			return i, true
		}
		if i >= at+removed {
			return i - removed + inserted, true
		}
		return kept.get(i)
	}
	spliceStayed := func(i int) (int, bool) {
		to, ok := newIndex(i)
		if !ok {
			return 0, false
		}
		before, beforeOK := newIndex(i - 1)
		after, afterOK := newIndex(i + 1)
		if (beforeOK && before >= to) || (afterOK && after <= to) {
			return 0, false
		}
		return to, true
	}
	anchor, moved, fromTop, anchored := 0, 0, Points(0), false
	if !replaced && s.keepsVisibleRows() && s.count > 0 && s.viewport > 0 && (!s.parent || s.naturalOffset() > 0) && s.anchorsHere() {
		top := s.naturalOffset()
		bottom := top + s.viewport
		row := s.rows.find(max(top-s.blocks().body, 0))
		for i := min(row*s.columns, s.count-1); i < s.count && s.itemAt(i) < bottom; i++ {
			if to, ok := spliceStayed(i); ok {
				anchor, moved, fromTop, anchored = i, to, s.itemAt(i)-top, true
				break
			}
		}
	}
	naturalBefore := s.naturalOffset()
	var fresh []Points
	if inserted > 0 {
		if cap(s.freshBuf) >= inserted {
			s.freshBuf = s.freshBuf[:inserted]
		} else {
			s.freshBuf = make([]Points, inserted)
		}
		fresh = s.freshBuf
		for i := range fresh {
			fresh[i] = nan
		}
		if kept.count > 0 {
			for off, v := range kept.to {
				if v != 0 {
					fresh[int(v)-1-at] = s.sizes[at+off]
				}
			}
		}
	}
	s.sizes = slices.Replace(s.sizes, at, at+removed, fresh...)
	s.count = s.count - removed + inserted
	s.rebuild()
	if replaced {
		// A new dataset starts at the end, as when the list opened.
		s.pin = &listPin{end: true}
	}
	if anchored {
		if !s.inverted && fromTop > 0 && moved > anchor {
			s.spliceRow = s.rowOf(moved) + 1
		}
		if s.inverted {
			// anchorEnd brings the natural offset back to what it was;
			// the visible rows need it moved as far as they did.
			d := max(s.itemAt(moved)-fromTop, -s.inset[1]) - naturalBefore
			s.offset -= d
			s.spliceAnchor -= d
		} else {
			d := s.itemAt(moved) - fromTop - s.naturalOffset()
			s.offset += d
			s.spliceAnchor += d
		}
	}
}

// anchorsHere reports whether a change to the rows may keep the visible
// ones in place where the list is scrolled: not for a list resting at its
// start, unless it is a chat or loads what comes before its rows, which
// would otherwise show there as they arrive and have it ask for more.
func (s *listState) anchorsHere() bool {
	return s.chat() || s.loadsAtStart || s.naturalOffset()+s.startInset() > pinSlack
}

// keepsVisibleRows reports whether changes before the viewport keep the
// visible rows in place: always for a list that is no chat. A chat keeps
// its distance from item 0's end (the bottom) unless it loads at its start
// and is laid out and scrolled away from it: at its start (naturalOffset ==
// -startInset) it keeps showing item 0, its newest message.
func (s *listState) keepsVisibleRows() bool {
	if s.inverted && isNaN(s.anchoredEnd) {
		return false
	}
	return !s.chat() || s.loadsAtStart && s.naturalOffset()+s.startInset() > pinSlack
}

// startInset is the content inset at item 0's end.
func (s *listState) startInset() Points {
	if s.inverted {
		return s.inset[1]
	}
	return s.inset[0]
}

// beforeViewportChanged is the scroll that keeps the visible rows in
// place, when keep, after something before the viewport changed by d at
// natural offset natural. An inverted list cancels what anchorEnd will
// scroll to keep its distance from the end, without passing its start.
func (s *listState) beforeViewportChanged(keep bool, d, natural Points) Points {
	switch {
	case !keep:
		return 0
	case s.inverted:
		return -max(d, -(natural + s.inset[1]))
	}
	return d
}

// takeSpliceAnchor returns the scroll a splice asked for, once.
func (s *listState) takeSpliceAnchor() Points {
	d := s.spliceAnchor
	s.spliceAnchor = 0
	return d
}

// measured records item i's size and returns the change when its row
// lies wholly before the viewport, which the list scrolls by so the
// visible content stays put.
func (s *listState) measured(i int, size Points) Points {
	if i >= len(s.sizes) || s.sizes[i] == size {
		return 0
	}
	row := s.rowOf(i)
	before := s.rowSize(row)
	start := s.itemAt(i)
	natural := s.naturalOffset()
	unseen := isNaN(s.sizes[i])
	// An inverted list lays its rows out from the bottom, but each row still
	// reads from its top: an already-measured row ending below the viewport's
	// top keeps its top in place so the rows above it stay put.
	readFromTop := s.chat() && s.inverted && !unseen && start+before <= natural+s.viewport
	keep := ((start < natural && start+before <= natural) || readFromTop) && s.keepsVisibleRows()
	if s.spliceRow != 0 {
		keep = row+1 < s.spliceRow
	}
	s.sizes[i] = size
	d := s.rowSize(row) - before
	if d != 0 {
		s.rows.set(row, s.rows.at(row)+d)
	}
	return s.beforeViewportChanged(keep, d, natural)
}

// measuredExtra records an extra cell's size, anchoring as measured does.
func (s *listState) measuredExtra(kind int, size Points) Points {
	b := s.blocks()
	natural, keeps := s.naturalOffset(), s.keepsVisibleRows()
	e := &s.extras[kind]
	if e.size == size {
		return 0
	}
	d := size - e.size
	e.size = size
	at := b.header
	switch kind {
	case extraFooter:
		at = b.footer
	case extraEmpty:
		at = b.body
	}
	// Wholly before the viewport's start, as it was before the change.
	keep := keeps && at < natural && at+size-d <= natural
	return s.beforeViewportChanged(keep || kind == extraHeader && s.spliceRow != 0, d, natural)
}

// measuredItem is an item index and its newly laid-out main-axis size.
type measuredItem struct {
	index int
	size  Points
}

// preViewportRowCount returns the number of rows wholly before natural in
// the current layout (rows r with 0 <= r < beforeRow).
func (s *listState) preViewportRowCount(natural Points) int {
	if s.spliceRow != 0 {
		return max(s.spliceRow-1, 0)
	}
	if s.count == 0 {
		return 0
	}
	body := s.blocks().body
	if natural <= body {
		return 0
	}
	r := min(s.rows.find(natural-body), s.rowCount())
	for r < s.rowCount() {
		start := body + s.rows.sum(r)
		if !(start < natural && start+s.rowSize(r) <= natural) {
			break
		}
		r++
	}
	for r > 0 {
		start := body + s.rows.sum(r-1)
		if start < natural && start+s.rowSize(r-1) <= natural {
			break
		}
		r--
	}
	return r
}

// measureBatch records a batch of laid-out item and extra sizes against the
// pre-pass viewport boundary, updates s.offset once for all pre-viewport
// changes, and returns that anchoring scroll delta.
func (s *listState) measureBatch(items []measuredItem, extras [3]Points, hasExtra [3]bool) Points {
	if len(items) == 0 && !hasExtra[0] && !hasExtra[1] && !hasExtra[2] {
		return 0
	}
	natural := s.naturalOffset()
	keeps := s.keepsVisibleRows()
	keepRows := keeps || s.spliceRow != 0
	beforeRow := 0
	if keepRows {
		beforeRow = s.preViewportRowCount(natural)
	}
	b := s.blocks()
	var extraBefore [3]bool
	for kind := range s.extras {
		if !hasExtra[kind] {
			continue
		}
		at := [...]Points{b.header, b.footer, b.body}[kind]
		extraBefore[kind] = keeps && at < natural && at+s.extras[kind].size <= natural ||
			kind == extraHeader && s.spliceRow != 0
	}

	slices.SortFunc(items, func(a, b measuredItem) int { return a.index - b.index })
	var beforeDelta Points
	for _, m := range items {
		if m.index < 0 || m.index >= len(s.sizes) || s.sizes[m.index] == m.size {
			continue
		}
		row := s.rowOf(m.index)
		before := s.rowSize(row)
		s.sizes[m.index] = m.size
		if d := s.rowSize(row) - before; d != 0 {
			s.rows.set(row, s.rows.at(row)+d)
			if keepRows && row < beforeRow {
				beforeDelta += d
			}
		}
	}
	for kind := range s.extras {
		if !hasExtra[kind] {
			continue
		}
		e := &s.extras[kind]
		if e.size == extras[kind] {
			continue
		}
		d := extras[kind] - e.size
		e.size = extras[kind]
		if extraBefore[kind] {
			beforeDelta += d
		}
	}
	if beforeDelta == 0 {
		return 0
	}
	anchor := s.beforeViewportChanged(true, beforeDelta, natural)
	s.offset += anchor
	return anchor
}

// watchesScrollOwnership reports whether the list mounts scroll lifecycle
// events for itself to pause following its end while a user gesture owns the
// scroll: own-viewport lists other than chats that follow their end.
func (s *listState) watchesScrollOwnership() bool {
	return !s.parent && !s.chat() && s.followEnd >= 0
}

// scrollLifecycle updates gesture ownership for a scroll lifecycle event.
func (s *listState) scrollLifecycle(kind driver.EventKind, now time.Time) {
	switch kind {
	case driver.EventScrollDragStart:
		s.ownership = ownershipDragging
		s.pin = nil
		s.cancelFollowAnim()
	case driver.EventScrollDragEnd:
		if s.ownership == ownershipDragging {
			s.ownership = ownershipSettling
			s.settleSince = now
		}
	case driver.EventMomentumStart:
		if s.ownership != ownershipDragging {
			s.ownership = ownershipSettling
			s.settleSince = now
		}
		s.pin = nil
	case driver.EventScrollEnd:
		if s.ownership != ownershipDragging {
			s.ownership = ownershipIdle
		}
	}
}

// commandScrolled lets a programmatic scroll command reclaim scroll ownership:
// ScrollToEnd reclaims even mid-drag; ScrollTo and ScrollToIndex clear only a
// settling release while leaving an active drag intact.
func (s *listState) commandScrolled(toEnd bool) {
	if toEnd || s.ownership == ownershipSettling {
		s.ownership = ownershipIdle
	}
}

// userOwnsScroll reports whether an active drag or settling release owns the
// scroll, healing a quiet settling release after settleQuiet.
func (s *listState) userOwnsScroll(now time.Time) bool {
	switch s.ownership {
	case ownershipIdle:
		return false
	case ownershipDragging:
		return true
	case ownershipSettling:
		if !now.IsZero() && now.Sub(s.settleSince) >= settleQuiet {
			s.ownership = ownershipIdle
			return false
		}
		return true
	}
	return false
}

// anchorEnd keeps an inverted list's distance from the end of its
// content, starting at the end, and keeps a list that follows its end at
// it while within the threshold. It returns how far to scroll.
func (s *listState) anchorEnd() Points {
	by, _, _, _ := s.anchorEndStep(0, 0, false, time.Time{})
	return by
}

// anchorEndStep updates end anchoring for commit, given beforeAnchor already
// applied to s.offset by pre-viewport measurements and splices in this pass.
// When allowAnimate is true and animateFollowEnd is enabled on a non-inverted
// list without an active pin, a single commit moving the end forward by at
// least a quarter of the viewport returns an animated destination to
// (hasTo && animated) instead of snapping immediately, and further growth
// while animating retargets it. Steps caused by the list's own resize follow
// immediately without animating. While a user gesture owns the scroll,
// anchorEndStep records the new anchoredEnd and returns without moving.
func (s *listState) anchorEndStep(commit int, beforeAnchor Points, allowAnimate bool, now time.Time) (by, to Points, hasTo, animated bool) {
	resized := s.resized || (commit != 0 && s.resizedCommit == commit)
	s.resized = false
	if s.viewport <= 0 {
		s.ownership = ownershipIdle
		return 0, 0, false, false
	}
	end := s.ownEnd()
	if !s.inverted {
		if s.followEnd < 0 {
			return 0, 0, false, false
		}
		was := s.anchoredEnd
		s.anchoredEnd = end
		if isNaN(was) {
			s.followCommit = commit
			s.followCommitActive = false
			s.followCommitBy = 0
			return 0, 0, false, false
		}
		if s.userOwnsScroll(now) {
			s.cancelFollowAnim()
			return 0, 0, false, false
		}
		if beforeAnchor != 0 {
			was += beforeAnchor
			if s.followAnim {
				s.followTarget += beforeAnchor
				s.followProgress += beforeAnchor
			}
			if s.followCommit == commit && s.followCommitActive {
				s.followCommitStart += beforeAnchor
				s.followCommitOffset += beforeAnchor
			}
		}
		if s.pin != nil {
			s.cancelFollowAnim()
			return 0, 0, false, false
		}
		canAnimate := allowAnimate && s.animateFollowEnd && !resized
		if s.followAnim {
			if commit != 0 && s.followAnimCommit == commit {
				// Still inside the commit that tentatively started followAnim:
				// nothing has been sent to the platform yet, so re-evaluate
				// against the measured single-commit growth.
				endDelta := end - s.followCommitStart
				if canAnimate && endDelta >= s.viewport/4 && end > s.followCommitOffset {
					if end != s.followTarget || beforeAnchor != 0 {
						s.followTarget = end
						return 0, end, true, true
					}
					return 0, 0, false, false
				}
				s.followAnim = false
				s.followAnimCommit = 0
				if endDelta == 0 {
					return 0, 0, false, false
				}
				d := end - s.offset
				if d == 0 {
					return 0, 0, false, false
				}
				s.offset = end
				s.followCommitBy += d
				return d, 0, false, false
			}
			// An animated follow-end scroll is already in flight on the platform.
			if !canAnimate || end <= s.offset {
				s.followAnim = false
				s.followAnimCommit = 0
				s.offset = end
				return 0, end, true, false
			}
			if end != s.followTarget || beforeAnchor != 0 {
				s.followTarget = end
				return 0, end, true, true
			}
			return 0, 0, false, false
		}
		if commit == 0 || s.followCommit != commit {
			s.followCommit = commit
			s.followCommitBy = 0
			s.followCommitStart = was
			s.followCommitOffset = s.offset
			s.followCommitActive = was-s.offset <= s.followEnd
		}
		if !s.followCommitActive {
			return 0, 0, false, false
		}
		endDelta := end - s.followCommitStart
		if endDelta == 0 {
			return 0, 0, false, false
		}
		if canAnimate && endDelta >= s.viewport/4 && end > s.followCommitOffset {
			undo := -s.followCommitBy
			s.offset = s.followCommitOffset
			s.followCommitBy = 0
			s.followAnim = true
			s.followAnimCommit = commit
			s.followTarget = end
			s.followProgress = min(s.offset, s.followCommitStart)
			return undo, end, true, true
		}
		// At the end, it stays there as the content grows or shrinks:
		// scroll views keep an offset past content that shrank.
		d := end - s.offset
		if d == 0 {
			return 0, 0, false, false
		}
		s.offset = end
		s.followCommitBy += d
		return d, 0, false, false
	}
	var d Points
	if isNaN(s.anchoredEnd) {
		if s.parent {
			// The view around it says where it starts.
			s.anchoredEnd = end
			return 0, 0, false, false
		}
		d = end - s.offset
	} else if last := s.endOffset(); !s.chat() && s.followEnd >= 0 && s.pin == nil && end != s.anchoredEnd &&
		!s.userOwnsScroll(now) && s.offset-beforeAnchor-last <= s.followEnd {
		// Right to left the last item is at the left, which stays where it is as rows arrive there.
		d = last - s.offset
	} else {
		d = end - s.anchoredEnd
	}
	s.anchoredEnd = end
	s.offset += d
	return d, 0, false, false
}

func (s *listState) cancelFollowAnim() {
	s.followAnim = false
	s.followAnimCommit = 0
	s.followCommit = 0
	s.followCommitActive = false
	s.followCommitBy = 0
}

func (s *listState) endFollowAnim() {
	s.followAnim = false
	s.followAnimCommit = 0
}

// jump moves the list to offset ahead of the platform: the window
// follows it at once, and inverted lists anchor to it.
func (s *listState) jump(offset Points) {
	s.spliceRow = 0
	s.cancelFollowAnim()
	s.offset = offset
	if s.inverted {
		s.anchoredEnd = s.ownEnd()
	}
}

// offsetLimits are the offsets the list scrolls to: its content's, or in
// its parent's viewport its view's, in the list's coordinates.
func (s *listState) offsetLimits() (Points, Points) {
	if s.parent {
		return s.limits[0], s.limits[1]
	}
	return -s.inset[0], s.ownEnd()
}

func (s *listState) clamped(offset Points) Points {
	lo, hi := s.offsetLimits()
	return min(max(offset, lo), hi)
}

// offsetForIndex is the offset that shows item index at viewPosition (0
// the viewport's start, 1 its end), shifted by viewOffset.
func (s *listState) offsetForIndex(index int, viewPosition float32, viewOffset Points) Points {
	index = min(index, max(s.count-1, 0))
	size := s.rowSize(s.rowOf(index))
	at := s.toContent(s.itemAt(index), size)
	free := s.viewport - size
	var offset Points
	if s.inverted {
		offset = at - Points(1-viewPosition)*free + viewOffset
	} else {
		offset = at - Points(viewPosition)*free - viewOffset
	}
	return s.clamped(offset)
}

func (s *listState) endOffset() Points {
	switch {
	case s.inverted:
		return -s.inset[0]
	case s.parent:
		return min(max(s.contentLen()-s.viewport, s.limits[0]), s.limits[1])
	}
	return s.ownEnd()
}

func (s *listState) targetOffset(p *listPin) Points {
	if p.end {
		return s.endOffset()
	}
	if p.nearest {
		return s.nearestOffset(p.index)
	}
	return s.offsetForIndex(p.index, p.viewPosition, p.viewOffset)
}

// nearestOffset is the offset nearest the list's that shows item index
// whole, as Reveal's ScrollAlignNearest: the list's own while it does,
// and the one showing the item's start when it is longer than the
// viewport.
func (s *listState) nearestOffset(index int) Points {
	start, end := s.offsetForIndex(index, 0, 0), s.offsetForIndex(index, 1, 0)
	if s.rowSize(s.rowOf(min(index, max(s.count-1, 0)))) > s.viewport {
		return start
	}
	return min(max(s.offset, min(start, end)), max(start, end))
}

// movedTo records the offset the platform reports, with every scroll the
// core issued applied when settled: a pinned target the list is away
// from then was left by the user.
//
// A splice moves the offset at once, but its scroll goes out with the next commit, so a report that comes in between lacks it: the offset adds it, while the scrolls already sent are compared with the report itself. Without it an end-following list would seem to be at its end already, and the splice's scroll would then take it away from there. In its parent's viewport the list reads its view's offset anew in each update (setOuter).
func (s *listState) movedTo(at Points, settled bool, now time.Time) {
	reported := at
	if !s.parent {
		at += s.spliceAnchor
	}
	if step := at - s.offset; step != 0 {
		if s.ownership == ownershipSettling && !now.IsZero() {
			s.settleSince = now
		}
		if s.inverted {
			step = -step
		}
		s.lead = step
	}
	if abs32(at-s.offset) > pinSlack {
		// Not a platform's rounding: the user scrolled.
		s.moved = true
		s.spliceRow = 0
	}
	s.offset = at
	if s.followAnim {
		switch {
		case reported < s.followProgress-pinSlack:
			s.endFollowAnim()
		case settled && abs32(reported-s.followTarget) <= pinSlack:
			s.endFollowAnim()
		case reported > s.followProgress:
			s.followProgress = reported
		}
	}
	p := s.pin
	if p == nil || !settled {
		return
	}
	if abs32(reported-p.at) <= pinSlack {
		p.animating = false
	} else if !p.animating {
		s.pin = nil
	}
}

// followPin is how a pinned list follows its target after measurements: by is a scroll to add to the anchoring one, to an animated scroll's new target, which replaces the anchoring scroll. The pin ends once the list is there and every item in the viewport is measured.
//
// An animated scroll is sent its target again whenever the list anchors, even when the target is where it was: the platform eases to an absolute offset, and a scroll by on the way lands only where the platform carries the ease along with it. Sent as a new target, the anchoring is in the offset the ease ends at on every platform (#2719).
func (s *listState) followPin(anchored Points) (by Points, to Points, retarget bool) {
	p := s.pin
	if p == nil || s.viewport <= 0 {
		return 0, 0, false
	}
	target := s.targetOffset(p)
	if p.animating {
		if anchored != 0 || abs32(target-p.at) > pinSlack {
			p.at = target
			return 0, target, true
		}
		return 0, 0, false
	}
	d := target - s.offset
	if d != 0 {
		s.jump(target)
	}
	p.at = target
	if s.viewportMeasured() {
		s.pin = nil
	}
	return d, 0, false
}

func (s *listState) viewportMeasured() bool {
	start := s.naturalOffset()
	first, last, ok := s.itemsIn(start, start+s.viewport)
	if !ok {
		return true
	}
	return !slices.ContainsFunc(s.sizes[first:last+1], isNaN)
}

// setOuter places a list in its parent's viewport: its content starts at
// start of the view's content, which is at offset with a viewport that
// long and scrolls between minOffset and maxOffset.
func (s *listState) setOuter(start, offset, viewport, minOffset, maxOffset Points, settled bool, now time.Time) {
	if shift := start - s.outerStart; shift != 0 && !isNaN(shift) && s.pin != nil {
		// The list moving in its view is no scroll of the user's.
		s.pin.at -= shift
	}
	s.outerStart = start
	s.limits = [2]Points{minOffset - start, max(maxOffset-start, minOffset-start)}
	s.viewport = viewport
	s.movedTo(offset-start, settled, now)
}

// --- Window ---

// itemsIn returns the items of the rows overlapping the natural span
// start to end.
func (s *listState) itemsIn(start, end Points) (first, last int, ok bool) {
	if s.count == 0 {
		return 0, 0, false
	}
	body := s.blocks().body
	if end < body || start > body+s.itemsLen() {
		return 0, 0, false
	}
	firstRow := min(s.rows.find(max(start-body, 0)), s.rowCount()-1)
	// Rows of zero stride share their offset with the following row; walk back
	// so a row measured at zero height stays in the render window.
	for firstRow > 0 && s.rows.sum(firstRow-1) == s.rows.sum(firstRow) {
		firstRow--
	}
	lastRow := min(s.rows.find(max(end-body, 0)), s.rowCount()-1)
	return firstRow * s.columns, min((lastRow+1)*s.columns-1, s.count-1), true
}

// overscan returns how far beyond the viewport, on each side, items stay
// rendered: one viewport capped at listMaxOverscan.
func (s *listState) overscan() Points {
	return min(s.viewport*listOverscan, listMaxOverscan)
}

// window returns the items to render: the viewport and overscan either
// side, the pinned sticky item and the one before it.
func (s *listState) window() (first, last int, ok bool, sticky []int) {
	if s.count == 0 || s.viewport <= 0 {
		return 0, 0, false, nil
	}
	at := s.naturalOffset()
	over := s.overscan()
	first, last, ok = s.itemsIn(at-over, at+s.viewport+over)
	if a, found := s.activeSticky(); found {
		sticky = append(sticky, a)
		// Scrolled back, the one before shows at once, pushed by it.
		if k := slices.Index(s.sticky, a); k > 0 {
			sticky = append(sticky, s.sticky[k-1])
		}
	}
	return first, last, ok, sticky
}

// listOverscan is how far beyond the viewport cells stay rendered, in
// viewports, capped at listMaxOverscan points per side.
const (
	listOverscan             = 1
	listMaxOverscan   Points = 1000
	prefetchLookahead        = 6
)

// listRetain is how much farther than listOverscan a list with RetainNearbyRows keeps rows it has already bound, in viewports.
const listRetain = 3

// lookahead returns the inclusive item range of the prefetchLookahead rows
// just past the render window in the direction of travel (towards the end
// until the user scrolls back).
func (s *listState) lookahead() (first, last int, ok bool) {
	if s.count == 0 || s.viewport <= 0 {
		return 0, 0, false
	}
	at := s.naturalOffset()
	over := s.overscan()
	wFirst, wLast, wOK := s.itemsIn(at-over, at+s.viewport+over)
	if !wOK {
		return 0, 0, false
	}
	firstRow, lastRow := s.rowOf(wFirst), s.rowOf(wLast)
	rows := s.rowCount()
	var from, to int
	if s.lead < 0 {
		if firstRow <= 0 {
			return 0, 0, false
		}
		from, to = max(firstRow-prefetchLookahead, 0), firstRow-1
	} else {
		if lastRow+1 >= rows {
			return 0, 0, false
		}
		from, to = lastRow+1, min(lastRow+prefetchLookahead, rows-1)
	}
	return from * s.columns, min((to+1)*s.columns-1, s.count-1), true
}

// prefetch returns the newly entered inclusive item ranges in the
// prefetchLookahead rows past the render window (at most two when the
// lookahead grew on both sides of the previous one).
func (s *listState) prefetch() (ranges [2][2]int, count int) {
	first, last, ok := s.lookahead()
	prev, hadPrev := s.prefetched, s.hasPrefetched
	s.prefetched, s.hasPrefetched = [2]int{first, last}, ok
	if !ok {
		return ranges, 0
	}
	if hadPrev && prev[0] <= last && first <= prev[1] {
		if first < prev[0] {
			ranges[count] = [2]int{first, prev[0] - 1}
			count++
		}
		if last > prev[1] {
			ranges[count] = [2]int{prev[1] + 1, last}
			count++
		}
		return ranges, count
	}
	ranges[0] = [2]int{first, last}
	return ranges, 1
}

// urgentSpan is the natural span whose rows bind in the commit that shows
// them: the viewport, and ahead of it in the scroll direction twice the
// last step, what a fling's next frames show. A step longer than the
// viewport is a jump: only the viewport. The rest of the window binds
// paced (Tree.pace).
func (s *listState) urgentSpan() (start, end Points) {
	at := s.naturalOffset()
	step := abs32(s.lead)
	ahead := Points(0)
	if step <= s.viewport {
		ahead = min(2*step, s.overscan())
	}
	if s.lead > 0 {
		return at, at + s.viewport + ahead
	}
	return at - ahead, at + s.viewport
}

// overlaps reports whether item i's row overlaps the natural span start
// to end.
func (s *listState) overlaps(i int, start, end Points) bool {
	top := s.itemAt(i)
	return top < end && top+s.rowExtent(i) > start
}

// paceOrder sorts waiting items to bind nearest the viewport first, on
// the side the list scrolls towards before the other.
func (s *listState) paceOrder(items []int) {
	at := s.naturalOffset()
	top, bottom := at, at+s.viewport
	forward := s.lead >= 0
	key := func(i int) (bool, Points) {
		start := s.itemAt(i)
		if start >= bottom {
			return !forward, start - bottom
		}
		return forward, max(top-(start+s.rowExtent(i)), 0)
	}
	slices.SortFunc(items, func(a, b int) int {
		behindA, da := key(a)
		behindB, db := key(b)
		switch {
		case behindA != behindB:
			if behindA {
				return 1
			}
			return -1
		case da < db:
			return -1
		case da > db:
			return 1
		}
		return a - b
	})
}

func (s *listState) stickyEnabled() bool {
	return len(s.sticky) > 0 && s.columns == 1 && !s.chat()
}

// activeSticky is the sticky item pinned now: the last one starting
// before the viewport's start plus the sticky offset.
func (s *listState) activeSticky() (int, bool) {
	if !s.stickyEnabled() {
		return 0, false
	}
	at := s.naturalOffset() + s.stickyOffset
	active, found := 0, false
	for _, i := range s.sticky {
		if i >= s.count || s.itemAt(i) > at {
			break
		}
		active, found = i, true
	}
	return active, found
}

// stickyRange is sticky item index's travel: from where it reaches the
// sticky offset from the viewport's start to where the next sticky item
// pushes it out. In its parent's viewport it is in the view's offsets,
// and the last one stops where its end meets the end of the list's
// content.
func (s *listState) stickyRange(index int, cell NodeID, size Points) stickyRange {
	start := s.itemAt(index) - s.stickyOffset
	end := Points(math.Inf(1))
	if k := slices.IndexFunc(s.sticky, func(i int) bool { return i > index && i < s.count }); k >= 0 {
		end = max(s.itemAt(s.sticky[k])-size-s.stickyOffset, start)
	} else if s.parent {
		end = max(s.blocks().total-s.padEnd-size-s.stickyOffset, start)
	}
	if s.inverted {
		// Right to left it pins to the viewport's right, as a view does to an end inset.
		travel := end - start
		start = s.toContent(s.itemAt(index), size) + size + s.stickyOffset - s.viewport
		end = start - travel
	}
	if s.parent {
		start += s.outerStart
		end += s.outerStart
	}
	return stickyRange{Cell: cell, Start: start, End: end, Node: s.stickyNode, Inset: s.stickyOffset}
}

// viewableItems are the items viewable under the list's viewability
// config, as React Native's ViewabilityHelper decides.
func (s *listState) viewableItems() (first, last int, ok bool) {
	if s.viewport <= 0 {
		return 0, 0, false
	}
	top := s.naturalOffset()
	bottom := top + s.viewport
	first, last, ok = s.itemsIn(top, bottom)
	if !ok {
		return 0, 0, false
	}
	viewable := func(row int) bool {
		start := s.itemAt(row * s.columns)
		size := s.rowSize(row)
		end := start + size
		if start >= top && end <= bottom {
			return true
		}
		pixels := max(min(end, bottom)-max(start, top), 0)
		var percent, threshold float32
		switch c := &s.viewability; {
		case c.ViewAreaCoveragePercentThreshold > 0:
			percent, threshold = float32(100*pixels/s.viewport), c.ViewAreaCoveragePercentThreshold
		case c.ItemVisiblePercentThreshold > 0:
			percent, threshold = float32(100*pixels/max(size, 1e-6)), c.ItemVisiblePercentThreshold
		default:
			return pixels > 0
		}
		return percent >= threshold
	}
	firstRow, lastRow := s.rowOf(first), s.rowOf(last)
	for firstRow <= lastRow && !viewable(firstRow) {
		firstRow++
	}
	for lastRow >= firstRow && !viewable(lastRow) {
		lastRow--
	}
	if firstRow > lastRow {
		return 0, 0, false
	}
	return firstRow * s.columns, min((lastRow+1)*s.columns-1, s.count-1), true
}

// listSplice returns how the keys changed from old to new: removed items
// at at replaced by inserted ones, by the common start and end, and false
// when they are the same.
func listSplice(old, new []any) (at, removed, inserted int, changed bool) {
	n := min(len(old), len(new))
	for at < n && old[at] == new[at] {
		at++
	}
	end := 0
	for end < n-at && old[len(old)-1-end] == new[len(new)-1-end] {
		end++
	}
	removed, inserted = len(old)-at-end, len(new)-at-end
	return at, removed, inserted, removed > 0 || inserted > 0
}

// keptIndex maps old indices in [at, at+removed) that survive a splice to
// their new indices in [at, at+inserted). Entry k corresponds to old index
// at+k and stores newIndex+1 (0 means not kept).
type keptIndex struct {
	at    int
	to    []int32
	count int
}

func (k keptIndex) get(i int) (int, bool) {
	off := i - k.at
	if off < 0 || off >= len(k.to) {
		return 0, false
	}
	v := k.to[off]
	if v == 0 {
		return 0, false
	}
	return int(v) - 1, true
}

// listKeptInto fills a compact keptIndex using reusable scratch storage in and
// buf. in is cleared before returning so no key references are retained.
func listKeptInto(old, new []any, at, removed, inserted int, in map[any]int, buf []int32) (keptIndex, map[any]int, []int32) {
	if removed == 0 || inserted == 0 {
		return keptIndex{}, in, buf
	}
	if in == nil {
		in = make(map[any]int, inserted)
	} else if len(in) > 0 {
		clear(in)
	}
	for j := at + inserted - 1; j >= at; j-- {
		in[new[j]] = j
	}
	var to []int32
	count := 0
	for i := at; i < at+removed; i++ {
		j, ok := in[old[i]]
		if !ok {
			continue
		}
		if to == nil {
			if cap(buf) >= removed {
				to = buf[:removed]
				clear(to)
			} else {
				to = make([]int32, removed)
				buf = to
			}
		}
		to[i-at] = int32(j + 1)
		count++
		delete(in, old[i])
	}
	clear(in)
	if count == 0 {
		return keptIndex{}, in, buf
	}
	return keptIndex{at: at, to: to, count: count}, in, buf
}

// listKept maps the items a splice of old into new replaces whose keys come back among the inserted ones, as an item between two changes, from their old indices to their new ones; nil for none.
func listKept(old, new []any, at, removed, inserted int) map[int]int {
	if removed == 0 || inserted == 0 {
		return nil
	}
	in := make(map[any]int, inserted)
	for j := at + inserted - 1; j >= at; j-- {
		in[new[j]] = j
	}
	var kept map[int]int
	for i := at; i < at+removed; i++ {
		j, ok := in[old[i]]
		if !ok {
			continue
		}
		if kept == nil {
			kept = make(map[int]int, min(removed, inserted))
		}
		kept[i] = j
		delete(in, old[i])
	}
	return kept
}

func abs32(p Points) Points {
	if p < 0 {
		return -p
	}
	return p
}
