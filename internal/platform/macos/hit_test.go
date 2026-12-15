//go:build darwin && !ios

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// TestGoPickFollowsPointerEventsAndPressThrough tests the single Go pick a
// surface root makes: pointer-events, hit slop, overflow, hidden views and
// press-through to the nearest pressable ancestor.
func TestGoPickFollowsPointerEventsAndPressThrough(t *testing.T) {
	onMain(func() {
		loadAppKit()
		s := &surface{}
		makeView := func(parent *view, f driver.Bounds) *view {
			n := objc.ID(classView).Send(selNew)
			n.Send(selSetWantsLayer, true)
			v := &view{kind: driver.KindView, native: n, content: n, surface: s, up: parent,
				frame: f, framed: true, style: &driver.ViewStyle{Opacity: 1}}
			views[n] = v
			n.Send(selSetFrame, apple.Rect(float64(f.Origin.X), float64(f.Origin.Y), float64(f.Size.Width), float64(f.Size.Height)))
			if parent != nil {
				parent.childHost().Send(selAddSubview, n)
			}
			t.Cleanup(func() {
				onMain(func() {
					delete(views, n)
					n.Send(selRelease)
				})
			})
			return v
		}
		root := makeView(nil, driver.Bounds{Size: driver.Size{Width: 400, Height: 400}})
		button := makeView(root, driver.Bounds{Origin: driver.Point{X: 100, Y: 100}, Size: driver.Size{Width: 200, Height: 100}})
		button.events = 1 << driver.EventPress
		label := makeView(button, driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 100, Height: 40}})

		at := apple.CGPoint{X: 150, Y: 130}
		if got := hitView(root, root.native, at, false); got != button.native {
			t.Errorf("press on a plain label hit %v, want its pressable ancestor %v", got, button.native)
		}
		if got := hitView(root, root.native, at, true); got != label.native {
			t.Errorf("raw pick on the label hit %v, want %v", got, label.native)
		}

		label.props = &driver.ViewProps{PointerEvents: driver.PointerEventsNone}
		if got := hitView(root, root.native, at, false); got != button.native {
			t.Errorf("press on a pointer-events:none label hit %v, want the button %v", got, button.native)
		}

		// A box-none overlay lets the pointer through its empty area but takes it on its child.
		overlay := makeView(root, driver.Bounds{Size: driver.Size{Width: 400, Height: 400}})
		overlay.props = &driver.ViewProps{PointerEvents: driver.PointerEventsBoxNone}
		child := makeView(overlay, driver.Bounds{Origin: driver.Point{X: 300, Y: 200}, Size: driver.Size{Width: 50, Height: 50}})
		child.events = 1 << driver.EventPress
		if got := hitView(root, root.native, at, false); got != button.native {
			t.Errorf("press through a box-none overlay hit %v, want the button %v", got, button.native)
		}
		if got := hitView(root, root.native, apple.CGPoint{X: 320, Y: 220}, false); got != child.native {
			t.Errorf("press on a box-none overlay's child hit %v, want %v", got, child.native)
		}

		// Hit slop extends the view itself outside its frame.
		slop := makeView(root, driver.Bounds{Origin: driver.Point{X: 20, Y: 300}, Size: driver.Size{Width: 40, Height: 40}})
		slop.props = &driver.ViewProps{HitSlop: driver.Edges{Top: 10}}
		slop.events = 1 << driver.EventPress
		if got := hitView(root, root.native, apple.CGPoint{X: 30, Y: 295}, false); got != slop.native {
			t.Errorf("press in hit slop hit %v, want %v", got, slop.native)
		}

		// A child outside an unclipped parent's bounds is picked through its overflow area.
		holder := makeView(root, driver.Bounds{Origin: driver.Point{X: 200, Y: 300}, Size: driver.Size{Width: 60, Height: 60}})
		holder.overflow = driver.Bounds{Size: driver.Size{Width: 120, Height: 60}}
		over := makeView(holder, driver.Bounds{Origin: driver.Point{X: 80, Y: 10}, Size: driver.Size{Width: 30, Height: 30}})
		over.events = 1 << driver.EventPress
		if got := hitView(root, root.native, apple.CGPoint{X: 290, Y: 320}, false); got != over.native {
			t.Errorf("press on an overflowing child hit %v, want %v", got, over.native)
		}

		slop.style = &driver.ViewStyle{Opacity: 1, Hidden: true}
		if got := hitView(root, root.native, apple.CGPoint{X: 30, Y: 295}, false); got == slop.native {
			t.Errorf("hidden view still took the press; hit %v", got)
		}
	})
}

// TestGoPickMapsScrollContentThroughOffsetAndZoom checks that children of a
// scroll view are picked through its committed offset and zoom, as AppKit
// converts the point into the container's bounds.
func TestGoPickMapsScrollContentThroughOffsetAndZoom(t *testing.T) {
	onMain(func() {
		loadAppKit()
		s := &surface{}
		scrollNative := objc.ID(classView).Send(selNew)
		scrollNative.Send(selSetWantsLayer, true)
		container := objc.ID(classView).Send(selNew)
		scrollNative.Send(selAddSubview, container)
		container.Send(selRelease)
		scroll := &view{kind: driver.KindScroll, native: scrollNative, content: container, surface: s,
			frame: driver.Bounds{Size: driver.Size{Width: 200, Height: 200}}, framed: true,
			style: &driver.ViewStyle{Opacity: 1}, sc: &scrollState{committed: driver.Point{X: 100}, zoomed: 2}}
		views[scrollNative] = scroll
		childNative := objc.ID(classView).Send(selNew)
		container.Send(selAddSubview, childNative)
		child := &view{kind: driver.KindView, native: childNative, content: childNative, surface: s, up: scroll,
			frame: driver.Bounds{Origin: driver.Point{X: 60, Y: 10}, Size: driver.Size{Width: 20, Height: 20}}, framed: true,
			style: &driver.ViewStyle{Opacity: 1}, events: 1 << driver.EventPress}
		views[childNative] = child
		t.Cleanup(func() {
			onMain(func() {
				delete(views, childNative)
				delete(views, scrollNative)
				childNative.Send(selRelease)
				scrollNative.Send(selRelease)
			})
		})

		// Viewport (40, 40): content ((100+40)/2, 40/2) = (70, 20), inside the child.
		if got := hitView(scroll, scrollNative, apple.CGPoint{X: 40, Y: 40}, false); got != childNative {
			t.Errorf("press on a scrolled, zoomed child hit %v, want %v", got, childNative)
		}
		// Viewport (10, 40): content (55, 20), left of the child.
		if got := hitView(scroll, scrollNative, apple.CGPoint{X: 10, Y: 40}, false); got == childNative {
			t.Error("point left of the scrolled child hit it")
		}
	})
}
