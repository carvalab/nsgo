//go:build linux && !android

package linux

import "testing"

// TestQueuedApplyRunsAfterTheFrameRedraw checks the priority a queued commit
// applies at: it must not run above GDK's redraw (G_PRIORITY_HIGH_IDLE+20), or
// an apply can land before the frame that acknowledges the compositor's
// configure. A GtkPopover opened then blocks in GDK's popup present, which
// dispatches only the popup's queue until its configure arrives, and the
// parent's acknowledge commit is what the loop would have to run next.
func TestQueuedApplyRunsAfterTheFrameRedraw(t *testing.T) {
	origAdd, origFull := gIdleAdd, gIdleAddFull
	t.Cleanup(func() { gIdleAdd, gIdleAddFull = origAdd, origFull })
	const redraw = gPriorityHighIdle + 20 // GDK_PRIORITY_REDRAW
	var priority int32
	gIdleAdd = func(uintptr, uintptr) uint32 { priority = gPriorityDefaultIdle; return 1 }
	gIdleAddFull = func(p int32, _, _, _ uintptr) uint32 { priority = p; return 1 }
	gIdleApply(0, 0)
	if priority < redraw {
		t.Fatalf("queued apply runs at priority %d, above GDK's redraw %d", priority, redraw)
	}
}
