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

func TestBulkDetachFlushesBeforeReinsert(t *testing.T) {
	tr := newTree(nil)
	var create []driver.MountItem
	for _, id := range []driver.NodeID{1, 2, 3, 4, 5} {
		create = append(create, driver.MountItem{Kind: driver.ItemCreate, ID: id, View: driver.KindView})
		if id != 1 {
			create = append(create, driver.MountItem{Kind: driver.ItemInsert, ID: id, Parent: 1})
		}
	}
	tr.apply(&driver.MountBatch{Root: 1, Items: create})
	tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemRemove, ID: 3},
		{Kind: driver.ItemInsert, ID: 3, Parent: 1, Before: 5},
		{Kind: driver.ItemRemove, ID: 2},
		{Kind: driver.ItemDelete, ID: 4},
	}})
	root := tr.views[1]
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

func TestBulkDetachAcrossParents(t *testing.T) {
	tr := newTree(nil)
	items := []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 2, Parent: 1},
		{Kind: driver.ItemCreate, ID: 3, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 3, Parent: 1},
		{Kind: driver.ItemCreate, ID: 4, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 4, Parent: 2},
		{Kind: driver.ItemCreate, ID: 5, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 5, Parent: 2},
		{Kind: driver.ItemCreate, ID: 10, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 10, Parent: 2},
		{Kind: driver.ItemCreate, ID: 6, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 6, Parent: 3},
		{Kind: driver.ItemCreate, ID: 7, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 7, Parent: 3},
		{Kind: driver.ItemCreate, ID: 11, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 11, Parent: 3},
	}
	tr.apply(&driver.MountBatch{Root: 1, Items: items})
	tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemRemove, ID: 4},
		{Kind: driver.ItemRemove, ID: 6},
		{Kind: driver.ItemDelete, ID: 10},
		{Kind: driver.ItemDelete, ID: 11},
	}})
	for _, c := range []struct {
		parent driver.NodeID
		want   []driver.NodeID
	}{{2, []driver.NodeID{5}}, {3, []driver.NodeID{7}}} {
		kids := tr.views[c.parent].children
		if len(kids) != len(c.want) {
			t.Fatalf("parent %d keeps %d children, want %v", c.parent, len(kids), c.want)
		}
		for i, k := range kids {
			if k.id != c.want[i] {
				t.Fatalf("parent %d child %d = %d, want %d", c.parent, i, k.id, c.want[i])
			}
		}
	}
	if tr.views[10] != nil || tr.views[11] != nil {
		t.Fatal("deleted children remain")
	}
}

func TestBulkDetachParentAndChildDeletedTogether(t *testing.T) {
	tr := newTree(nil)
	tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 1, View: driver.KindView},
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 2, Parent: 1},
		{Kind: driver.ItemCreate, ID: 4, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 4, Parent: 2},
		{Kind: driver.ItemCreate, ID: 8, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 8, Parent: 1},
		{Kind: driver.ItemCreate, ID: 9, View: driver.KindView}, {Kind: driver.ItemInsert, ID: 9, Parent: 8},
	}})
	tr.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemDelete, ID: 4},
		{Kind: driver.ItemDelete, ID: 2},
		{Kind: driver.ItemDelete, ID: 8},
		{Kind: driver.ItemDelete, ID: 9},
	}})
	if kids := tr.views[1].children; len(kids) != 0 {
		t.Fatalf("root keeps %d children after deleting parents and children", len(kids))
	}
	for _, id := range []driver.NodeID{2, 4, 8, 9} {
		if tr.views[id] != nil {
			t.Fatalf("deleted view %d remains", id)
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
