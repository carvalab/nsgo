package linux

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestDrawKeyframe checks which views draw their running keyframe animation
// in their own snapshot instead of their parent's allocation, following
// NSH's uses_draw_extra: unless pointer events are none, a view with
// children or events keeps its allocation, as do views with a style or
// animated transform, hosted widgets, continuous corners or an outer
// shadow. Such a view queues no parent allocation, so GTK does not lay the
// window out each frame and request a motion event for it.
func TestDrawKeyframe(t *testing.T) {
	spin := driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	leaf := func() *view {
		return &view{
			widget: 1,
			kind:   driver.KindView,
			style: func() driver.ViewStyle {
				s := driver.DefaultViewStyle
				s.Animation, s.Background, s.CornerRadius = spin, driver.RGB(0x3366ff), 6
				return s
			}(),
		}
	}
	if !leaf().drawKeyframe() {
		t.Fatal("a plain leaf view with a spin keyframe should draw it in its snapshot")
	}
	// As NSH: what the snapshot draws anyway (opacity, clip, effects, blend,
	// backface, a text or canvas leaf) does not keep the keyframe out of it.
	more := []struct {
		name string
		make func() *view
	}{
		{"text leaf", func() *view { v := leaf(); v.kind = driver.KindText; return v }},
		{"opacity", func() *view { v := leaf(); v.style.Opacity = 0.5; return v }},
		{"effects", func() *view { v := leaf(); v.style.Effects = &driver.Effects{}; return v }},
		{"inset box shadow", func() *view {
			v := leaf()
			v.style.Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4, Inset: true}}}
			return v
		}},

		{"clip", func() *view { v := leaf(); v.style.Clip = true; return v }},
		{"backface hidden", func() *view { v := leaf(); v.style.BackfaceHidden = true; return v }},
		{"blend", func() *view { v := leaf(); v.style.BlendMode = driver.BlendMultiply; return v }},
		{"box-none child", func() *view {
			v := leaf()
			v.props.PointerEvents = driver.PointerEventsNone
			v.children = []*view{{}}
			return v
		}},
		{"box-none events", func() *view {
			v := leaf()
			v.props.PointerEvents = driver.PointerEventsNone
			v.events = 1 << driver.EventPress
			return v
		}},
	}
	for _, c := range more {
		if !c.make().drawKeyframe() {
			t.Errorf("%s: drawKeyframe = false, want true", c.name)
		}
	}
	cases := []struct {
		name string
		make func() *view
	}{
		{"no animation", func() *view { v := leaf(); v.style.Animation = driver.KeyframeAnimation{}; return v }},
		{"child", func() *view { v := leaf(); v.children = []*view{{}}; return v }},
		{"events", func() *view { v := leaf(); v.events = 1 << driver.EventPress; return v }},
		{"hosted editor", func() *view { v := leaf(); v.entry = 1; return v }},
		{"effect area", func() *view { v := leaf(); v.fxArea = 1; return v }},
		{"canvas parts", func() *view { v := leaf(); v.parts = []canvasPart{{}}; return v }},
		{"hosted native", func() *view { v := leaf(); v.native = &component{}; return v }},
		{"static transform", func() *view {
			v := leaf()
			v.style.Transform = driver.Transform{Scale: 2}
			return v
		}},
		{"animated transform", func() *view {
			v := leaf()
			v.animated = &driver.AnimatedValues{Set: 1 << driver.PropScale}
			return v
		}},
		{"transition", func() *view { v := leaf(); v.transition = &transition{}; return v }},
		{"shadow", func() *view {
			v := leaf()
			v.style.ShadowColor = driver.RGB(0)
			v.style.ShadowRadius = 8
			return v
		}},
		{"outer box shadow", func() *view {
			v := leaf()
			v.style.Effects = &driver.Effects{Shadows: []driver.BoxShadow{{Color: driver.RGB(0), Blur: 4}}}
			return v
		}},
		{"continuous corners", func() *view { v := leaf(); v.style.ContinuousCorners = true; return v }},
		{"zoomed scroll parent", func() *view {
			v := leaf()
			v.parent = &view{kind: driver.KindScroll, zoom: 2, scroll: driver.ScrollConfig{MinZoomScale: 1, MaxZoomScale: 2}}
			return v
		}},
		{"perspective parent", func() *view {
			v := leaf()
			v.parent = &view{style: driver.ViewStyle{ChildPerspective: 500}}
			return v
		}},
	}
	for _, c := range cases {
		if c.make().drawKeyframe() {
			t.Errorf("%s: drawKeyframe = true, want false", c.name)
		}
	}
}

// TestPlacementLeavesOutDrawnKeyframe checks the one matrix helper the
// allocation and the snapshot paths use: a view that draws its keyframe in
// its own snapshot is placed without it, while hit tests keep the full
// placement.
func TestPlacementLeavesOutDrawnKeyframe(t *testing.T) {
	v := &view{widget: 1, kind: driver.KindView}
	v.style = driver.DefaultViewStyle
	v.style.Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	v.frame = driver.Bounds{Origin: driver.Point{X: 5, Y: 7}, Size: driver.Size{Width: 24, Height: 24}}
	v.keyframeStart = time.Now().Add(-250 * time.Millisecond) // a quarter turn of the 1 s spin
	base := driver.Translate3D(5, 7, 0)
	if v.placement(0, 0) == base {
		t.Fatal("the full placement has no keyframe turn")
	}
	v.keyframeDrawn = true
	if got := v.placedMatrix(0, 0); got != base {
		t.Fatalf("placedMatrix = %v, want its frame alone %v", got, base)
	}
	if v.placement(0, 0) == base {
		t.Fatal("hit-testing placement lost the keyframe")
	}
	v.keyframeDrawn = false
	if v.placedMatrix(0, 0) == base {
		t.Fatal("placedMatrix kept out the keyframe of a view that does not draw it")
	}
}

// TestKeyframeDrawFlipReallocatesOnce checks the flip: a view takes the
// keyframe into its snapshot once (allocating its parent), redraws alone
// while it stays drawn there, and allocates its parent again when it stops
// drawing it, as NSH's moved() does when uses_draw_extra changes.
func TestKeyframeDrawFlipReallocatesOnce(t *testing.T) {
	w := &window{}
	v := &view{widget: 1, kind: driver.KindView}
	v.style = driver.DefaultViewStyle
	v.style.Animation = driver.KeyframeAnimation{Keyframes: driver.KeyframesSpin}
	if got := w.keyframeDraw(v, true); got != keyframeReallocate || !v.keyframeDrawn {
		t.Fatalf("starting to draw the keyframe: %v, drawn=%v", got, v.keyframeDrawn)
	}
	for range 3 {
		if got := w.keyframeDraw(v, true); got != keyframeRedraw {
			t.Fatalf("a frame that keeps drawing the keyframe allocated its parent: %v", got)
		}
	}
	// A child appears: the view leaves the snapshot path, and its parent is
	// allocated once.
	v.children = []*view{{}}
	if got := w.keyframeDraw(v, true); got != keyframeReallocate || v.keyframeDrawn {
		t.Fatalf("a child taking the keyframe out of the snapshot: %v, drawn=%v", got, v.keyframeDrawn)
	}
	// The animation stops while the view still draws it: allocated once.
	v.children = nil
	if got := w.keyframeDraw(v, true); got != keyframeReallocate || !v.keyframeDrawn {
		t.Fatalf("drawing the keyframe again: %v, drawn=%v", got, v.keyframeDrawn)
	}
	if got := w.keyframeDraw(v, true); got != keyframeRedraw {
		t.Fatalf("steady drawn frame: %v", got)
	}
	if got := w.keyframeDraw(v, false); got != keyframeReallocate || v.keyframeDrawn {
		t.Fatalf("the animation stopping: %v, drawn=%v", got, v.keyframeDrawn)
	}
}
