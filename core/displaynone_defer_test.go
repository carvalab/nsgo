package core

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestDisplayNoneSubtreeDefersNativeViewCreation(t *testing.T) {
	var active *Signal[int]
	var hiddenText *Signal[string]
	var hiddenInput *Signal[string]
	var hiddenSel *Signal[TextRange]
	panelRef := &Ref{}
	scrollRef := &Ref{}
	inputRef := &Ref{}

	h := newHost(t, Size{Width: 320, Height: 480}, func(cx *Scope) Node {
		active = NewSignal(cx, 0)
		hiddenText = NewSignal(cx, "initial")
		hiddenInput = NewSignal(cx, "draft-0")
		hiddenSel = NewSignal(cx, TextRange{Start: 0, End: 5})

		panels := make([]Node, 8)
		for i := range panels {
			idx := i
			children := []Node{
				Text{TestID: fmt.Sprintf("title-%d", idx), Content: fmt.Sprintf("Tab %d", idx)},
			}
			if idx == 3 {
				rows := make([]Node, 10)
				for r := range rows {
					rows[r] = View{TestID: fmt.Sprintf("p3-row-%d", r), Style: Style{Height: Pt(30)}}
				}
				children = append(children,
					Text{TestID: "p3-text", ContentFunc: hiddenText.Get},
					Input{TestID: "p3-input", Ref: inputRef, Value: hiddenInput.Get, SelectedRange: hiddenSel.Get},
					Scroll{TestID: "p3-scroll", Ref: scrollRef, ContentOffset: Point{Y: 90}, Style: Style{Height: Pt(120)}, Children: rows},
					Canvas{TestID: "p3-canvas", Style: Style{Width: Pt(40), Height: Pt(20)}, Draw: func(d *Drawing, s Size) {
						d.FillRect(0, 0, float32(s.Width), float32(s.Height))
					}},
					Overlay{TestID: "p3-overlay", Style: Style{Width: Pt(50), Height: Pt(20)}, Children: []Node{
						Text{TestID: "p3-overlay-text", Content: "over"},
					}},
					Modal{TestID: "p3-modal", Children: []Node{
						View{TestID: "p3-modal-body", Style: Style{Width: Pt(20), Height: Pt(20)}},
					}},
				)
			} else {
				for j := range 20 {
					children = append(children, View{
						TestID: fmt.Sprintf("p%d-item-%d", idx, j),
						Style:  Style{Height: Pt(10)},
						Children: []Node{
							Text{Content: fmt.Sprintf("panel %d item %d", idx, j)},
						},
					})
				}
			}
			v := View{
				TestID: fmt.Sprintf("panel-%d", idx),
				StyleFunc: func() Style {
					if active.Get() != idx {
						return Style{Display: DisplayNone}
					}
					return Style{FlexGrow: 1}
				},
				Children: children,
			}
			if idx == 3 {
				v.Ref = panelRef
			}
			panels[idx] = v
		}
		return View{TestID: "root", Style: Style{FlexGrow: 1}, Children: panels}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commit := func() *driver.MountBatch {
		t.Helper()
		b := h.commit()
		commandViews(t, made, b)
		return b
	}

	b1 := commit()
	if h.tree.Pacing() {
		t.Fatal("hidden DisplayNone panels triggered view pacing")
	}
	if !h.find("panel-0").created || !h.find("p0-item-19").created {
		t.Fatal("active panel 0 was not created on initial commit")
	}
	for i := 1; i < 8; i++ {
		p := h.find(fmt.Sprintf("panel-%d", i))
		if p.created {
			t.Fatalf("inactive DisplayNone panel %d was created on initial commit", i)
		}
		if made[p.id] {
			t.Fatalf("inactive DisplayNone panel %d emitted ItemCreate", i)
		}
	}
	for _, id := range []string{"p3-text", "p3-input", "p3-scroll", "p3-row-0", "p3-canvas", "p3-overlay", "p3-overlay-text", "p3-modal", "p3-modal-body"} {
		if h.find(id).created {
			t.Fatalf("hidden descendant %q was created before first display", id)
		}
	}
	// Go-side nodes and refs remain mounted and inspectable while hidden.
	if f, ok := panelRef.Frame(); !ok || f != (Bounds{}) {
		t.Fatalf("hidden panelRef.Frame() = (%v, %v), want (empty, true)", f, ok)
	}
	if got := h.find("p3-scroll").scroll.Issued(); got != 0 {
		t.Fatalf("deferred hidden scroll issued = %d, want 0", got)
	}
	if k := kinds(b1); k[driver.ItemScrollTo] != 0 || k[driver.ItemSelection] != 0 || k[driver.ItemCanvas] != 0 {
		t.Fatalf("hidden panel emitted items while DisplayNone: %v", k)
	}

	// Reactive updates inside a DisplayNone subtree update Go state without creating native views.
	hiddenText.Set("updated-while-hidden")
	hiddenInput.Set("draft-1")
	hiddenSel.Set(TextRange{Start: 2, End: 7})
	b2 := commit()
	if created(b2) != 0 {
		t.Fatalf("reactive updates in hidden panel created %d views, want 0", created(b2))
	}
	if h.find("p3-text").text.content != "updated-while-hidden" || h.find("p3-input").input.value != "draft-1" {
		t.Fatal("reactive updates in hidden panel did not update Go-side state")
	}
	if h.find("panel-3").created {
		t.Fatal("panel-3 was created during hidden reactive update")
	}

	// Reveal panel 3 for the first time: its subtree and deferred commands emit cleanly.
	active.Set(3)
	b3 := commit()
	for _, id := range []string{"panel-3", "p3-text", "p3-input", "p3-scroll", "p3-row-0", "p3-canvas", "p3-overlay", "p3-overlay-text", "p3-modal", "p3-modal-body"} {
		if !h.find(id).created {
			t.Fatalf("revealed node %q was not created", id)
		}
	}
	// Other inactive panels remain deferred.
	for _, idx := range []int{1, 2, 4, 5, 6, 7} {
		if h.find(fmt.Sprintf("panel-%d", idx)).created {
			t.Fatalf("still-hidden panel %d was unexpectedly created", idx)
		}
	}
	// Panel 0 was already created, so hiding it keeps it created and sets Hidden=true.
	if !h.find("panel-0").created || !h.find("panel-0").sent.viewStyle.Hidden {
		t.Fatal("previously visible panel 0 did not stay created and hide")
	}
	var gotText, gotInput string
	var gotScroll Point
	var gotSel TextRange
	var gotCanvas bool
	for _, it := range b3.Items {
		switch {
		case it.Kind == driver.ItemText && it.ID == h.find("p3-text").id:
			gotText = it.Text.Text
		case it.Kind == driver.ItemInputValue && it.ID == h.find("p3-input").id:
			gotInput = it.Value
		case it.Kind == driver.ItemScrollTo && it.ID == h.find("p3-scroll").id:
			gotScroll = it.Point
		case it.Kind == driver.ItemSelection && it.ID == h.find("p3-input").id:
			gotSel = it.Selection
		case it.Kind == driver.ItemCanvas && it.ID == h.find("p3-canvas").id:
			gotCanvas = true
		}
	}
	if gotText != "updated-while-hidden" {
		t.Fatalf("revealed text = %q, want updated-while-hidden", gotText)
	}
	if gotInput != "draft-1" {
		t.Fatalf("revealed input = %q, want draft-1", gotInput)
	}
	if gotScroll != (Point{Y: 90}) {
		t.Fatalf("revealed scroll offset = %v, want {0 90}", gotScroll)
	}
	if gotSel != (TextRange{Start: 2, End: 7}) {
		t.Fatalf("revealed selection = %+v, want {2 7}", gotSel)
	}
	if !gotCanvas {
		t.Fatal("revealed canvas did not emit its drawing")
	}
	// Panel 3 was inserted into root's native children alongside panel 0 in order.
	root := h.find("root")
	wantKids := []*node{h.find("panel-0"), h.find("panel-3")}
	if !slices.Equal(root.sent.children, wantKids) {
		t.Fatalf("root sent children = %v, want [panel-0 panel-3]", root.sent.children)
	}
	// Follow-up commit emits nothing.
	if b := h.tree.Commit(); b != nil {
		t.Fatalf("steady state after reveal emitted %d items", len(b.Items))
	}
}

func TestDisplayNoneRevealRespectsScrollViewPacing(t *testing.T) {
	var open *Signal[bool]
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		open = NewSignal(cx, false)
		rows := make([]Node, 20)
		for i := range rows {
			cells := make([]Node, 30)
			for j := range cells {
				cells[j] = View{Style: Style{Height: Pt(1)}, TestID: "cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)}
			}
			if i == 0 {
				cells = append(cells, View{
					TestID: "nested-hidden",
					Style:  Style{Display: DisplayNone},
					Children: []Node{
						Text{TestID: "nested-hidden-text", Content: "still hidden"},
					},
				})
			}
			rows[i] = View{Style: Style{Height: Pt(50), FlexShrink: NoShrink}, TestID: "row " + strconv.Itoa(i), Children: cells}
		}
		return View{Style: Style{FlexGrow: 1}, Children: []Node{
			View{
				TestID: "panel",
				StyleFunc: func() Style {
					if !open.Get() {
						return Style{Display: DisplayNone}
					}
					return Style{FlexGrow: 1}
				},
				Children: []Node{
					Scroll{Style: Style{Height: Pt(300)}, Children: rows},
				},
			},
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	b1 := h.commit()
	commandViews(t, made, b1)
	if h.find("panel").created || h.tree.Pacing() {
		t.Fatalf("hidden scroll panel created=%v pacing=%v, want false/false", h.find("panel").created, h.tree.Pacing())
	}

	open.Set(true)
	b2 := h.commit()
	commandViews(t, made, b2)
	for i := range 6 {
		for j := range 30 {
			if !h.find("cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)).created {
				t.Fatalf("in-viewport cell %d %d was not created on reveal", i, j)
			}
		}
	}
	if h.find("cell 19 29").created || !h.tree.Pacing() {
		t.Fatal("off-viewport cells in revealed scroll did not pace")
	}
	if h.find("nested-hidden").created || h.find("nested-hidden-text").created {
		t.Fatal("nested DisplayNone view inside revealed panel was eagerly created")
	}

	for h.tree.Pacing() {
		h.frame()
		b := h.commit()
		commandViews(t, made, b)
		if n := created(b); n > paceViews {
			t.Fatalf("paced frame after reveal created %d views, want <= %d", n, paceViews)
		}
	}
	if !h.find("cell 11 29").created {
		t.Fatal("paced overscan cell was not created after pacing completed")
	}
	if h.find("cell 19 29").created {
		t.Fatal("a cell far out of sight was created")
	}
	if h.find("nested-hidden").created || h.find("nested-hidden-text").created {
		t.Fatal("nested DisplayNone view was created during scroll pacing")
	}
}

func TestHidingPacingScrollStopsPacingAndResumesWhenShown(t *testing.T) {
	var open *Signal[bool]
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		open = NewSignal(cx, true)
		rows := make([]Node, 20)
		for i := range rows {
			cells := make([]Node, 30)
			for j := range cells {
				cells[j] = View{Style: Style{Height: Pt(1)}, TestID: "cell " + strconv.Itoa(i) + " " + strconv.Itoa(j)}
			}
			rows[i] = View{Style: Style{Height: Pt(50), FlexShrink: NoShrink}, TestID: "row " + strconv.Itoa(i), Children: cells}
		}
		return View{
			TestID: "panel",
			StyleFunc: func() Style {
				if !open.Get() {
					return Style{Display: DisplayNone}
				}
				return Style{FlexGrow: 1}
			},
			Children: []Node{
				Scroll{Style: Style{Height: Pt(300)}, Children: rows},
			},
		}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commandViews(t, made, h.commit())
	if !h.tree.Pacing() || h.find("cell 19 29").created {
		t.Fatal("expected active scroll to be pacing off-viewport cells")
	}

	// Hiding the panel stops pacing immediately without creating remaining off-viewport cells.
	open.Set(false)
	bHide := h.commit()
	commandViews(t, made, bHide)
	if h.tree.Pacing() {
		t.Fatal("hiding a pacing scroll panel did not stop pacing")
	}
	if len(h.tree.waiting) != 0 {
		t.Fatalf("hiding left %d nodes in waiting queue", len(h.tree.waiting))
	}
	if created(bHide) != 0 {
		t.Fatalf("hiding created %d views, want 0", created(bHide))
	}

	// Showing it again resumes pacing and makes the views near the viewport.
	open.Set(true)
	commandViews(t, made, h.commit())
	if !h.tree.Pacing() {
		t.Fatal("re-showing scroll panel did not resume pacing for uncreated off-viewport rows")
	}
	for h.tree.Pacing() {
		h.frame()
		commandViews(t, made, h.commit())
	}
	if !h.find("cell 11 29").created {
		t.Fatal("overscan cell was not created after resuming pacing")
	}
	if h.find("cell 19 29").created {
		t.Fatal("far cell was created after resuming pacing")
	}
}

func TestDisplayNoneRefCommandsAndFocusInvariants(t *testing.T) {
	var open *Signal[bool]
	inputRef, viewRef, scrollRef := &Ref{}, &Ref{}, &Ref{}
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		open = NewSignal(cx, false)
		return View{Style: Style{FlexGrow: 1}, Children: []Node{
			View{TestID: "visible-btn", Focusable: func() bool { return true }, Style: Style{Height: Pt(30)}},
			View{
				TestID: "hidden-panel",
				StyleFunc: func() Style {
					if !open.Get() {
						return Style{Display: DisplayNone}
					}
					return Style{FlexGrow: 1}
				},
				Children: []Node{
					View{TestID: "hidden-btn", Ref: viewRef, Focusable: func() bool { return true }, Style: Style{Height: Pt(30)}},
					Input{TestID: "hidden-input", Ref: inputRef, Style: Style{Height: Pt(30)}},
					Scroll{TestID: "hidden-scroll", Ref: scrollRef, MaxZoomScale: 4, Style: Style{Height: Pt(80)}, Children: []Node{
						View{Style: Style{Height: Pt(400)}},
					}},
				},
			},
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commandViews(t, made, h.commit())

	// Imperative focus/scroll/zoom/selection commands while DisplayNone must not create hidden views or emit invalid IDs.
	inputRef.Focus()
	inputRef.Blur()
	inputRef.SetAccessibilityFocus()
	viewRef.Focus()
	inputRef.SetSelection(1, 4)
	scrollRef.ScrollTo(Point{Y: 150}, false)
	scrollRef.ZoomTo(2, nil, false)
	bHidden := h.commit()
	commandViews(t, made, bHidden)
	if created(bHidden) != 0 || refCommands(bHidden) != 0 {
		t.Fatalf("commands on DisplayNone subtree created %d views and sent %d ref commands", created(bHidden), refCommands(bHidden))
	}
	if sc := scrollRef.n.scroll; sc.Issued() != 0 || sc.PendingLen() != 0 {
		t.Fatalf("deferred scroll left issued=%d pending=%d", sc.Issued(), sc.PendingLen())
	}

	// MoveFocus skips DisplayNone stops.
	if !MoveFocus(h.root, FocusDirNext, true) {
		t.Fatal("MoveFocus did not focus visible button")
	}
	commandViews(t, made, h.commit())
	if MoveFocus(h.root, FocusDirNext, true) {
		t.Fatal("MoveFocus moved onto a DisplayNone stop")
	}

	// Revealing the panel and focusing inputRef in the same turn creates the view and delivers focus.
	open.Set(true)
	inputRef.Focus()
	bShow := h.commit()
	commandViews(t, made, bShow)
	if !inputRef.n.created || !scrollRef.n.created {
		t.Fatal("revealed panel views were not created")
	}
	var focused, scrolled, zoomed, selected bool
	for _, it := range bShow.Items {
		switch {
		case it.Kind == driver.ItemFocus && it.ID == inputRef.n.id:
			focused = true
		case it.Kind == driver.ItemScrollTo && it.ID == scrollRef.n.id && it.Point == (Point{Y: 150}):
			scrolled = true
		case it.Kind == driver.ItemZoomTo && it.ID == scrollRef.n.id && it.Zoom().Scale == 2:
			zoomed = true
		case it.Kind == driver.ItemSelection && it.ID == inputRef.n.id && it.Selection == (TextRange{Start: 1, End: 4}):
			selected = true
		}
	}
	if !focused || !scrolled || !zoomed || !selected {
		t.Fatalf("reveal commands: focused=%v scrolled=%v zoomed=%v selected=%v", focused, scrolled, zoomed, selected)
	}
}

func TestDisplayNoneUnmountBeforeFirstShowEmitsNoDeletes(t *testing.T) {
	var mounted *Signal[bool]
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		mounted = NewSignal(cx, true)
		return Show{When: mounted.Get, Then: func(*Scope) Node {
			return View{
				TestID: "panel",
				Style:  Style{Display: DisplayNone},
				Children: []Node{
					Text{Content: "never shown"},
					Scroll{ContentOffset: Point{Y: 40}, Children: []Node{View{Style: Style{Height: Pt(200)}}}},
					Overlay{Children: []Node{Text{Content: "overlay"}}},
					Modal{Children: []Node{Text{Content: "modal"}}},
				},
			}
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	b1 := h.commit()
	commandViews(t, made, b1)
	if created(b1) != 1 {
		t.Fatalf("initial commit created %d views, want 1 (root only)", created(b1))
	}

	mounted.Set(false)
	b2 := h.commit()
	commandViews(t, made, b2)
	if k := kinds(b2); k[driver.ItemDelete] != 0 || k[driver.ItemRemove] != 0 {
		t.Fatalf("unmounting never-created DisplayNone subtree emitted deletes/removes: %v", k)
	}
}

func TestDisplayNoneRemountPreservesDeferredAndRestoresOnShow(t *testing.T) {
	var open *Signal[bool]
	scrollRef := &Ref{}
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		open = NewSignal(cx, false)
		return View{Children: []Node{
			Text{TestID: "shown", Content: "visible"},
			View{
				TestID: "hidden",
				StyleFunc: func() Style {
					if !open.Get() {
						return Style{Display: DisplayNone}
					}
					return Style{}
				},
				Children: []Node{
					Scroll{TestID: "scroll", Ref: scrollRef, ContentOffset: Point{Y: 80}, Style: Style{Height: Pt(60)}, Children: []Node{
						View{Style: Style{Height: Pt(300)}},
					}},
				},
			},
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commandViews(t, made, h.commit())
	if h.find("hidden").created {
		t.Fatal("hidden panel created before remount")
	}

	h.tree.Remount()
	remountMade := map[NodeID]bool{}
	bRemount := h.commit()
	commandViews(t, remountMade, bRemount)
	if h.find("hidden").created || h.find("scroll").created {
		t.Fatal("Remount created deferred DisplayNone views")
	}
	if !h.find("shown").created {
		t.Fatal("Remount did not recreate visible view")
	}

	open.Set(true)
	bShow := h.commit()
	commandViews(t, remountMade, bShow)
	if !h.find("hidden").created || !h.find("scroll").created {
		t.Fatal("hidden panel was not created when shown after Remount")
	}
	foundScroll := false
	for _, it := range bShow.Items {
		if it.Kind == driver.ItemScrollTo && it.ID == scrollRef.n.id && it.Point == (Point{Y: 80}) {
			foundScroll = true
		}
	}
	if !foundScroll {
		t.Fatal("scroll offset was not restored when shown after Remount")
	}
}

func TestDisplayNoneSetViewPacingOffCreatesDeferredViews(t *testing.T) {
	h := newHost(t, Size{Width: 200, Height: 200}, func(*Scope) Node {
		return View{Children: []Node{
			View{TestID: "hidden", Style: Style{Display: DisplayNone}, Children: []Node{
				Text{TestID: "leaf", Content: "deferred"},
			}},
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commandViews(t, made, h.commit())
	if h.find("hidden").created || h.find("leaf").created {
		t.Fatal("DisplayNone views were created with pacing on")
	}

	h.tree.SetViewPacing(false)
	commandViews(t, made, h.commit())
	if !h.find("hidden").created || !h.find("leaf").created {
		t.Fatal("SetViewPacing(false) did not create deferred DisplayNone views")
	}
}

func TestDisplayNoneDynamicChildrenAndHoistedInsideBoundary(t *testing.T) {
	var open, extra *Signal[bool]
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		open = NewSignal(cx, false)
		extra = NewSignal(cx, false)
		// Fixed-size relayout boundary holding a DisplayNone subtree with hoisted Overlay and Modal.
		return View{Style: Style{Width: Pt(200), Height: Pt(200), FlexShrink: NoShrink}, Children: []Node{
			View{
				TestID: "panel",
				StyleFunc: func() Style {
					if !open.Get() {
						return Style{Display: DisplayNone}
					}
					return Style{FlexGrow: 1}
				},
				Children: []Node{
					Text{TestID: "first", Content: "first"},
					Show{When: extra.Get, Then: func(*Scope) Node {
						return Text{TestID: "dynamic", Content: "added while hidden"}
					}},
					Overlay{TestID: "ov", Style: Style{Width: Pt(40), Height: Pt(20)}, Children: []Node{
						Text{TestID: "ov-text", Content: "ov"},
					}},
					Modal{TestID: "md", Children: []Node{
						Text{TestID: "md-text", Content: "md"},
					}},
				},
			},
		}}
	})
	defer h.root.Dispose()

	made := map[NodeID]bool{}
	commandViews(t, made, h.commit())
	if h.find("panel").created || h.find("ov").created || h.find("md").created {
		t.Fatal("hidden panel or hoisted descendants created inside boundary")
	}

	// Mount a dynamic child while the panel is still DisplayNone.
	extra.Set(true)
	bDyn := h.commit()
	commandViews(t, made, bDyn)
	if created(bDyn) != 0 || h.find("dynamic").created {
		t.Fatal("dynamic child added to DisplayNone panel was eagerly created")
	}

	// Reveal the panel inside the relayout boundary: children, overlay, and modal all appear cleanly.
	open.Set(true)
	commandViews(t, made, h.commit())
	for _, id := range []string{"panel", "first", "dynamic", "ov", "ov-text", "md", "md-text"} {
		if !h.find(id).created || h.find(id).hidden {
			t.Fatalf("node %q: created=%v hidden=%v, want true/false", id, h.find(id).created, h.find(id).hidden)
		}
	}

	// Hide panel (now already created), add another dynamic toggle, and re-show.
	open.Set(false)
	extra.Set(false)
	commandViews(t, made, h.commit())
	extra.Set(true)
	bHiddenAdd := h.commit()
	commandViews(t, made, bHiddenAdd)
	if created(bHiddenAdd) != 0 || h.find("dynamic").created {
		t.Fatal("new child added to already-created DisplayNone panel was eagerly created")
	}
	open.Set(true)
	commandViews(t, made, h.commit())
	if !h.find("dynamic").created {
		t.Fatal("new child in re-shown panel was not created")
	}
}
