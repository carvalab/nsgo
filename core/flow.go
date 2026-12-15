package core

import (
	"reflect"
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Regions are spans of their parent's children that change: each owns
// the scope its nodes were built under and disposes it when they go.

// Dynamic builds its nodes again whenever what fn read changes. The nodes it built before go first, so their bindings never run against what replaced them.
type Dynamic func(cx *Scope) Node

// Render implements Node.
func (d Dynamic) Render(*Scope) Node { return d }

// Show builds Then while When is true and Else otherwise. Each branch is built only when When changes, and goes before its bindings can run again, so a binding in Then never runs once When has turned false.
type Show struct {
	When func() bool
	Then func(cx *Scope) Node
	Else func(cx *Scope) Node
}

// Render implements Node.
func (s Show) Render(*Scope) Node { return s }

// Catch builds Try and, when it or anything under it panics, Fallback instead, disposing what failed before its bindings can run again. Calling reset builds Try again.
//
// Catch isolates the failed subtree and disposes its scope (running its
// cleanups), but does not roll back Signal.Set calls already made to signals
// outside Try before the panic. Keep boundary-local state inside Try so
// disposal discards it on failure, or reset shared signals in Fallback before
// calling reset.
type Catch struct {
	Try      func(cx *Scope) Node
	Fallback func(cx *Scope, err error, reset func()) Node
}

// Render implements Node.
func (c Catch) Render(*Scope) Node { return c }

// Each builds a row per item, matched to items by key: a row whose key
// stays is kept and moved, its item and index updated; rows are built for
// new keys and disposed for keys gone. An item of plain values (numbers,
// strings, and arrays and structs of them) updates its row only when it
// changes; any other item, which may point at what changed, every time
// the items are read again. Go methods cannot take type
// parameters, so Each is a function.
func Each[T any, K comparable](items func() []T, key func(T) K,
	row func(cx *Scope, item func() T, index func() int) Node) Node {
	return &each[T, K]{items: items, key: key, row: row}
}

// AfterEachRow returns a copy of node, an Each, that builds after's node after each of its rows, from the node the row built and under the row's scope, so it moves and goes with its row. For any other node it returns node and false. WrapRegion builds a node in place of each row instead.
func AfterEachRow(node Node, after func(cx *Scope, row Node) Node) (Node, bool) {
	if e, ok := node.(afterRows); ok {
		return e.withAfter(after), true
	}
	return node, false
}

type afterRows interface {
	withAfter(func(cx *Scope, row Node) Node) Node
}

// WrapRegion returns a copy of node, a region that builds its nodes as it runs (Show, Dynamic, Catch, Deferred, Presence, PresenceOf, Suspense or Each), that builds wrap's node in place of each node it builds: a branch, a fallback or a row, under the scope that node is built in, so what wrap adds comes, goes and moves with it. For any other node, Group included, it returns node and false. ui.FormSection hangs a hairline below each row the regions among its children render with it, and none for a branch that renders nothing.
func WrapRegion(node Node, wrap func(cx *Scope, built Node) Node) (Node, bool) {
	if r, ok := node.(wrapsBuilt); ok {
		return r.wrapBuilt(wrap), true
	}
	return node, false
}

type wrapsBuilt interface {
	wrapBuilt(wrap func(cx *Scope, built Node) Node) Node
}

// wrapBuild is build with wrap applied to what it builds, nil for nil.
func wrapBuild(build func(cx *Scope) Node, wrap func(cx *Scope, built Node) Node) func(cx *Scope) Node {
	if build == nil {
		return nil
	}
	return func(cx *Scope) Node { return wrap(cx, build(cx)) }
}

func (d Dynamic) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	return Dynamic(wrapBuild(d, wrap))
}

func (s Show) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	s.Then, s.Else = wrapBuild(s.Then, wrap), wrapBuild(s.Else, wrap)
	return s
}

func (c Catch) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	c.Try = wrapBuild(c.Try, wrap)
	if fallback := c.Fallback; fallback != nil {
		c.Fallback = func(cx *Scope, err error, reset func()) Node { return wrap(cx, fallback(cx, err, reset)) }
	}
	return c
}

func (p Presence) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	p.Then, p.Else = wrapBuild(p.Then, wrap), wrapBuild(p.Else, wrap)
	return p
}

func (p PresenceOf[K]) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	if content := p.Content; content != nil {
		p.Content = func(cx *Scope, key K) Node { return wrap(cx, content(cx, key)) }
	}
	return p
}

func (s Suspense) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	s.Content, s.Fallback = wrapBuild(s.Content, wrap), wrapBuild(s.Fallback, wrap)
	return s
}

// wrapBuilt wraps each row; AfterEachRow's after still receives the node the row built, before wrap.
func (e *each[T, K]) wrapBuilt(wrap func(cx *Scope, built Node) Node) Node {
	c := *e
	if prev := e.wrap; prev != nil {
		c.wrap = func(cx *Scope, row Node) Node { return wrap(cx, prev(cx, row)) }
	} else {
		c.wrap = wrap
	}
	return &c
}

type each[T any, K comparable] struct {
	items func() []T
	key   func(T) K
	row   func(cx *Scope, item func() T, index func() int) Node
	// after builds what follows each row (AfterEachRow).
	after func(cx *Scope, row Node) Node
	// wrap builds what is mounted in place of each row (WrapRegion).
	wrap func(cx *Scope, row Node) Node
}

func (e *each[T, K]) withAfter(after func(cx *Scope, row Node) Node) Node {
	c := *e
	if prev := e.after; prev != nil {
		c.after = func(cx *Scope, row Node) Node { return Group{prev(cx, row), after(cx, row)} }
	} else {
		c.after = after
	}
	return &c
}

func (e *each[T, K]) Render(*Scope) Node { return e }

const (
	// eachEagerRows is how many rows a lazy Each builds as it is made,
	// wherever they are, as NSH's EAGER_ROWS: a short list is never lazy,
	// and the first rows give the placeholders their size.
	eachEagerRows = 32
	// eachPlaceholderHeight is how high a placeholder row starts before
	// rows built beside it give its size, as NSH's PLACEHOLDER_HEIGHT.
	eachPlaceholderHeight Points = 44
)

// rowPlaceholder is an unbuilt row of a lazy Each in a culling scroll
// view: one placeholder node, of view kind with no native view, sized by an
// estimate, in the row's place until the row comes near the viewport and is
// built.
type rowPlaceholder interface {
	materializeRow(t *Tree)
}

// placeholderSizer is a parent whose placeholder children are sized by the
// tree after layout: an Each's region, or a parent Element placeholders sit in.
type placeholderSizer interface {
	// settlePlaceholders sizes the unbuilt rows from the rows built beside
	// them, and reports whether the tree should keep it: false once its
	// parent left the tree or, for Element placeholders, has none left.
	settlePlaceholders(t *Tree) bool
}

// eachRow is one row of an Each.
type eachRow[T any, K comparable] struct {
	scope *Scope
	item  *Signal[T]
	index *Signal[int]
	node  *node // the row's region, or its placeholder node while unbuilt
	gen   uint64
	// st, pending and at hold a lazy row not built yet; st is nil once built.
	st      *eachState[T, K]
	pending T
	at      int
}

// eachState is a lazy Each mount's placeholders and their size estimate.
type eachState[T any, K comparable] struct {
	e       *each[T, K]
	owner   *Scope
	region  *node
	same    func(a, b T) bool
	est     Points
	pending int
}

// dispose releases the row's scope and removes its node.
func (r *eachRow[T, K]) dispose(t *Tree) {
	if r.scope != nil {
		r.scope.Dispose()
	}
	r.st = nil
	t.discard(r.node)
}

// buildRow builds and mounts the row's nodes in its region.
func (e *each[T, K]) buildRow(t *Tree, r *eachRow[T, K]) {
	t.within(r.scope, func() {
		row := e.row(r.scope, r.item.Get, r.index.Get)
		mounted := row
		if e.wrap != nil {
			mounted = e.wrap(r.scope, row)
		}
		t.mount(r.scope, r.node, mounted)
		if e.after != nil {
			t.mount(r.scope, r.node, e.after(r.scope, row))
		}
	})
}

// materializeRow builds a lazy row, replacing its placeholder in place.
func (r *eachRow[T, K]) materializeRow(t *Tree) {
	st := r.st
	if st == nil || r.node == nil || r.node.deleted {
		return
	}
	old := r.node
	r.scope = &Scope{}
	st.owner.adopt(r.scope)
	r.item = NewSignalFunc(r.scope, r.pending, st.same)
	r.index = NewSignal(r.scope, r.at)
	r.node = t.newRegion(st.region, r.scope)
	r.st = nil
	var zero T
	r.pending = zero
	st.pending--
	st.e.buildRow(t, r)
	t.replaceChild(st.region, old, r.node)
	t.discard(old)
}

// settlePlaceholders sizes each placeholder as the rows built beside it in
// the same Each are on average, keeping an estimate within 5% and a point.
func (st *eachState[T, K]) settlePlaceholders(t *Tree) bool {
	if st.region.deleted {
		return false
	}
	if st.pending == 0 {
		return true
	}
	t.settleParentPlaceholders(st.region, &st.est)
	return true
}

// placeholderParent sizes the Element placeholders inserted into one parent
// (NewPlaceholder), keeping the parent's last estimate between commits.
type placeholderParent struct {
	parent *node
	est    Points
}

func (g *placeholderParent) settlePlaceholders(t *Tree) bool {
	if g.parent.deleted {
		return false
	}
	return t.settleParentPlaceholders(g.parent, &g.est)
}

// settleParentPlaceholders sizes the placeholder views among parent's
// children by the average height of the built rows beside them, updating est
// when the average differs by more than 5% and a point. It reports whether
// parent has placeholder children left.
func (t *Tree) settleParentPlaceholders(parent *node, est *Points) bool {
	var sum Points
	var count, unbuilt int
	for _, c := range parent.children {
		if c.deleted {
			continue
		}
		if c.placeholderRow() != nil {
			unbuilt++
			continue
		}
		if h := builtRowHeight(c); h > 0 {
			sum += h
			count++
		}
	}
	if unbuilt == 0 {
		return false
	}
	if count == 0 {
		return true
	}
	avg := sum / Points(count)
	diff := avg - *est
	if diff < 0 {
		diff = -diff
	}
	if diff <= max(*est*0.05, 1) {
		return true
	}
	*est = avg
	for _, p := range parent.children {
		if !p.deleted && p.placeholderRow() != nil {
			t.setPlaceholderHeight(p, avg)
		}
	}
	return true
}

// builtRowHeight is the height of a built row child c: a view's own frame, or
// a row region's flow children's extent.
func builtRowHeight(c *node) Points {
	if c.kind != 0 {
		if c.frame.Size.Height > 0 {
			return c.frame.Size.Height
		}
		return 0
	}
	var top, bottom Points
	found := false
	for _, k := range c.flatChildren() {
		if k.deleted || k.kind == 0 || k.frame.Size.Height <= 0 {
			continue
		}
		f := k.frame
		if !found {
			top, bottom, found = f.Origin.Y, f.Origin.Y+f.Size.Height, true
		} else {
			top = min(top, f.Origin.Y)
			bottom = max(bottom, f.Origin.Y+f.Size.Height)
		}
	}
	if found && bottom > top {
		return bottom - top
	}
	return 0
}

// NewPlaceholder returns a detached View element standing in for a row a
// renderer outside core has not built yet, as Each's rows do in a culling
// scroll view. Core sizes it by the rows built beside it and calls ask once,
// in a batch with the other rows of that commit, when culling finds it near
// the viewport, or at once where nothing culls it. In ask the renderer inserts
// the row before the placeholder and releases it; a placeholder released
// before it is asked never asks.
func NewPlaceholder(cx *Scope, ask func()) *Element {
	e := NewElement(cx, View{Style: Style{Height: Pt(eachPlaceholderHeight), FlexShrink: NoShrink}})
	p := &elementPlaceholder{node: e.n, ask: ask}
	e.n.ownExtra().placeholder = p
	return e
}

// elementPlaceholder is an Element placeholder (NewPlaceholder).
type elementPlaceholder struct {
	node  *node
	ask   func()
	asked bool
}

func (p *elementPlaceholder) materializeRow(t *Tree) {
	if p.asked || p.node.deleted || p.node.parent == nil {
		return
	}
	p.asked = true
	t.placeholderAsks = append(t.placeholderAsks, p)
	t.changed = true
}

// trackPlaceholderParent gives parent a placeholder sizer when an Element
// placeholder sits in it.
func (t *Tree) trackPlaceholderParent(parent *node) {
	for _, s := range t.placeholderSizers {
		if g, ok := s.(*placeholderParent); ok && g.parent == parent {
			return
		}
	}
	t.placeholderSizers = append(t.placeholderSizers, &placeholderParent{parent: parent, est: eachPlaceholderHeight})
}

// flushPlaceholderAsks calls the Element placeholders asked this round in one
// batch, skipping those released since.
func (t *Tree) flushPlaceholderAsks() {
	tasks := t.placeholderAsks
	if len(tasks) == 0 {
		return
	}
	t.placeholderAsks = nil
	t.root.Batch(func() {
		for _, p := range tasks {
			if p.node.deleted || p.ask == nil {
				continue
			}
			if p.node.parent == nil {
				p.asked = false
				continue
			}
			p.ask()
		}
	})
	clear(tasks)
	if t.placeholderAsks == nil {
		t.placeholderAsks = tasks[:0]
	}
}

// newPlaceholderRow makes the node standing in for one row of a lazy Each
// until the row is built: one node of view kind, the height of the estimate,
// with no bindings of its own. It sends no native view: holdView holds it
// (pace.go) and materializes the row in its place.
func (t *Tree) newPlaceholderRow(parent *node, owner *Scope, h Points, ph rowPlaceholder) *node {
	n := t.newNode(driver.KindView, parent, owner)
	n.setBase(t, &Style{Height: Pt(h), FlexShrink: NoShrink})
	t.restyle(n)
	t.syncPosition(n)
	n.ownExtra().placeholder = ph
	return n
}

// placeholderRow returns n's unbuilt row of a lazy Each, or nil.
func (n *node) placeholderRow() rowPlaceholder {
	if n.nodeExtra == &zeroExtra {
		return nil
	}
	return n.placeholder
}

// setPlaceholderHeight changes a placeholder's estimated height.
func (t *Tree) setPlaceholderHeight(n *node, h Points) {
	if n.base.Height == Pt(h) {
		return
	}
	s := *n.base
	s.Height = Pt(h)
	n.setBase(t, &s)
	t.restyle(n)
	t.markLayout(n)
}

// replaceChild puts n in the place old held among region's children, where
// newRegion left n last.
func (t *Tree) replaceChild(region, old, n *node) {
	i := slices.Index(region.children, old)
	if i < 0 {
		return
	}
	if j := slices.Index(region.children, n); j >= 0 && j != i {
		region.children = slices.Delete(region.children, j, j+1)
		if j < i {
			i--
		}
	}
	region.children[i] = n
	t.childrenChanged(region)
}

// mount implements regionMounter: one render effect matches rows to keys.
// Rows belong to owner, not to the effect, so they outlive its runs.
func (e *each[T, K]) mount(t *Tree, region *node, owner *Scope) {
	var same func(a, b T) bool
	if plainValue(reflect.TypeFor[T]()) {
		same = func(a, b T) bool { return any(a) == any(b) }
	}
	// In a culling scroll view, rows not yet built wait as placeholders
	// until the cull brings them near the viewport.
	var st *eachState[T, K]
	if t.cullScope(region) != nil && !t.views.off {
		st = &eachState[T, K]{e: e, owner: owner, region: region, same: same, est: eachPlaceholderHeight}
		t.placeholderSizers = append(t.placeholderSizers, st)
	}
	rows := map[K]*eachRow[T, K]{}
	var extra []*eachRow[T, K] // rows of duplicate keys, built again each run
	var order []*node
	var gen uint64
	owner.renderEffect(func() {
		items := e.items()
		owner.Untrack(func() {
			gen++
			var nextExtra []*eachRow[T, K]
			if len(items) == 0 {
				for _, r := range rows {
					r.dispose(t)
				}
				if len(rows) > 64 {
					rows = map[K]*eachRow[T, K]{}
				} else {
					clear(rows)
				}
				for _, r := range extra {
					r.dispose(t)
				}
				extra = nil
				if st != nil {
					st.pending = 0
				}
				t.setChildren(region, nil)
				if cap(order) > 64 {
					order = nil
				}
				return
			}
			if cap(order) < len(items) {
				order = make([]*node, 0, len(items))
			} else {
				order = order[:0]
			}
			unique, pending := 0, 0
			for i, it := range items {
				k := e.key(it)
				r, exists := rows[k]
				if exists && r.gen != gen {
					r.gen = gen
					unique++
					if r.scope != nil {
						r.item.Set(it)
						r.index.Set(i)
					} else {
						r.pending, r.at = it, i
					}
				} else {
					dup := exists // already claimed in this generation
					r = &eachRow[T, K]{gen: gen}
					if st != nil && !t.views.off && i >= eachEagerRows {
						r.st, r.pending, r.at = st, it, i
						r.node = t.newPlaceholderRow(region, owner, st.est, r)
					} else {
						r.scope = &Scope{}
						owner.adopt(r.scope)
						r.item = NewSignalFunc(r.scope, it, same)
						r.index = NewSignal(r.scope, i)
						r.node = t.newRegion(region, r.scope)
						e.buildRow(t, r)
					}
					if dup {
						nextExtra = append(nextExtra, r)
					} else {
						rows[k] = r
						unique++
					}
				}
				if r.scope == nil {
					pending++
				}
				order = append(order, r.node)
			}
			if len(rows) > unique {
				for k, r := range rows {
					if r.gen != gen {
						delete(rows, k)
						r.dispose(t)
					}
				}
			}
			for _, r := range extra {
				r.dispose(t)
			}
			extra = nextExtra
			if st != nil {
				st.pending = pending
			}
			t.setChildren(region, order)
			clear(order)
			order = order[:0]
		})
	})
}

// plainValue reports whether values of t are all of what they hold, so ==
// tells whether one changed: no pointers, interfaces, slices, maps,
// functions or channels.
func plainValue(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Array:
		return plainValue(t.Elem())
	case reflect.Struct:
		for field := range t.Fields() {
			if !plainValue(field.Type) {
				return false
			}
		}
		return true
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8,
		reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr, reflect.Float32, reflect.Float64, reflect.Complex64,
		reflect.Complex128, reflect.String:
		return true
	}
	return false
}
