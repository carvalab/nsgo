package linux

import (
	"testing"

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
