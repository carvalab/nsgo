package core

import (
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// eachRowNode is a 30-point row of a test Each, with one text.
func eachRowNode(i int) Node {
	id := strconv.Itoa(i)
	return View{TestID: "row " + id, Style: Style{Height: Pt(30), FlexShrink: NoShrink},
		Children: []Node{Text{TestID: "text " + id, Content: "row " + id}}}
}

// eachScrollApp builds a 300-point scroll view of one Each over items,
// calling built for each key whose row renders.
func eachScrollApp(items func() []int, built func(int)) func(cx *Scope) Node {
	return func(cx *Scope) Node {
		return Scroll{TestID: "scroll", Style: Style{Height: Pt(300)}, Children: []Node{
			Each(items, func(i int) int { return i }, func(cx *Scope, item func() int, _ func() int) Node {
				i := item()
				if built != nil {
					built(i)
				}
				return eachRowNode(i)
			}),
		}}
	}
}

func eachItems(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func TestEachInScrollBuildsOnlyRowsNearTheViewport(t *testing.T) {
	items := eachItems(1000)
	var built []int
	h := newHost(t, Size{Width: 200, Height: 300}, eachScrollApp(func() []int { return items }, func(i int) { built = append(built, i) }))
	h.commit()
	h.paced()
	if len(built) == 0 || len(built) > 40 {
		t.Fatalf("built %d rows at mount, want only the first rows near the viewport", len(built))
	}
	keys := map[int]bool{}
	for _, i := range built {
		keys[i] = true
	}
	for i := range 10 {
		if !keys[i] {
			t.Fatalf("row %d in sight was not built", i)
		}
	}
	if h.has("row 999") || h.has("row 500") {
		t.Fatal("a row far below the viewport was built")
	}
	if !h.find("row 0").created || !h.find("text 0").created {
		t.Fatal("row 0 in sight has no native view")
	}
}

func TestEachInScrollMatchesFullyBuiltRows(t *testing.T) {
	const count = 1000
	items := eachItems(count)
	lazy := newHost(t, Size{Width: 200, Height: 300}, eachScrollApp(func() []int { return items }, nil))
	lazy.commit()
	lazy.paced()
	full := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		rows := make([]Node, count)
		for i := range rows {
			rows[i] = eachRowNode(i)
		}
		return Scroll{TestID: "scroll", Style: Style{Height: Pt(300)}, Children: rows}
	})
	full.commit()
	full.paced()

	scrollTo(t, lazy, lazy.find("scroll").id, 6000)
	scrollTo(t, full, full.find("scroll").id, 6000)

	inSight := 0
	for i := range count {
		f := full.find("row " + strconv.Itoa(i))
		if f.frame.Origin.Y < 6300 && f.frame.Origin.Y+f.frame.Size.Height > 6000 {
			inSight++
			if !lazy.has("row " + strconv.Itoa(i)) {
				t.Fatalf("row %d in sight after scrolling was not built", i)
			}
		}
		if !lazy.has("row " + strconv.Itoa(i)) {
			continue
		}
		l := lazy.find("row " + strconv.Itoa(i))
		if l.frame != f.frame {
			t.Fatalf("row %d frame = %v, want %v", i, l.frame, f.frame)
		}
		if got, want := lazy.find("text "+strconv.Itoa(i)).text.content, full.find("text "+strconv.Itoa(i)).text.content; got != want {
			t.Fatalf("row %d text = %q, want %q", i, got, want)
		}
	}
	if inSight < 8 {
		t.Fatalf("only %d rows were in sight at y=6000", inSight)
	}
	if lazy.has("row 999") {
		t.Fatal("row 999, far below the viewport, was built after scrolling")
	}
	if lazy.has("row 0") && lazy.find("row 0").created {
		t.Fatal("row 0, far above the viewport, kept its native view")
	}
	if got, want := lazy.find("scroll").scroll.content.Height, full.find("scroll").scroll.content.Height; got != want {
		t.Fatalf("scroll content height = %v, want %v", got, want)
	}
}

func TestEachInScrollBuildsNearRowsAgainAfterFilteringToNone(t *testing.T) {
	items := eachItems(1000)
	var query *Signal[string]
	var built int
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		query = NewSignal(cx, "")
		return eachScrollApp(func() []int {
			if query.Get() != "" {
				return nil
			}
			return items
		}, func(int) { built++ })(cx)
	})
	h.commit()
	h.paced()
	if built == 0 || built > 40 {
		t.Fatalf("built %d rows at mount, want only the first rows near the viewport", built)
	}
	query.Set("z")
	h.commit()
	h.paced()
	if h.has("row 0") || h.has("row 999") {
		t.Fatal("rows stayed after the filter removed them")
	}
	built = 0
	query.Set("")
	h.commit()
	h.paced()
	if built == 0 || built > 40 {
		t.Fatalf("built %d rows after the filter came back, want only the first rows near the viewport", built)
	}
	if !h.has("row 0") || h.has("row 999") {
		t.Fatal("the rows near the viewport did not come back, or a far row was built")
	}
}

func TestEachInScrollShowsUpdatedItemsOfPendingRows(t *testing.T) {
	type item struct {
		key  int
		name string
	}
	list := make([]item, 200)
	for i := range list {
		list[i] = item{i, "first " + strconv.Itoa(i)}
	}
	var names *Signal[[]item]
	var scroll *Ref
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		names = NewSignalFunc(cx, list, nil)
		scroll = &Ref{}
		return Scroll{Ref: scroll, TestID: "scroll", Style: Style{Height: Pt(300)}, Children: []Node{
			Each(names.Get, func(it item) int { return it.key },
				func(cx *Scope, it func() item, _ func() int) Node {
					key := strconv.Itoa(it().key)
					return View{TestID: "row " + key, Style: Style{Height: Pt(30), FlexShrink: NoShrink},
						Children: []Node{Text{TestID: "text " + key, ContentFunc: func() string { return it().name }}}}
				}),
		}}
	})
	h.commit()
	h.paced()
	if h.has("row 150") {
		t.Fatal("row 150, far below the viewport, was built before scrolling to it")
	}
	changed := make([]item, 200)
	for i := range changed {
		changed[i] = item{i, "changed " + strconv.Itoa(i)}
	}
	names.Set(changed)
	h.commit()
	h.paced()
	scroll.ScrollTo(Point{Y: 150 * 30}, false)
	h.commit()
	h.paced()
	if !h.has("row 150") {
		t.Fatal("row 150 was not built after scrolling to it")
	}
	if got := h.find("text 150").text.content; got != "changed 150" {
		t.Fatalf("row 150 says %q, want changed 150", got)
	}
}

func TestEachInScrollKeepsMaterializedRowState(t *testing.T) {
	items := eachItems(200)
	var inputRef *Ref
	var label *Signal[string]
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		return Scroll{TestID: "scroll", Style: Style{Height: Pt(300)}, Children: []Node{
			Each(func() []int { return items }, func(i int) int { return i }, func(cx *Scope, item func() int, _ func() int) Node {
				i := item()
				switch i {
				case 0:
					inputRef = &Ref{}
					return View{TestID: "row 0", Style: Style{Height: Pt(30), FlexShrink: NoShrink}, Children: []Node{
						Input{TestID: "input 0", Ref: inputRef, Style: Style{Height: Pt(30)}},
					}}
				case 1:
					label = NewSignal(cx, "first")
					return View{TestID: "row 1", Style: Style{Height: Pt(30), FlexShrink: NoShrink}, Children: []Node{
						Text{TestID: "text 1", ContentFunc: label.Get},
					}}
				default:
					return eachRowNode(i)
				}
			}),
		}}
	})
	h.commit()
	h.paced()
	if !h.has("row 1") || !h.find("row 0").created || !h.find("input 0").created {
		t.Fatal("the rows near the viewport were not built")
	}
	inputRef.Focus()
	b := h.commit()
	h.paced()
	if command(b, driver.ItemFocus) == nil {
		t.Fatal("no focus command for the input")
	}
	input := h.find("input 0")
	h.tree.Dispatch(driver.Event{Kind: driver.EventFocus, ID: input.id})
	if h.tree.focus != input {
		t.Fatal("the input did not take the focus")
	}
	h.commit()
	h.paced()
	scroll := h.find("scroll")
	scrollTo(t, h, scroll.id, 3000)
	if !h.has("row 1") {
		t.Fatal("materialized row 1 was thrown away far from the viewport")
	}
	if h.find("row 1").created {
		t.Fatal("row 1 kept its native view far from the viewport")
	}
	label.Set("changed")
	h.commit()
	if h.find("text 1").text.content != "changed" {
		t.Fatal("the Go state of row 1 did not update while away")
	}
	if !h.find("row 0").created || !h.find("input 0").created {
		t.Fatal("the input's row was released far from the viewport")
	}
	if h.tree.focus != input || inputRef.n != input {
		t.Fatal("the input lost its focus or ref far from the viewport")
	}
	scrollTo(t, h, scroll.id, 0)
	if !h.find("row 1").created || !h.find("text 1").created {
		t.Fatal("row 1 was not made again at the top")
	}
	if got := h.find("text 1").text.content; got != "changed" {
		t.Fatalf("row 1 came back saying %q, want changed", got)
	}
	if !h.find("input 0").created || inputRef.n != input {
		t.Fatal("the input's row came back without its ref")
	}
}

func TestEachOutsideScrollBuildsEveryRow(t *testing.T) {
	items := eachItems(100)
	var built int
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		return View{TestID: "column", Style: Style{Height: Pt(300)}, Children: []Node{
			Each(func() []int { return items }, func(i int) int { return i }, func(cx *Scope, item func() int, _ func() int) Node {
				built++
				return eachRowNode(item())
			}),
		}}
	})
	h.commit()
	h.paced()
	if built != 100 {
		t.Fatalf("built %d rows outside a scroll view, want all 100", built)
	}
	for i := range 100 {
		if !h.has("row " + strconv.Itoa(i)) {
			t.Fatalf("row %d outside a scroll view was not built", i)
		}
	}
}

func TestEachInScrollBuildsEveryRowWhenPacingTurnsOff(t *testing.T) {
	items := eachItems(1000)
	h := newHost(t, Size{Width: 200, Height: 300}, eachScrollApp(func() []int { return items }, nil))
	h.commit()
	h.paced()
	h.tree.SetViewPacing(false)
	h.commit()
	h.paced()
	for _, id := range []string{"row 0", "row 500", "row 999"} {
		if !h.has(id) {
			t.Fatalf("%s was not built with pacing off", id)
		}
		if !h.find(id).created {
			t.Fatalf("%s has no view with pacing off", id)
		}
	}
}

func TestEachRowBuiltByCullingKeepsItsScrollView(t *testing.T) {
	var scroll *Ref
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		scroll = &Ref{}
		return Scroll{Ref: scroll, Style: Style{Height: Pt(300)}, Children: []Node{
			Each(func() []int { return eachItems(200) }, func(i int) int { return i },
				func(cx *Scope, item func() int, _ func() int) Node {
					id := strconv.Itoa(item())
					return Scroll{TestID: "inner " + id, Style: Style{Height: Pt(30), FlexShrink: NoShrink},
						Children: []Node{eachRowNode(item())}}
				}),
		}}
	})
	h.commit()
	h.paced()
	scroll.ScrollTo(Point{Y: 150 * 30}, false)
	h.commit()
	h.paced()
	if !h.has("inner 150") {
		t.Fatal("row 150 was not built after scrolling to it")
	}
	if !slices.Contains(h.tree.scrolls, h.find("inner 150")) {
		t.Fatal("the scroll view of a row built by culling left the tree's scroll views")
	}
}
