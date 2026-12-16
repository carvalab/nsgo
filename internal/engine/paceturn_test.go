package engine

import (
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// batchesSince returns the batches the recorder was handed since n.
func (r *recorder) batchesSince(n int) []*driver.MountBatch {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*driver.MountBatch(nil), r.batches[n:]...)
}

func itemCount(bs []*driver.MountBatch, kind driver.ItemKind) int {
	n := 0
	for _, b := range bs {
		for i := range b.Items {
			if b.Items[i].Kind == kind {
				n++
			}
		}
	}
	return n
}

// A turn that is not a display frame's (an event, a timer, a message from the
// main thread) makes only the views that show: the waiting views out of sight
// stay waiting for the display frame's turn, as NSH's hold_paced_mounts.
func TestANonFrameTurnHoldsWaitingViewsForTheFrame(t *testing.T) {
	const rows, cells = 20, 30
	p := &recorder{mounted: make(chan struct{}, 8), frames: make(chan struct{}, 16)}
	var tick *core.Signal[int]
	e := Start(p, func(cx *core.Scope) core.Node {
		tick = core.NewSignal(cx, 0)
		rowNodes := make([]core.Node, rows)
		for i := range rowNodes {
			kids := make([]core.Node, cells)
			for j := range kids {
				kids[j] = core.View{Style: core.Style{Height: core.Pt(1)}}
			}
			rowNodes[i] = core.View{Style: core.Style{Height: core.Pt(50), FlexShrink: core.NoShrink}, Children: kids}
		}
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.Text{ContentFunc: func() string { return strconv.Itoa(tick.Get()) }},
			core.Show{When: func() bool { return tick.Get() > 0 }, Then: func(*core.Scope) core.Node {
				return core.View{Style: core.Style{Height: core.Pt(1)}}
			}},
			core.Scroll{Style: core.Style{Height: core.Pt(299)}, Children: rowNodes},
		}}
	}, Options{Size: driver.Size{Width: 200, Height: 299}})
	defer e.Close()
	e.Sync()
	p.mu.Lock()
	before, made := len(p.batches), 0
	p.mu.Unlock()
	for _, b := range p.batchesSince(0) {
		for i := range b.Items {
			if b.Items[i].Kind == driver.ItemCreate {
				made++
			}
		}
	}
	if made == 0 || made >= rows*(cells+1) {
		t.Fatalf("the mount made %d views of %d", made, rows*(cells+1))
	}

	// A display frame's turn comes first, as at startup: it makes its slice
	// of the views that wait.
	before = len(p.batches)
	e.StepFrame()
	if n := itemCount(p.batchesSince(before), driver.ItemCreate); n == 0 || n > 32 {
		t.Fatalf("the frame's turn made %d waiting views", n)
	}

	// A message from outside the display frame changes what shows: its turn
	// makes that view and nothing that waits out of sight.
	before = len(p.batches)
	done := make(chan struct{})
	e.push(message{fn: func() { tick.Set(1); close(done) }})
	<-done
	e.Sync()
	turn := p.batchesSince(before)
	if itemCount(turn, driver.ItemText) == 0 {
		t.Fatal("the turn did not commit the changed text")
	}
	if n := itemCount(turn, driver.ItemCreate); n != 1 {
		t.Fatalf("a turn that is not a frame's made %d views, want 1", n)
	}

	// The next frame's turn makes its slice of what waits, at most the
	// budget of a turn, and the turns after it make the rest.
	before = len(p.batches)
	e.StepFrame()
	frame := p.batchesSince(before)
	if n := itemCount(frame, driver.ItemCreate); n == 0 || n > 32 {
		t.Fatalf("the frame's turn made %d waiting views", n)
	}
	settled := false
	for range 10 {
		before = len(p.batches)
		e.StepFrame()
		b := p.batchesSince(before)
		if n := itemCount(b, driver.ItemCreate); n > 32 {
			t.Fatalf("a frame's turn made %d waiting views", n)
		}
		if len(b) == 0 {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("the frames kept committing")
	}
}
