//go:build darwin && !ios

package macos

import (
	"image/color"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// AppKit uses the window's active appearance for both its chrome and its
// Liquid Glass. Query that state directly without taking the user's focus.
func TestLiquidGlassNativeInactiveAppearance(t *testing.T) {
	onMain(func() {
		loadAppKit()
		glassClass := apple.Class("NSGlassEffectView")
		if glassClass == 0 {
			t.Skip("NSGlassEffectView requires macOS 26 or later")
		}
		pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
		defer pool.Send(sel("drain"))

		host := objc.ID(apple.Class("NSWindow")).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"),
			apple.Rect(0, 0, 200, 120), uint(styleTitled|styleClosable), uint(2), false)
		host.Send(sel("setReleasedWhenClosed:"), false)
		defer host.Send(selRelease)
		defer host.Send(sel("close"))
		active := sel("_hasActiveAppearance")
		for _, selector := range []objc.SEL{active, sel("_setForceMainAppearance:")} {
			if !objc.Send[bool](host, sel("respondsToSelector:"), selector) {
				t.Skip("AppKit does not expose the active appearance selectors")
			}
		}
		hostWasActive := objc.Send[bool](host, active)
		glass := func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Width: core.Pt(80), Height: core.Pt(48), GlassEffect: core.GlassRegular}}
		}
		hasGlass := func(s *surface) bool {
			for _, v := range s.views {
				if v != nil && v.backdrop != 0 && objc.Send[bool](v.backdrop, sel("isKindOfClass:"), glassClass) {
					return true
				}
			}
			return false
		}
		embedded := NewView(glass, Options{})
		defer embedded.Close()
		host.Send(sel("setContentView:"), objc.ID(embedded.Handle()))

		const mainTitle, optedOutTitle, defaultTitle = "Glass main", "Glass opt-out", "Glass default"
		previousOwn, previousDir, previousID, previousCache := own, macDownloadDir, macDownloadID, macCacheDir
		owner := startOwn(core.AppRoot(func(cx *core.Scope) {
			cx.SetMainView(glass)
			cx.OpenWindow(core.WindowOptions{Title: optedOutTitle, Hidden: true, NativeInactiveAppearance: true}, glass)
			cx.OpenWindow(core.WindowOptions{Title: defaultTitle, Hidden: true}, glass)
		}), Options{Title: mainTitle, Width: 200, Height: 120, Hidden: true, NativeInactiveAppearance: true})
		defer func() {
			for s := range surfaces {
				if s.windowOwner == owner {
					s.destroy()
				}
			}
			owner.destroy()
			own, macDownloadDir, macDownloadID, macCacheDir = previousOwn, previousDir, previousID, previousCache
		}()

		windows := make(map[string]objc.ID, 3)
		if !panelTestPump(func() bool {
			for s := range surfaces {
				if s.windowOwner == owner && s.window != 0 && hasGlass(s) {
					windows[apple.GoString(s.window.Send(sel("title")))] = s.window
				}
			}
			return len(windows) == 3 && hasGlass(embedded.s)
		}, 3*time.Second) {
			t.Fatalf("Liquid Glass did not mount in all four windows (app windows: %v, embedded: %v)", windows, hasGlass(embedded.s))
		}
		check := func(w objc.ID, label string, wantActive bool) {
			t.Helper()
			if w == 0 || w.Send(sel("standardWindowButton:"), uint(0)) == 0 {
				t.Fatalf("%s is missing its native close button", label)
			}
			if objc.Send[bool](w, sel("isKeyWindow")) || objc.Send[bool](w, sel("isMainWindow")) {
				t.Fatalf("%s took focus", label)
			}
			if got := objc.Send[bool](w, active); got != wantActive {
				t.Errorf("%s active appearance = %t, want %t", label, got, wantActive)
			}
		}
		check(windows[mainTitle], mainTitle, false)
		check(windows[optedOutTitle], optedOutTitle, false)
		check(windows[defaultTitle], defaultTitle, true)
		check(host, "embedded host", hostWasActive)
	})
}

func TestMaterialCode(t *testing.T) {
	cases := map[driver.WindowMaterial]int{
		driver.WindowMaterialWindow:       12,
		driver.WindowMaterialContent:      18,
		driver.WindowMaterialSidebar:      7,
		driver.WindowMaterialHeader:       10,
		driver.WindowMaterialTitlebar:     3,
		driver.WindowMaterialUnderWindow:  21,
		driver.WindowMaterialUnderPage:    22,
		driver.WindowMaterialMenu:         5,
		driver.WindowMaterialPopover:      6,
		driver.WindowMaterialHUD:          13,
		driver.WindowMaterialSheet:        11,
		driver.WindowMaterialTooltip:      17,
		driver.WindowMaterialSelection:    4,
		driver.WindowMaterialFullScreenUI: 15,
		driver.WindowMaterialMica:         21,
		driver.WindowMaterialAcrylic:      13,
		driver.WindowMaterialTabbed:       21,
	}
	for m, want := range cases {
		if got, ok := materialCode(m); !ok || got != want {
			t.Errorf("materialCode(%d) = %d, %v; want %d, true", m, got, ok, want)
		}
	}
	for _, m := range []driver.WindowMaterial{driver.WindowMaterialNone, driver.WindowMaterial(100)} {
		if code, ok := materialCode(m); ok {
			t.Errorf("materialCode(%d) = %d, true; want no material", m, code)
		}
	}
}

func TestViewsClipAsTheirStyleSays(t *testing.T) {
	if clipsBounds(nil, 1) {
		t.Fatal("a view not yet registered clips, masking its layer for good")
	}
	plain := &view{native: 1, content: 1}
	if clipsBounds(plain, 1) {
		t.Fatal("a view whose style does not clip clips")
	}
	plain.style = &driver.ViewStyle{Clip: true}
	if !clipsBounds(plain, 1) {
		t.Fatal("a view whose style clips does not")
	}
	// A holder clips the children of a view with a shadow, whose own layer would clip the shadow.
	plain.content, plain.clipHeld = 2, true
	if clipsBounds(plain, 1) {
		t.Fatal("a view whose holder clips its children clips its own shadow")
	}
	if !clipsBounds(plain, 2) {
		t.Fatal("the holder of a view that clips does not")
	}
}

// TestApplyAfterClose ignores the apply message of a surface closed while
// it waited on the main thread.
func TestApplyAfterClose(t *testing.T) {
	surfaceApply(0, 0, 0)
}

// A view clips what it holds without its own layer only where that layer would clip its shadow or outline with it, and only where a holder or its image layer clips all it holds.
func TestViewsClipInAHolderToKeepTheirShadow(t *testing.T) {
	shadow := &driver.Effects{Shadows: []driver.BoxShadow{{Blur: 24, Color: driver.RGBA(0, 0x59)}}}
	card := driver.ViewStyle{Clip: true, CornerRadius: 16, Effects: shadow}
	shaped := card
	shaped.Corners = driver.Corners{TopLeft: 16, TopRight: 4, BottomRight: 4, BottomLeft: 4}
	for _, c := range []struct {
		name string
		v    *view
		vs   driver.ViewStyle
		want bool
	}{
		{"a card", &view{kind: driver.KindView}, card, true},
		{"a card of corners that differ", &view{kind: driver.KindView}, shaped, true},
		{"a card that does not clip", &view{kind: driver.KindView}, driver.ViewStyle{CornerRadius: 16, Effects: shadow}, false},
		{"a clip with no shadow", &view{kind: driver.KindView}, driver.ViewStyle{Clip: true, CornerRadius: 16}, false},
		{"a text", &view{kind: driver.KindText}, card, true},
		{"a canvas", &view{kind: driver.KindCanvas}, card, true},
		{"a shader", &view{kind: driver.KindShader}, card, true},
		{"an input", &view{kind: driver.KindInput}, shaped, true},
		{"a web view", &view{kind: driver.KindWeb}, shaped, true},
		{"a video", &view{kind: driver.KindVideo}, shaped, true},
		{"a native component", &view{kind: driver.KindNative}, shaped, true},
		{"an image, which clips to one radius itself", &view{kind: driver.KindImage}, card, true},
		{"an image of corners that differ", &view{kind: driver.KindImage}, shaped, true},
		{"a scroll view", &view{kind: driver.KindScroll, sc: &scrollState{}}, card, true},
		{"a scroll view of corners that differ", &view{kind: driver.KindScroll, sc: &scrollState{}}, shaped, true},
	} {
		if got := c.v.clipsInHolder(&c.vs); got != c.want {
			t.Errorf("%s: clipsInHolder = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestABareBackdropBlurFollowsItsRadius draws a blur with no material named as CSS does: a Gaussian blur of the style's radius, which the pointer goes through, with the view's background drawn once, over it, and not again in the view's own layer under the blur. A named material keeps AppKit's.
func TestABareBackdropBlurFollowsItsRadius(t *testing.T) {
	onMain(func() { aBareBackdropBlurFollowsItsRadius(t) })
}

func aBareBackdropBlurFollowsItsRadius(t *testing.T) {
	loadAppKit()
	native := objc.ID(classView).Send(selNew)
	defer native.Send(selRelease)
	native.Send(selSetWantsLayer, true)
	native.Send(selSetFrame, apple.Rect(0, 0, 200, 120))
	v := &view{kind: driver.KindView, native: native, content: native, surface: &surface{}}
	views[native] = v
	defer delete(views, native)
	defer v.setBackdrop(&driver.ViewStyle{})

	apply := func(blur float32, m driver.BackdropMaterial) {
		vs := driver.ViewStyle{Background: driver.RGBA(0, 0.4), CornerRadius: 12, Material: m,
			Effects: &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: blur}}}}
		v.style = &vs
		v.setBackdrop(&vs)
		v.styleLayer(&vs, 0)
	}
	isA := func(o objc.ID, class objc.Class) bool {
		return o != 0 && objc.Send[bool](o, sel("isKindOfClass:"), class)
	}
	radius := func() float64 {
		filters := v.backdropLayer.Send(sel("filters"))
		if apple.Msg(filters, selCount) != 1 {
			return -1
		}
		f := filters.Send(selObjectAtIndex, uint(0))
		return objc.Send[float64](f.Send(sel("valueForKey:"), apple.NSString("inputRadius")), sel("doubleValue"))
	}
	ownBackground := func() bool { return native.Send(selLayer).Send(sel("backgroundColor")) != 0 }

	apply(6, driver.BackdropUltraThin)
	if !isA(v.backdrop, classOverlay) || !isA(v.backdropLayer, apple.Class("CABackdropLayer")) {
		t.Fatalf("a bare blur's backdrop is %v holding %v, want a holder the pointer goes through holding a CABackdropLayer", v.backdrop, v.backdropLayer)
	}
	if got := radius(); got != 6 {
		t.Fatalf("a blur of 6 blurs by %v", got)
	}
	if got := v.backdrop.Send(sel("hitTest:"), apple.CGPoint{X: 100, Y: 60}); got != 0 {
		t.Fatalf("the blur took the pointer: %v", got)
	}
	if ownBackground() {
		t.Fatal("the view's own layer draws its background under the blur, which blurs it and shows it twice")
	}
	if v.tint == 0 || v.tint.Send(selLayer).Send(sel("backgroundColor")) == 0 {
		t.Fatal("the background is not drawn over the blur")
	}
	if got, want := objc.Send[apple.CGRect](v.backdropLayer, selFrame), objc.Send[apple.CGRect](v.backdrop, selBounds); got != want {
		t.Fatalf("the blur's layer is at %v, want the holder's bounds %v", got, want)
	}

	held := v.backdrop
	apply(30, driver.BackdropUltraThin)
	if v.backdrop != held {
		t.Fatal("a new radius made a new backdrop")
	}
	if got := radius(); got != 30 {
		t.Fatalf("a blur of 30 blurs by %v", got)
	}

	apply(30, driver.BackdropThin)
	if !isA(v.backdrop, classMaterial) || v.backdropLayer != 0 {
		t.Fatalf("a named material's backdrop is %v, want AppKit's material", v.backdrop)
	}
	if !ownBackground() {
		t.Fatal("the view's own layer gave up its background under a material, which hides it")
	}

	apply(8, driver.BackdropUltraThin)
	if !isA(v.backdrop, classOverlay) || radius() != 8 || ownBackground() {
		t.Fatal("going back from a material does not blur by the radius again")
	}
	apply(0, driver.BackdropUltraThin)
	if v.backdrop != 0 || v.backdropLayer != 0 || v.tint != 0 || !ownBackground() {
		t.Fatal("taking the blur away left its backdrop or kept the background off the view's layer")
	}
}

// TestBackdropColorFiltersChangeWhatIsBehind puts a backdrop with filters over the right half of a red window and reads the window as WindowServer composites it, as CSS's backdrop-filter draws them: a brightness of a half darkens the red behind with no blur, an invert turns it cyan, a blur with saturate(0) greys it, and taking the filters away leaves the red. A named material does not stand in for color filters without a blur.
func TestBackdropColorFiltersChangeWhatIsBehind(t *testing.T) {
	onMain(func() { backdropColorFiltersChangeWhatIsBehind(t) })
}

func backdropColorFiltersChangeWhatIsBehind(t *testing.T) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))
	window := objc.ID(classWindow).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"), apple.Rect(200, 200, 200, 100), uint(0), uint(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()
	root := window.Send(sel("contentView"))
	root.Send(selSetWantsLayer, true)
	red := apple.CGColor(driver.RGB(0xff0000))
	defer apple.Release(red)
	root.Send(selLayer).Send(sel("setBackgroundColor:"), red)
	native := objc.ID(classView).Send(selNew)
	native.Send(selSetWantsLayer, true)
	native.Send(selSetFrame, apple.Rect(100, 0, 100, 100))
	root.Send(selAddSubview, native)
	native.Send(selRelease)
	v := &view{kind: driver.KindView, native: native, content: native, surface: &surface{window: window}}
	views[native] = v
	defer delete(views, native)
	defer v.setBackdrop(&driver.ViewStyle{})
	window.Send(sel("orderFrontRegardless"))

	// shown applies filters and returns the colors composited behind the plain left half and the filtered right half, ok false when WindowServer gives no picture of the window.
	shown := func(m driver.BackdropMaterial, filters ...driver.Filter) (left, right color.RGBA, ok bool) {
		vs := driver.ViewStyle{Opacity: 1, Material: m, Effects: &driver.Effects{BackdropFilters: filters}}
		v.style = &vs
		v.setBackdrop(&vs)
		v.styleLayer(&vs, 0)
		for range 20 {
			objc.ID(apple.Class("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("runUntilDate:"), objc.ID(apple.Class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.05))
		}
		img := captureView(root)
		if img == nil {
			return left, right, false
		}
		b := img.Bounds()
		at := func(fx float64) color.RGBA {
			return color.RGBAModel.Convert(img.At(b.Min.X+int(fx*float64(b.Dx())), b.Min.Y+b.Dy()/2)).(color.RGBA)
		}
		return at(0.25), at(0.75), true
	}

	left, right, ok := shown(driver.BackdropUltraThin, driver.Filter{Kind: driver.FilterBrightness, Amount: 0.5})
	if !ok {
		t.Skip("WindowServer gives no picture of the window here, so the composited pixels are not checked")
	}
	if v.backdropLayer == 0 || int(right.R) > int(left.R)*3/4 || right.R < 40 {
		t.Errorf("brightness(0.5) over red shows %v beside the red %v, want a darker red", right, left)
	}
	if _, right, _ := shown(driver.BackdropUltraThin, driver.Filter{Kind: driver.FilterInvert, Amount: 1}); right.R > 100 || right.G < 150 || right.B < 150 {
		t.Errorf("invert(1) over red shows %v, want cyan", right)
	}
	if _, right, _ := shown(driver.BackdropUltraThin, driver.Filter{Kind: driver.FilterBlur, Amount: 8}, driver.Filter{Kind: driver.FilterSaturate, Amount: 0}); absDiff(right.R, right.G) > 30 || absDiff(right.G, right.B) > 30 {
		t.Errorf("blur(8) saturate(0) over red shows %v, want a grey", right)
	}
	if _, right, _ := shown(driver.BackdropThin, driver.Filter{Kind: driver.FilterBrightness, Amount: 0.5}); !objc.Send[bool](v.backdrop, sel("isKindOfClass:"), classOverlay) || int(right.R) > int(left.R)*3/4 {
		t.Errorf("brightness(0.5) with a named material shows %v in %v, want the darker red of a CABackdropLayer", right, v.backdrop)
	}
	if left, right, _ := shown(driver.BackdropUltraThin); v.backdrop != 0 || absDiff(left.R, right.R) > 10 || absDiff(left.G, right.G) > 10 {
		t.Errorf("with no backdrop filters the right half shows %v beside %v, want the same red (backdrop %v)", right, left, v.backdrop)
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// TestMaterialsBlendBehindATransparentPanel gives a rounded view of a transparent panel a material, as a floating HUD's card: it blends behind the window, clipped by a mask of its corner radius clamped to half its shorter side, the mask following new radii and frames, and a window framed again blends the material within itself, unmasked. The panel's pixels, clear outside the card's corners and drawn inside them, confirm the outcome but not the blending mode, which a single window's capture cannot tell apart, so the mode and mask are asserted directly.
func TestMaterialsBlendBehindATransparentPanel(t *testing.T) {
	onMain(func() { materialsBlendBehindATransparentPanel(t) })
}

func materialsBlendBehindATransparentPanel(t *testing.T) {
	loadAppKit()
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))
	panel := newPanel(driver.SurfaceConfig{Kind: driver.SurfacePanel, Width: 240, Height: 160, Transparent: true}, false)
	panel.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		panel.Send(sel("close"))
		panel.Send(selRelease)
	}()
	panel.Send(sel("setFrameOrigin:"), apple.CGPoint{X: 240, Y: 240})
	root := panel.Send(sel("contentView"))
	root.Send(selSetWantsLayer, true)
	native := objc.ID(classView).Send(selNew)
	native.Send(selSetWantsLayer, true)
	native.Send(selSetFrame, apple.Rect(20, 20, 200, 120))
	root.Send(selAddSubview, native)
	native.Send(selRelease)
	s := &surface{window: panel, transparent: true}
	v := &view{kind: driver.KindView, native: native, content: native, surface: s}
	s.views = []*view{nil, v}
	views[native] = v
	defer delete(views, native)
	defer v.setBackdrop(&driver.ViewStyle{})

	apply := func(radius driver.Points) {
		vs := driver.ViewStyle{Opacity: 1, CornerRadius: radius, Material: driver.BackdropThin,
			Effects: &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 20}}}}
		v.style = &vs
		v.setBackdrop(&vs)
		v.styleLayer(&vs, 0)
	}
	mask := func() objc.ID { return v.backdrop.Send(sel("maskImage")) }
	maskSide := func() float64 { return objc.Send[apple.CGSize](mask(), sel("size")).Width }
	apply(16)
	if !objc.Send[bool](v.backdrop, sel("isKindOfClass:"), classMaterial) {
		t.Fatalf("a material's backdrop is %v, want an NSVisualEffectView", v.backdrop)
	}
	if mode := objc.Send[int](v.backdrop, sel("blendingMode")); mode != blendingBehindWindow {
		t.Errorf("a material in a transparent panel blends in mode %d, want behind the window (%d)", mode, blendingBehindWindow)
	}
	if mask() == 0 || maskSide() != 33 {
		t.Fatalf("a material of radius 16 behind the window has mask %v, want a stretchable 33-point rounded square", mask())
	}

	panel.Send(sel("orderFrontRegardless"))
	for range 20 {
		objc.ID(apple.Class("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("runUntilDate:"), objc.ID(apple.Class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.05))
	}
	if img := captureView(native); img == nil {
		t.Log("WindowServer gives no picture of the panel here, so its corners' pixels are not checked")
	} else {
		b := img.Bounds()
		_, _, _, corner := img.At(b.Min.X+1, b.Min.Y+1).RGBA()
		_, _, _, middle := img.At(b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2).RGBA()
		if corner > 0x0800 || middle < 0x8000 {
			t.Errorf("the panel's alpha is %#x at the card's corner and %#x in its middle, want it clear outside the corner and the material inside", corner, middle)
		}
	}

	apply(8)
	if maskSide() != 17 {
		t.Errorf("a new radius of 8 keeps a mask %v points wide, want 17", maskSide())
	}

	// A pill's radius is clamped to half its height, as the layer's is, and follows the frame as it changes.
	native.Send(selSetFrame, apple.Rect(20, 20, 200, 40))
	apply(999)
	if maskSide() != 41 {
		t.Errorf("a 200x40 pill of radius 999 has a mask %v points wide, want 41", maskSide())
	}
	native.Send(selSetFrame, apple.Rect(20, 20, 200, 24))
	v.fitBackdrop(v.viewStyle())
	if maskSide() != 25 {
		t.Errorf("a pill shrunk to 24 points high keeps a mask %v points wide, want 25", maskSide())
	}

	s.transparent = false
	s.reblend()
	if mode := objc.Send[int](v.backdrop, sel("blendingMode")); mode != blendingWithinWindow || mask() != 0 {
		t.Errorf("a window framed again blends its material in mode %d with mask %v, want within the window (%d) with none", mode, mask(), blendingWithinWindow)
	}
}

// TestInteractiveLiquidGlassRoutesPresses verifies that an interactive Liquid
// Glass view sets effectIsInteractive on macOS 27+, routes hit testing to its
// glassContent view (which accepts first mouse and does not drag the window)
// whose responder chain reaches the owning view so OnPress still fires, leaves
// pressable children with their own presses, and restores normal hit testing
// when GlassInteractive is disabled or GlassEffect is removed.
func TestInteractiveLiquidGlassRoutesPresses(t *testing.T) {
	onMain(func() { interactiveLiquidGlassRoutesPresses(t) })
}

func interactiveLiquidGlassRoutesPresses(t *testing.T) {
	loadAppKit()
	if apple.Class("NSGlassEffectView") == 0 {
		t.Skip("NSGlassEffectView requires macOS 26 or later")
	}
	pool := objc.ID(apple.Class("NSAutoreleasePool")).Send(selNew)
	defer pool.Send(sel("drain"))

	window := objc.ID(classWindow).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(100, 100, 300, 200), uint(0), uint(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer func() {
		window.Send(sel("close"))
		window.Send(selRelease)
	}()

	var (
		glassPresses atomic.Int32
		childPresses atomic.Int32
		glassSig     *core.Signal[core.GlassEffect]
		interSig     *core.Signal[bool]
		scope        *core.Scope
	)

	ev := NewView(func(cx *core.Scope) core.Node {
		scope = cx
		glassSig = core.NewSignal(cx, core.GlassRegular)
		interSig = core.NewSignal(cx, true)
		return core.View{
			Style: core.Style{Width: core.Pt(300), Height: core.Pt(200), Padding: core.All(20)},
			Children: []core.Node{
				core.View{
					TestID: "glass",
					OnPress: func(core.PressEvent) {
						glassPresses.Add(1)
					},
					StyleFunc: func() core.Style {
						return core.Style{
							Width:            core.Pt(200),
							Height:           core.Pt(100),
							CornerRadius:     16,
							Direction:        core.Row,
							Padding:          core.All(10),
							Gap:              20,
							GlassEffect:      glassSig.Get(),
							GlassInteractive: interSig.Get(),
						}
					},
					Children: []core.Node{
						core.Text{
							TestID:  "label",
							Content: "Glass",
							Style:   core.Style{Width: core.Pt(80), Height: core.Pt(40)},
						},
						core.View{
							TestID: "child",
							OnPress: func(core.PressEvent) {
								childPresses.Add(1)
							},
							Style: core.Style{Width: core.Pt(70), Height: core.Pt(40)},
						},
					},
				},
			},
		}
	}, Options{Width: 300, Height: 200})
	defer ev.Close()

	window.Send(sel("setContentView:"), objc.ID(ev.Handle()))
	window.Send(sel("orderFrontRegardless"))

	pump := func(cond func() bool) {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			objc.ID(apple.Class("NSRunLoop")).Send(sel("mainRunLoop")).Send(
				sel("runUntilDate:"), objc.ID(apple.Class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.01))
		}
	}
	findView := func(id string) *view {
		for _, v := range ev.s.views {
			if v != nil && v.viewProps().TestID == id {
				return v
			}
		}
		return nil
	}
	pump(func() bool {
		return findView("glass") != nil && findView("label") != nil && findView("child") != nil && findView("glass").backdrop != 0
	})

	glassView := findView("glass")
	childBtn := findView("child")
	if glassView == nil || childBtn == nil {
		t.Fatalf("views did not mount: glass=%v child=%v", glassView, childBtn)
	}
	if glassView.backdrop == 0 || glassView.glassContent == 0 {
		t.Fatalf("expected glass backdrop and glassContent, got backdrop=%v content=%v", glassView.backdrop, glassView.glassContent)
	}

	rootNative := ev.s.native
	hitAt := func(x, y float64) objc.ID {
		p := objc.Send[apple.CGPoint](rootNative.Send(selSuperview), sel("convertPoint:fromView:"), apple.CGPoint{X: x, Y: y}, rootNative)
		return rootNative.Send(sel("hitTest:"), p)
	}

	if !objc.Send[bool](glassView.backdrop, sel("respondsToSelector:"), selSetEffectIsInteractive) {
		if glassView.glassInteractive {
			t.Fatal("glassInteractive should remain false when setEffectIsInteractive: is unavailable")
		}
		if got := hitAt(50, 90); got != glassView.native {
			t.Fatalf("hitTest without effectIsInteractive = %v, want glassView.native %v", got, glassView.native)
		}
		t.Skip("NSGlassEffectView.setEffectIsInteractive: requires macOS 27 or later")
	}

	if !objc.Send[bool](glassView.backdrop, sel("effectIsInteractive")) {
		t.Fatal("NSGlassEffectView.effectIsInteractive = false, want true")
	}
	if !objc.Send[bool](glassView.glassContent, sel("acceptsFirstMouse:"), objc.ID(0)) {
		t.Fatal("glassContent.acceptsFirstMouse: = false, want true")
	}
	if objc.Send[bool](glassView.glassContent, sel("mouseDownCanMoveWindow")) {
		t.Fatal("glassContent.mouseDownCanMoveWindow = true, want false")
	}

	// Bare glass area (20+50=70, 20+80=100) and non-pressable label (20+30=50, 20+25=45)
	// must hit glassContent so AppKit's FlexInteraction gesture recognizer sees the press.
	for _, pt := range []struct {
		name string
		x, y float64
	}{
		{"bare glass", 70, 100},
		{"non-pressable label", 50, 45},
	} {
		got := hitAt(pt.x, pt.y)
		if got != glassView.glassContent {
			t.Fatalf("hitTest(%s) = %v, want glassContent %v", pt.name, got, glassView.glassContent)
		}
		if !objc.Send[bool](got, sel("isDescendantOf:"), glassView.backdrop) {
			t.Fatalf("hitTest(%s) = %v is not a descendant of NSGlassEffectView %v", pt.name, got, glassView.backdrop)
		}
	}

	// Responder chain from glassContent must reach glassView.native.
	reaches := false
	for r := glassView.glassContent; r != 0; r = r.Send(sel("nextResponder")) {
		if r == glassView.native {
			reaches = true
			break
		}
	}
	if !reaches {
		t.Fatal("glassContent responder chain does not reach glassView.native")
	}

	// Pressable child inside the interactive glass view must keep its own hit target.
	// childBtn frame in root: padding(20)+padding(10)+label(80)+gap(20)=130..200, y=30..70 -> center (165, 50).
	if got := hitAt(165, 50); got != childBtn.native {
		t.Fatalf("hitTest(pressable child) = %v, want childBtn.native %v", got, childBtn.native)
	}

	// Send real leftMouseDown + leftMouseUp events through NSWindow to verify
	// OnPress fires for glassView (bare glass + label) and for childBtn.
	sendClick := func(x, y float64) {
		winPt := objc.Send[apple.CGPoint](rootNative, sel("convertPoint:toView:"), apple.CGPoint{X: x, Y: y}, objc.ID(0))
		wn := objc.Send[int](window, sel("windowNumber"))
		mk := func(kind uint) objc.ID {
			return objc.ID(apple.Class("NSEvent")).Send(
				sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
				kind, winPt, uint(0), 0.0, wn, objc.ID(0), 1, 1, float32(1))
		}
		window.Send(sel("sendEvent:"), mk(evLeftDown))
		window.Send(sel("sendEvent:"), mk(evLeftUp))
	}

	sendClick(70, 100)
	pump(func() bool { return glassPresses.Load() == 1 })
	if got := glassPresses.Load(); got != 1 {
		t.Fatalf("click on bare interactive glass fired %d presses, want 1", got)
	}

	sendClick(50, 45)
	pump(func() bool { return glassPresses.Load() == 2 })
	if got := glassPresses.Load(); got != 2 {
		t.Fatalf("click on label in interactive glass fired %d presses total, want 2", got)
	}

	sendClick(165, 50)
	pump(func() bool { return childPresses.Load() == 1 })
	if childPresses.Load() != 1 || glassPresses.Load() != 2 {
		t.Fatalf("click on pressable child: childPresses=%d glassPresses=%d, want 1 and 2", childPresses.Load(), glassPresses.Load())
	}

	// Turning GlassInteractive off restores effectIsInteractive=false and normal hitTest.
	scope.Post(func() { interSig.Set(false) })
	pump(func() bool { return !glassView.glassInteractive })
	if objc.Send[bool](glassView.backdrop, sel("effectIsInteractive")) {
		t.Fatal("NSGlassEffectView.effectIsInteractive stayed true after disabling")
	}
	if got := hitAt(70, 100); got != glassView.native {
		t.Fatalf("hitTest after GlassInteractive=false = %v, want glassView.native %v", got, glassView.native)
	}

	// Re-enabling then removing GlassEffect clears the backdrop and restores normal hitTest.
	scope.Post(func() { interSig.Set(true) })
	pump(func() bool { return glassView.glassInteractive })
	if got := hitAt(70, 100); got != glassView.glassContent {
		t.Fatalf("hitTest after re-enabling = %v, want glassContent %v", got, glassView.glassContent)
	}
	scope.Post(func() { glassSig.Set(core.GlassNone) })
	pump(func() bool { return glassView.backdrop == 0 })
	if glassView.backdrop != 0 || glassView.glassContent != 0 || glassView.glassInteractive {
		t.Fatalf("removing glass left backdrop=%v content=%v interactive=%v", glassView.backdrop, glassView.glassContent, glassView.glassInteractive)
	}
	if got := hitAt(70, 100); got != glassView.native {
		t.Fatalf("hitTest after removing glass = %v, want glassView.native %v", got, glassView.native)
	}
}

// TestInteractiveGlassAnswersChildPresses has a press a pressable child takes land inside the interactive glass of a parent that clips its children, where AppKit's glass sees it, while the child keeps the press and its place; the children stay beside the glass of a parent that does not clip them, which the glass would, and leave the glass with its interactivity or the parent's clip.
func TestInteractiveGlassAnswersChildPresses(t *testing.T) {
	onMain(func() {
		loadAppKit()
		glass := objc.ID(apple.Class("NSGlassEffectView"))
		if glass == 0 || !objc.Send[bool](glass, sel("instancesRespondToSelector:"), selSetEffectIsInteractive) {
			t.Skip("Liquid Glass answers presses from macOS 27")
		}
		s := &surface{}
		makeView := func(parent *view, f driver.Bounds) *view {
			n := objc.ID(classView).Send(selNew)
			n.Send(selSetWantsLayer, true)
			v := &view{native: n, content: n, surface: s, kind: driver.KindView, up: parent, frame: f, framed: true,
				style: &driver.ViewStyle{Opacity: 1}}
			views[n] = v
			n.Send(selSetFrame, apple.Rect(float64(f.Origin.X), float64(f.Origin.Y), float64(f.Size.Width), float64(f.Size.Height)))
			if parent != nil {
				parent.childHost().Send(selAddSubview, n)
			}
			t.Cleanup(func() { onMain(func() { delete(views, n); n.Send(selRelease) }) })
			return v
		}
		root := makeView(nil, driver.Bounds{Size: driver.Size{Width: 400, Height: 400}})
		button := makeView(root, driver.Bounds{Origin: driver.Point{X: 100, Y: 100}, Size: driver.Size{Width: 200, Height: 60}})
		child := makeView(button, driver.Bounds{Origin: driver.Point{X: 150, Y: 10}, Size: driver.Size{Width: 40, Height: 40}})
		button.events = driver.EventMask(1) << driver.EventPress
		child.events = driver.EventMask(1) << driver.EventPress
		onButton, onChild := apple.CGPoint{X: 130, Y: 130}, apple.CGPoint{X: 270, Y: 130}
		hit := func(p apple.CGPoint) objc.ID { return hitView(root, root.native, p, false) }
		interactive := func() bool { return objc.Send[bool](button.backdrop, sel("effectIsInteractive")) }
		inGlass := func(n objc.ID) bool {
			return n != 0 && objc.Send[bool](n, sel("isDescendantOf:"), button.backdrop.Send(sel("contentView")))
		}
		childFrame := func() apple.CGRect {
			bounds := objc.Send[apple.CGRect](child.native, selBounds)
			return objc.Send[apple.CGRect](child.native, sel("convertRect:toView:"), bounds, root.native)
		}
		before := childFrame()

		vs := driver.ViewStyle{Opacity: 1, Glass: driver.GlassRegular, CornerRadius: 30}
		button.setBackdrop(&vs)
		if interactive() || hit(onButton) != button.native || inGlass(hit(onChild)) {
			t.Fatalf("glass not asked to answer presses does, or holds its view's children: interactive %v, hit %v, want the view %v", interactive(), hit(onButton), button.native)
		}

		vs.GlassInteractive = true
		button.setBackdrop(&vs)
		if !interactive() || hit(onChild) != child.native || inGlass(child.native) {
			t.Fatal("interactive glass of a view that does not clip takes its children, which it would cut off where they reach outside it")
		}

		vs.Clip = true
		button.setBackdrop(&vs)
		root.native.Send(sel("layoutSubtreeIfNeeded"))
		if !interactive() {
			t.Fatal("the glass does not answer presses")
		}
		if got := hit(onButton); got != button.glassContent {
			t.Fatalf("the view's press goes to %v, want its glass's content view %v", got, button.glassContent)
		}
		if got := hit(onChild); got != child.native {
			t.Fatalf("a child's press goes to %v, want the child %v", got, child.native)
		}
		if !inGlass(hit(onChild)) {
			t.Fatal("the glass cannot answer the child's press: the hit is outside its content view")
		}
		if got := childFrame(); got != before {
			t.Fatalf("interactive glass moved its child: got %+v, want %+v", got, before)
		}
		late := makeView(button, driver.Bounds{Origin: driver.Point{X: 100, Y: 10}, Size: driver.Size{Width: 40, Height: 40}})
		late.events = driver.EventMask(1) << driver.EventPress
		if got := hit(apple.CGPoint{X: 220, Y: 130}); got != late.native || !inGlass(got) {
			t.Fatalf("a child added to interactive glass takes its press at %v, want %v inside the glass", got, late.native)
		}

		vs.Clip = false
		button.setBackdrop(&vs)
		if !interactive() || inGlass(child.native) || inGlass(late.native) || hit(onChild) != child.native {
			t.Fatal("interactive glass goes on holding the children of a view that no longer clips them")
		}
		if got := childFrame(); got != before {
			t.Fatalf("the child left the glass somewhere else: got %+v, want %+v", got, before)
		}
		vs.Clip = true
		button.setBackdrop(&vs)
		if !inGlass(child.native) {
			t.Fatal("interactive glass does not take back the children of a view that clips them again")
		}

		vs.GlassInteractive = false
		button.setBackdrop(&vs)
		if interactive() || hit(onButton) != button.native || hit(onChild) != child.native || inGlass(child.native) {
			t.Fatal("glass told to stay still goes on answering presses, taking its view's, or holding its children")
		}
		if got := childFrame(); got != before {
			t.Fatalf("the child left the glass somewhere else: got %+v, want %+v", got, before)
		}
		vs.GlassInteractive = true
		button.setBackdrop(&vs)
		button.setBackdrop(&driver.ViewStyle{Opacity: 1})
		if got := hit(onButton); got != button.native {
			t.Fatalf("with its glass gone the view's press goes to %v, want the view %v", got, button.native)
		}
		if got := hit(onChild); got != child.native {
			t.Fatalf("with its glass gone the child's press goes to %v, want the child %v", got, child.native)
		}
		if objc.Send[objc.ID](child.native, selSuperview) != button.native {
			t.Fatal("the child went with the glass")
		}
	})
}
