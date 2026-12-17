package core

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// DragEvent reports a value in the window and the pointer in the receiving view's coordinates.
type DragEvent struct {
	Value    any
	Position Point
	Size     Size
}

type viewDrop struct {
	value                    any
	preview                  Node
	show                     *Signal[*viewDrag]
	accepts                  func(any) bool
	enter, over, leave, drop func(DragEvent)
	dragging, inside         bool
	data                     []string
}

type viewDrag struct {
	source, target *node
	value          any
	at             Point
	point          *Signal[Point]
	event          DragEvent
	checked        map[*node]bool
	stop           func()
	last           time.Time
	native         bool
	outside        bool
}

func (v *viewDrop) partData() []string {
	data := v.data
	if v.dragging {
		data = append(slices.Clip(data), "dragging")
	}
	if v.inside {
		data = append(slices.Clip(data), "drag-over")
	}
	return data
}

func (t *Tree) dragState(n *node) {
	n.part.Data = n.drop.partData()
	t.restyled(n)
	t.restyleGroup(n)
}

func (t *Tree) setViewDrag(n *node, v *View) {
	p := n.drop
	if p == nil {
		p = &viewDrop{}
		n.ownExtra().drop = p
	} else if d := t.drag; d != nil {
		if d.source == n {
			t.finishViewDrag(false)
		} else {
			delete(d.checked, n)
			if d.target == n {
				d.target = nil
				p.inside = false
			}
		}
	}
	p.value, p.preview = v.DragValue, v.DragPreview
	p.accepts, p.enter, p.over, p.leave, p.drop = v.CanDrop, v.OnDragEnter, v.OnDragOver, v.OnDragLeave, v.OnDrop
	if p.value == nil {
		return
	}
	if p.show == nil {
		p.show = NewSignal[*viewDrag](n.owner, nil)
		t.mountDynamic(n.owner, n, func(*Scope) Node {
			d := p.show.Get()
			if d == nil {
				return nil
			}
			preview := p.preview
			if preview == nil {
				if n.props.Label == "" {
					return nil
				}
				preview = Text{Content: n.props.Label}
			}
			return Overlay{Topmost: true, PointerEvents: PointerEventsNone, OnCancel: func() {
				if t.drag == d {
					t.finishViewDrag(false)
				}
			}, StyleFunc: func() Style {
				at := d.point.Get()
				return Style{Position: Absolute, Left: Pt(at.X + 8), Top: Pt(at.Y + 8)}
			}, Children: []Node{View{AccessibilityElementsHidden: func() bool { return true }, Children: []Node{preview}}}}
		})
	}
	// An explicit gesture owns the view's responder.
	if v.Responder != nil {
		return
	}
	cancel := func(ResponderEvent) {
		if d := t.drag; d != nil && d.source == n && !d.native {
			t.finishViewDrag(false)
		}
	}
	v.Responder = &Responder{
		Keep: true, Claims: []TouchClaim{{OnMove: true, Ask: func(e ResponderEvent) bool {
			d := e.Gesture.Delta
			return t.drag == nil && e.Gesture.Touches == 1 && d.X*d.X+d.Y*d.Y >= 16
		}}},
		OnGrant: func(e ResponderEvent) { t.beginViewDrag(n, e.PagePosition) },
		OnStart: cancel,
		OnMove: func(e ResponderEvent) {
			if d := t.drag; d != nil && d.source == n && !d.native {
				d.at = e.PagePosition
				d.point.Set(d.at)
				t.moveViewDrag(d, true)
			}
		},
		OnRelease: func(e ResponderEvent) {
			if d := t.drag; d != nil && d.source == n && !d.native {
				moved := d.at != e.PagePosition
				d.at = e.PagePosition
				t.moveViewDrag(d, moved)
				if t.drag == d {
					t.finishViewDrag(true)
				}
			}
		},
		OnTerminate: cancel,
	}
}

// A browser or system drag takes ownership of the session when it cancels the pointer stream. Keep the original value and any cached target decisions.
func (t *Tree) nativeViewDrag(ev driver.Event) {
	n := t.node(ev.ID)
	if !n.alive() || n.drop == nil || n.drop.value == nil || n.props.Disabled {
		return
	}
	if ev.Phase == GestureBegan {
		if t.drag == nil || t.drag.source != n {
			t.beginViewDrag(n, ev.Point)
		}
		t.drag.native = true
	}
	d := t.drag
	if d == nil || d.source != n || !d.native {
		return
	}
	if ev.Phase == GestureCancelled {
		t.finishViewDrag(false)
		return
	}
	if ev.Phase == GestureChanged && ev.Index == driver.ViewDragExit {
		d.outside = true
		n.drop.show.Set(nil)
		t.leaveViewDrag(d, false)
		return
	}
	if d.outside {
		d.outside = false
		n.drop.show.Set(d)
	}
	moved := ev.Point != d.at
	d.at = ev.Point
	d.point.Set(d.at)
	t.moveViewDrag(d, moved)
	if ev.Phase == GestureEnded && t.drag == d {
		t.finishViewDrag(true)
	}
}

func (t *Tree) beginViewDrag(n *node, at Point) {
	t.finishViewDrag(false)
	d := &viewDrag{source: n, value: n.drop.value, point: NewSignal(n.owner, at), at: at, checked: make(map[*node]bool)}
	t.drag = d
	n.drop.dragging = true
	n.drop.show.Set(d)
	t.dragState(n)
	var tick func(time.Time)
	tick = func(now time.Time) {
		if t.drag != d {
			return
		}
		elapsed := now.Sub(d.last)
		d.last = now
		if !n.alive() || n.props.Disabled {
			t.finishViewDrag(false)
			return
		}
		if !d.outside {
			moved := t.dragScroll(d.at, min(elapsed, time.Second/30))
			t.moveViewDrag(d, moved)
		}
		if t.drag == d {
			d.stop = n.owner.RequestAnimationFrame(tick)
		}
	}
	d.stop = n.owner.RequestAnimationFrame(tick)
}

// dragScroll steps the innermost scroll view that can move, including a list's own viewport.
func (t *Tree) dragScroll(at Point, dt time.Duration) bool {
	for n := t.hitLeaf(at); n != nil; n = n.nativeParent() {
		sc := n.scroll
		if sc == nil || sc.config.Behavior.NoScroll || !t.labelActive(n) {
			continue
		}
		local := n.surfacePoint(at)
		pos, extent, total := local.Y, n.frame.Size.Height, sc.content.Height
		if sc.config.Horizontal {
			pos, extent, total = local.X, n.frame.Size.Width, sc.content.Width
		}
		band := min(40, extent/3)
		if band <= 0 || total <= extent {
			continue
		}
		speed := (max(0, pos-extent+band) - max(0, band-pos)) / band
		if speed == 0 {
			continue
		}
		old := sc.main(sc.Offset)
		next := min(max(0, old+speed*640*Points(dt.Seconds())), total-extent)
		if next == old {
			continue
		}
		t.scrollTo(n, sc.along(next), false)
		return true
	}
	return false
}

func (t *Tree) moveViewDrag(d *viewDrag, over bool) {
	if !d.source.alive() || d.source.props.Disabled {
		t.finishViewDrag(false)
		return
	}
	var next *node
	for n := t.hitLeafAt(d.at); n != nil; n = n.nativeParent() {
		if n.drop == nil || n.drop.drop == nil || !n.alive() || disabledWithin(n) || !t.labelActive(n) {
			continue
		}
		if fn := n.drop.accepts; fn != nil {
			accepted, ok := d.checked[n]
			if !ok {
				t.within(n.owner, func() { accepted = fn(d.value) })
				d.checked[n] = accepted
			}
			if !accepted {
				continue
			}
		}
		next = n
		break
	}
	if t.drag != d {
		return
	}
	changed := next != d.target
	if changed {
		t.leaveViewDrag(d, false)
		if t.drag != d {
			return
		}
	}
	if !next.alive() {
		return
	}
	d.event = DragEvent{Value: d.value, Position: next.surfacePoint(d.at), Size: next.frame.Size}
	if changed {
		d.target = next
		next.drop.inside = true
		t.dragState(next)
		if fn := next.drop.enter; fn != nil {
			t.within(next.owner, func() { fn(d.event) })
		}
	}
	if (over || changed) && t.drag == d && next.alive() && d.target == next {
		if fn := next.drop.over; fn != nil {
			t.within(next.owner, func() { fn(d.event) })
		}
	}
}

func (t *Tree) leaveViewDrag(d *viewDrag, drop bool) {
	n := d.target
	d.target = nil
	if !n.alive() {
		return
	}
	n.drop.inside = false
	t.dragState(n)
	fn := n.drop.leave
	if drop && !n.props.Disabled {
		fn = n.drop.drop
	}
	if fn != nil {
		t.within(n.owner, func() { fn(d.event) })
	}
}

func (t *Tree) finishViewDrag(drop bool) {
	d := t.drag
	if d == nil {
		return
	}
	t.drag = nil
	if d.stop != nil {
		d.stop()
	}
	if n := d.source; n.alive() {
		n.drop.dragging = false
		n.drop.show.Set(nil)
		t.dragState(n)
	}
	t.leaveViewDrag(d, drop)
}
