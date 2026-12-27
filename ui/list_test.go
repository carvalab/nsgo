package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// fruits is a list's rows in the tests.
func fruits(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("Fruit %d", i)
	}
	return out
}

// TestListSelects chooses a row by a press and moves the choice with the keys, reporting each choice to OnSelectionChange, activating the cursor's row with Enter, and the list builds only the rows near what shows.
func TestListSelects(t *testing.T) {
	each(t, func(t *testing.T, e core.Environment) {
		rows := fruits(500)
		var sel *Selection
		activated := -1
		var changes []any
		app, p := start(t, e, func(cx *core.Scope) core.Node {
			sel = NewSelection(cx, false)
			return List{TestID: "list", Label: "Fruits", Count: func() int { return len(rows) }, Key: func(i int) any { return rows[i] },
				RowLabel: func(i int) string { return rows[i] }, Selection: sel, OnActivate: func(i int) { activated = i },
				OnSelectionChange: func(s *Selection) { changes = append(changes, s.Keys()...) },
				Row: func(cx *core.Scope, r core.ListRow) core.Node {
					return core.Text{ContentFunc: func() string { return rows[r.Index()] }}
				}, Style: core.Style{Height: core.Pt(300)}}
		})
		if app.Exists("label:Fruit 300") {
			t.Fatal("the list built rows far from what shows")
		}
		app.Press("label:Fruit 2")
		if !app.Find("label:Fruit 2").Props.Selected || app.Find("label:Fruit 2").Style.Background != Alpha(p.Text, 0.1) {
			t.Fatal("a pressed row is not selected")
		}
		app.Key("down")
		app.Key("down")
		if got := sel.Keys(); !slices.Equal(got, []any{"Fruit 4"}) || !app.Find("label:Fruit 4").Props.Selected {
			t.Fatalf("after two downs the selection is %v, want Fruit 4", got)
		}
		if want := []any{"Fruit 2", "Fruit 3", "Fruit 4"}; !slices.Equal(changes, want) {
			t.Fatalf("OnSelectionChange heard %v, want %v", changes, want)
		}
		app.Key("end")
		app.Settle()
		if !app.Find("label:Fruit 499").Props.Selected {
			t.Fatal("End did not choose and show the last row")
		}
		app.Key("enter")
		if activated != 499 {
			t.Fatalf("Enter activated %d, want 499", activated)
		}
	})
}

// TestListLoadsMoreAtTheStart forwards base.List's OnLoadMoreAtStart and its threshold.
func TestListLoadsMoreAtTheStart(t *testing.T) {
	rows := fruits(100)
	ref, loads := new(core.Ref), 0
	app, _ := start(t, core.Environment{Idiom: core.IdiomDesktop}, func(*core.Scope) core.Node {
		return List{Ref: ref, Count: func() int { return len(rows) }, Key: func(i int) any { return rows[i] },
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return rows[r.Index()] }}
			}, OnLoadMoreAtStart: func() { loads++ }, LoadMoreAtStartThreshold: 3, Style: core.Style{Height: core.Pt(300)}, EstimatedSize: 30}
	})
	ref.ScrollToIndex(50, false)
	app.Settle()
	// Some two viewports and a half from the start, within 3.
	ref.ScrollToIndex(25, false)
	app.Settle()
	if loads != 1 {
		t.Errorf("scrolling near the start loaded %d times, want once", loads)
	}
}

// TestListMultiple extends a multiple selection with Shift, chooses every
// row with Mod+A, and moves through a grid's lines.
func TestListMultiple(t *testing.T) {
	rows := fruits(40)
	var sel *Selection
	app, _ := start(t, desktopEnv, func(cx *core.Scope) core.Node {
		sel = NewSelection(cx, true)
		return List{Count: func() int { return len(rows) }, Key: func(i int) any { return rows[i] }, Columns: 4,
			RowLabel: func(i int) string { return rows[i] }, Selection: sel,
			Row: func(cx *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return rows[r.Index()] }}
			}, Style: core.Style{Height: core.Pt(400)}}
	})
	app.Press("label:Fruit 1")
	app.Key("right")
	app.Key("down")
	if got := sel.Keys(); !slices.Equal(got, []any{"Fruit 6"}) {
		t.Fatalf("right and down chose %v, want Fruit 6 a line below", got)
	}
	app.Key("shift+right")
	if got := sel.Keys(); !slices.Equal(got, []any{"Fruit 6", "Fruit 7"}) {
		t.Fatalf("shift+right chose %v, want Fruit 6 and 7", got)
	}
	app.Key("shift+down")
	if got := sel.Keys(); !slices.Equal(got, []any{"Fruit 6", "Fruit 7", "Fruit 8", "Fruit 9", "Fruit 10", "Fruit 11"}) {
		t.Fatalf("shift+down chose %v, want Fruit 6 to Fruit 11", got)
	}
	app.Key("mod+a")
	if sel.Len() != 40 || sel.Cursor() != "Fruit 11" {
		t.Fatalf("mod+a chose %d rows with the cursor on %v", sel.Len(), sel.Cursor())
	}
	app.Key("space")
	if sel.Has("Fruit 11") || sel.Len() != 39 {
		t.Fatal("space did not unchoose the cursor's row")
	}
}

// TestListFocus takes the keys while the list has the keyboard focus on
// a desktop, ringing the cursor's row, and lets them go with it.
func TestListFocus(t *testing.T) {
	rows := fruits(10)
	var sel *Selection
	app, _ := start(t, desktopEnv, func(cx *core.Scope) core.Node {
		sel = NewSelection(cx, false)
		return core.View{Children: []core.Node{
			List{TestID: "list", Count: func() int { return len(rows) }, RowLabel: func(i int) string { return rows[i] }, Selection: sel,
				Row: func(cx *core.Scope, r core.ListRow) core.Node {
					return core.Text{ContentFunc: func() string { return rows[r.Index()] }}
				}, Style: core.Style{Height: core.Pt(300)}},
			Button{Text: "After"},
		}}
	})
	app.Key("tab")
	app.Key("down")
	if got := sel.Keys(); !slices.Equal(got, []any{0}) {
		t.Fatalf("down from no row chose %v, want the first by index", got)
	}
	if app.Find("label:Fruit 0").Style.Outline.Color != core.DefaultTheme().Light.Focus {
		t.Fatal("the cursor's row shows no ring while the list has the focus")
	}
	app.Key("tab")
	if app.Find("label:Fruit 0").Style.Outline.Width != 0 {
		t.Fatal("the ring stays after the focus left")
	}
}

// TestListStyleFuncRestylesInPlace has ListStyleFunc merge over ui's padding and the app's ListStyle as what it reads changes, keeping the scroll view and its offset.
func TestListStyleFuncRestylesInPlace(t *testing.T) {
	each(t, func(t *testing.T, e core.Environment) {
		rows := fruits(40)
		tint := core.RGB(0x123456)
		var inset *core.Signal[core.Points]
		app, _ := start(t, e, func(cx *core.Scope) core.Node {
			inset = core.NewSignal(cx, core.Points(6))
			return List{TestID: "list", Count: func() int { return len(rows) }, RowLabel: func(i int) string { return rows[i] },
				Row: func(cx *core.Scope, r core.ListRow) core.Node {
					return core.Text{ContentFunc: func() string { return rows[r.Index()] }}
				}, Style: core.Style{Height: core.Pt(200)}, ListStyle: core.Style{Background: tint},
				ListStyleFunc: func() core.Style { return core.Style{Padding: core.All(inset.Get())} }}
		})
		app.Scroll("id:list", 200)
		scroll := app.Find("id:list").Children[0]
		offset := scroll.Offset.Y
		left := func() core.Points {
			var x core.Points
			for v := app.Find("label:Fruit 10"); v != nil && v.ID != scroll.ID; v = v.Parent {
				x += v.Frame.Origin.X
			}
			return x
		}
		if got := left(); got != 6 {
			t.Fatalf("a row starts at %v, want ListStyleFunc's padding 6", got)
		}
		inset.Set(12)
		app.Settle()
		after := app.Find("id:list").Children[0]
		if after.ID != scroll.ID || after.Offset.Y != offset {
			t.Fatalf("restyling remounted or moved the rows: view %d at %v, then %d at %v", scroll.ID, offset, after.ID, after.Offset.Y)
		}
		if got := left(); got != 12 {
			t.Fatalf("a row starts at %v, want ListStyleFunc's padding 12", got)
		}
		if after.Style.Background != tint {
			t.Fatalf("the rows' background is %v, want ListStyle's %v", after.Style.Background, tint)
		}
	})
}

// TestListPullsToRefresh has a pull past the top ask the app for a refresh, whose spinner shows while it runs, and leaves a list without OnRefresh as it was.
func TestListPullsToRefresh(t *testing.T) {
	var refreshing *core.Signal[bool]
	refreshes := 0
	rows := func(id string) List {
		return List{TestID: id, Count: func() int { return 40 }, Style: core.Style{Height: core.Pt(300)},
			Row: func(_ *core.Scope, r core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return fmt.Sprint(id, " ", r.Index()) }}
			}}
	}
	app, _ := start(t, phoneEnv, func(cx *core.Scope) core.Node {
		refreshing = core.NewSignal(cx, false)
		fresh := rows("fresh")
		fresh.OnRefresh, fresh.Refreshing = func() { refreshes++; refreshing.Set(true) }, refreshing.Get
		return core.View{Children: []core.Node{fresh, rows("plain")}}
	})
	scroll := func(id string) nsgotest.ScrollConfig { return app.Find(id).Children[0].Scroll }
	if s := scroll("plain"); s.Refreshable || s.Refreshing {
		t.Fatalf("a list without OnRefresh is refreshable: %+v", s)
	}
	if s := scroll("fresh"); !s.Refreshable || s.Refreshing {
		t.Fatalf("at rest Refreshable is %v and Refreshing %v", s.Refreshable, s.Refreshing)
	}
	app.Drag("text:fresh 0", core.Point{Y: 200})
	if refreshes != 1 || !scroll("fresh").Refreshing {
		t.Fatalf("a pull asked for %d refreshes, spinner %v", refreshes, scroll("fresh").Refreshing)
	}
	refreshing.Set(false)
	app.Settle()
	if scroll("fresh").Refreshing {
		t.Fatal("the spinner stays after the refresh")
	}
}
