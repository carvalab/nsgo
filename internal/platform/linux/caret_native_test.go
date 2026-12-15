//go:build linux && !android

package linux

import (
	"testing"
	"time"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

var gtkWidgetHasCSSClass func(widget uintptr, class *byte) int32

// TestCaretBlinksOnTheNamedEditor focuses a single-line and a multiline
// input and checks the caret blinks on the widget the editor's style names:
// hidden, shown again, then stopped shown at GTK's blink timeout, and
// stopped shown as soon as the field loses focus.
func TestCaretBlinksOnTheNamedEditor(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	purego.RegisterLibFunc(&gtkWidgetHasCSSClass, gtkLib, "gtk_widget_has_css_class")
	title := "nsgo-caret-blink"
	app := func(cx *core.Scope) core.Node {
		cx.SetTitle(title)
		return core.View{Style: core.Style{Padding: driver.All(10), Gap: driver.Points(8), Width: driver.Pt(280), Height: driver.Pt(200)},
			Children: []core.Node{
				core.Input{TestID: "single", Style: core.Style{Height: driver.Pt(30)}},
				core.Input{TestID: "multi", Multiline: true, Style: core.Style{Height: driver.Pt(80)}},
			}}
	}
	w := startTestWindow(t, app, Options{Title: title, Width: 320, Height: 240})
	waitForTitle(t, w, title)
	var single, multi *view
	var blinkOn bool
	var origBlink caretBlink
	w.onLoop(t, func() {
		// A short blink keeps the test quick; GTK's settings are kept by takeCaretBlink.
		if orig := takeCaretBlink(); orig.on > 0 {
			blinkOn = true
			origBlink = orig
			caretBlinkSetting = caretBlink{on: 60 * time.Millisecond, off: 40 * time.Millisecond, timeout: 300 * time.Millisecond}
		}
	})
	if blinkOn {
		t.Cleanup(func() { w.onLoop(t, func() { caretBlinkSetting = origBlink }) })
	}
	w.onLoop(t, func() {
		for _, v := range w.entries {
			if v.kind != driver.KindInput {
				continue
			}
			if v.input.Multiline {
				multi = v
			} else {
				single = v
			}
		}
	})
	if !blinkOn {
		t.Skip("GTK's settings turn cursor blinking off")
	}
	waitCaret(t, w, func() bool {
		w.onLoop(t, func() {
			for _, v := range w.entries {
				if v.kind != driver.KindInput {
					continue
				}
				if v.input.Multiline {
					multi = v
				} else {
					single = v
				}
			}
		})
		return single != nil && multi != nil
	}, "the window has both input fields")
	if single == nil || multi == nil {
		t.Fatalf("fields: single=%v multi=%v, want both", single != nil, multi != nil)
	}
	for _, tc := range []struct {
		name string
		v    *view
	}{
		{"single-line", single},
		{"multiline", multi},
	} {
		widget := caretWidget(tc.v)
		if widget == 0 || (tc.name == "multiline" && widget != tc.v.textView) || (tc.name == "single-line" && widget != tc.v.entry) {
			t.Fatalf("%s caret widget = %#x, want its named widget", tc.name, widget)
		}
		w.onLoop(t, func() { w.focusEntry(tc.v) })
		// Focus shows the caret and starts the blink: hidden, then shown again.
		waitCaretClass(t, w, widget, false)
		waitCaretClass(t, w, widget, true)
		waitCaretClass(t, w, widget, false)
		// The blink ends at GTK's timeout, shown, with no source left.
		waitCaretSource(t, w, 0)
		if caretHidden(t, w, widget) {
			t.Fatalf("%s caret is hidden after the blink timed out", tc.name)
		}
		// Shown again, then a blur mid-blink stops it and leaves the caret shown.
		w.onLoop(t, func() { w.blinkCaret(tc.v) })
		waitCaretClass(t, w, widget, true)
		w.onLoop(t, func() { w.focusEntry(nil) })
		waitCaretSource(t, w, 0)
		if caretHidden(t, w, widget) {
			t.Fatalf("%s caret is hidden after losing focus", tc.name)
		}
	}
}

// caretHidden reports whether widget carries the caret-off class.
func caretHidden(t *testing.T, w *window, widget uintptr) bool {
	t.Helper()
	var hidden bool
	w.onLoop(t, func() { hidden = gtkWidgetHasCSSClass(widget, cstr(caretOffClass)) != 0 })
	return hidden
}

// waitCaretClass waits until widget's caret-off class is on or off.
func waitCaretClass(t *testing.T, w *window, widget uintptr, want bool) {
	t.Helper()
	waitCaret(t, w, func() bool {
		var hidden bool
		w.onLoop(t, func() { hidden = gtkWidgetHasCSSClass(widget, cstr(caretOffClass)) != 0 })
		return hidden == want
	}, "caret-off class on %#x = %v", widget, want)
}

// waitCaretSource waits until the window's blink source has the id want.
func waitCaretSource(t *testing.T, w *window, want uint32) {
	t.Helper()
	waitCaret(t, w, func() bool {
		var src uint32
		w.onLoop(t, func() { src = w.caret.src })
		return src == want
	}, "caret blink source = %d", want)
}

// waitCaret polls cond on the window's loop.
func waitCaret(t *testing.T, w *window, cond func() bool, format string, args ...any) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf(format, args...)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
