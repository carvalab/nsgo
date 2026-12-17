//go:build windows

package windows

import "github.com/nsgo-dev/nsgo/internal/driver"

// uiaSiblingList is a parent's exposed children in navigation order and
// each child's index, so UIA sibling navigation is O(1).
type uiaSiblingList struct {
	list []*uiaElement
	pos  map[*uiaElement]int
}

// uiaSiblingBuilds counts sibling lists built, for tests.
var uiaSiblingBuilds int

// siblingsOf returns e's cached children, rebuilt only after a tree change.
func (w *window) siblingsOf(e *uiaElement) *uiaSiblingList {
	if e.part > 0 { // a canvas part shares its view's id and has no children
		return nil
	}
	if list := w.uiaSiblings[e.id]; list != nil {
		return list
	}
	kids := e.children()
	uiaSiblingBuilds++
	list := &uiaSiblingList{list: kids, pos: make(map[*uiaElement]int, len(kids))}
	for i, k := range kids {
		list.pos[k] = i
	}
	if w.uiaSiblings == nil {
		w.uiaSiblings = map[driver.NodeID]*uiaSiblingList{}
	}
	w.uiaSiblings[e.id] = list
	return list
}

func (l *uiaSiblingList) first() *uiaElement {
	if l == nil || len(l.list) == 0 {
		return nil
	}
	return l.list[0]
}

func (l *uiaSiblingList) last() *uiaElement {
	if l == nil || len(l.list) == 0 {
		return nil
	}
	return l.list[len(l.list)-1]
}

// sibling returns e's next or previous sibling among p's children.
func (w *window) sibling(p, e *uiaElement, next bool) *uiaElement {
	list := w.siblingsOf(p)
	if list == nil {
		return nil
	}
	i, ok := list.pos[e]
	if !ok {
		return nil
	}
	if next {
		if i+1 < len(list.list) {
			return list.list[i+1]
		}
		return nil
	}
	if i > 0 {
		return list.list[i-1]
	}
	return nil
}
