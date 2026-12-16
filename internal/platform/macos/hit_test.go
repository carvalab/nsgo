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

// TestSurfaceRootHitTestPicksInGo sends hitTest: to a flipped NsgoSurface
// root, so the registration at macos.go must run the Go pick: it answers a
// press and hit slop outside the root's frame, and an empty pick returns the
// root itself, never AppKit's default hit of a child Go refused, but only inside the root's frame while it shows.
func TestSurfaceRootHitTestPicksInGo(t *testing.T) {
	onMain(func() {
		loadAppKit()
		s := &surface{}
		host := objc.ID(apple.Class("NSView")).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 400, 400))
		native := objc.ID(classSurface).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 400, 400))
		host.Send(selAddSubview, native)
		s.native = native
		views[native] = &view{surface: s}
		var made []objc.ID
		makeView := func(parent *view, f driver.Bounds) *view {
			n := objc.ID(classView).Send(selNew)
			n.Send(selSetWantsLayer, true)
			v := &view{kind: driver.KindView, native: n, content: n, surface: s, up: parent,
				frame: f, framed: true, style: &driver.ViewStyle{Opacity: 1}}
			views[n] = v
			n.Send(selSetFrame, apple.Rect(float64(f.Origin.X), float64(f.Origin.Y), float64(f.Size.Width), float64(f.Size.Height)))
			if parent == nil {
				native.Send(selAddSubview, n)
			} else {
				parent.childHost().Send(selAddSubview, n)
			}
			made = append(made, n)
			return v
		}
		defer func() {
			for _, n := range made {
				delete(views, n)
				n.Send(selRelease)
			}
			delete(views, native)
			native.Send(selRelease)
			host.Send(selRelease)
		}()
		// hit takes a point in native's own flipped coordinates and passes the
		// superview's point to hitTest:, as AppKit does.
		hit := func(x, y float64) objc.ID {
			p := objc.Send[apple.CGPoint](native, sel("convertPoint:toView:"), apple.CGPoint{X: x, Y: y}, host)
			return native.Send(sel("hitTest:"), p)
		}
		root := makeView(nil, driver.Bounds{Size: driver.Size{Width: 400, Height: 400}})
		button := makeView(root, driver.Bounds{Origin: driver.Point{X: 100, Y: 100}, Size: driver.Size{Width: 100, Height: 50}})
		button.events = 1 << driver.EventPress
		if got := hit(120, 110); got != button.native {
			t.Errorf("root hitTest on a button = %v, want %v", got, button.native)
		}
		// Hit slop past the root view's frame still reaches the child.
		slop := makeView(root, driver.Bounds{Origin: driver.Point{X: 10}, Size: driver.Size{Width: 40, Height: 40}})
		slop.props = &driver.ViewProps{HitSlop: driver.Edges{Top: 10}}
		slop.events = 1 << driver.EventPress
		root.transformedKids = true
		if got := hit(20, -5); got != slop.native {
			t.Errorf("root hitTest in hit slop past the root = %v, want %v", got, slop.native)
		}
		// An empty pick returns the root surface, not the child Go refused.
		root.props = &driver.ViewProps{PointerEvents: driver.PointerEventsNone}
		if got := hit(200, 200); got != native {
			t.Errorf("root hitTest with pointer-events:none root = %v, want the root %v", got, native)
		}
		// Past the root's frame with nothing picked, or while the root is hidden, the root takes nothing, so a host's view beside it gets the click.
		if got := hit(450, 200); got != 0 {
			t.Errorf("root hitTest past the root's frame = %v, want nil", got)
		}
		native.Send(sel("setHidden:"), true)
		if got := hit(200, 200); got != 0 {
			t.Errorf("root hitTest on a hidden root = %v, want nil", got)
		}
		native.Send(sel("setHidden:"), false)
	})
}

// TestOverlayHostHitTestPicksInGo sends hitTest: to NsgoOverlayHost, as AppKit
// does for a popup's own window: hit slop and pointer-events none follow the
// Go pick, and an empty pick returns the host.
func TestOverlayHostHitTestPicksInGo(t *testing.T) {
	onMain(func() {
		loadAppKit()
		registerOverlayPanels()
		s := &surface{}
		host := objc.ID(classOverlayHost).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 200, 200))
		v := &view{kind: driver.KindView, native: objc.ID(classView).Send(selNew), surface: s,
			frame: driver.Bounds{Size: driver.Size{Width: 200, Height: 200}}, framed: true, style: &driver.ViewStyle{Opacity: 1}}
		v.content = v.native
		views[v.native] = v
		host.Send(selAddSubview, v.native)
		p := &overlayPanel{s: s, v: v, host: host}
		overlayPanels = append(overlayPanels, p)
		var made []*view
		makeView := func(f driver.Bounds) *view {
			n := objc.ID(classView).Send(selNew)
			c := &view{kind: driver.KindView, native: n, content: n, surface: s, up: v,
				frame: f, framed: true, style: &driver.ViewStyle{Opacity: 1}}
			views[n] = c
			n.Send(selSetFrame, apple.Rect(float64(f.Origin.X), float64(f.Origin.Y), float64(f.Size.Width), float64(f.Size.Height)))
			v.native.Send(selAddSubview, n)
			made = append(made, c)
			return c
		}
		defer func() {
			for i, q := range overlayPanels {
				if q == p {
					overlayPanels = append(overlayPanels[:i], overlayPanels[i+1:]...)
					break
				}
			}
			for _, c := range made {
				delete(views, c.native)
				c.native.Send(selRelease)
			}
			delete(views, v.native)
			v.native.Send(selRelease)
			host.Send(selRelease)
		}()
		slop := makeView(driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 40, Height: 40}})
		slop.props = &driver.ViewProps{HitSlop: driver.Edges{Top: 20}}
		slop.events = 1 << driver.EventPress
		if got := host.Send(sel("hitTest:"), apple.CGPoint{X: 20, Y: 0}); got != slop.native {
			t.Errorf("overlay host hitTest in hit slop = %v, want %v", got, slop.native)
		}
		back := makeView(driver.Bounds{Origin: driver.Point{X: 100, Y: 100}, Size: driver.Size{Width: 50, Height: 50}})
		back.events = 1 << driver.EventPress
		front := makeView(driver.Bounds{Size: driver.Size{Width: 200, Height: 200}})
		front.props = &driver.ViewProps{PointerEvents: driver.PointerEventsNone}
		if got := host.Send(sel("hitTest:"), apple.CGPoint{X: 110, Y: 110}); got != back.native {
			t.Errorf("overlay host hitTest through pointer-events:none = %v, want %v", got, back.native)
		}
		v.props = &driver.ViewProps{PointerEvents: driver.PointerEventsNone}
		if got := host.Send(sel("hitTest:"), apple.CGPoint{X: 50, Y: 50}); got != host {
			t.Errorf("overlay host hitTest with empty pick = %v, want the host %v", got, host)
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
