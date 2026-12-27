package base_test

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// longList is a 100-row List 10 rows tall, counting the calls of its OnLoadMoreAtStart.
func longList(t *testing.T, ref *core.Ref, loads *int, threshold float32) *nsgotest.App {
	t.Helper()
	name := func(i int) string { return fmt.Sprintf("row %d", i) }
	return startDesktop(t, func(cx *core.Scope) core.Node {
		return base.List{TestID: "list", Ref: ref, Selection: base.NewSelection(cx, false), Count: func() int { return 100 },
			Key: func(i int) any { return i }, RowLabel: name,
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return name(r.Index()) }}
			},
			OnLoadMoreAtStart: func() { *loads++ }, LoadMoreAtStartThreshold: threshold,
			Style: core.Style{Height: core.Pt(300)}, ItemStyle: core.Style{Height: core.Pt(30)}, EstimatedSize: 30}
	})
}

func TestListLoadsMoreAtTheStartAsItScrollsThere(t *testing.T) {
	ref, loads := new(core.Ref), 0
	app := longList(t, ref, &loads, 0)
	if loads != 0 {
		t.Fatalf("opening at the top loaded %d times, want none before the list moves", loads)
	}
	ref.ScrollToIndex(50, false)
	app.Settle()
	ref.ScrollToIndex(2, false)
	app.Settle()
	if loads != 1 {
		t.Fatalf("scrolling back to the start loaded %d times, want once", loads)
	}
	// The keys reaching the first row ask no second time for the same rows.
	app.Press("label:row 2")
	app.Key("home")
	app.Key("up")
	if loads != 1 {
		t.Errorf("after the keys reached the first row it loaded %d times, want once", loads)
	}
}

func TestListForwardsTheLoadMoreAtStartThreshold(t *testing.T) {
	for _, c := range []struct {
		threshold float32
		want      int
	}{{0, 0}, {3, 1}} {
		ref, loads := new(core.Ref), 0
		app := longList(t, ref, &loads, c.threshold)
		ref.ScrollToIndex(50, false)
		app.Settle()
		// Two viewports and a half from the start.
		ref.ScrollToIndex(25, false)
		app.Settle()
		if loads != c.want {
			t.Errorf("threshold %v: 2.5 viewports from the start loaded %d times, want %d", c.threshold, loads, c.want)
		}
	}
}

// Home from the middle scrolls to the start, which asks: the key itself asks nothing, or the app would hear it twice.
func TestListHomeLoadsMoreAtTheStartOnce(t *testing.T) {
	ref, loads := new(core.Ref), 0
	app := longList(t, ref, &loads, 0)
	ref.ScrollToIndex(50, false)
	app.Settle()
	app.Press("label:row 52")
	app.Key("home")
	app.Settle()
	if loads != 1 {
		t.Errorf("home loaded %d times, want once", loads)
	}
}

// A list that shows every row never scrolls, so the keys reaching its first row ask, once per count.
func TestListKeysLoadMoreAtTheFirstRow(t *testing.T) {
	loads := 0
	app := startDesktop(t, func(cx *core.Scope) core.Node {
		l := rowsOf(base.NewSelection(cx, false), nil)
		l.OnLoadMoreAtStart = func() { loads++ }
		return l
	})
	app.Press("label:Banana")
	app.Key("up")
	if loads != 0 {
		t.Fatalf("a row after the first loaded %d times", loads)
	}
	app.Key("up")
	app.Key("up")
	app.Key("home")
	if loads != 1 {
		t.Errorf("reaching the first row loaded %d times, want once", loads)
	}
}

// The keys ask at a first row that shows before anything scrolled: a scroll there afterwards asks no second time for those rows, and leaving and coming back asks again.
func TestListScrollAfterTheKeysAskedLoadsNoSecondTime(t *testing.T) {
	ref, loads := new(core.Ref), 0
	app := longList(t, ref, &loads, 0)
	app.Press("label:row 1")
	app.Key("up")
	app.Scroll("id:list", 10)
	app.Settle()
	if loads != 1 {
		t.Fatalf("the keys and the scroll after them loaded %d times, want once", loads)
	}
	ref.ScrollToIndex(50, false)
	app.Settle()
	ref.ScrollToIndex(2, false)
	app.Settle()
	if loads != 2 {
		t.Errorf("coming back to the start loaded %d times in all, want twice", loads)
	}
}

// A row taller than the list never shows whole, so the keys reaching it ask and the scroll that reveals it would too.
func TestListKeysReachingATallFirstRowLoadOnce(t *testing.T) {
	ref, loads := new(core.Ref), 0
	name := func(i int) string { return fmt.Sprintf("row %d", i) }
	app := startDesktop(t, func(cx *core.Scope) core.Node {
		return base.List{TestID: "list", Ref: ref, Selection: base.NewSelection(cx, false), Count: func() int { return 100 },
			Key: func(i int) any { return i }, RowLabel: name,
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return name(r.Index()) }}
			},
			OnLoadMoreAtStart: func() { loads++ },
			Style:             core.Style{Height: core.Pt(300)}, ItemStyle: core.Style{Height: core.Pt(400)}, EstimatedSize: 400}
	})
	ref.ScrollToIndex(1, false)
	app.Settle()
	app.Press("label:row 1")
	app.Settle()
	if loads != 0 {
		t.Fatalf("away from the start it loaded %d times", loads)
	}
	app.Key("up")
	app.Settle()
	if loads != 1 {
		t.Errorf("reaching the first row loaded %d times, want once", loads)
	}
}
