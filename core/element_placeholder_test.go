package core

import (
	"strconv"
	"testing"
)

// elementPlaceholderApp builds a view of count placeholder elements in a
// content element, inside a 300-point scroll view when scroll is true, or in a
// plain 300-point view when it is false. Each ask records its index and, unless
// releaseOnAsk names another index or releaseBefore names this one, inserts a
// 30-point row before the placeholder and releases it.
func elementPlaceholderApp(t *testing.T, count int, scroll bool,
	asked map[int]int, placeholders []*Element, releaseBefore map[int]bool, releaseOnAsk map[int]int, onAsk func()) func(cx *Scope) Node {
	return func(cx *Scope) Node {
		root := NewElement(cx, View{TestID: "root", Style: Style{Width: Pct(100), Height: Pt(300)}})
		var parent *Element
		if scroll {
			sc := NewElement(cx, Scroll{TestID: "scroll", Style: Style{Width: Pct(100), Height: Pt(300)}})
			parent = NewElement(cx, nil)
			sc.Insert(parent, nil)
			root.Insert(sc, nil)
		} else {
			parent = NewElement(cx, nil)
			root.Insert(parent, nil)
		}
		for i := range count {
			id := i
			var ph *Element
			ph = NewPlaceholder(cx, func() {
				asked[id]++
				if onAsk != nil {
					onAsk()
				}
				if other, ok := releaseOnAsk[id]; ok {
					placeholders[other].Release()
				}
				row := NewElement(cx, View{TestID: "row " + strconv.Itoa(id),
					Style: Style{Height: Pt(30), FlexShrink: NoShrink}})
				parent.Insert(row, ph)
				ph.Release()
			})
			placeholders[id] = ph
			parent.Insert(ph, nil)
			if releaseBefore[id] {
				ph.Release()
			}
		}
		return root
	}
}

func TestPlaceholderElementsInScrollAskOnlyNearTheViewport(t *testing.T) {
	const count = 1000
	asked := map[int]int{}
	placeholders := make([]*Element, count)
	h := newHost(t, Size{Width: 200, Height: 300}, elementPlaceholderApp(t, count, true, asked, placeholders, nil, nil, nil))
	h.commit()
	h.paced()
	if len(asked) == 0 || len(asked) > 40 {
		t.Fatalf("asked %d placeholders at mount, want only those near the viewport", len(asked))
	}
	for i := range 10 {
		if asked[i] == 0 {
			t.Fatalf("placeholder %d in sight was not asked", i)
		}
	}
	if asked[999] != 0 || asked[500] != 0 {
		t.Fatal("a placeholder far below the viewport was asked")
	}
	if got := placeholders[999].n.base.Height; got != Pt(30) {
		t.Fatalf("far placeholder height = %v, want 30 from the rows built beside it", got)
	}
	if !h.find("row 0").created {
		t.Fatal("the row inserted for placeholder 0 has no view")
	}

	askedBefore := len(asked)
	scrollTo(t, h, h.find("scroll").id, 9000)
	if asked[300] == 0 {
		t.Fatal("placeholder 300 near the scrolled viewport was not asked")
	}
	if len(asked) <= askedBefore {
		t.Fatal("scrolling asked no new placeholders")
	}
	if asked[999] != 0 {
		t.Fatal("placeholder 999 far below the scrolled viewport was asked")
	}
}

func TestPlaceholderElementsOutsideAScrollAllAskAtOnce(t *testing.T) {
	const count = 1000
	asked := map[int]int{}
	placeholders := make([]*Element, count)
	var counter *Signal[int]
	runs := 0
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		counter = NewSignal(cx, 0)
		cx.Effect(func() {
			counter.Get()
			runs++
		})
		return elementPlaceholderApp(t, count, false, asked, placeholders, nil, nil, func() {
			counter.Update(func(n int) int { return n + 1 })
		})(cx)
	})
	// The counter moves once per batch, so all 1000 asks in one batch
	// recompute the effect once.
	h.commit()
	h.paced()
	if len(asked) != count {
		t.Fatalf("asked %d placeholders outside a scroll view, want all %d", len(asked), count)
	}
	for i := range count {
		if asked[i] != 1 {
			t.Fatalf("placeholder %d asked %d times, want once", i, asked[i])
		}
	}
	if runs > 2 {
		t.Fatalf("effect ran %d times for one commit's asks, want at most twice", runs)
	}
	if !h.find("row 999").created {
		t.Fatal("the row inserted for placeholder 999 has no view")
	}
}

func TestReleasedPlaceholderElementIsNeverAsked(t *testing.T) {
	const count = 100
	asked := map[int]int{}
	placeholders := make([]*Element, count)
	releaseBefore := map[int]bool{2: true}
	releaseOnAsk := map[int]int{0: 1}
	h := newHost(t, Size{Width: 200, Height: 300},
		elementPlaceholderApp(t, count, true, asked, placeholders, releaseBefore, releaseOnAsk, nil))
	h.commit()
	h.paced()
	if asked[2] != 0 {
		t.Fatalf("placeholder 2, released before commit, asked %d times", asked[2])
	}
	if asked[0] != 1 {
		t.Fatalf("placeholder 0 asked %d times, want once", asked[0])
	}
	if asked[1] != 0 {
		t.Fatalf("placeholder 1, released by another ask before it was asked, asked %d times", asked[1])
	}
	if h.has("row 1") || h.has("row 2") {
		t.Fatal("a released placeholder built a row")
	}
	if !h.has("row 0") {
		t.Fatal("placeholder 0 did not build its row")
	}
}

func TestDetachedPlaceholderStillAsksAfterSetViewPacingOff(t *testing.T) {
	var parent, detached *Element
	asked := 0
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		root := NewElement(cx, View{Style: Style{Width: Pct(100), Height: Pt(300)}})
		sc := NewElement(cx, Scroll{TestID: "scroll", Style: Style{Width: Pct(100), Height: Pt(300)}})
		parent = NewElement(cx, nil)
		sc.Insert(parent, nil)
		root.Insert(sc, nil)
		detached = NewPlaceholder(cx, func() {
			asked++
			row := NewElement(cx, View{TestID: "late row", Style: Style{Height: Pt(30), FlexShrink: NoShrink}})
			parent.Insert(row, detached)
			detached.Release()
		})
		return root
	})
	h.commit()
	// Turning pacing off while the placeholder is still detached must not
	// mark it asked before it enters the tree.
	h.tree.SetViewPacing(false)
	h.commit()
	if asked != 0 {
		t.Fatalf("detached placeholder asked %d times before insertion, want 0", asked)
	}
	parent.Insert(detached, nil)
	h.commit()
	if asked != 1 {
		t.Fatalf("placeholder asked %d times after insertion, want 1", asked)
	}
	if !h.has("late row") || !h.find("late row").created {
		t.Fatal("inserted placeholder did not materialize its row")
	}
}

func TestReentrantPlaceholderAskDoesNotCorruptQueue(t *testing.T) {
	asked := map[int]int{}
	var hostRef *Tree
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		root := NewElement(cx, View{Style: Style{Width: Pct(100), Height: Pt(300)}})
		sc := NewElement(cx, Scroll{TestID: "scroll", Style: Style{Width: Pct(100), Height: Pt(300)}})
		parent := NewElement(cx, nil)
		sc.Insert(parent, nil)
		root.Insert(sc, nil)
		for i := range 60 {
			id := i
			var ph *Element
			ph = NewPlaceholder(cx, func() {
				asked[id]++
				if id == 0 && hostRef != nil {
					// Re-entrantly disable pacing while flushing placeholder asks.
					hostRef.SetViewPacing(false)
				}
				row := NewElement(cx, View{TestID: "row " + strconv.Itoa(id), Style: Style{Height: Pt(30), FlexShrink: NoShrink}})
				parent.Insert(row, ph)
				ph.Release()
			})
			parent.Insert(ph, nil)
		}
		return root
	})
	hostRef = h.tree
	h.commit()
	h.paced()
	for i := range 60 {
		if asked[i] != 1 {
			t.Fatalf("placeholder %d asked %d times, want 1", i, asked[i])
		}
		if !h.has("row " + strconv.Itoa(i)) {
			t.Fatalf("row %d was not built", i)
		}
	}
}
