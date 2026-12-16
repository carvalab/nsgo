package core

import (
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// bigRows is a 300-point scroll view of 20 rows 50 points high, each a
// column of 30 views, and 40 views beside it, outside any scroll view.
func bigRows(t *testing.T, ref *Ref) *host {
	return newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		rows := make([]Node, 20)
		for i := range rows {
			cells := make([]Node, 30)
			for j := range cells {
				v := View{Style: Style{Height: Pt(1)}, TestID: "cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)}
				if i == 19 && j == 29 {
					v.Ref = ref
				}
				cells[j] = v
			}
			rows[i] = View{Style: Style{Height: Pt(50), FlexShrink: NoShrink}, TestID: "row " + strconv.Itoa(i), Children: cells}
		}
		beside := make([]Node, 40)
		for i := range beside {
			beside[i] = View{Style: Style{Width: Pt(1), Height: Pt(1)}, TestID: "beside " + strconv.Itoa(i)}
		}
		return View{Style: Style{FlexGrow: 1}, Children: []Node{
			View{Style: Style{Direction: Row}, Children: beside},
			Scroll{Style: Style{Height: Pt(299)}, Children: rows},
		}}
	})
}

func created(b *driver.MountBatch) int { return kinds(b)[driver.ItemCreate] }

func TestViewsNearTheViewportAreMadeOverLaterFramesAndFarOnesCulled(t *testing.T) {
	h := bigRows(t, nil)
	first := created(h.commit())
	// The views beside it are made whatever the count; in the scroll view,
	// the rows that show (0 to 5, as it sits under a 1-point row) with
	// every view in them.
	for i := range 40 {
		if !h.find("beside " + strconv.Itoa(i)).created {
			t.Fatalf("view %d outside the scroll view waits", i)
		}
	}
	for i := range 6 {
		for j := range 30 {
			if n := h.find("cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)); !n.created {
				t.Fatalf("cell %d %d, in sight, waits", i, j)
			}
		}
	}
	if h.find("cell 11 29").created || !h.tree.Pacing() {
		t.Fatal("views in the overscan were all made at once")
	}
	if first >= 20*31+40 {
		t.Fatalf("the first commit made %d views", first)
	}
	total := first
	for h.tree.Pacing() {
		h.frame()
		n := created(h.commit())
		if n > paceViews {
			t.Fatalf("a later commit made %d views", n)
		}
		total += n
	}
	// The root, the views beside the scroll view, and the rows within a
	// viewport of the visible ones; the rest stay culled.
	if want := 12*31 + 40 + 4; total != want {
		t.Fatalf("made %d views, want %d", total, want)
	}
	if !h.find("cell 11 29").created {
		t.Fatal("the last view within the overscan waits")
	}
	if h.find("cell 12 0").created || h.find("cell 19 29").created {
		t.Fatal("a view far out of sight was made")
	}
}

func TestACommandMakesTheViewItNames(t *testing.T) {
	ref := &Ref{}
	h := bigRows(t, ref)
	h.commit()
	if h.find("cell 19 29").created {
		t.Fatal("the last view is made at once")
	}
	ref.Focus()
	b := h.commit()
	if !h.find("cell 19 29").created || !h.find("row 19").created {
		t.Fatal("the focused view waits")
	}
	for _, it := range b.Items {
		if it.Kind == driver.ItemFocus && it.ID != h.find("cell 19 29").id {
			t.Fatalf("focus went to %d", it.ID)
		}
	}
}

func TestViewPacingTurnedOffMakesEveryView(t *testing.T) {
	h := bigRows(t, nil)
	h.tree.SetViewPacing(false)
	if n := created(h.commit()); n != 20*31+40+4 {
		t.Fatalf("made %d views", n)
	}
	h = bigRows(t, nil)
	h.commit()
	h.tree.SetViewPacing(false)
	h.commit()
	if !h.find("cell 19 29").created {
		t.Fatal("a waiting view waits with pacing off")
	}
}

func TestAScrollMakesWhatComesIntoSightAtOnce(t *testing.T) {
	h := bigRows(t, nil)
	h.commit()
	scroll := h.find("row 0").nativeParent()
	h.tree.Dispatch(driver.Event{Kind: driver.EventScroll, ID: scroll.id, Point: Point{Y: 700}})
	b := h.commit()
	for i := 14; i < 20; i++ {
		for j := range 30 {
			if !h.find("cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)).created {
				t.Fatalf("cell %d %d, scrolled into sight, waits", i, j)
			}
		}
	}
	// The rows into sight with their views, and the budget of the others.
	if n := created(b); n > 7*31+paceViews {
		t.Fatalf("the scroll made %d views", n)
	}
	// Nearest first: the rows just above the viewport before those further.
	if h.tree.Pacing() && h.find("row 6").created && !h.find("row 13").created {
		t.Fatal("a row far from the viewport was made before a near one")
	}
	h.paced()
	if !h.find("cell 8 29").created {
		t.Fatal("a row in the overscan wait forever")
	}
	if h.find("cell 7 0").created {
		t.Fatal("a row far above the viewport was made")
	}
}

// A turn that is not a display frame's leaves the waiting views out of sight
// for the frame's turn, as NSH's Core::hold_paced_mounts: what shows is made
// at once, nothing more.
func TestATurnBetweenFramesLeavesWaitingViewsForTheFrame(t *testing.T) {
	h := bigRows(t, nil)
	h.tree.BeginMountTurn()
	h.commit()
	if !h.tree.Pacing() {
		t.Fatal("no view waits after the first turn")
	}
	// The scroll brings rows 14 to 19 into sight: the turn makes them and
	// leaves the overscan around them for the frame.
	scroll := h.find("row 0").nativeParent()
	h.tree.Dispatch(driver.Event{Kind: driver.EventScroll, ID: scroll.id, Point: Point{Y: 700}})
	h.tree.BeginMountTurn()
	h.tree.HoldPacedMounts()
	hb := h.commit()
	for i := 14; i < 20; i++ {
		if !h.find("row " + strconv.Itoa(i)).created {
			t.Fatalf("row %d, in sight, waits", i)
		}
		for j := range 30 {
			if !h.find("cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)).created {
				t.Fatalf("cell %d %d, in sight, waits", i, j)
			}
		}
	}
	if h.find("row 12").created || h.find("cell 13 0").created {
		t.Fatal("a view out of sight was made in a turn that is not a frame's")
	}
	// Only the views in sight (row 13's own view touches the viewport's top
	// edge) and the scroll view's own.
	if n := created(hb); n > 6*31+1 {
		t.Fatalf("the turn made %d views, want at most the %d in sight", n, 6*31+1)
	}
	if !h.tree.Pacing() {
		t.Fatal("no view waits after the turn")
	}
	// The next frame's turn makes its slice of what waits.
	h.tree.BeginMountTurn()
	if n := created(h.commit()); n == 0 || n > paceViews {
		t.Fatalf("the frame's turn made %d views", n)
	}
	// A turn that changes nothing commits nothing, frame or not.
	h.tree.BeginMountTurn()
	h.tree.HoldPacedMounts()
	if b := h.tree.Commit(); b != nil {
		t.Fatalf("a turn with nothing changed committed %d items", len(b.Items))
	}
}
