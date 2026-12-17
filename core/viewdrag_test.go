package core

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestViewDragNativeHandoff(t *testing.T) {
	drops, entered, leaves := 0, 0, 0
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "from", Style: Style{Height: Pt(60)}, DragValue: 42},
			View{Style: Style{Height: Pt(100)}, OnDragEnter: func(DragEvent) { entered++ }, OnDragLeave: func(DragEvent) { leaves++ }, OnDrop: func(e DragEvent) {
				if e.Value != 42 {
					t.Errorf("got %v", e.Value)
				}
				drops++
			}},
		}}
	})
	h.commit()
	n := h.find("from")
	if !n.events().Has(driver.EventViewDrag) {
		t.Fatal("native source was not registered")
	}
	start, end := Point{X: 20, Y: 20}, Point{X: 20, Y: 90}
	send := func(phase GesturePhase, at Point) {
		h.tree.Dispatch(driver.Event{Kind: driver.EventViewDrag, ID: n.id, Phase: phase, Point: at})
	}
	h.tree.Dispatch(finger(GestureBegan, start, 0))
	h.tree.Dispatch(finger(GestureChanged, end, 10))
	send(GestureBegan, end)
	h.tree.Dispatch(finger(GestureCancelled, end, 20))
	send(GestureChanged, end)
	h.tree.Dispatch(driver.Event{Kind: driver.EventViewDrag, ID: n.id, Phase: GestureChanged, Index: driver.ViewDragExit})
	h.tree.root.RunFrame()
	if d := h.tree.drag; d == nil || d.target != nil || n.drop.show.GetUntracked() != nil || leaves != 1 {
		t.Fatal("leaving the surface must hide the preview and release the target without cancelling")
	}
	send(GestureChanged, end)
	if n.drop.show.GetUntracked() == nil {
		t.Fatal("reentering the surface did not restore the preview")
	}
	send(GestureEnded, end)
	send(GestureCancelled, end)
	send(GestureBegan, start)
	send(GestureChanged, end)
	send(GestureCancelled, end)
	send(GestureEnded, end)
	if entered != 3 || drops != 1 || leaves != 2 || h.tree.drag != nil {
		t.Fatalf("entered=%d, drops=%d, leaves=%d", entered, drops, leaves)
	}
}

func TestViewDragEventsAndStyles(t *testing.T) {
	var events []string
	var received DragEvent
	checks := 0
	h := newHost(t, Size{Width: 200, Height: 240}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "source", Class: "data-dragging:opacity-50", Style: Style{Height: Pt(60)}, DragValue: []int{3, 5}, DragPreview: Text{TestID: "preview", Content: "Film"}},
			View{TestID: "dest", Class: "data-drag-over:opacity-25", Style: Style{Height: Pt(80)},
				CanDrop:     func(v any) bool { checks++; return slices.Equal(v.([]int), []int{3, 5}) },
				OnDragEnter: func(DragEvent) { events = append(events, "enter") },
				OnDragOver:  func(DragEvent) { events = append(events, "over") },
				OnDragLeave: func(DragEvent) { events = append(events, "leave") },
				OnDrop:      func(e DragEvent) { events = append(events, "drop"); received = e }},
			View{Style: Style{Height: Pt(60)}, CanDrop: func(any) bool { return false }, OnDrop: func(DragEvent) { t.Fatal("rejected drop") }},
		}}
	})
	h.commit()
	h.tree.Dispatch(finger(GestureBegan, Point{X: 20, Y: 20}, 0))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 80}, 10))
	h.commit()
	if h.find("preview") == nil || h.find("source").style.Opacity.Value() != 0.5 || h.find("dest").style.Opacity.Value() != 0.25 {
		t.Fatal("missing preview or data variant")
	}
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 160}, 20))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 90}, 30))
	h.tree.Dispatch(finger(GestureEnded, Point{X: 20, Y: 90}, 40))
	h.commit()
	if checks != 1 || !slices.Equal(events, []string{"enter", "over", "leave", "enter", "over", "drop"}) {
		t.Fatalf("checks %d, events %v", checks, events)
	}
	if !slices.Equal(received.Value.([]int), []int{3, 5}) || received.Position != (Point{X: 20, Y: 30}) || received.Size != (Size{Width: 200, Height: 80}) {
		t.Fatalf("drop = %+v", received)
	}
	if h.tree.drag != nil || h.find("source").style.Opacity.Value() != 1 || h.find("dest").style.Opacity.Value() != 1 {
		t.Fatal("drag states after drop")
	}
}

func TestViewDragHeldEdgeAndCancel(t *testing.T) {
	left := 0
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "tile", Style: Style{Height: Pt(50)}, DragValue: "film"},
			Scroll{TestID: "scroll", Style: Style{Height: Pt(150)}, Children: []Node{
				View{Style: Style{Height: Pt(500)}, OnDragLeave: func(DragEvent) { left++ }, OnDrop: func(DragEvent) { t.Fatal("drop on cancel") }},
			}},
		}}
	})
	h.commit()
	h.tree.Dispatch(finger(GestureBegan, Point{X: 20, Y: 20}, 0))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 195}, 10))
	h.commit()
	scroll := h.find("scroll")
	for i := range 3 {
		h.tree.root.RunFrameAt(time.Unix(10, int64(i)*16000000))
		h.commit()
	}
	if scroll.scroll.Offset.Y <= 0 {
		t.Fatal("held drag did not scroll")
	}
	h.tree.Dispatch(finger(GestureCancelled, Point{X: 20, Y: 195}, 70))
	h.commit()
	before := scroll.scroll.Offset
	h.tree.root.RunFrame()
	if left != 1 || h.tree.drag != nil || scroll.scroll.Offset != before {
		t.Fatalf("cancelled drag left=%d offset=%v", left, scroll.scroll.Offset)
	}
	id := h.find("tile").id
	h.tree.Dispatch(driver.Event{Kind: driver.EventViewDrag, ID: id, Phase: GestureBegan, Point: Point{X: 20, Y: 195}})
	h.tree.Dispatch(driver.Event{Kind: driver.EventViewDrag, ID: id, Phase: GestureChanged, Index: driver.ViewDragExit})
	h.tree.root.RunFrameAt(time.Unix(11, 0))
	if left != 2 || scroll.scroll.Offset != before {
		t.Fatalf("outside drag left=%d offset=%v", left, scroll.scroll.Offset)
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventViewDrag, ID: id, Phase: GestureCancelled})
}

func TestViewDragSkipsDisabledTarget(t *testing.T) {
	var events []string
	record := func(name string) func(DragEvent) {
		return func(DragEvent) { events = append(events, name) }
	}
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "source", Style: Style{Height: Pt(40)}, DragValue: "film"},
			View{TestID: "outer", Style: Style{Height: Pt(100)},
				OnDragEnter: record("outer-enter"), OnDragOver: record("outer-over"),
				OnDragLeave: record("outer-leave"), OnDrop: record("outer-drop"),
				Children: []Node{
					View{TestID: "inner", Disabled: func() bool { return true }, Style: Style{Height: Pt(50)},
						OnDragEnter: record("inner-enter"), OnDragOver: record("inner-over"),
						OnDragLeave: record("inner-leave"), OnDrop: record("inner-drop")},
				}},
		}}
	})
	h.commit()
	h.tree.Dispatch(finger(GestureBegan, Point{X: 20, Y: 20}, 0))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 60}, 10))
	h.tree.Dispatch(finger(GestureEnded, Point{X: 20, Y: 60}, 20))
	h.commit()
	if !slices.Equal(events, []string{"outer-enter", "outer-over", "outer-drop"}) {
		t.Fatalf("events = %v", events)
	}
}

func TestViewDragSkipsTargetInDisabledView(t *testing.T) {
	var events []string
	record := func(name string) func(DragEvent) {
		return func(DragEvent) { events = append(events, name) }
	}
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "source", Style: Style{Height: Pt(40)}, DragValue: "film"},
			View{TestID: "outer", Style: Style{Height: Pt(100)},
				OnDragEnter: record("outer-enter"), OnDragOver: record("outer-over"),
				OnDragLeave: record("outer-leave"), OnDrop: record("outer-drop"),
				Children: []Node{
					View{TestID: "middle", Disabled: func() bool { return true }, Style: Style{Height: Pt(50)},
						Children: []Node{
							View{TestID: "inner", Style: Style{Height: Pt(50)},
								OnDragEnter: record("inner-enter"), OnDragOver: record("inner-over"),
								OnDragLeave: record("inner-leave"), OnDrop: record("inner-drop")},
						}},
				}},
		}}
	})
	h.commit()
	h.tree.Dispatch(finger(GestureBegan, Point{X: 20, Y: 20}, 0))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 60}, 10))
	h.tree.Dispatch(finger(GestureEnded, Point{X: 20, Y: 60}, 20))
	h.commit()
	if !slices.Equal(events, []string{"outer-enter", "outer-over", "outer-drop"}) {
		t.Fatalf("events = %v", events)
	}
}

func TestViewDragEscapeCancelsWithoutPreview(t *testing.T) {
	var events []string
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		return View{Children: []Node{
			View{TestID: "source", Style: Style{Height: Pt(40)}, DragValue: "film"},
			View{TestID: "dest", Style: Style{Height: Pt(100)},
				OnDragEnter: func(DragEvent) { events = append(events, "enter") },
				OnDragLeave: func(DragEvent) { events = append(events, "leave") },
				OnDrop:      func(DragEvent) { events = append(events, "drop") }},
		}}
	})
	h.commit()
	h.tree.Dispatch(finger(GestureBegan, Point{X: 20, Y: 20}, 0))
	h.tree.Dispatch(finger(GestureChanged, Point{X: 20, Y: 60}, 10))
	h.commit()
	if h.tree.drag == nil {
		t.Fatal("drag did not start")
	}
	h.tree.Dispatch(driver.Event{Kind: driver.EventBack})
	if !h.tree.historyAgain {
		t.Error("Back's cleanup did not run: the browser keeps the history entry it took")
	}
	batch := h.commit()
	if h.tree.drag != nil || !slices.Equal(events, []string{"enter", "leave"}) {
		t.Fatalf("drag=%v events=%v", h.tree.drag, events)
	}
	for _, it := range batch.Items {
		if it.Kind == driver.ItemBackUnhandled {
			t.Fatal("Escape leaked to the app")
		}
	}
	h.tree.Dispatch(finger(GestureEnded, Point{X: 20, Y: 60}, 20))
	h.commit()
	if h.tree.drag != nil || !slices.Equal(events, []string{"enter", "leave"}) {
		t.Fatalf("after release: events=%v", events)
	}
}
