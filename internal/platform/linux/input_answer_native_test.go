//go:build linux && !android

package linux

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestInputAnswerAppliesBeforePaint makes input whose commit lands a little
// after GDK started its frame apply inside that frame's before-paint, as
// NSH's answer_before_paint does, instead of waiting a whole refresh.
func TestInputAnswerAppliesBeforePaint(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	title := "nsgo-answer-" + t.Name()
	app := func(cx *core.Scope) core.Node {
		entered := core.NewSignal(cx, 0)
		cx.Effect(func() { cx.SetTitle(fmt.Sprintf("%s|%d", title, entered.Get())) })
		return core.View{
			Style: core.Style{Width: driver.Pt(200), Height: driver.Pt(120), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.View{
					TestID: "hover",
					Style:  core.Style{Width: driver.Pt(100), Height: driver.Pt(80), Background: driver.RGB(0x123456)},
					OnMouseEnter: func(core.MouseEvent) {
						entered.Update(func(n int) int { return n + 1 })
					},
				},
			},
		}
	}
	w := startTestWindow(t, app, Options{Title: title + "|0", Width: 200, Height: 120})
	waitForTitle(t, w, title+"|0")

	var got, clock uintptr
	var handler uint64
	w.onLoop(t, func() {
		clock = gtkWidgetGetFrameClock(w.surface)
		motionCallback(0, 50, 40, w.handle)
		w.noteInput(0)
		handler = w.answer.handler
		// The frame clock's before-paint runs before GTK paints, without the
		// main loop turning between the input and its answer.
		inputBeforePaintCallback(clock, w.handle)
		got = gtkWindowGetTitle(w.win)
	})
	if clock == 0 || handler == 0 || w.answer.clock != clock {
		t.Fatalf("frame clock %#x, before-paint handler %d, answer clock %#x: the input's frame is not watched", clock, handler, w.answer.clock)
	}
	if page := goString(got); page != title+"|1" {
		t.Fatalf("title at before-paint = %q, want %q: the input's answer missed the frame", page, title+"|1")
	}
}
