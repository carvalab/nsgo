package tui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func bulkFixture(n int) (*tree, []driver.NodeID) {
	tr := newTree(nil)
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
	tr.apply(&driver.MountBatch{Root: 1, Items: items})
	return tr, ids
}

func TestBulkDetachPreservesRemainingChildrenOrder(t *testing.T) {
	tr, ids := bulkFixture(40)
	var items []driver.MountItem
	for i, id := range ids {
		if i%2 == 0 {
			items = append(items,
				driver.MountItem{Kind: driver.ItemRemove, ID: id},
				driver.MountItem{Kind: driver.ItemDelete, ID: id},
			)
		}
	}
	tr.apply(&driver.MountBatch{Root: 1, Items: items})
	var want []driver.NodeID
	for i, id := range ids {
		if i%2 != 0 {
			want = append(want, id)
		}
	}
	root := tr.views[1]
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
			if tr.views[id] != nil {
				t.Fatalf("deleted view %d remains", id)
			}
		} else if tr.views[id] == nil {
			t.Fatalf("kept view %d is gone", id)
		}
	}
}

func TestBulkDetachScansChildrenOncePerParent(t *testing.T) {
	count := func(n int) int {
		tr, ids := bulkFixture(n)
		items := make([]driver.MountItem, 0, 2*len(ids))
		for _, id := range ids {
			items = append(items,
				driver.MountItem{Kind: driver.ItemRemove, ID: id},
				driver.MountItem{Kind: driver.ItemDelete, ID: id},
			)
		}
		before := detachScans
		tr.apply(&driver.MountBatch{Root: 1, Items: items})
		if got := len(tr.views[1].children); got != 0 {
			t.Fatalf("root keeps %d children after unmounting %d", got, n)
		}
		return detachScans - before
	}
	small, large := count(100), count(400)
	if small != 100 || large != 400 || large != 4*small {
		t.Fatalf("detach scans: %d for 100 children, %d for 400; want one pass each", small, large)
	}
}
