//go:build windows

package windows

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func detachTestWindow() *window {
	return &window{animator: driver.NewAnimator(func(driver.Event) {}), drops: map[*view]bool{}, hosts: map[*component]bool{}}
}

func mountChildren(t *testing.T, w *window, n int) []driver.NodeID {
	t.Helper()
	items := []driver.MountItem{{Kind: driver.ItemCreate, ID: 1, View: driver.KindView}}
	ids := make([]driver.NodeID, 0, n)
	for i := range n {
		id := driver.NodeID(i + 2)
		ids = append(ids, id)
		items = append(items,
			driver.MountItem{Kind: driver.ItemCreate, ID: id, View: driver.KindView},
			driver.MountItem{Kind: driver.ItemInsert, ID: id, Parent: 1},
		)
	}
	w.apply(&driver.MountBatch{Root: 1, Items: items})
	return ids
}

func TestBulkRemoveAndDeletePreserveRemainingChildrenOrder(t *testing.T) {
	w := detachTestWindow()
	ids := mountChildren(t, w, 40)
	var items []driver.MountItem
	for i, id := range ids {
		if i%2 == 0 {
			items = append(items,
				driver.MountItem{Kind: driver.ItemRemove, ID: id},
				driver.MountItem{Kind: driver.ItemDelete, ID: id},
			)
		}
	}
	before := detachScans
	w.apply(&driver.MountBatch{Root: 1, Items: items})
	if got := detachScans - before; got != 40 {
		t.Fatalf("detach scanned %d children, want 40 in one pass", got)
	}
	root := w.views[1]
	var want []driver.NodeID
	for i, id := range ids {
		if i%2 != 0 {
			want = append(want, id)
		}
	}
	if len(root.children) != len(want) {
		t.Fatalf("root keeps %d children, want %d", len(root.children), len(want))
	}
	for i, c := range root.children {
		if c.id != want[i] || c.parent != root {
			t.Fatalf("child %d = %d (parent %v), want %d", i, c.id, c.parent, want[i])
		}
	}
	for i, id := range ids {
		if i%2 == 0 {
			if w.views[id] != nil {
				t.Fatalf("deleted view %d remains", id)
			}
		} else if w.views[id] == nil {
			t.Fatalf("kept view %d is gone", id)
		}
	}
}

func TestBulkDetachFlushesBeforeReinsert(t *testing.T) {
	w := detachTestWindow()
	var create []driver.MountItem
	for _, id := range []driver.NodeID{1, 2, 3, 4, 5} {
		create = append(create, driver.MountItem{Kind: driver.ItemCreate, ID: id, View: driver.KindView})
		if id != 1 {
			create = append(create, driver.MountItem{Kind: driver.ItemInsert, ID: id, Parent: 1})
		}
	}
	w.apply(&driver.MountBatch{Root: 1, Items: create})
	w.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemRemove, ID: 3},
		{Kind: driver.ItemInsert, ID: 3, Parent: 1, Before: 5},
		{Kind: driver.ItemRemove, ID: 2},
		{Kind: driver.ItemDelete, ID: 4},
	}})
	root := w.views[1]
	want := []driver.NodeID{3, 5}
	if len(root.children) != len(want) {
		t.Fatalf("root keeps %d children, want %v", len(root.children), want)
	}
	for i, c := range root.children {
		if c.id != want[i] || c.parent != root {
			t.Fatalf("child %d = %d (parent %v), want %d", i, c.id, c.parent, want[i])
		}
	}
}

func TestDeleteAnimationFlushesPendingRemovals(t *testing.T) {
	w := detachTestWindow()
	frame := func(id driver.NodeID, x driver.Points) driver.MountItem {
		return driver.MountItem{Kind: driver.ItemFrame, ID: id, Frame: driver.Bounds{Origin: driver.Point{X: x},
			Size: driver.Size{Width: 100, Height: 50}}}
	}
	w.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView}, frame(1, 0),
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 3, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 4, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1}, frame(2, 0),
		{Kind: driver.ItemInsert, ID: 3, Parent: 1}, frame(3, 100),
		{Kind: driver.ItemInsert, ID: 4, Parent: 1}, frame(4, 200),
	}})
	root := w.views[1]
	going := w.views[3]
	tr := &driver.LayoutTransition{Duration: time.Second}
	w.apply(&driver.MountBatch{Root: 1, LayoutAnimation: &driver.LayoutAnimation{Update: tr, Delete: tr, Create: tr},
		Items: []driver.MountItem{
			{Kind: driver.ItemRemove, ID: 2},
			{Kind: driver.ItemDelete, ID: 3},
		}})
	if len(root.leaving) != 1 || root.leaving[0].v != going || root.leaving[0].at != 0 {
		t.Fatalf("root keeps %d leaving views, want view 3 at 0", len(root.leaving))
	}
	if len(root.children) != 1 || root.children[0].id != 4 {
		t.Fatalf("root keeps children %v, want [4]", root.children)
	}
}

func TestBulkDetachScansChildrenOncePerParent(t *testing.T) {
	count := func(n int) int {
		w := detachTestWindow()
		ids := mountChildren(t, w, n)
		items := make([]driver.MountItem, 0, 2*len(ids))
		for _, id := range ids {
			items = append(items,
				driver.MountItem{Kind: driver.ItemRemove, ID: id},
				driver.MountItem{Kind: driver.ItemDelete, ID: id},
			)
		}
		before := detachScans
		w.apply(&driver.MountBatch{Root: 1, Items: items})
		if got := len(w.views[1].children); got != 0 {
			t.Fatalf("root keeps %d children after unmounting %d", got, n)
		}
		return detachScans - before
	}
	small, large := count(100), count(400)
	if small != 100 || large != 400 || large != 4*small {
		t.Fatalf("detach scans: %d for 100 children, %d for 400; want one pass each", small, large)
	}
}
