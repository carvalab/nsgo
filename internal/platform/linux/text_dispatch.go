//go:build linux && !android

package linux

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// Cairo's FreeType backend shares a process-global _cairo_ft_unscaled_font_map
// (one FT_Library and a 10-entry LRU FT_Face pool) across every
// PangoCairoFontMap. GTK 4 drives Pango, Cairo and FreeType on its main thread
// inside g_main_context_iteration, so calling Pango, Cairo or Fontconfig from
// any other OS thread races with GTK and crashes inside FreeType/Cairo.
//
// In windowed mode (nsgo.Run, multi-window and embedded nsgo.NewView), every
// Pango, Cairo and Fontconfig call runs on the GTK main thread via
// pangoDispatcher (text_wait.go). In windowless mode (PlatformTextEngine,
// RenderDrawing, zero-value &window{} unit tests), headlessPangoMu serializes
// all offscreen callers.

const (
	gPriorityHigh        = -100 // G_PRIORITY_HIGH
	gPriorityHighIdle    = 100  // G_PRIORITY_HIGH_IDLE, before the frame clock's redraw
	gPriorityDefaultIdle = 200  // G_PRIORITY_DEFAULT_IDLE
	gPriorityPostDraw    = 121  // after GDK_PRIORITY_REDRAW (120)
)

// gIdleApply schedules an apply cb(handle) on the main loop; the callback
// returns G_SOURCE_REMOVE.
func gIdleApply(cb uintptr, handle uintptr) {
	// At the default idle priority, after GDK's redraw (G_PRIORITY_HIGH_IDLE+20):
	// an apply above it runs before the frame that acknowledges a toplevel
	// configure, and a GTK popover opened before that commit waits in
	// gdk_popup_present's dispatch of the popup queue, which never gets its
	// configure, while the loop that would commit stays blocked.
	gIdleAdd(cb, handle)
}

var (
	// gtkThreadID records the Linux TID of the locked OS thread running GTK.
	gtkThreadID atomic.Int64
	// headlessPangoMu serializes windowless Pango, Cairo and Fontconfig calls.
	headlessPangoMu sync.Mutex
	// pangoDispatchTimeout optionally bounds Direction 1 (engine->GTK) waits
	// when injected by stress tests; zero uses window-close cancellation alone.
	pangoDispatchTimeout time.Duration
	// pangoBatchMaxOps and pangoBatchTimeBudget bound each GTK main-thread
	// dispatch slice for MeasureBatch and LayoutBatch so large updates yield
	// regularly to input events and frame clock ticks.
	pangoBatchMaxOps     = defaultTextBatchMaxOps
	pangoBatchTimeBudget = defaultTextBatchTimeBudget
)

func markGtkThread() {
	gtkThreadID.Store(int64(syscall.Gettid()))
}

func onGtkThread() bool {
	tid := gtkThreadID.Load()
	return tid != 0 && int64(syscall.Gettid()) == tid
}

const (
	releaseGObject uint8 = iota + 1
	releaseGskRenderNode
)

type pangoRelease struct {
	kind uint8
	ptr  uintptr
}

func (r pangoRelease) free() {
	if r.ptr == 0 {
		return
	}
	switch r.kind {
	case releaseGObject:
		gObjectUnref(r.ptr)
	case releaseGskRenderNode:
		gskRenderNodeUnref(r.ptr)
	}
}

// pangoDispatcher is the process-wide GTK main-thread text dispatcher enforcing
// the bidirectional wait contract in text_wait.go.
var pangoDispatcher = newTextDispatcher(onGtkThread, func() {
	if gIdleAddFull != nil {
		gIdleAddFull(gPriorityHigh, cbPangoWork, 0, 0)
	}
})

// pangoWorkCallback is the G_PRIORITY_HIGH GLib idle callback that drains
// pangoDispatcher on the GTK main thread (both in nsgo.Run and embedded nsgo.NewView).
func pangoWorkCallback(uintptr) int32 {
	drainPangoWork(true)
	return 0 // G_SOURCE_REMOVE
}

// drainPangoWork executes every queued pure Pango task and deferred release on
// the GTK main thread. Only pangoWorkCallback passes clearScheduled=true so a
// pending high-priority GLib source never gets double-scheduled or lost.
func drainPangoWork(clearScheduled bool) {
	pangoDispatcher.drain(clearScheduled)
}

func (w *window) isTextClosed() bool {
	return w != nil && w.textGate.Closed()
}

// closeText marks w closed for text engine dispatch and unblocks any callers
// waiting in runPangoOp or waitForEngine. Call only on the GTK main thread so
// it is strictly ordered with respect to pure text closures on that thread.
func (w *window) closeText() {
	if w == nil {
		return
	}
	w.textGate.Close()
}

// runPangoOp executes an allowlisted pure Pango/Fontconfig operation with
// exclusive access to Pango/Fontconfig:
//   - Windowless mode (!w.windowed): under headlessPangoMu on the caller's thread.
//   - Windowed mode on the GTK main thread: inline, unless w has closed.
//   - Windowed mode off the GTK main thread: synchronously dispatched to the GTK
//     main thread via pangoDispatcher, unblocking immediately if w closes or a
//     configured timeout elapses.
//
// It returns false only when a windowed surface closed or timed out before fn ran.
func (w *window) runPangoOp(op textOpKind, fn func()) bool {
	if !op.allowed() {
		return false
	}
	if w == nil || !w.windowed {
		headlessPangoMu.Lock()
		defer headlessPangoMu.Unlock()
		fn()
		return true
	}
	ok, _ := pangoDispatcher.run(&w.textGate, op, pangoDispatchTimeout, fn)
	return ok
}

// deferRelease frees GObject/GskRenderNode handles safely: inline on the GTK
// main thread (or under headlessPangoMu in windowless mode), and asynchronously
// queued onto pangoDispatcher when called from another thread in windowed mode.
func (w *window) deferRelease(objs ...pangoRelease) {
	if len(objs) == 0 {
		return
	}
	if w == nil || !w.windowed {
		headlessPangoMu.Lock()
		defer headlessPangoMu.Unlock()
		for _, obj := range objs {
			obj.free()
		}
		return
	}
	copied := append([]pangoRelease(nil), objs...)
	pangoDispatcher.deferRelease(func() {
		for _, obj := range copied {
			obj.free()
		}
	})
}
