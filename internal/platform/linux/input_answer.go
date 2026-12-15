//go:build linux && !android

package linux

import (
	"time"

	"github.com/ebitengine/purego"
)

// NSH's answer before paint: GDK runs a frame as soon as it has delivered
// input, so a commit that comes a fraction of a millisecond later missed
// that frame and waited a whole refresh for the next. A frame after user
// input waits (bounded) for the engine to finish what the input asked and
// applies its batches before GTK paints, so the change shows in the same
// frame, as NSH's Surface::answer_before_paint does.

const (
	// idleAnswerMin and idleAnswerMax bound how long an idle window's frame
	// waits for input's answer: most of a frame, leaving time to paint.
	idleAnswerMin = 4 * time.Millisecond
	idleAnswerMax = 6 * time.Millisecond
	// busyAnswerMax bounds the wait while the window animates, so the frame
	// still makes its refresh.
	busyAnswerMax = 3 * time.Millisecond
)

type inputAnswer struct {
	// given says user input came since the last frame.
	given bool
	// clock and handler are the frame clock and before-paint handler
	// answering here.
	clock   uintptr
	handler uint64
	// late says the engine did not answer within a frame's budget and has
	// not yet; frames do not wait again until it has.
	late bool
}

var (
	inputAnswerBound   bool
	cbInputBeforePaint uintptr
	answerEventSurface func(uintptr) uintptr
	answerSurfaceClock func(uintptr) uintptr
	answerRefreshInfo  func(clock uintptr, base int64, interval, presentation *int64)
)

func bindInputAnswer() {
	if inputAnswerBound {
		return
	}
	inputAnswerBound = true
	cbInputBeforePaint = newCallback(inputBeforePaintCallback)
	purego.RegisterLibFunc(&answerEventSurface, gtkLib, "gdk_event_get_surface")
	purego.RegisterLibFunc(&answerSurfaceClock, gtkLib, "gdk_surface_get_frame_clock")
	purego.RegisterLibFunc(&answerRefreshInfo, gtkLib, "gdk_frame_clock_get_refresh_info")
}

// noteInput records user input whose answer the next frame of event's
// surface waits for, and connects that surface's frame clock the first time.
func (w *window) noteInput(event uintptr) {
	if w == nil || w.closing.Load() {
		return
	}
	w.answer.given = true
	bindInputAnswer()
	var clock uintptr
	if w.surface != 0 && gtkWidgetGetFrameClock != nil {
		clock = gtkWidgetGetFrameClock(w.surface)
	}
	if clock == 0 && event != 0 {
		if surface := answerEventSurface(event); surface != 0 {
			clock = answerSurfaceClock(surface)
		}
	}
	if clock == 0 || clock == w.answer.clock {
		return
	}
	if w.answer.clock != 0 {
		if w.answer.handler != 0 {
			gSignalHandlerDisconnect(w.answer.clock, w.answer.handler)
		}
		if gObjectUnref != nil {
			gObjectUnref(w.answer.clock)
		}
	}
	if gObjectRef != nil {
		clock = gObjectRef(clock)
	}
	w.answer.clock = clock
	w.answer.handler = gSignalConnect(clock, "before-paint", cbInputBeforePaint, w.handle)
}

// noteInputController records input from the event controller controller,
// whose current event gives its surface; scripted tests pass no controller.
func (w *window) noteInputController(controller uintptr) {
	if controller != 0 {
		w.noteInput(gtkEventControllerGetCurrentEvent(controller))
	}
}

// detachInputAnswer disconnects the before-paint handler when the surface
// or its window goes.
func (w *window) detachInputAnswer() {
	if w.answer.clock != 0 {
		if w.answer.handler != 0 {
			gSignalHandlerDisconnect(w.answer.clock, w.answer.handler)
		}
		if gObjectUnref != nil {
			gObjectUnref(w.answer.clock)
		}
	}
	w.answer = inputAnswer{}
}

func inputBeforePaintCallback(clock, data uintptr) {
	w := windowOf(data)
	if w == nil || w.closing.Load() || clock != w.answer.clock {
		return
	}
	w.answerBeforePaint(clock)
}

// answerBeforePaint waits up to the frame's budget for the engine to finish
// what the input since the last frame asked, then applies its batches so
// this frame paints them. An engine that takes longer (a slow handler) is
// not waited for, nor again until it has answered.
func (w *window) answerBeforePaint(clock uintptr) {
	if !w.answer.given || w.applying {
		return
	}
	w.answer.given = false
	if w.answer.late {
		return
	}
	eng := w.surfaceEngine()
	if eng == nil || w.isTextClosed() {
		return
	}
	done := make(chan struct{})
	go func() {
		eng.Sync()
		close(done)
	}()
	switch pangoDispatcher.waitForEngine(engineWaitFlush, &w.textGate, done, answerBudget(clock, w.ticking)) {
	case waitCompleted:
		w.applyBatches()
	case waitTimedOut:
		select {
		case <-done:
			w.applyBatches()
		default:
			w.answer.late = true
			go func() {
				<-done
				w.post(func() { w.answer.late = false })
			}()
		}
	}
}

// answerBudget is how long a frame with refresh interval refresh_us waits
// for the engine's answer to input, as NSH's answer_budget_for: tight while
// animating so the frame makes its refresh, and most of a frame when idle,
// clamped between 4 and 6 ms.
func answerBudget(clock uintptr, animating bool) time.Duration {
	var interval, presentation int64
	if answerRefreshInfo != nil {
		answerRefreshInfo(clock, gdkFrameClockGetFrameTime(clock), &interval, &presentation)
	}
	refresh := time.Duration(interval) * time.Microsecond
	if refresh <= 0 {
		if animating {
			return busyAnswerMax
		}
		return idleAnswerMax
	}
	if animating {
		return min(busyAnswerMax, refresh*2/5)
	}
	return min(max(refresh*3/4, idleAnswerMin), idleAnswerMax)
}
