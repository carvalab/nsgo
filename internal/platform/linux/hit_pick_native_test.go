//go:build linux && !android

package linux

import (
	"fmt"
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestViewClassUsesGTKContains checks NsgoView keeps GtkWidget's own
// contains vfunc, so GTK's picking crosses into Go for no view.
func TestViewClassUsesGTKContains(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	w := startTestWindow(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: driver.Pt(80), Height: driver.Pt(60)}}
	}, Options{Title: "nsgo-contains", Width: 80, Height: 60})
	waitForTitle(t, w, "nsgo-contains")
	var got, want uintptr
	w.onLoop(t, func() {
		class := gTypeClassRef(viewType)
		parent := gTypeClassPeekParent(class)
		const offContains = objectClassSize + 24*8
		got = *(*uintptr)(cPointer(class + offContains))
		want = *(*uintptr)(cPointer(parent + offContains))
	})
	if got == 0 || got != want {
		t.Fatalf("NsgoView contains = %#x, want GtkWidget's own %#x", got, want)
	}
}

// TestNativePickingFollowsPointerEvents checks GTK's picking skips a
// pointer-events:none view and its subtree, through can_target, while a
// box-none parent still lets GTK reach the field it hosts.
func TestNativePickingFollowsPointerEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	title := "nsgo-picking-" + t.Name()
	app := func(cx *core.Scope) core.Node {
		cx.SetTitle(title)
		return core.View{
			Style: core.Style{Width: driver.Pt(360), Height: driver.Pt(200), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.View{TestID: "below", Style: core.Style{Position: core.Absolute, Left: driver.Pt(10), Top: driver.Pt(10),
					Width: driver.Pt(100), Height: driver.Pt(80), Background: driver.RGB(0x222222)}},
				core.View{TestID: "none", PointerEvents: core.PointerEventsNone, Style: core.Style{Position: core.Absolute,
					Left: driver.Pt(10), Top: driver.Pt(10), Width: driver.Pt(100), Height: driver.Pt(80), Background: driver.RGB(0x333333)}},
				core.View{TestID: "boxnone", PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute,
					Left: driver.Pt(140), Top: driver.Pt(10), Width: driver.Pt(180), Height: driver.Pt(100)},
					Children: []core.Node{
						core.Input{TestID: "field", Style: core.Style{Position: core.Absolute, Left: driver.Pt(10), Top: driver.Pt(10),
							Width: driver.Pt(160), Height: driver.Pt(36)}},
					}},
			},
		}
	}
	w := startTestWindow(t, app, Options{Title: title, Width: 360, Height: 200})
	waitForTitle(t, w, title)
	var getCanTarget func(uintptr) int32
	purego.RegisterLibFunc(&getCanTarget, gtkLib, "gtk_widget_get_can_target")
	var (
		below, none, boxnone, pickedBelow, pickedField uintptr
		field                                          *view
		noneTarget, boxTarget                          int32
	)
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ready bool
		w.onLoop(t, func() {
			ready = gtkWidgetGetMapped(w.surface) != 0 && gtkWidgetGetWidth(w.surface) >= 360
			field = nil
			for _, v := range w.views {
				if v == nil {
					continue
				}
				switch v.props.TestID {
				case "below":
					below = v.widget
				case "none":
					none = v.widget
				case "boxnone":
					boxnone = v.widget
				case "field":
					field = v
					ready = ready && v.entry != 0 && gtkWidgetGetMapped(v.entry) != 0
				}
			}
			ready = ready && below != 0 && none != 0 && boxnone != 0
		})
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("window never mapped with its views and field")
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.onLoop(t, func() {
		noneTarget = getCanTarget(none)
		boxTarget = getCanTarget(boxnone)
		pickedBelow = gtkWidgetPick(w.surface, 50, 50, gtkPickDefault)
		if b, ok := w.surfaceBounds(field); ok {
			pickedField = gtkWidgetPick(w.surface, float64(b.Origin.X+b.Size.Width/2), float64(b.Origin.Y+b.Size.Height/2), gtkPickDefault)
		}
	})
	if noneTarget != 0 {
		t.Errorf("pointer-events:none view can_target = %d, want 0", noneTarget)
	}
	if boxTarget == 0 {
		t.Error("pointer-events:box-none view can_target = 0, hides its children from GTK")
	}
	if pickedBelow == 0 || pickedBelow != below {
		t.Errorf("picked %#x over pointer-events:none, want the view below %#x", pickedBelow, below)
	}
	if field == nil || field.entry == 0 {
		t.Fatal("box-none field never mounted an entry")
	}
	foundField := false
	for p := pickedField; p != 0 && p != w.surface; p = gtkWidgetGetParent(p) {
		if w.entries[p] == field {
			foundField = true
			break
		}
	}
	if !foundField {
		t.Errorf("picked %#x over box-none field, want its entry %#x", pickedField, field.entry)
	}
}

// TestPickPassesThroughASiblingBoxNoneLayer puts a full-window overlay with
// pointer-events:box-none over a field that is its sibling. GTK's picking
// must reach the field, not stop at the overlay.
func TestPickPassesThroughASiblingBoxNoneLayer(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	title := "nsgo-boxnone-sibling-" + t.Name()
	app := func(cx *core.Scope) core.Node {
		cx.SetTitle(title)
		return core.View{
			Style: core.Style{Width: driver.Pt(360), Height: driver.Pt(200), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.Input{TestID: "field", Style: core.Style{Position: core.Absolute, Left: driver.Pt(40), Top: driver.Pt(40),
					Width: driver.Pt(160), Height: driver.Pt(36)}},
				core.View{TestID: "layer", PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute,
					Left: driver.Pt(0), Top: driver.Pt(0), Width: driver.Pt(360), Height: driver.Pt(200)}},
			},
		}
	}
	w := startTestWindow(t, app, Options{Title: title, Width: 360, Height: 200})
	waitForTitle(t, w, title)
	var field, layer *view
	deadline := time.Now().Add(10 * time.Second)
	for {
		var ready bool
		w.onLoop(t, func() {
			if gtkWidgetGetMapped(w.surface) == 0 {
				return
			}
			field, layer = nil, nil
			for _, v := range w.views {
				if v != nil && v.props.TestID == "field" {
					field = v
				}
				if v != nil && v.props.TestID == "layer" {
					layer = v
				}
			}
			if field == nil || layer == nil || field.entry == 0 || !field.allocated || !layer.allocated {
				return
			}
			var fb, lb grapheneRect
			if gtkWidgetComputeBounds(field.widget, w.surface, &fb) == 0 || gtkWidgetComputeBounds(layer.widget, w.surface, &lb) == 0 {
				return
			}
			ready = gtkWidgetGetMapped(field.entry) != 0 && fb.x == 40 && fb.y == 40 && lb.w == 360 && lb.h == 200
		})
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("window never laid out with its field and overlay")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var picked uintptr
	var pickedField bool
	w.onLoop(t, func() {
		if b, ok := w.surfaceBounds(field); ok {
			picked = gtkWidgetPick(w.surface, float64(b.Origin.X+b.Size.Width/2), float64(b.Origin.Y+b.Size.Height/2), gtkPickDefault)
		}
		// gtkWidgetPick must reach the field's entry (or a child of it).
		for p := picked; p != 0 && p != w.surface; p = gtkWidgetGetParent(p) {
			if w.entries[p] == field {
				pickedField = true
				break
			}
		}
	})
	if !pickedField {
		t.Fatalf("gtk_widget_pick returned %#x over a sibling box-none layer, want the field's entry %#x", picked, field.entry)
	}
}

// TestBoxNoneSwitchRemakesWidget checks that changing pointer-events to or
// from box-none swaps the view's widget type: a box-none layer passes GTK's
// pick through to the field under it, and an auto layer takes the pick.
func TestBoxNoneSwitchRemakesWidget(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	title := "nsgo-boxnone-switch-" + t.Name()
	var boxnone *core.Signal[bool]
	var scope *core.Scope
	app := func(cx *core.Scope) core.Node {
		boxnone = core.NewSignal(cx, true)
		scope = cx
		cx.Effect(func() { cx.SetTitle(fmt.Sprintf("%s|%v", title, boxnone.Get())) })
		return core.View{
			Style: core.Style{Width: driver.Pt(360), Height: driver.Pt(200), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.Input{TestID: "field", Style: core.Style{Position: core.Absolute, Left: driver.Pt(40), Top: driver.Pt(40),
					Width: driver.Pt(160), Height: driver.Pt(36)}},
				core.View{TestID: "layer", StyleFunc: func() core.Style {
					pe := core.PointerEventsAuto
					if boxnone.Get() {
						pe = core.PointerEventsBoxNone
					}
					return core.Style{Position: core.Absolute, Left: driver.Pt(0), Top: driver.Pt(0),
						Width: driver.Pt(360), Height: driver.Pt(200), PointerEvents: pe}
				}, Children: []core.Node{
					core.View{TestID: "badge", Style: core.Style{Position: core.Absolute, Left: driver.Pt(280), Top: driver.Pt(140),
						Width: driver.Pt(40), Height: driver.Pt(30), Background: driver.RGB(0x444444)}},
				}},
			},
		}
	}
	w := startTestWindow(t, app, Options{Title: title + "|true", Width: 360, Height: 200})
	waitForTitle(t, w, title+"|true")
	var field, layer, badge *view
	pickField := func() (picked uintptr, through bool) {
		w.onLoop(t, func() {
			if b, ok := w.surfaceBounds(field); ok {
				picked = gtkWidgetPick(w.surface, float64(b.Origin.X+b.Size.Width/2), float64(b.Origin.Y+b.Size.Height/2), gtkPickDefault)
			}
			for p := picked; p != 0 && p != w.surface; p = gtkWidgetGetParent(p) {
				if w.entries[p] == field {
					through = true
					break
				}
			}
		})
		return picked, through
	}
	pickBadge := func() uintptr {
		var picked uintptr
		w.onLoop(t, func() {
			if b, ok := w.surfaceBounds(badge); ok {
				picked = gtkWidgetPick(w.surface, float64(b.Origin.X+b.Size.Width/2), float64(b.Origin.Y+b.Size.Height/2), gtkPickDefault)
			}
		})
		return picked
	}
	waitFor := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatalf("%s: widget never settled", what)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor("initial layout", func() bool {
		w.onLoop(t, func() {
			field, layer, badge = nil, nil, nil
			for _, v := range w.views {
				if v != nil && v.props.TestID == "field" {
					field = v
				}
				if v != nil && v.props.TestID == "layer" {
					layer = v
				}
				if v != nil && v.props.TestID == "badge" {
					badge = v
				}
			}
		})
		return field != nil && layer != nil && badge != nil && field.entry != 0 && field.allocated && layer.allocated && badge.allocated && gtkWidgetGetMapped(w.surface) != 0
	})
	waitFor("box-none pick through", func() bool {
		_, through := pickField()
		return through && pickBadge() == badge.widget
	})
	scope.Post(func() { boxnone.Set(false) })
	waitForTitle(t, w, title+"|false")
	waitFor("auto layer takes pick", func() bool {
		picked, _ := pickField()
		return picked == layer.widget && pickBadge() == badge.widget
	})
	scope.Post(func() { boxnone.Set(true) })
	waitForTitle(t, w, title+"|true")
	waitFor("box-none pick through again", func() bool {
		_, through := pickField()
		return through && pickBadge() == badge.widget
	})
}
