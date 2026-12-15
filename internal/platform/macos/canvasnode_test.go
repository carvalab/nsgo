//go:build darwin && !ios

package macos

import (
	"slices"
	"testing"

	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/engine"
	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

func TestCanvasNodeAccessibility(t *testing.T) { onMain(func() { testCanvasNodeAccessibility(t) }) }

func testCanvasNodeAccessibility(t *testing.T) {
	loadAppKit()
	var reported []driver.Event
	eng := engine.Start(actionEngine{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{Event: func(_ uint32, e driver.Event) {
		if e.Kind == driver.EventAccessibilityAction {
			reported = append(reported, e)
		}
	}})
	defer eng.Close()

	s := &surface{engine: eng, animator: driver.NewAnimator(func(driver.Event) {})}
	v := &view{id: 11, kind: driver.KindCanvas, surface: s, native: objc.ID(classView).Send(selNew)}
	s.views = make([]*view, 12)
	s.views[11] = v
	v.events = 1 << driver.EventAccessibilityAction
	defer func() {
		v.releaseCanvasNodes()
		v.native.Send(selRelease)
	}()

	nodes := []driver.CanvasNode{
		{
			ID:        "vol",
			TestID:    "volume-slider",
			Bounds:    driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 100, Height: 24}},
			Role:      driver.RoleAdjustable,
			Label:     "Volume",
			Hint:      "Adjusts level",
			Value:     40,
			Min:       0,
			Max:       100,
			Step:      10,
			ValueText: "40%",
		},
		{
			ID:       "cb",
			Bounds:   driver.Bounds{Origin: driver.Point{X: 10, Y: 40}, Size: driver.Size{Width: 80, Height: 24}},
			Role:     driver.RoleCheckbox,
			Label:    "All",
			Checked:  driver.CheckedMixed,
			Expanded: driver.ExpandedTrue,
			Busy:     true,
		},
		{
			ID:      "feed",
			Bounds:  driver.Bounds{Origin: driver.Point{X: 10, Y: 70}, Size: driver.Size{Width: 100, Height: 24}},
			Role:    driver.RoleDialog,
			Label:   "Log",
			Actions: driver.CanvasActionScroll | driver.CanvasActionDismiss,
		},
		{
			ID:       "off",
			Bounds:   driver.Bounds{Origin: driver.Point{X: 10, Y: 100}, Size: driver.Size{Width: 80, Height: 24}},
			Role:     driver.RoleButton,
			Label:    "Locked",
			Disabled: true,
		},
	}
	v.setCanvasNodes(nodes)
	if len(v.axNodes) != 4 {
		t.Fatalf("got %d axNodes, want 4", len(v.axNodes))
	}
	// Redrawing with identical nodes must keep the existing elements intact.
	orig := slices.Clone(v.axNodes)
	v.setCanvasNodes(slices.Clone(nodes))
	if !slices.Equal(v.axNodes, orig) {
		t.Fatalf("unchanged setCanvasNodes rebuilt axNodes: got %v, want %v", v.axNodes, orig)
	}

	vol := v.axNodes[0]
	if got := apple.GoString(vol.Send(sel("accessibilityRole"))); got != "AXSlider" {
		t.Errorf("slider role = %q, want AXSlider", got)
	}
	if got := apple.GoString(vol.Send(sel("accessibilityLabel"))); got != "Volume" {
		t.Errorf("slider label = %q, want Volume", got)
	}
	if got := apple.GoString(vol.Send(sel("accessibilityHelp"))); got != "Adjusts level" {
		t.Errorf("slider help = %q, want Adjusts level", got)
	}
	if got := apple.GoString(vol.Send(sel("accessibilityIdentifier"))); got != "volume-slider" {
		t.Errorf("slider id = %q, want volume-slider", got)
	}
	if got := apple.GoString(vol.Send(sel("accessibilityValueDescription"))); got != "40%" {
		t.Errorf("slider value description = %q, want 40%%", got)
	}
	if got := objc.Send[float64](vol.Send(sel("accessibilityValue")), sel("doubleValue")); got != 40 {
		t.Errorf("slider value = %v, want 40", got)
	}
	if got := objc.Send[float64](vol.Send(sel("accessibilityMinValue")), sel("doubleValue")); got != 0 {
		t.Errorf("slider min = %v, want 0", got)
	}
	if got := objc.Send[float64](vol.Send(sel("accessibilityMaxValue")), sel("doubleValue")); got != 100 {
		t.Errorf("slider max = %v, want 100", got)
	}
	if !objc.Send[bool](vol, sel("isAccessibilitySelectorAllowed:"), sel("accessibilityPerformIncrement")) ||
		!objc.Send[bool](vol, sel("isAccessibilitySelectorAllowed:"), sel("accessibilityPerformDecrement")) ||
		objc.Send[bool](vol, sel("isAccessibilitySelectorAllowed:"), sel("accessibilityPerformCancel")) {
		t.Error("slider allowed selectors mismatch")
	}

	cb := v.axNodes[1]
	if got := objc.Send[int](cb.Send(sel("accessibilityValue")), sel("intValue")); got != 2 {
		t.Errorf("mixed checkbox value = %d, want 2", got)
	}
	if !objc.Send[bool](cb, sel("isAccessibilityExpanded")) {
		t.Error("checkbox expected expanded")
	}
	if busy := cb.Send(sel("accessibilityAttributeValue:"), apple.NSString("AXElementBusy")); busy == 0 || !objc.Send[bool](busy, sel("boolValue")) {
		t.Error("busy node did not report AXElementBusy=true")
	}

	off := v.axNodes[3]
	if objc.Send[bool](off, sel("isAccessibilityEnabled")) {
		t.Error("disabled node reported enabled")
	}
	if objc.Send[bool](off, sel("accessibilityPerformPress")) {
		t.Error("disabled node accepted press")
	}

	// Trigger increment, decrement, activate, cancel and scroll actions.
	if !objc.Send[bool](vol, sel("accessibilityPerformIncrement")) {
		t.Error("slider increment returned false")
	}
	if !objc.Send[bool](vol, sel("accessibilityPerformDecrement")) {
		t.Error("slider decrement returned false")
	}
	if !objc.Send[bool](cb, sel("accessibilityPerformPress")) {
		t.Error("checkbox press returned false")
	}
	feed := v.axNodes[2]
	if !objc.Send[bool](feed, sel("accessibilityPerformCancel")) {
		t.Error("feed cancel returned false")
	}
	customActions := feed.Send(sel("accessibilityCustomActions"))
	if count := objc.Send[uint](customActions, sel("count")); count != 1 {
		t.Fatalf("feed custom actions count = %d, want 1", count)
	}
	scrollAct := customActions.Send(sel("objectAtIndex:"), uint(0))
	if !objc.Send[bool](feed, selCanvasCustomAction, scrollAct) {
		t.Error("feed scroll custom action returned false")
	}

	// Changing a node field must update the existing NSAccessibilityElement in
	// place (so VoiceOver keeps focus) and post NSAccessibilityValueChangedNotification.
	type axNote struct {
		element      objc.ID
		name         string
		announcement string
		priority     int
	}
	var notes []axNote
	origPost := axPost
	realPost := origPost()
	axPost = func() func(element, name, info objc.ID) {
		return func(element, name, info objc.ID) {
			n := axNote{element: element, name: apple.GoString(name)}
			if info != 0 {
				if msg := info.Send(sel("objectForKey:"), apple.Global(appKitPath, "NSAccessibilityAnnouncementKey")); msg != 0 {
					n.announcement = apple.GoString(msg)
				}
				if prio := info.Send(sel("objectForKey:"), apple.Global(appKitPath, "NSAccessibilityPriorityKey")); prio != 0 {
					n.priority = objc.Send[int](prio, sel("intValue"))
				}
			}
			notes = append(notes, n)
			realPost(element, name, info)
		}
	}
	defer func() { axPost = origPost }()

	updated := slices.Clone(nodes)
	updated[0].Value = 50
	updated[0].ValueText = "50%"
	updated[0].Bounds = driver.Bounds{Origin: driver.Point{X: 25, Y: 15}, Size: driver.Size{Width: 140, Height: 30}}
	// Remove scroll action from feed and verify custom actions clear in place.
	updated[2].Actions = driver.CanvasActionDismiss
	v.setCanvasNodes(updated)
	if len(v.axNodes) != 4 {
		t.Fatalf("got %d axNodes after update, want 4", len(v.axNodes))
	}
	if !slices.Equal(v.axNodes, orig) {
		t.Fatalf("in-place update replaced axNodes: got %v, want %v", v.axNodes, orig)
	}
	if got := objc.Send[float64](vol.Send(sel("accessibilityValue")), sel("doubleValue")); got != 50 {
		t.Errorf("updated slider value = %v, want 50", got)
	}
	if got := apple.GoString(vol.Send(sel("accessibilityValueDescription"))); got != "50%" {
		t.Errorf("updated slider value description = %q, want 50%%", got)
	}
	if got := axNodes[vol].node.Bounds; got != updated[0].Bounds {
		t.Errorf("updated slider bounds = %+v, want %+v", got, updated[0].Bounds)
	}
	if got := objc.Send[apple.CGRect](vol, sel("accessibilityFrame")); got != (apple.CGRect{}) {
		t.Errorf("detached slider accessibilityFrame = %+v, want zero rect", got)
	}
	if ca := feed.Send(sel("accessibilityCustomActions")); ca != 0 && objc.Send[uint](ca, sel("count")) != 0 {
		t.Errorf("stale custom actions remained after removing CanvasActionScroll: count=%d", objc.Send[uint](ca, sel("count")))
	}
	valChangedName := apple.GoString(apple.Global(appKitPath, "NSAccessibilityValueChangedNotification"))
	if len(notes) != 1 || notes[0].element != vol || notes[0].name != valChangedName {
		t.Fatalf("value-change notifications = %+v, want single %s on vol", notes, valChangedName)
	}

	// Reordering nodes must preserve element identity for every node.
	notes = nil
	reordered := []driver.CanvasNode{updated[1], updated[0], updated[2], updated[3]}
	v.setCanvasNodes(reordered)
	if v.axNodes[0] != orig[1] || v.axNodes[1] != orig[0] {
		t.Fatalf("reorder did not preserve element identity: got %v, orig %v", v.axNodes, orig)
	}
	if len(notes) != 0 {
		t.Fatalf("reorder with unchanged values emitted unexpected notifications: %+v", notes)
	}

	// Exercise focusAccessibilityNode: known ID posts layout+focus notifications, unknown ID is a no-op.
	notes = nil
	v.focusAccessibilityNode("vol")
	layoutChangedName := apple.GoString(apple.Global(appKitPath, "NSAccessibilityLayoutChangedNotification"))
	focusChangedName := apple.GoString(apple.Global(appKitPath, "NSAccessibilityFocusedUIElementChangedNotification"))
	if len(notes) != 2 || notes[0].element != vol || notes[0].name != layoutChangedName ||
		notes[1].element != vol || notes[1].name != focusChangedName {
		t.Fatalf("focusAccessibilityNode(vol) notifications = %+v", notes)
	}
	notes = nil
	v.focusAccessibilityNode("missing")
	if len(notes) != 0 {
		t.Fatalf("focusAccessibilityNode(missing) emitted notifications: %+v", notes)
	}

	// Removing a node releases it from axNodes and keeps remaining elements intact.
	v.setCanvasNodes(reordered[:2])
	if len(v.axNodes) != 2 {
		t.Fatalf("got %d axNodes after shrink, want 2", len(v.axNodes))
	}
	if _, leaked := axNodes[orig[2]]; leaked {
		t.Error("removed feed element leaked in axNodes")
	}
	if _, leaked := axNodes[orig[3]]; leaked {
		t.Error("removed off element leaked in axNodes")
	}

	// Live regions: initial addition of live nodes is silent; subsequent changes announce polite (50) and assertive (90).
	notes = nil
	live0 := []driver.CanvasNode{
		{ID: "score", Bounds: driver.Bounds{Size: driver.Size{Width: 80, Height: 20}}, Role: driver.RoleStatus, Label: "Score", ValueText: "10", Live: driver.LiveRegionPolite},
		{ID: "alert", Bounds: driver.Bounds{Size: driver.Size{Width: 80, Height: 20}}, Role: driver.RoleAlert, Label: "Alert", ValueText: "OK", Live: driver.LiveRegionAssertive},
	}
	v.setCanvasNodes(live0)
	announceName := apple.GoString(apple.Global(appKitPath, "NSAccessibilityAnnouncementRequestedNotification"))
	for _, n := range notes {
		if n.name == announceName {
			t.Fatalf("initial mount of live nodes emitted announcement: %+v", n)
		}
	}
	notes = nil
	live1 := slices.Clone(live0)
	live1[0].ValueText = "25"
	live1[1].ValueText = "Low battery"
	v.setCanvasNodes(live1)
	var announcements []axNote
	for _, n := range notes {
		if n.name == announceName {
			announcements = append(announcements, n)
		}
	}
	if len(announcements) != 2 ||
		announcements[0].announcement != "Score, 25" || announcements[0].priority != 50 ||
		announcements[1].announcement != "Alert, Low battery" || announcements[1].priority != 90 {
		t.Fatalf("live-region announcements = %+v", announcements)
	}

	// Wait for dispatched events to flush through engine.
	eng.Close()
	want := []string{"vol:" + driver.ActionIncrement, "vol:" + driver.ActionDecrement, "cb:" + driver.ActionActivate, "feed:" + driver.ActionDismiss, "feed:" + driver.ActionScroll}
	var got []string
	for _, ev := range reported {
		got = append(got, ev.CanvasNode+":"+ev.Text)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reported actions = %v, want %v", got, want)
	}
}

// TestCanvasNodeWindowTreeAndCenterPressFallback verifies that a mounted
// canvas's CanvasNodes are discoverable through an NSWindow's accessibility
// tree (accessibilityChildren) and that pressing a node without
// EventAccessibilityAction falls back to a press at the node's updated center.
func TestCanvasNodeWindowTreeAndCenterPressFallback(t *testing.T) {
	onMain(func() { testCanvasNodeWindowTreeAndCenterPressFallback(t) })
}

func testCanvasNodeWindowTreeAndCenterPressFallback(t *testing.T) {
	loadAppKit()
	var presses []driver.Event
	eng := engine.Start(actionEngine{}, func(*core.Scope) core.Node { return core.View{} }, engine.Options{Event: func(_ uint32, e driver.Event) {
		if e.Kind == driver.EventPress {
			presses = append(presses, e)
		}
	}})
	defer eng.Close()

	window := objc.ID(apple.Class("NSWindow")).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(0, 0, 300, 200), uint(0), uint(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer window.Send(selRelease)

	surfNative := objc.ID(classSurface).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 300, 200))
	window.Send(sel("contentView")).Send(selAddSubview, surfNative)
	defer surfNative.Send(selRelease)

	s := &surface{native: surfNative, engine: eng, animator: driver.NewAnimator(func(driver.Event) {})}
	views[surfNative] = &view{surface: s, native: surfNative, content: surfNative}
	canvasNative := objc.ID(classView).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 240, 120))
	surfNative.Send(selAddSubview, canvasNative)

	v := &view{id: 1, kind: driver.KindCanvas, surface: s, native: canvasNative, events: 1 << driver.EventPress}
	s.views = []*view{nil, v}
	views[canvasNative] = v
	defer func() {
		v.releaseCanvasNodes()
		delete(views, canvasNative)
		delete(views, surfNative)
		canvasNative.Send(selRelease)
	}()

	v.setCanvasNodes([]driver.CanvasNode{
		{
			ID:     "bar",
			Bounds: driver.Bounds{Origin: driver.Point{X: 20, Y: 10}, Size: driver.Size{Width: 60, Height: 40}},
			Role:   driver.RoleButton,
			Label:  "Bar A",
		},
	})

	// Discover the CanvasNode by walking the NSWindow accessibility tree as VoiceOver does.
	el := findAX(window, axIs("AXButton", "Bar A"))
	if el == 0 {
		t.Fatal("CanvasNode Bar A was not found in NSWindow accessibility tree")
	}
	if !objc.Send[bool](el, sel("isAccessibilitySelectorAllowed:"), sel("accessibilityPerformPress")) {
		t.Fatal("Bar A did not allow accessibilityPerformPress")
	}
	if !objc.Send[bool](el, sel("accessibilityPerformPress")) {
		t.Fatal("Bar A center-press fallback returned false")
	}

	// Move Bounds and verify center-press hits the updated center on the preserved element.
	v.setCanvasNodes([]driver.CanvasNode{
		{
			ID:     "bar",
			Bounds: driver.Bounds{Origin: driver.Point{X: 100, Y: 40}, Size: driver.Size{Width: 80, Height: 20}},
			Role:   driver.RoleButton,
			Label:  "Bar A",
		},
	})
	if got := findAX(window, axIs("AXButton", "Bar A")); got != el {
		t.Fatalf("moved CanvasNode element = %#x, want preserved %#x", got, el)
	}
	if !objc.Send[bool](el, sel("accessibilityPerformPress")) {
		t.Fatal("moved Bar A center-press fallback returned false")
	}

	eng.Close()
	if len(presses) != 2 {
		t.Fatalf("center-press fallback count = %d, want 2", len(presses))
	}
	wantPoints := []driver.Point{{X: 50, Y: 30}, {X: 140, Y: 50}}
	for i, want := range wantPoints {
		if presses[i].Point != want {
			t.Errorf("press[%d] point = %+v, want %+v", i, presses[i].Point, want)
		}
	}
}

// A node's accessibility frame is its bounds on screen through the flipped canvas, so VoiceOver highlights and hit-tests the drawn control and reads the nodes top-down, after the canvas resizes, the node moves in place, and its window moves too (#4123).
func TestCanvasNodeScreenFrame(t *testing.T) { onMain(func() { testCanvasNodeScreenFrame(t) }) }

func testCanvasNodeScreenFrame(t *testing.T) {
	loadAppKit()
	window := objc.ID(apple.Class("NSWindow")).Send(selAlloc).Send(sel("initWithContentRect:styleMask:backing:defer:"),
		apple.Rect(220, 310, 600, 400), uint(0), uint(2), false)
	window.Send(sel("setReleasedWhenClosed:"), false)
	defer window.Send(selRelease)
	root := objc.ID(classView).Send(selAlloc).Send(sel("initWithFrame:"), apple.Rect(0, 0, 600, 400))
	window.Send(sel("setContentView:"), root)
	defer root.Send(selRelease)
	s := &surface{window: window, native: root, views: make([]*view, 2), animator: driver.NewAnimator(func(driver.Event) {})}
	v := s.create(driver.KindCanvas, 1)
	s.views[1] = v
	defer func() {
		v.releaseCanvasNodes()
		delete(views, v.native)
		v.native.Send(selRelease)
	}()
	root.Send(selAddSubview, v.native)
	v.native.Send(selSetFrame, apple.Rect(30, 20, 360, 290))

	nodes := []driver.CanvasNode{
		{ID: "master", Role: driver.RoleButton, Label: "Master volume", Bounds: driver.Bounds{Origin: driver.Point{X: 10, Y: 10}, Size: driver.Size{Width: 220, Height: 28}}},
		{ID: "log", Role: driver.RoleButton, Label: "Combat log", Bounds: driver.Bounds{Origin: driver.Point{X: 10, Y: 214}, Size: driver.Size{Width: 160, Height: 28}}},
	}
	v.setCanvasNodes(nodes)
	if len(v.axNodes) != 2 {
		t.Fatalf("got %d axNodes, want 2", len(v.axNodes))
	}
	top, bottom := v.axNodes[0], v.axNodes[1]
	check := func(when string, el objc.ID, want apple.CGRect) {
		t.Helper()
		if got := objc.Send[apple.CGRect](el, sel("accessibilityFrame")); got != want {
			t.Errorf("%s: frame %+v, want %+v", when, got, want)
		}
		center := apple.CGPoint{X: want.Origin.X + want.Size.Width/2, Y: want.Origin.Y + want.Size.Height/2}
		if hit := objc.Send[objc.ID](window, sel("accessibilityHitTest:"), center); hit != el {
			t.Errorf("%s: hit test at %+v found %v, want %v", when, center, hit, el)
		}
	}
	// The window's content spans screen y 310 to 710, its top-left counting down; the canvas starts 20 below that, and the node 10 below the canvas's top.
	check("at first", top, apple.Rect(260, 710-20-10-28, 220, 28))
	check("at first", bottom, apple.Rect(260, 710-20-214-28, 160, 28))

	// Updating bounds in place preserves the element and moves its screen frame immediately.
	moved := slices.Clone(nodes)
	moved[0].Bounds = driver.Bounds{Origin: driver.Point{X: 40, Y: 60}, Size: driver.Size{Width: 180, Height: 32}}
	v.setCanvasNodes(moved)
	if v.axNodes[0] != top {
		t.Fatalf("bounds update replaced axNode: got %#x, want %#x", v.axNodes[0], top)
	}
	check("after bounds update", top, apple.Rect(290, 710-20-60-32, 180, 32))

	v.native.Send(selSetFrame, apple.Rect(30, 50, 360, 200))
	check("after the canvas resizes", top, apple.Rect(290, 710-50-60-32, 180, 32))

	window.Send(sel("setFrameOrigin:"), apple.CGPoint{X: 100, Y: 120})
	check("after the window moves", top, apple.Rect(170, 520-50-60-32, 180, 32))
}
