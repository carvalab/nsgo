package core

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ids returns the test IDs of the native children n last sent, in order.
func (h *host) ids(n *node) []string {
	var out []string
	for _, c := range n.sent.children {
		out = append(out, c.props.TestID)
	}
	return out
}

// has reports whether a node with testID is in the tree's table.
func (h *host) has(testID string) bool {
	for _, n := range h.tree.nodes {
		if n != nil && !n.deleted && n.props.TestID == testID {
			return true
		}
	}
	return false
}

func TestElementsBuiltOneChangeAtATime(t *testing.T) {
	var box, a, b *Element
	var branch *Scope
	h := newHost(t, Size{Width: 100, Height: 100}, func(cx *Scope) Node {
		root := NewElement(cx, nil)
		box = NewElement(cx, View{TestID: "box"})
		a = NewElement(cx, View{TestID: "a", Style: Style{Height: Pt(10)}})
		branch = cx.Child()
		branch.Run(func() { b = NewElement(cx, Text{TestID: "b", Content: "hi"}) })
		root.Insert(box, nil)
		box.Insert(a, nil)
		box.Insert(b, a)
		return root
	})
	h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"b", "a"}) {
		t.Fatalf("children %q, want b before a", got)
	}
	// Moved and set again, the text keeps its view.
	id := h.find("b").id
	box.Insert(b, nil)
	b.Set(Text{TestID: "b", Content: "bye"})
	batch := h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("children %q after the move, want a before b", got)
	}
	if n := h.find("b"); n.id != id || n.text.content != "bye" {
		t.Errorf("the text is view %d with %q, want view %d with bye", n.id, n.text.content, id)
	}
	for _, it := range batch.Items {
		if it.Kind == driver.ItemCreate || it.Kind == driver.ItemDelete {
			t.Errorf("the move sent %v", it.Kind)
		}
	}
	// Taken out, it stays until its owner goes.
	box.Remove(b)
	h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("children %q after the removal, want a", got)
	}
	if !h.has("b") {
		t.Fatal("a removed element is gone before its owner")
	}
	box.Insert(b, nil)
	h.commit()
	branch.Dispose()
	h.commit()
	if h.has("b") || !slices.Equal(h.ids(h.find("box")), []string{"a"}) {
		t.Errorf("the element outlived its owner: children %q", h.ids(h.find("box")))
	}
}

func TestAnElementMountedByGoLeavesWithItsRegion(t *testing.T) {
	var shown *Signal[bool]
	var el *Element
	h := newHost(t, Size{Width: 100, Height: 100}, func(cx *Scope) Node {
		shown = NewSignal(cx, true)
		el = NewElement(cx, View{TestID: "el"})
		return View{TestID: "box", Children: []Node{Show{When: shown.Get, Then: func(*Scope) Node { return el }}}}
	})
	h.commit()
	id := h.find("el").id
	shown.Set(false)
	h.commit()
	if got := h.ids(h.find("box")); len(got) != 0 || !h.has("el") {
		t.Fatalf("hidden, the box shows %q and the element is kept: %v", got, h.has("el"))
	}
	shown.Set(true)
	h.commit()
	if n := h.find("el"); n.id != id {
		t.Errorf("shown again, the element is not the same view")
	}
}

func TestElementInputReadsConfigurationFunctionsOnEachSet(t *testing.T) {
	var element *Element
	var readonly *Signal[bool]
	var keyboard *Signal[KeyboardType]
	readonlyCalls, keyboardCalls := 0, 0
	props := func() Input {
		return Input{TestID: "element",
			ReadonlyFunc:     func() bool { readonlyCalls++; return readonly.Get() },
			KeyboardTypeFunc: func() KeyboardType { keyboardCalls++; return keyboard.Get() }}
	}
	h := newHost(t, Size{Width: 200, Height: 200}, func(cx *Scope) Node {
		readonly, keyboard = NewSignal(cx, true), NewSignal(cx, KeyboardNumber)
		element = NewElement(cx, props())
		return View{Children: []Node{element,
			Input{TestID: "mounted",
				ReadonlyFunc: readonly.Get, KeyboardTypeFunc: keyboard.Get},
		}}
	})
	check := func(batch *driver.MountBatch, wantReadonly bool, wantKeyboard KeyboardType) {
		t.Helper()
		configs := map[NodeID]*driver.InputConfig{}
		for _, item := range batch.Items {
			if item.Kind == driver.ItemInput {
				configs[item.ID] = item.Input()
			}
		}
		for _, name := range []string{"element", "mounted"} {
			config := configs[h.find(name).id]
			if config == nil || config.Readonly != wantReadonly || config.KeyboardType != wantKeyboard {
				t.Errorf("%s config = %+v, want readonly %v and keyboard %v", name, config, wantReadonly, wantKeyboard)
			}
		}
	}
	if len(h.errs) > 0 {
		t.Fatalf("mount: %v", h.errs)
	}
	check(h.commit(), true, KeyboardNumber)
	if readonlyCalls != 1 || keyboardCalls != 1 {
		t.Fatalf("NewElement called functions %d and %d times, want once each", readonlyCalls, keyboardCalls)
	}
	readonly.Set(false)
	keyboard.Set(KeyboardDefault)
	// Element functions are snapshots, not bindings: only a later Set picks up the new values, including false and the zero keyboard.
	if config := h.find("element").input.config; !config.Readonly || config.KeyboardType != KeyboardNumber {
		t.Fatal("the element changed without Set")
	}
	element.Set(props())
	check(h.commit(), false, KeyboardDefault)
	if readonlyCalls != 2 || keyboardCalls != 2 {
		t.Fatalf("Set called functions %d and %d times in total, want twice each", readonlyCalls, keyboardCalls)
	}
	// Removing the functions restores the static fields.
	element.Set(Input{TestID: "element", Readonly: true, KeyboardType: KeyboardEmail})
	h.commit()
	if config := h.find("element").input.config; !config.Readonly || config.KeyboardType != KeyboardEmail {
		t.Fatalf("static configuration after functions removed = %+v", config)
	}
}

// TestElementSetChildren reorders, adds and removes in one pass: a child that
// stays keeps its view, one left out leaves as Remove leaves it, and one
// given twice is placed once.
func TestElementSetChildren(t *testing.T) {
	var box, other, a, b, c, d *Element
	h := newHost(t, Size{Width: 100, Height: 100}, func(cx *Scope) Node {
		root := NewElement(cx, nil)
		box = NewElement(cx, View{TestID: "box"})
		other = NewElement(cx, View{TestID: "other"})
		a = NewElement(cx, View{TestID: "a", Style: Style{Height: Pt(10)}})
		b = NewElement(cx, View{TestID: "b", Style: Style{Height: Pt(10)}})
		c = NewElement(cx, View{TestID: "c", Style: Style{Height: Pt(10)}})
		d = NewElement(cx, View{TestID: "d", Style: Style{Height: Pt(10)}})
		root.Insert(box, nil)
		root.Insert(other, nil)
		box.SetChildren([]*Element{a, b})
		return root
	})
	h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("children %q, want a, b", got)
	}
	id := h.find("a").id
	box.SetChildren([]*Element{b, c, a, a})
	h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("children %q after the set, want b, c, a", got)
	}
	if n := h.find("a"); n.id != id {
		t.Errorf("a is view %d after the set, want view %d", n.id, id)
	}
	box.SetChildren([]*Element{a})
	h.commit()
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("children %q after the set, want a", got)
	}
	if !h.has("b") || !h.has("c") {
		t.Error("an element left out of the set is gone before its owner")
	}
	if h.find("b").parent != nil || h.find("c").parent != nil {
		t.Error("a child left out of the set still has a parent")
	}
	// A child of another box moves in, and leaves its old box empty.
	other.SetChildren([]*Element{d})
	h.commit()
	box.SetChildren([]*Element{a, d})
	h.commit()
	if got := h.ids(h.find("other")); len(got) != 0 {
		t.Errorf("the other box has children %q after its child moved out", got)
	}
	if got := h.ids(h.find("box")); !slices.Equal(got, []string{"a", "d"}) {
		t.Fatalf("children %q after the move, want a, d", got)
	}
}

// opBar draws a scroll view's bar as a view with a test ID.
type opBar struct{}

func (opBar) Scrollbar(*Scope, *Ref, bool) Node { return View{TestID: "opbar"} }

// TestElementSetChildrenKeepsCoreChildren checks that children core made in
// an element stay after SetChildren: a scroll view's bar host last, and a
// view's tooltip content in place.
func TestElementSetChildrenKeepsCoreChildren(t *testing.T) {
	var box, sc, a, b, x, y, z *Element
	h := newHost(t, Size{Width: 200, Height: 300}, func(cx *Scope) Node {
		root := NewElement(cx, nil)
		box = NewElement(cx, View{TestID: "box", Tooltip: Text{Content: "tip"}, Style: Style{Height: Pt(80), Width: Pt(100)}})
		sc = NewElement(cx, Scroll{TestID: "sc", Bar: opBar{}, Style: Style{Height: Pt(100), Width: Pt(100)}})
		a = NewElement(cx, View{TestID: "a", Style: Style{Height: Pt(20)}})
		b = NewElement(cx, View{TestID: "b", Style: Style{Height: Pt(20)}})
		x = NewElement(cx, View{TestID: "x", Style: Style{Height: Pt(20)}})
		y = NewElement(cx, View{TestID: "y", Style: Style{Height: Pt(20)}})
		z = NewElement(cx, View{TestID: "z", Style: Style{Height: Pt(20)}})
		root.Insert(box, nil)
		root.Insert(sc, nil)
		box.SetChildren([]*Element{a, b})
		sc.SetChildren([]*Element{x, y})
		return root
	})
	h.commit()
	boxNode := h.find("box")
	if boxNode.tip == nil || boxNode.tip.content == nil || boxNode.tip.content.parent != boxNode {
		t.Fatal("the tooltip content left the view")
	}
	if got := h.ids(boxNode); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("view children %q, want a, b", got)
	}
	scNode := h.find("sc")
	if scNode.scroll.barHost == nil {
		t.Fatal("no scroll bar host")
	}
	if last := scNode.children[len(scNode.children)-1]; last != scNode.scroll.barHost {
		t.Error("the scroll bar host is not last")
	}
	sc.SetChildren([]*Element{y, x})
	h.commit()
	if last := scNode.children[len(scNode.children)-1]; last != scNode.scroll.barHost {
		t.Error("the scroll bar host is not last after the reorder")
	}
	if got := h.ids(scNode); !slices.Equal(got, []string{"y", "x", ""}) {
		t.Errorf("scroll children %q after the reorder, want y, x and the bar host", got)
	}
	box.SetChildren([]*Element{b, a})
	h.commit()
	if boxNode.tip.content.parent != boxNode {
		t.Error("the tooltip content left the view after the reorder")
	}
	if got := h.ids(boxNode); !slices.Equal(got, []string{"b", "a"}) {
		t.Errorf("view children %q after the reorder, want b, a", got)
	}
	// A duplicate leaves spare room in the list, which must not shift the
	// new child out from under the core child placed before it.
	box.SetChildren([]*Element{a, a, z})
	h.commit()
	if z.n.parent != boxNode {
		t.Error("a new child after a duplicate has no parent")
	}
	if got := h.ids(boxNode); !slices.Equal(got, []string{"a", "z"}) {
		t.Errorf("view children %q after a duplicate, want a, z", got)
	}
}
