package base

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// List is a long run of the app's rows over core.List, built only near
// what shows, side by side in Columns for a grid. It looks like nothing:
// the app sizes it and styles its rows (ItemClass, ItemStyle), whose
// Selected and Focused states say what is chosen and where the keyboard's
// cursor is.
//
// With a Selection its rows are chosen by a press and by the keyboard:
// arrows, Home, End and the page keys move the cursor, Shift extends a
// multiple selection and Mod+A chooses every row, Space toggles the
// cursor's row in one, letters move it by typeahead over RowLabel, and
// Enter or a double click activate a row. The list takes these keys while
// it has the keyboard focus, or after a press on a row until another list
// takes them.
type List struct {
	// Invalid is core.View.Invalid, for accessibility and aria-invalid styles.
	Invalid func() bool
	Count   func() int
	// Key returns row i's identity, a comparable value such as an ID,
	// which the selection holds; without it, the selection holds indexes.
	Key func(i int) any
	// Row builds a row's content: a cell is built once and shows other
	// rows as it scrolls, so read row's index as a signal.
	Row       func(cx *core.Scope, row core.ListRow) core.Node
	Selection *Selection
	// OnSelectionChange receives the Selection once a press, a key or typeahead has changed which rows it holds. It does not run when the app changes Selection itself, nor when only the cursor moves or the rows stay the same, such as a press on the row already chosen alone.
	OnSelectionChange func(s *Selection)
	// OnActivate receives the row Enter or a double click activates, or
	// on touch screens a tap in a list that is not Multiple.
	OnActivate func(i int)
	// TapSelects has a tap only select on touch screens, and a second
	// activate, for rows a tap should not leave.
	TapSelects bool
	// RowLabel is what assistive technology reads for row i, its text
	// when nil, and what typeahead matches.
	RowLabel func(i int) string
	// Columns lays rows side by side, 1 when 0; the arrows then move
	// along a line and between lines.
	Columns int
	// EstimatedSize is a row's expected height, 20 when 0.
	EstimatedSize core.Points
	Gap           core.Points
	Header        core.Node
	Footer        core.Node
	// Empty shows while Count is 0.
	Empty core.Node
	// OnLoadMore runs as the end of the rows comes near, for the next page,
	// and as the keys reach the last row.
	OnLoadMore func()
	// OnRefresh and Refreshing are core.Scroll's: pulling the rows down past their top calls OnRefresh, and the platform's spinner shows while Refreshing returns true.
	OnRefresh  func()
	Refreshing func() bool
	// OnLoadMoreAtStart and LoadMoreAtStartThreshold are core.List's, for
	// the rows before the first; the keys reaching the first row ask too
	// while it already shows, as no scroll would. Give Key, so the rows in
	// view stay as earlier ones arrive.
	OnLoadMoreAtStart        func()
	LoadMoreAtStartThreshold float32
	// Label names the list for assistive technology.
	Label     string
	LabelFunc func() string
	// Ref is the list of rows', for the app's scrolls.
	Ref       *core.Ref
	TestID    string
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	// ListClass and ListStyle are the list of rows', whose padding is the content's. ListStyleFunc merges over ListStyle whenever what it reads changes, restyling the list in place: its scroll offset, cells, keyboard focus and keys stay.
	ListClass     string
	ListStyle     core.Style
	ListStyleFunc func() core.Style
	ItemClass     string
	ItemStyle     core.Style
	// ItemStyleFunc is each row's style following what it reads.
	ItemStyleFunc func() core.Style
}

// listKeys is a List's cursor as its keys move it.
type listKeys struct {
	list    *List
	columns int
	// at and anchorAt are where the cursor's and anchor's keys were found last,
	// to look there first before falling back to a scan.
	at, anchorAt int
	// first and last are the rows wholly shown, -1 before the list
	// reports them.
	first, last int
	ref         *core.Ref
	animate     bool
	// announce has the screen reader's focus follow the cursor to row i.
	announce func(i int)
	// loadAt is the count the keys last ran OnLoadMore for, -1 for none,
	// and loadAtStart the one OnLoadMoreAtStart last ran for. keyAsked is
	// that count when the keys ran it, for core.List's next call.
	loadAt, loadAtStart, keyAsked int
}

// key returns row i's key.
func (k *listKeys) key(i int) any {
	if k.list.Key == nil {
		return i
	}
	return k.list.Key(i)
}

// cursor returns the cursor's row, -1 for none.
func (k *listKeys) cursor() int {
	s := k.list.Selection
	c := s.Cursor()
	if c == nil {
		return -1
	}
	n := k.list.Count()
	if k.list.Key == nil {
		if idx, ok := c.(int); ok && idx >= 0 && idx < n {
			k.at = idx
			return idx
		}
		return -1
	}
	if k.at >= 0 && k.at < n && k.key(k.at) == c {
		return k.at
	}
	for i := range n {
		if k.key(i) == c {
			k.at = i
			return i
		}
	}
	return -1
}

// reveal scrolls row i into view, when it is not.
func (k *listKeys) reveal(i int) {
	switch {
	case k.first < 0:
		k.ref.ScrollToIndex(i, k.animate)
	case i < k.first:
		k.ref.ScrollToIndexAt(i, 0, 0, k.animate)
	case i > k.last:
		k.ref.ScrollToIndexAt(i, 1, 0, k.animate)
	}
}

// moveTo puts the cursor on row i, choosing it alone, or with extend the
// rows from the anchor to it.
func (k *listKeys) moveTo(i int, extend bool) {
	n := k.list.Count()
	if n == 0 {
		return
	}
	i = min(max(i, 0), n-1)
	s := k.list.Selection
	k.at = i
	k.changeSelection(func() {
		if extend && s.Multiple() && s.Anchor() != nil {
			k.extendTo(i)
		} else {
			k.anchorAt = i
			s.Set(k.key(i))
		}
	})
	k.reveal(i)
	k.announce(i)
	// The keys reaching the last row ask for more, once per count, as a
	// list that shows every row never scrolls near its end.
	if i == n-1 && k.list.OnLoadMore != nil && k.loadAt != n {
		k.loadAt = n
		k.list.OnLoadMore()
	}
	// A first row not yet wholly shown is scrolled to, where core.List asks.
	if i == 0 && k.first <= 0 && k.list.OnLoadMoreAtStart != nil && k.loadAtStart != n {
		k.loadAtStart, k.keyAsked = n, n
		k.list.OnLoadMoreAtStart()
	}
}

// extendTo chooses the rows from the anchor to row i, keeping the anchor.
func (k *listKeys) extendTo(i int) {
	s := k.list.Selection
	anchor := s.Anchor()
	n := k.list.Count()
	from := i
	if k.list.Key == nil {
		if idx, ok := anchor.(int); ok && idx >= 0 && idx < n {
			from = idx
			k.anchorAt = idx
		}
	} else if k.anchorAt >= 0 && k.anchorAt < n && k.key(k.anchorAt) == anchor {
		from = k.anchorAt
	} else {
		for j := range n {
			if k.key(j) == anchor {
				from = j
				k.anchorAt = j
				break
			}
		}
	}
	lo, hi := min(from, i), max(from, i)
	keys := make([]any, 0, hi-lo+1)
	for j := lo; j <= hi; j++ {
		keys = append(keys, k.key(j))
	}
	s.SetRange(anchor, k.key(i), keys...)
}

// changeSelection runs fn, a user's change to the selection, and reports it to OnSelectionChange when the chosen rows differ after it. The Selection methods themselves stay silent, so the app's own writes do not look like the user's choices.
func (k *listKeys) changeSelection(fn func()) {
	if k.list.OnSelectionChange == nil {
		fn()
		return
	}
	s := k.list.Selection
	nBefore := len(s.order)
	var before0 any
	var before []any
	if nBefore == 1 {
		before0 = s.order[0]
	} else if nBefore > 1 {
		before = slices.Clone(s.order)
	}
	fn()
	var changed bool
	switch {
	case nBefore != len(s.order):
		changed = true
	case nBefore == 0:
		changed = false
	case nBefore == 1:
		changed = s.order[0] != before0
	default:
		changed = !sameSelectionRows(before, s)
	}
	if changed {
		k.list.OnSelectionChange(s)
	}
}

// sameSelectionRows reports whether before (unique keys snapshotted from s.order)
// holds the same set of rows as s currently holds, in any order, without allocating.
func sameSelectionRows(before []any, s *Selection) bool {
	if len(before) != len(s.order) {
		return false
	}
	if slices.Equal(before, s.order) {
		return true
	}
	for _, key := range before {
		if _, ok := s.chosen[key]; !ok {
			return false
		}
	}
	return true
}

// step moves the cursor by delta rows, from the first row when it is on
// none.
func (k *listKeys) step(delta int, extend bool) {
	c := k.cursor()
	if c < 0 {
		k.moveTo(0, false)
		return
	}
	k.moveTo(c+delta, extend)
}

// page is how many rows a page key moves: a viewport's worth.
func (k *listKeys) page() int {
	if k.first < 0 {
		return 10 * k.columns
	}
	return max(k.last-k.first, 1)
}

// activate activates row i.
func (k *listKeys) activate(i int) {
	if i >= 0 && k.list.OnActivate != nil {
		k.list.OnActivate(i)
	}
}

// typed moves the cursor to the next row whose label starts with prefix,
// from the row after the cursor when one character repeats, as a tree's.
func (k *listKeys) typed(prefix string) {
	n := k.list.Count()
	if n == 0 || prefix == "" {
		return
	}
	prefix, repeated := repeatedRunePrefix(prefix)
	cur := k.cursor()
	start := max(cur, 0)
	if repeated && cur >= 0 {
		start++
	}
	for i := range n {
		row := (start + i) % n
		if hasFoldPrefix(k.list.RowLabel(row), prefix) {
			k.moveTo(row, false)
			return
		}
	}
}

// bind binds the keys while the list holds them, as when says: KeyNotEditing while the list has the keyboard focus, as it uses its keys itself, else KeyAuto, so a control focused since a press on the list keeps its own.
func (k *listKeys) bind(cx *core.Scope, when core.KeyWhen) {
	repeat := core.KeyOptions{When: when, Repeat: true}
	once := core.KeyOptions{When: when}
	s := k.list.Selection
	cx.OnKeyWith("up", repeat, func() { k.step(-k.columns, false) })
	cx.OnKeyWith("down", repeat, func() { k.step(k.columns, false) })
	if k.columns > 1 {
		cx.OnKeyWith("left", repeat, func() { k.step(-1, false) })
		cx.OnKeyWith("right", repeat, func() { k.step(1, false) })
	}
	cx.OnKeyWith("home", once, func() { k.moveTo(0, false) })
	cx.OnKeyWith("end", once, func() { k.moveTo(k.list.Count()-1, false) })
	cx.OnKeyWith("pageup", repeat, func() { k.step(-k.page(), false) })
	cx.OnKeyWith("pagedown", repeat, func() { k.step(k.page(), false) })
	cx.OnKeyWith("enter", once, func() { k.activate(k.cursor()) })
	if s.Multiple() {
		cx.OnKeyWith("shift+up", repeat, func() { k.step(-k.columns, true) })
		cx.OnKeyWith("shift+down", repeat, func() { k.step(k.columns, true) })
		if k.columns > 1 {
			cx.OnKeyWith("shift+left", repeat, func() { k.step(-1, true) })
			cx.OnKeyWith("shift+right", repeat, func() { k.step(1, true) })
		}
		cx.OnKeyWith("shift+home", once, func() { k.moveTo(0, true) })
		cx.OnKeyWith("shift+end", once, func() { k.moveTo(k.list.Count()-1, true) })
		cx.OnKeyWith("mod+a", once, func() {
			keys := make([]any, k.list.Count())
			for i := range keys {
				keys[i] = k.key(i)
			}
			cursor := s.Cursor()
			k.changeSelection(func() {
				s.Set(keys...)
				if cursor != nil {
					s.SetCursor(cursor)
				}
			})
		})
		cx.OnKeyWith("space", once, func() {
			if c := k.cursor(); c >= 0 {
				k.changeSelection(func() { s.Toggle(k.key(c)) })
			}
		})
	} else {
		cx.OnKeyWith("space", once, func() {
			if c := k.cursor(); c >= 0 {
				k.changeSelection(func() { s.Set(k.key(c)) })
			}
		})
	}
}

// press chooses row i as a press with mods does: alone, toggled with
// Mod (or a tap in a multiple selection on a touch screen), or the range
// from the anchor with Shift.
func (k *listKeys) press(i int, e core.PressEvent, touch bool) {
	s := k.list.Selection
	m := e.Modifiers
	k.at = i
	k.changeSelection(func() {
		switch {
		case s.Multiple() && m.Shift && s.Anchor() != nil:
			k.extendTo(i)
		case s.Multiple() && (m.Platform || m.Control || touch):
			k.anchorAt = i
			s.Toggle(k.key(i))
		default:
			k.anchorAt = i
			s.Set(k.key(i))
		}
	})
	if e.Clicks >= 2 || touch && !s.Multiple() && !k.list.TapSelects {
		k.activate(i)
	}
}

// Render implements core.Node.
func (l List) Render(cx *core.Scope) core.Node {
	env := cx.Env()
	onDesktop := core.Untracked(cx, env.Desktop)
	columns := max(l.Columns, 1)
	ref := l.Ref
	if ref == nil {
		ref = &core.Ref{}
	}
	// spoken is the row the screen reader's focus goes to, -1 for none.
	spoken := core.NewSignal(cx, -1)
	k := &listKeys{list: &l, columns: columns, at: -1, anchorAt: -1, first: -1, last: -1, loadAt: -1, loadAtStart: -1, keyAsked: -1, ref: ref, animate: !core.Untracked(cx, env.ReduceMotion),
		announce: func(i int) {
			if core.Untracked(cx, env.ScreenReader) {
				spoken.Set(i)
			}
		}}
	count := l.Count
	if count == nil {
		count = func() int { return 0 }
	}
	l.Count = count
	selectable := l.Selection != nil
	// focused is the keyboard focus on the list; held counts the times
	// the list took the keys, 0 while it holds none, so taking them again
	// binds them anew, above another list's.
	focused, held := core.NewSignal(cx, false), core.NewSignal(cx, 0)
	take := func() { held.Update(func(n int) int { return n + 1 }) }
	cell := func(cx *core.Scope, r core.ListRow) core.Node {
		var content []core.Node
		if l.Row != nil {
			content = []core.Node{l.Row(cx, r)}
		}
		v := core.View{Class: l.ItemClass, Style: l.ItemStyle, StyleFunc: l.ItemStyleFunc, Children: content}
		if l.RowLabel != nil {
			v.LabelFunc = func() string { return l.RowLabel(r.Index()) }
		}
		if !selectable && l.OnActivate == nil {
			return v
		}
		v.Role, v.NoFocus = core.RoleButton, true
		v.OnPress = func(e core.PressEvent) {
			take()
			i := r.Index()
			if selectable {
				k.press(i, e, !onDesktop)
			} else if e.Clicks == 2 || !onDesktop {
				k.activate(i)
			}
		}
		if selectable {
			s := l.Selection
			me := new(core.Ref)
			v.Ref, v.Role = me, core.RoleOption
			v.Selected = func() bool { return s.Has(k.key(r.Index())) }
			v.PartStates = func() core.PartStates {
				return core.PartStates{Focused: focused.Get() && s.Cursor() == k.key(r.Index())}
			}
			cx.Effect(func() {
				if i := spoken.Get(); i >= 0 && i == r.Index() {
					cx.Untrack(func() {
						me.SetAccessibilityFocus()
						spoken.Set(-1)
					})
				}
			})
		}
		return v
	}
	list := core.List{Count: count, Key: l.Key, Row: cell, EstimatedSize: cmp.Or(l.EstimatedSize, 20), NumColumns: columns, Gap: l.Gap, ColumnGap: l.Gap,
		Header: l.Header, Footer: l.Footer, Empty: l.Empty, OnLoadMore: l.OnLoadMore, OnRefresh: l.OnRefresh, Refreshing: l.Refreshing, Ref: ref,
		ViewabilityConfig: core.ViewabilityConfig{ItemVisiblePercentThreshold: 100},
		OnViewableItemsChange: func(v core.ViewableItems) {
			k.first, k.last = -1, -1
			for _, tok := range v.Viewable {
				if k.first < 0 || tok.Index < k.first {
					k.first = tok.Index
				}
				k.last = max(k.last, tok.Index)
			}
		},
		LoadMoreAtStartThreshold: l.LoadMoreAtStartThreshold,
		Class:                    l.ListClass, Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}.Merge(l.ListStyle), StyleFunc: l.ListStyleFunc}
	if l.OnLoadMoreAtStart != nil {
		list.OnLoadMoreAtStart = func() {
			asked := k.keyAsked
			k.loadAtStart, k.keyAsked = l.Count(), -1
			// The keys asked for these rows before core.List did.
			if asked != k.loadAtStart {
				l.OnLoadMoreAtStart()
			}
		}
	}
	outer := core.View{Class: l.Class, TestID: l.TestID, Label: l.Label, LabelFunc: l.LabelFunc, Style: core.Style{MinHeight: core.Pt(0)}.Merge(l.Style),
		StyleFunc: l.StyleFunc, Invalid: l.Invalid, Children: []core.Node{list}}
	if !selectable {
		return outer
	}
	outer.Role = core.RoleListbox
	outer.Children = append(outer.Children, core.Dynamic(func(cx *core.Scope) core.Node {
		if held.Get() == 0 {
			return nil
		}
		when := core.KeyAuto
		if focused.Get() {
			when = core.KeyNotEditing
		}
		k.bind(cx, when)
		if l.RowLabel == nil {
			return nil
		}
		return typedPrefix(cx, func() bool { return true }, k.typed)
	}))
	if onDesktop {
		// On desktops the list is one Tab stop, which takes the keys while
		// it has the keyboard focus.
		outer.OnPress = func(core.PressEvent) { take() }
		outer.OnFocus = func() { focused.Set(true); take() }
		outer.OnBlur = func() { focused.Set(false); held.Set(0) }
	}
	return outer
}
