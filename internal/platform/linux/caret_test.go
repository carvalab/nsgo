//go:build linux && !android

package linux

import (
	"strings"
	"testing"
	"time"
)

// TestCaretNextBlinksThenStops checks a blink GTK's settings asked for: the
// caret shows for two thirds of the period, hides for one, and stops
// blinking, shown, after GTK's blink timeout.
func TestCaretNextBlinksThenStops(t *testing.T) {
	b := caretBlink{on: 800 * time.Millisecond, off: 400 * time.Millisecond, timeout: 10 * time.Second}
	if hide, wait, done := caretNext(b, b.on, false); !hide || wait != b.off || done {
		t.Fatalf("a shown caret hides, then waits %v, got hide=%v wait=%v done=%v", b.off, hide, wait, done)
	}
	if hide, wait, done := caretNext(b, b.on+b.off, true); hide || wait != b.on || done {
		t.Fatalf("a hidden caret shows, then waits %v, got hide=%v wait=%v done=%v", b.on, hide, wait, done)
	}
	if hide, wait, done := caretNext(b, b.timeout, true); !done || hide || wait != 0 {
		t.Fatalf("at the timeout the blink stops shown, got hide=%v wait=%v done=%v", hide, wait, done)
	}
	if hide, _, done := caretNext(b, b.timeout-time.Millisecond, false); done || !hide {
		t.Fatalf("just before the timeout the caret still blinks, got hide=%v done=%v", hide, done)
	}
}

// TestEntryStyleHidesTheCaretOfABlinkingEditor checks the class a blink
// switches: without it, turning GTK's blink off would leave no caret.
func TestEntryStyleHidesTheCaretOfABlinkingEditor(t *testing.T) {
	v := &view{}
	v.editorNum = 7
	css := entryStyle(v)
	rule := "#nsgo-input-7." + caretOffClass
	if !strings.Contains(css, rule) || !strings.Contains(css, "caret-color: transparent") {
		t.Fatalf("the editor's style must hide the caret of %s, got:\n%s", rule, css)
	}
}

// TestCaretWidgetPicksTheNamedEditor checks the widget the blink puts its
// class on: a multiline field's text view, which its style sheet names, and
// not the scrolled window around it.
func TestCaretWidgetPicksTheNamedEditor(t *testing.T) {
	if got := caretWidget(&view{entry: 11, textView: 22}); got != 22 {
		t.Fatalf("multiline caret widget = %d, want its text view 22", got)
	}
	if got := caretWidget(&view{entry: 11}); got != 11 {
		t.Fatalf("single-line caret widget = %d, want its entry 11", got)
	}
	if got := caretWidget(&view{}); got != 0 {
		t.Fatalf("a view with no editor has caret widget %d, want 0", got)
	}
}

// TestCaretStepClearsStateWhenUnfocusedOrDeleted checks that caretStep and
// stopCaretBlink clear the caret class and state when focus moved away, and
// avoid touching a deleted view's widget.
func TestCaretStepClearsStateWhenUnfocusedOrDeleted(t *testing.T) {
	origRemove := gtkWidgetRemoveCSSClass
	origSourceRemove := gSourceRemove
	t.Cleanup(func() {
		gtkWidgetRemoveCSSClass = origRemove
		gSourceRemove = origSourceRemove
	})
	var removedWidgets []uintptr
	var removedSources []uint32
	gtkWidgetRemoveCSSClass = func(widget uintptr, _ *byte) { removedWidgets = append(removedWidgets, widget) }
	gSourceRemove = func(id uint32) { removedSources = append(removedSources, id) }

	v := &view{entry: 42}
	w := &window{caret: caretState{v: v, hidden: true, src: 7}}
	// Focus moved elsewhere before the timer fired: caretStep must unhide v and clear w.caret.
	w.caretStep()
	if w.caret != (caretState{}) {
		t.Fatalf("caret state after unfocused step = %+v, want zero", w.caret)
	}
	if len(removedWidgets) != 1 || removedWidgets[0] != 42 {
		t.Fatalf("removed CSS class from %v, want [42]", removedWidgets)
	}

	// A deleted view must cancel its source without touching its widget.
	removedWidgets = nil
	v.deleted = true
	w.caret = caretState{v: v, hidden: true, src: 9}
	w.stopCaretBlink()
	if w.caret != (caretState{}) {
		t.Fatalf("caret state after stop on deleted view = %+v, want zero", w.caret)
	}
	if len(removedSources) != 1 || removedSources[0] != 9 {
		t.Fatalf("removed sources = %v, want [9]", removedSources)
	}
	if len(removedWidgets) != 0 {
		t.Fatalf("touched deleted widget %v, want none", removedWidgets)
	}
}
