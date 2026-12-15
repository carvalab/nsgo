//go:build linux && !android

package linux

import (
	"sync"
	"time"
)

// The caret's blink. GTK blinks a focused field's caret on the frame clock,
// which repaints the window every refresh for as long as it blinks (its
// blink timeout after the last key): a key's answer then waits for the next
// of those frames, which the compositor paces to the refresh, instead of
// painting at once. An editor blinks its caret here instead, with GTK's
// settings, by switching off the caret GTK draws, as NSH's Linux backend
// does with its `blink` module (nsh-platform-linux/src/text_input.rs).
const caretOffClass = "nsgo-caret-off"

// caretBlink is the blink GTK's settings ask for: how long the caret shows
// and hides in a period, and how long it blinks after the last edit.
type caretBlink struct {
	on, off, timeout time.Duration
}

var (
	caretBlinkOnce    sync.Once
	caretBlinkSetting caretBlink
)

// takeCaretBlink turns GTK's caret blink off once, keeping what its settings
// asked for; editors blink their own caret from then on.
func takeCaretBlink() caretBlink {
	caretBlinkOnce.Do(func() {
		settings := gtkSettingsGetDefault()
		if settings == 0 || !settingBool(settings, "gtk-cursor-blink") {
			return
		}
		// GTK's defaults hold through the clamp too: a period under 100 ms, or a timeout under a second, blinks too fast or ends at once.
		period := max(time.Duration(settingInt(settings, "gtk-cursor-blink-time"))*time.Millisecond, 100*time.Millisecond)
		timeout := max(time.Duration(settingInt(settings, "gtk-cursor-blink-timeout"))*time.Second, time.Second)
		var value gValue
		gValueInit(&value, gTypeBoolean)
		gValueSetBoolean(&value, 0)
		gObjectSetProperty(settings, cstr("gtk-cursor-blink"), &value)
		gValueUnset(&value)
		// On for two thirds of the period, off for one, as GTK blinks it.
		caretBlinkSetting = caretBlink{on: period * 2 / 3, off: period / 3, timeout: timeout}
	})
	return caretBlinkSetting
}

// caretState is the blink of the focused editor: when it began, whether the
// caret is hidden now, and the timeout source that switches it next.
type caretState struct {
	v       *view
	started time.Time
	hidden  bool
	src     uint32
}

// blinkCaret starts the focused editor's caret blinking anew, showing it, as
// GTK does on a focus, an edit and a key. It does nothing when GTK keeps its
// own blink.
func (w *window) blinkCaret(v *view) {
	if v == nil || v.deleted || caretWidget(v) == 0 || w.focus != v || w.closing.Load() {
		return
	}
	blink := takeCaretBlink()
	if blink.on == 0 {
		return
	}
	w.stopCaretBlink()
	w.caret.v, w.caret.started, w.caret.hidden = v, time.Now(), false
	w.setCaretHidden(v, false)
	w.caret.src = gTimeoutAdd(uint32(blink.on/time.Millisecond), cbCaretBlink, w.handle)
}

// caretStep switches the caret, and stops blinking once GTK's blink timeout
// has passed since the blink began, leaving it shown.
func (w *window) caretStep() {
	v := w.caret.v
	w.caret.src = 0
	if v == nil || v.deleted || caretWidget(v) == 0 || w.focus != v || w.closing.Load() {
		w.stopCaretBlink()
		return
	}
	hide, wait, done := caretNext(takeCaretBlink(), time.Since(w.caret.started), w.caret.hidden)
	if done {
		w.stopCaretBlink()
		return
	}
	w.caret.hidden = hide
	w.setCaretHidden(v, hide)
	w.caret.src = gTimeoutAdd(uint32(wait/time.Millisecond), cbCaretBlink, w.handle)
}

// stopCaretBlink ends the blink and shows the caret again.
func (w *window) stopCaretBlink() {
	if w.caret.src != 0 {
		gSourceRemove(w.caret.src)
	}
	if v := w.caret.v; v != nil && !v.deleted && !w.closing.Load() {
		w.setCaretHidden(v, false)
	}
	w.caret = caretState{}
}

// caretWidget is the widget whose style sheet carries the caret and names
// the editor: a multiline field's text view, else its entry. A multiline
// field's entry is the scrolled window around it.
func caretWidget(v *view) uintptr {
	if v.textView != 0 {
		return v.textView
	}
	return v.entry
}

// setCaretHidden draws the editor's caret or not, through the class its
// style sheet turns transparent.
func (w *window) setCaretHidden(v *view, hidden bool) {
	widget := caretWidget(v)
	if widget == 0 {
		return
	}
	if hidden {
		gtkWidgetAddCSSClass(widget, cstr(caretOffClass))
		return
	}
	gtkWidgetRemoveCSSClass(widget, cstr(caretOffClass))
}

func caretBlinkCallback(data uintptr) int32 {
	if w := windowOf(data); w != nil {
		w.caretStep()
	}
	return 0
}

// caretNext says what the blink does at a step since it began: switch the
// caret and wait before the next switch, or stop once GTK's blink timeout
// has passed, leaving the caret shown.
func caretNext(b caretBlink, since time.Duration, hidden bool) (hide bool, wait time.Duration, done bool) {
	if since >= b.timeout {
		return false, 0, true
	}
	if hidden {
		return false, b.on, false
	}
	return true, b.off, false
}
