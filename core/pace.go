package core

import (
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Views made over frames, as NSH's (performance.md): a list row bound in
// the overscan, or a long reply staged into a chat, would make its whole
// subtree in one batch, hundreds of native views nobody sees yet, which
// the platform creates and commits in one long frame. Lists pace their
// binds (list.go); this paces the views inside them, and the content of
// scroll views.
//
// Once a commit has made paceAfter views, a view about to be made in a
// scroll view or a list waits: it keeps its layout and frame, and its
// parent's native children leave it out. After the commit's views are
// sent, syncPaced makes the waiting views that show (their frame meets
// the viewport of every scroll view around them) at once, a level at a
// time down to their leaves, so nothing in sight is late; the rest come
// in later commits, nearest the viewport first, at most paceViews views
// or paceViewsTime a commit, and the tree asks for a display frame while
// some wait (paceLater). A command naming a waiting view makes it and the
// views around it at once.
//
// Nothing waits that may show away from its frame or lays out on its own
// (sticky views, followers, overlays and modals, transformed or animated
// views), nor what reads its frame (OnLayout) or takes the focus as it
// shows, nor anything outside scroll views and lists, whose content
// shows wherever its frame is.
const (
	// paceAfter is the views a commit makes before views out of sight
	// start to wait.
	paceAfter = 64
	// paceViews is the waiting views out of sight a commit makes at most.
	// Most of a view's cost is the platform's, about 0.2 ms a view on
	// macOS, so 32 keep a frame near 7 ms.
	paceViews = 32
	// paceViewsTime is the time a commit spends making waiting views out
	// of sight.
	paceViewsTime = 4 * time.Millisecond
)

// What a node's pace is.
const (
	paceWaiting uint8 = iota + 1 // in Tree.waiting, its view not made
	paceNow                      // made at the next commit, whatever it costs
	paceCulled                   // far out of sight, its view not made until it comes near
)

// How far around its viewport a scroll view makes the views of its content,
// and how far away it gives them up again, in viewports on each side.
const (
	cullOverscan = 1.0
	cullReclaim  = 3.0
)

// viewPace is what a tree keeps for pacing.
type viewPace struct {
	off bool // SetViewPacing(false)
	// made counts the views this commit made, paced the waiting views out
	// of sight, from started.
	made, paced int
	started     time.Time
	// all holds every view about to be made in a scroll view, while
	// syncPaced makes a level of waiting ones: their children are ranked
	// on their own.
	all bool
}

// SetViewPacing turns pacing views over frames on, as it starts, or off,
// as a test host does so its steps reach every view: what waits is made
// in the next commit.
func (t *Tree) SetViewPacing(on bool) {
	if t.views.off == !on {
		return
	}
	t.views.off = !on
	t.cullDirty = true
	if !on {
		for _, n := range t.waiting {
			t.makeNow(n)
		}
		for _, n := range t.nodes {
			if n == nil || n.deleted || t.detached(n) {
				continue
			}
			if ph := n.placeholderRow(); ph != nil {
				ph.materializeRow(t)
				continue
			}
			if !n.created && (n.hidden || n.pace == paceCulled) {
				t.makeNow(n)
			}
		}
		t.flushPlaceholderAsks()
	}
}

// resetPace starts a commit's budget: views waiting from an earlier one
// leave it only theirs, nothing more made first.
func (t *Tree) resetPace() {
	t.views.made = 0
	if len(t.waiting) > 0 {
		t.views.made = paceAfter
	}
	t.views.paced = 0
	t.views.started = time.Time{}
}

// left reports whether the commit may make another waiting view out of
// sight.
func (t *Tree) paceLeft() bool {
	return t.views.paced < paceViews && t.rt.clock.Now().Sub(t.views.started) < paceViewsTime
}

// deferHidden reports whether uncreated node n defers creating its native
// view because it or an ancestor is DisplayNone (or otherwise hidden before
// first display). When view pacing is turned off (as in test hosts), every
// mounted view is created eagerly.
func (t *Tree) deferHidden(n *node) bool {
	return !t.views.off && !n.created && n.hidden && n.pace != paceNow
}

// wouldHoldView is the read-only mirror of holdView for pre-emit batching,
// using a simulated view-creation count made without mutating Tree.waiting.
func (t *Tree) wouldHoldView(p, c *node, made int) bool {
	if c.placeholderRow() != nil {
		return true
	}
	if t.deferHidden(c) {
		return true
	}
	if t.views.off || c.pace == paceNow || neverPaced(t, c) || !pacesIn(p) {
		return false
	}
	if t.cullScope(p) != nil && sightWithin(c, cullOverscan) > 0 {
		return true
	}
	if !t.views.all && made < paceAfter {
		return false
	}
	return true
}

// holdView reports whether c, about to be made in p, waits, putting it in
// Tree.waiting when it should pace over frames or marking it culled when it
// is far from every scroll view's viewport.
func (t *Tree) holdView(p, c *node) bool {
	if ph := c.placeholderRow(); ph != nil {
		// A placeholder never makes a view of its own: the cull builds its
		// row when it comes near, and with nothing culling it, now.
		if t.views.off || t.cullScope(p) == nil {
			ph.materializeRow(t)
		}
		return true
	}
	if t.deferHidden(c) {
		if c.pace == paceWaiting {
			c.pace = 0
		}
		return true
	}
	if t.views.off || c.pace == paceNow || neverPaced(t, c) || !pacesIn(p) {
		return false
	}
	if t.cullScope(p) != nil && sightWithin(c, cullOverscan) > 0 {
		c.pace = paceCulled
		return true
	}
	if !t.views.all && t.views.made < paceAfter {
		return false
	}
	if c.pace != paceWaiting {
		c.pace = paceWaiting
		t.waiting = append(t.waiting, c)
	}
	return true
}

// neverPaced reports whether n is made with its parent wherever it is.
func neverPaced(t *Tree, n *node) bool {
	return t.sticky[n] || n.follow != nil || n.hoist != nil || n.isRoot || n.attach != nil || n.inputBar ||
		n.list != nil || n.h.layout != nil || n.input != nil && n.input.autoFocus ||
		n.text != nil && n.text.lines != nil || moves(n)
}

// moves reports whether n shows away from its frame: animated or
// transformed.
func moves(n *node) bool {
	return n.style.Animated != nil || n.anim != nil || n.style.Transform != (Transform{}) || len(n.style.Transforms) > 0
}

// pacesIn reports whether views made in p may wait: it is in a scroll view
// or a list, whose content shows only within its viewport.
func pacesIn(p *node) bool {
	for ; p != nil; p = p.nativeParent() {
		if p.scroll != nil || p.list != nil {
			return true
		}
		if p.isRoot {
			return false
		}
	}
	return false
}

// sight is how far waiting n's frame is from showing, in points: 0 when it
// meets the viewport of every scroll view around it, or when that cannot
// be told (it is empty, or a transform or a zoom is between it and the
// viewport), so it is made now; the most when it is hidden.
func sight(n *node) float32 { return sightWithin(n, 0) }

// sightWithin is sight with each scroll view's viewport enlarged by over
// of itself on every side: 0 when n meets that window of every scroll view
// around it.
func sightWithin(n *node, over float32) float32 {
	if n.hidden {
		return math.MaxFloat32
	}
	f := n.frame
	if f.Size.Width <= 0 || f.Size.Height <= 0 {
		return 0
	}
	r := [4]Points{f.Origin.X, f.Origin.Y, f.Origin.X + f.Size.Width, f.Origin.Y + f.Size.Height}
	var far Points
	for p := n.nativeParent(); p != nil; p = p.nativeParent() {
		if !p.created || moves(p) {
			// Past the viewports met so far, nothing moves it within them.
			return float32(far)
		}
		var off Point
		if sc := p.scroll; sc != nil {
			if sc.config.Zooms() {
				return float32(far)
			}
			off = sc.Offset
			w, h := p.frame.Size.Width, p.frame.Size.Height
			if w <= 0 || h <= 0 {
				return float32(far)
			}
			ox, oy := Points(over)*w, Points(over)*h
			far = max(far, gap(r, [4]Points{off.X - ox, off.Y - oy, off.X + w + ox, off.Y + h + oy}))
		}
		dx, dy := p.frame.Origin.X-off.X, p.frame.Origin.Y-off.Y
		r = [4]Points{r[0] + dx, r[1] + dy, r[2] + dx, r[3] + dy}
		if p.isRoot {
			break
		}
	}
	return float32(far)
}

// gap is how far rect r is from rect v (left, top, right, bottom): 0 when
// they meet.
func gap(r, v [4]Points) Points {
	return max(v[0]-r[2], r[0]-v[2], v[1]-r[3], r[1]-v[3], 0)
}

// cullScope returns the nearest scroll view that culls p's content, or nil
// when p is outside scroll views, in a list, under a transform, a sticky
// view or a zooming scroll view, where frames alone do not say what shows.
func (t *Tree) cullScope(p *node) *node {
	for q := p; q != nil; q = q.nativeParent() {
		if q.list != nil || q.hoist != nil || q.follow != nil || q.attach != nil || q.inputBar || q.isRoot ||
			q.panning || q.pinching || q.rotating || t.sticky[q] || moves(q) {
			return nil
		}
		if q.scroll != nil {
			if q.scroll.config.Zooms() {
				return nil
			}
			return q
		}
	}
	return nil
}

// keepView reports whether n's native view is kept however far it scrolls:
// it shows away from its frame, lays out on its own, holds focus or an
// input's selection state, or is hidden with DisplayNone.
func (t *Tree) keepView(n *node) bool {
	return neverPaced(t, n) || n.hidden || n.accessory != nil || n.pip != nil ||
		n.input != nil || n.text != nil && n.text.attachments > 0 ||
		n.web != nil || n.video != nil || n.native != nil || n.screen != nil ||
		n.bound != nil ||
		n.props.SelectionArea || n.props.Selectable == SelectableOn ||
		n == t.focus || n.states&stateFocusWithin != 0
}

// reclaimable reports whether releasing n's subtree keeps everything that
// shows away from its frame or holds state native views keep.
func (t *Tree) reclaimable(n *node, pinned map[*node]bool) bool {
	t.reclaimCalls++
	if n.deleted || pinned[n] {
		return false
	}
	if n.kind != 0 && t.keepView(n) {
		return false
	}
	for _, c := range n.children {
		if !t.reclaimable(c, pinned) {
			return false
		}
	}
	return true
}

// syncCulled looks at every scroll view's content: it promotes views that
// came near a viewport and releases those that went far past it.
func (t *Tree) syncCulled() {
	defer t.flushPlaceholderAsks()
	if t.views.off || !t.cullDirty {
		return
	}
	t.cullDirty = false
	t.settlePlaceholders()
	var pinned map[*node]bool
	pin := func(n *node) {
		for ; n != nil; n = n.nativeParent() {
			if pinned == nil {
				pinned = map[*node]bool{}
			}
			pinned[n] = true
		}
	}
	for _, it := range t.commands {
		if it.ID != 0 {
			pin(t.nodes[it.ID])
		}
		for _, c := range it.Sticky() {
			pin(t.nodes[c.Cell])
		}
	}
	if t.focus != nil {
		pin(t.focus)
	}
	// By index: a row the walk builds can add scroll views to t.scrolls.
	for i := 0; i < len(t.scrolls); i++ {
		s := t.scrolls[i]
		if !s.deleted && s.created && !s.hidden && !t.detached(s) && s.scroll != nil && !s.scroll.config.Zooms() {
			t.cullWalk(s, s, pinned)
		}
	}
	t.scrolls = slices.DeleteFunc(t.scrolls, func(s *node) bool { return s.deleted })
}

// cullWalk visits p's native children, culling each against scope (the
// nearest scroll view that culls) and recursing into what is made.
func (t *Tree) cullWalk(p, scope *node, pinned map[*node]bool) {
	for _, c := range p.nativeChildren() {
		if c.deleted || c.kind == 0 {
			continue
		}
		if scope != nil && c.hoist == nil && !c.isRoot {
			if t.cullChild(c, pinned) {
				continue
			}
		}
		if !c.created {
			continue
		}
		switch {
		case c.scroll != nil:
			if t.cullScope(c) == c {
				t.cullWalk(c, c, pinned)
			} else {
				t.cullWalk(c, nil, pinned)
			}
		case c.list != nil:
			t.cullWalk(c, nil, pinned)
		default:
			t.cullWalk(c, scope, pinned)
		}
	}
}

// settlePlaceholders sizes the placeholders of every lazy Each from the rows
// built beside them, dropping those whose region left the tree.
func (t *Tree) settlePlaceholders() {
	live := t.placeholderSizers[:0]
	for _, st := range t.placeholderSizers {
		if st.settlePlaceholders(t) {
			live = append(live, st)
		}
	}
	clear(t.placeholderSizers[len(live):])
	t.placeholderSizers = live
}

// cullChild evaluates c under scroll view scope: when made and far past
// the reclaim margin it releases its views; when unmade and culled, it
// makes it or queues it when it came within the overscan window.
func (t *Tree) cullChild(c *node, pinned map[*node]bool) bool {
	if ph := c.placeholderRow(); ph != nil {
		if !c.hidden && sightWithin(c, cullOverscan) == 0 {
			ph.materializeRow(t)
		}
		return true
	}
	if c.created {
		// In sight, nothing is released or kept: the walk of c's subtree
		// reclaimable does waits for a view far past the reclaim margin.
		if sightWithin(c, cullReclaim) <= 0 || !t.reclaimable(c, pinned) {
			return false
		}
		t.releaseViews(c)
		return true
	}
	if c.pace != paceCulled || c.hidden {
		return false
	}
	if neverPaced(t, c) {
		t.makeNow(c)
		return false
	}
	if sightWithin(c, cullOverscan) > 0 {
		return false
	}
	if sight(c) == 0 {
		t.makeNow(c)
		return false
	}
	c.pace = paceWaiting
	t.waiting = append(t.waiting, c)
	t.mark(c)
	return false
}

// releaseViews deletes the native views of root's subtree, keeping every
// Go node, its frame, its bindings and its state, ready to be made again
// when it comes near the viewport.
func (t *Tree) releaseViews(root *node) {
	var walk func(*node)
	walk = func(n *node) {
		if n.deleted {
			return
		}
		if n.kind != 0 && n.created {
			t.released = append(t.released, n.id)
			t.resetReleased(n)
		}
		for _, c := range n.children {
			walk(c)
		}
	}
	walk(root)
	root.pace = paceCulled
	if p := root.nativeParent(); p != nil {
		if i := slices.Index(p.sent.children, root); i >= 0 {
			t.items = append(t.items, driver.MountItem{Kind: driver.ItemRemove, ID: root.id})
			p.sent.children = slices.Delete(p.sent.children, i, i+1)
		}
	}
}

// resetReleased clears what n's native view had, as Remount does for every
// view, keeping the state the app and the core hold.
func (t *Tree) resetReleased(n *node) {
	n.created, n.pace = false, 0
	n.sent = sent{viewStyle: &defaultViewStyle, props: &zeroViewProps}
	n.flags &^= flagSentVSOwned
	n.childrenDirty, n.dirty, n.dirtyKids = true, true, true
	if n.text != nil {
		n.text.dropTextLayout()
		n.text.resent = true
	}
	if sc := n.scroll; sc != nil {
		sc.sticky = nil
		sc.Reset()
		sc.deferredScroll = true
		sc.deferredScrollAnim = false
		sc.deferredOffset = sc.Offset
		if sc.zoom > 0 && sc.zoom != 1 {
			sc.deferredZoom = &driver.ZoomRequest{Scale: sc.zoom}
			sc.deferredZoomAnim = false
		}
	}
	t.forgetNativeParts(n)
}

// makeNow has the next commit make n and the views around it not made yet,
// whatever it costs.
func (t *Tree) makeNow(n *node) {
	for ; n != nil && !n.created && !n.deleted; n = n.nativeParent() {
		n.pace = paceNow
		t.mark(n)
		if p := n.nativeParent(); p != nil {
			t.reorder(p)
		}
	}
}

// makeCommanded drops commands whose targets left the tree, then makes the views the remaining commands name before a backend receives them.
func (t *Tree) makeCommanded() {
	kept := t.commands[:0]
	// Queued scrolls have already contributed to core's predicted offset. Cancel them in reverse order so no unsent offset or count survives.
	for i := len(t.commands) - 1; i >= 0; i-- {
		it := &t.commands[i]
		if it.ID == 0 {
			continue
		}
		n := t.nodes[it.ID]
		if n != nil && (n.deleted || t.detached(n) || t.deferHidden(n)) && n.scroll != nil &&
			(it.Kind == driver.ItemScrollTo || it.Kind == driver.ItemScrollBy) {
			n.scroll.CancelLast()
		}
	}
	for _, it := range t.commands {
		if it.ID != 0 {
			n := t.nodes[it.ID]
			if n == nil || n.deleted || t.detached(n) && (!n.created || commandNeedsPlacement(it.Kind)) {
				continue
			}
			switch it.Kind {
			case driver.ItemFocus, driver.ItemBlur, driver.ItemAccessibilityFocus:
				if deferOverlayFocus(n, it) {
					continue
				}
			}
			if it.Kind == driver.ItemFocus && n.input != nil && n.hidden {
				continue
			}
			if t.deferHidden(n) {
				switch it.Kind {
				case driver.ItemFocus, driver.ItemBlur, driver.ItemAccessibilityFocus,
					driver.ItemEditMenu, driver.ItemPointerLock, driver.ItemStickyCells:
					continue
				case driver.ItemScrollTo:
					if sc := n.scroll; sc != nil {
						sc.deferredScroll = true
						sc.deferredScrollAnim = it.Animated
						sc.deferredOffset = it.Point
						if !it.Animated {
							sc.Offset = it.Point
						}
					}
					continue
				case driver.ItemScrollBy:
					if sc := n.scroll; sc != nil {
						if !sc.deferredScroll {
							sc.deferredOffset = sc.Offset
						}
						sc.deferredOffset.X += it.Point.X
						sc.deferredOffset.Y += it.Point.Y
						sc.deferredScroll = true
						sc.deferredScrollAnim = false
						sc.Offset.X += it.Point.X
						sc.Offset.Y += it.Point.Y
					}
					continue
				case driver.ItemZoomTo:
					if sc := n.scroll; sc != nil {
						if z := it.Zoom(); z != nil {
							cp := *z
							sc.deferredZoom = &cp
							sc.deferredZoomAnim = it.Animated
							sc.zoom = cp.Scale
						}
					}
					continue
				case driver.ItemSelection:
					if in := n.input; in != nil {
						sel := it.Selection
						in.deferredSelection = &sel
					}
					continue
				}
			} else {
				switch it.Kind {
				case driver.ItemScrollTo:
					if sc := n.scroll; sc != nil {
						sc.deferredScroll = false
					}
				case driver.ItemZoomTo:
					if sc := n.scroll; sc != nil {
						sc.deferredZoom = nil
					}
				case driver.ItemSelection:
					if in := n.input; in != nil {
						in.deferredSelection = nil
					}
				}
			}
			if !n.created {
				t.makeNow(n)
			}
		}
		for _, c := range it.Sticky() {
			if n := t.nodes[c.Cell]; n != nil && !n.deleted && !t.detached(n) && !n.created {
				t.makeNow(n)
			}
		}
		kept = append(kept, it)
	}
	clear(t.commands[len(kept):])
	t.commands = kept
	if t.focus != nil && !t.focus.created && !t.detached(t.focus) && !t.deferHidden(t.focus) && !(t.remounting && t.focus.input != nil && t.focus.hidden) {
		t.makeNow(t.focus)
	}
}

// Commands on retained web or native views may still run out of the tree; moving focus or scrolling instead requires a place showing the content.
func commandNeedsPlacement(kind driver.ItemKind) bool {
	switch kind {
	case driver.ItemFocus, driver.ItemBlur, driver.ItemAccessibilityFocus,
		driver.ItemScrollTo, driver.ItemScrollBy, driver.ItemZoomTo, driver.ItemEditMenu:
		return true
	}
	return false
}

// syncPaced makes the waiting views that show, down to their leaves, then
// as many of the others as the budget allows, nearest first.
func (t *Tree) syncPaced() {
	type ranked struct {
		far float32
		n   *node
	}
	var rank []ranked
	for len(t.waiting) > 0 {
		rank = rank[:0]
		for _, n := range t.waiting {
			if n.created || n.deleted || n.pace != paceWaiting {
				continue
			}
			if t.deferHidden(n) {
				n.pace = 0
				continue
			}
			// Its parent not made, or gone: it waits again as its parent
			// makes it.
			if p := n.nativeParent(); p == nil || !p.created || p.deleted {
				n.pace = 0
				continue
			}
			if t.cullScope(n.nativeParent()) != nil && !neverPaced(t, n) && sightWithin(n, cullOverscan) > 0 {
				n.pace = paceCulled
				continue
			}
			far := float32(0)
			if !t.views.off {
				far = sight(n)
			}
			rank = append(rank, ranked{far, n})
		}
		clear(t.waiting)
		t.waiting = t.waiting[:0]
		slices.SortStableFunc(rank, func(a, b ranked) int {
			switch {
			case a.far < b.far:
				return -1
			case a.far > b.far:
				return 1
			}
			return 0
		})
		shown, made := false, false
		for _, r := range rank {
			if r.far > 0 {
				if t.views.started.IsZero() {
					t.views.started = t.rt.clock.Now()
				}
				if !t.paceLeft() {
					t.waiting = append(t.waiting, r.n)
					continue
				}
				t.views.paced++
			} else {
				shown = true
			}
			r.n.pace = paceNow
			t.mark(r.n)
			t.reorder(r.n.nativeParent())
			made = true
		}
		if !made {
			break
		}
		// One level: the children of what it makes wait, ranked in the
		// next pass.
		t.views.all = true
		t.batchLayoutTexts(t.view)
		t.emit(t.view)
		t.views.all = false
		// Only what shows goes down a level in this commit; the rest waits
		// for the budget.
		if !shown {
			break
		}
	}
}

// madeChildren is kids without the views that wait.
func madeChildren(kids []*node) []*node {
	i := slices.IndexFunc(kids, func(c *node) bool { return !c.created })
	if i < 0 {
		return kids
	}
	out := slices.Clone(kids[:i])
	for _, c := range kids[i:] {
		if c.created {
			out = append(out, c)
		}
	}
	return out
}
