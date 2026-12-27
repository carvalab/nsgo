package base

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ShortcutInput records a keyboard shortcut, as the row of a settings page
// where the user presses the keys for "New Tab" does. Focused (a press,
// Tab), the next key pressed with its modifiers is its value, a stroke as the
// keymap binds it ("ctrl+shift+t", "meta+k", "f11"), shown as menus show it
// (core.Scope.KeyLabel). While it has the focus every key is its own: the
// app's shortcuts and the window's own keys, such as F11's full screen, do
// not run. Escape alone ends the recording, Backspace or Delete alone clears
// the shortcut, and Tab and Shift+Tab move the focus. Keys the system or a
// browser keeps for itself, such as Cmd+Tab or a browser's Ctrl+W, never
// reach the app and cannot be recorded, nor can a key without a name, such
// as Android's Back and volume keys, which do what they always do. The look is the app's: focus styles
// it while it records, data-empty: while it holds no shortcut.
type ShortcutInput struct {
	// Invalid is core.View.Invalid, for accessibility and aria-invalid styles.
	Invalid func() bool
	// Value makes the shortcut controlled, "" for none, shown as it is;
	// DefaultValue starts its own.
	Value        func() string
	DefaultValue string
	// Placeholder shows while it holds no shortcut.
	Placeholder string
	// Disabled keeps the focus off it and records nothing.
	Disabled func() bool
	// OnChange receives the shortcut the user recorded, or "" once cleared; a
	// Value the app passes is never reported.
	OnChange func(value string)
	// OnFocus and OnBlur say that it starts and stops recording.
	OnFocus, OnBlur func()
	// Label names the command for assistive technology, which then hears the
	// shortcut as its value.
	Label string
	// LabelFunc binds a changing Label.
	LabelFunc func() string
	Hint      string
	HintFunc  func() string
	// Ref's Focus starts recording, and its Blur ends it.
	Ref       *core.Ref
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	TestID    string
	// OnLayout, OnFocusIn, OnFocusOut and Tooltip are its view's, as a core.View's.
	OnLayout              func(core.Bounds)
	OnFocusIn, OnFocusOut func()
	Tooltip               core.Node
}

// Render implements core.Node.
func (s ShortcutInput) Render(cx *core.Scope) core.Node {
	own := core.NewSignal(cx, s.DefaultValue)
	value := own.Get
	if s.Value != nil {
		value = s.Value
	}
	ref := s.Ref
	if ref == nil {
		ref = &core.Ref{}
	}
	// A focused view that turns disabled keeps the focus by itself.
	cx.Effect(func() {
		if is(s.Disabled) {
			core.Untracked(cx, func() bool { ref.Blur(); return true })
		}
	})
	var accessible func() core.AccessibilityValue
	if s.Label != "" || s.LabelFunc != nil {
		accessible = func() core.AccessibilityValue { return core.AccessibilityValue{Text: cx.KeyLabel(value())} }
	}
	record := func(stroke string) {
		if s.Value == nil {
			own.Set(stroke)
		}
		if s.OnChange != nil {
			s.OnChange(stroke)
		}
	}
	return core.View{Class: s.Class, Style: s.Style, StyleFunc: s.StyleFunc, Role: core.RoleButton, Label: s.Label, LabelFunc: s.LabelFunc, Hint: s.Hint, HintFunc: s.HintFunc, AccessibilityValue: accessible,
		TestID: s.TestID, Ref: ref, Disabled: s.Disabled, Invalid: s.Invalid, OnLayout: s.OnLayout, OnFocus: s.OnFocus, OnBlur: s.OnBlur, OnFocusIn: s.OnFocusIn, OnFocusOut: s.OnFocusOut, Tooltip: s.Tooltip,
		// A click presses without focusing.
		OnPress: func(core.PressEvent) { ref.Focus() },
		OnKeyDown: func(e core.KeyEvent) bool {
			if core.Untracked(cx, func() bool { return is(s.Disabled) }) {
				return false
			}
			bare := !e.Modifiers.Control && !e.Modifiers.Alt && !e.Modifiers.Shift && !e.Modifiers.Platform
			switch {
			case e.Key == "tab" && !e.Modifiers.Control && !e.Modifiers.Alt && !e.Modifiers.Platform:
				// It moves the focus here, so the app's bindings on Tab do not run.
				dir := core.FocusDirNext
				if e.Modifiers.Shift {
					dir = core.FocusDirPrev
				}
				return core.MoveFocus(cx, dir, true)
			case e.Key == "":
				// A key without a name, such as Android's Back, volume and media keys, is the system's.
				return false
			case e.Key == "shift", e.Key == "ctrl", e.Key == "alt", e.Key == "meta":
				// The recording waits for a key.
			case e.Repeat:
			case e.Key == "escape" && bare:
				ref.Blur()
			case (e.Key == "backspace" || e.Key == "delete") && bare:
				record("")
			default:
				record(recordedStroke(e))
			}
			return true
		},
		PartStates: func() core.PartStates {
			if value() == "" {
				return core.PartStates{Data: []string{"empty"}}
			}
			return core.PartStates{}
		},
		Children: []core.Node{core.Text{ContentFunc: func() string {
			if v := value(); v != "" {
				return cx.KeyLabel(v)
			}
			return s.Placeholder
		}}}}
}

// recordedStroke writes e's key with its modifiers as the keymap matches it.
// A key that types a letter of another script, or a digit key that types
// none, is written as a US keyboard names it, which the keymap matches too.
func recordedStroke(e core.KeyEvent) string {
	name := e.Key
	if latin := (&driver.KeyLayout{}).LatinName(e.Key, e.Code); latin != "" {
		name = latin
	}
	// The literal modifiers come last, after any "mod" spelling.
	names := driver.ShortcutNames(name, driver.Modifiers{Control: e.Modifiers.Control, Alt: e.Modifiers.Alt, Shift: e.Modifiers.Shift, Platform: e.Modifiers.Platform}, false)
	return names[len(names)-1]
}
