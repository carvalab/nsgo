//go:build windows

package windows

import (
	"testing"
	"unsafe"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func uiaSiblingTestWindow(t *testing.T, n int) (*window, []driver.NodeID) {
	t.Helper()
	w := detachTestWindow()
	items := []driver.MountItem{{Kind: driver.ItemCreate, ID: 1, View: driver.KindView}}
	ids := make([]driver.NodeID, 0, n)
	for i := range n {
		id := driver.NodeID(i + 3)
		ids = append(ids, id)
		items = append(items,
			driver.MountItem{Kind: driver.ItemCreate, ID: id, View: driver.KindView},
			driver.MountItem{Kind: driver.ItemInsert, ID: id, Parent: 1},
			driver.MountItem{Kind: driver.ItemViewProps, ID: id, ViewProps: &driver.ViewProps{Role: driver.RoleButton, Label: "item"}},
		)
	}
	w.apply(&driver.MountBatch{Root: 1, Items: items})
	w.hwnd = 1 // the root element answers alive
	return w, ids
}

func navElement(t *testing.T, from *uiaElement, dir uintptr) (*uiaElement, bool) {
	t.Helper()
	var out unsafe.Pointer
	if code := uiaNavigate(&from.fragment, dir, &out); code != sOK {
		t.Fatalf("uiaNavigate dir %d: code %x", dir, code)
	}
	if out == nil {
		return nil, false
	}
	return (*uiaIface)(out).el, true
}

func TestUIASiblingCacheReusesOrderAcrossWalk(t *testing.T) {
	for _, n := range []int{200, 800} {
		w, ids := uiaSiblingTestWindow(t, n)
		uiaSiblingBuilds = 0
		root := w.element(0, 0)
		cur, ok := navElement(t, root, navFirst)
		if !ok || cur.id != ids[0] {
			t.Fatalf("%d children: first = %v, want %d", n, cur, ids[0])
		}
		seen := 1
		for {
			next, ok := navElement(t, cur, navNext)
			cur.release()
			if !ok {
				break
			}
			if next.id != ids[seen] {
				t.Fatalf("%d children: sibling %d = %d, want %d", n, seen, next.id, ids[seen])
			}
			seen++
			cur = next
		}
		if seen != n {
			t.Fatalf("walked %d of %d children", seen, n)
		}
		if uiaSiblingBuilds != 1 {
			t.Fatalf("%d children: built sibling order %d times, want 1", n, uiaSiblingBuilds)
		}
	}
}

func TestUIASiblingCacheInvalidatesAfterBatch(t *testing.T) {
	w, _ := uiaSiblingTestWindow(t, 3)
	root := w.element(0, 0)
	cur, ok := navElement(t, root, navFirst)
	if !ok || cur.id != 3 {
		t.Fatalf("first = %v, want 3", cur)
	}
	cur.release()
	w.apply(&driver.MountBatch{Root: 1, Items: []driver.MountItem{
		{Kind: driver.ItemCreate, ID: 2, View: driver.KindView},
		{Kind: driver.ItemInsert, ID: 2, Parent: 1, Before: 3},
		{Kind: driver.ItemViewProps, ID: 2, ViewProps: &driver.ViewProps{Role: driver.RoleButton, Label: "new"}},
	}})
	uiaSiblingBuilds = 0
	cur, ok = navElement(t, w.element(0, 0), navFirst)
	if !ok || cur.id != 2 {
		t.Fatalf("after insert, first = %v, want 2", cur)
	}
	next, ok := navElement(t, cur, navNext)
	cur.release()
	if !ok || next.id != 3 {
		t.Fatalf("after insert, next = %v, want 3", next)
	}
	next.release()
	if uiaSiblingBuilds != 1 {
		t.Fatalf("rebuilt sibling order %d times after one batch, want 1", uiaSiblingBuilds)
	}
}
