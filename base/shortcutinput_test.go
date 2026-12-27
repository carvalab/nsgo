package base_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A focused recorder takes every key for itself: what it records, clears and leaves to the focus and the app.
func TestShortcutInputRecordsTheNextKey(t *testing.T) {
	var changes, fired []string
	var focus, blur int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		for _, k := range []string{"ctrl+t", "f11", "escape", "enter", "space", "tab", "shift+tab"} {
			cx.OnKeyWith(k, core.KeyOptions{When: core.KeyAlways}, func() { fired = append(fired, k) })
		}
		return core.View{Children: []core.Node{
			base.ShortcutInput{TestID: "shortcut", Label: "New Tab", Placeholder: "Record shortcut",
				OnChange: func(v string) { changes = append(changes, v) },
				OnFocus:  func() { focus++ }, OnBlur: func() { blur++ }},
			base.Button{TestID: "next", Label: "Next", Children: []core.Node{core.Text{Content: "Next"}}},
		}}
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	shows := func(want string) {
		t.Helper()
		if got := app.Find("shortcut").Children[0].Text; got != want {
			t.Errorf("shows %q, want %q", got, want)
		}
	}
	shows("Record shortcut")
	app.Press("shortcut")
	if !app.Find("shortcut").Focused || focus != 1 {
		t.Fatalf("a press did not focus it: focus %d", focus)
	}
	press := func(key string, want ...string) {
		t.Helper()
		changes, fired = nil, nil
		app.Key(key)
		if !slices.Equal(changes, want) {
			t.Errorf("%s reported %q, want %q", key, changes, want)
		}
		if len(fired) != 0 {
			t.Errorf("%s ran the app's %q", key, fired)
		}
	}
	press("ctrl+t", "ctrl+t")
	shows("Ctrl+T")
	if got := app.Find("shortcut").Props.Value.Text; got != "Ctrl+T" {
		t.Errorf("assistive technology hears the value %q", got)
	}
	press("meta+alt+shift+ctrl+k", "ctrl+alt+shift+meta+k")
	press("f11", "f11")
	press("enter", "enter")
	press("space", "space")
	press("shift+1", "shift+1")
	press("ctrl+escape", "ctrl+escape")
	press("ctrl+tab", "ctrl+tab")
	press("shift+backspace", "shift+backspace")
	press("shift")
	press("backspace", "")
	shows("Record shortcut")
	press("x", "x")
	press("delete", "")

	// Tab moves the focus, as from any control, without running the app's binding.
	changes, fired = nil, nil
	app.Key("tab")
	if !app.Find("next").Focused || blur != 1 || len(changes) != 0 {
		t.Errorf("Tab left the focus on it, or recorded %q (blurs %d)", changes, blur)
	}
	if len(fired) != 0 {
		t.Errorf("Tab ran the app's %q", fired)
	}
	app.Focus("shortcut")
	app.Key("shift+tab")
	if !app.Find("next").Focused || len(fired) != 0 {
		t.Errorf("Shift+Tab left the focus on it, or ran the app's %q", fired)
	}
	app.Focus("shortcut")

	press("ctrl+t", "ctrl+t")
	press("escape")
	if app.Find("shortcut").Focused {
		t.Error("Escape did not end the recording")
	}
	shows("Ctrl+T")
	fired = nil
	app.Key("ctrl+t")
	if !slices.Equal(fired, []string{"ctrl+t"}) {
		t.Errorf("the app's shortcut did not come back: %q", fired)
	}
}

// Value is the app's, disabled records nothing, and Escape ends the recording without closing the dialog around it.
func TestShortcutInputControlledDisabledAndInADialog(t *testing.T) {
	value, disabled, open := "meta+k", false, true
	var values *core.Signal[string]
	var off, shown *core.Signal[bool]
	var changes []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		values, off, shown = core.NewSignal(cx, value), core.NewSignal(cx, disabled), core.NewSignal(cx, open)
		return base.Dialog{Open: shown.Get, OnOpenChange: func(o bool, _ base.Reason) { shown.Set(o) }, Label: "Shortcuts",
			Children: []core.Node{base.ShortcutInput{TestID: "shortcut", Value: values.Get, Disabled: off.Get,
				OnChange: func(v string) { changes = append(changes, v) }}}}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	shows := func(want string) {
		t.Helper()
		if got := app.Find("shortcut").Children[0].Text; got != want {
			t.Errorf("shows %q, want %q", got, want)
		}
	}
	shows("⌘K")
	app.Focus("shortcut")
	app.Key("meta+j")
	if !slices.Equal(changes, []string{"meta+j"}) {
		t.Errorf("reported %q", changes)
	}
	// The app did not take it.
	shows("⌘K")
	values.Set("ctrl+shift+t")
	app.Settle()
	shows("⌃⇧T")

	app.Key("escape")
	if app.Find("shortcut").Focused || !shown.GetUntracked() {
		t.Errorf("Escape closed the dialog, or kept the recording")
	}

	app.Focus("shortcut")
	off.Set(true)
	app.Settle()
	if app.Find("shortcut").Focused {
		t.Error("disabled, it keeps the focus")
	}
	changes = nil
	app.Key("meta+j")
	if len(changes) != 0 || app.Find("shortcut").Focused {
		t.Errorf("disabled, it records %q", changes)
	}
}

// Disabled while it records, it stops once and gives the app its shortcuts back; enabled again, it waits to be focused.
func TestShortcutInputDisabledWhileRecording(t *testing.T) {
	var changes []string
	var blurs, fired int
	var off *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		off = core.NewSignal(cx, false)
		cx.OnKeyWith("ctrl+k", core.KeyOptions{When: core.KeyAlways}, func() { fired++ })
		return base.ShortcutInput{TestID: "shortcut", Disabled: off.Get,
			OnChange: func(v string) { changes = append(changes, v) }, OnBlur: func() { blurs++ }}
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	app.Focus("shortcut")
	off.Set(true)
	app.Settle()
	app.Key("ctrl+k")
	off.Set(false)
	app.Settle()
	app.Key("ctrl+k")
	if blurs != 1 || fired != 2 || len(changes) != 0 || app.Find("shortcut").Focused {
		t.Errorf("%d blurs, the app's shortcut ran %d times, recorded %q", blurs, fired, changes)
	}
}

// Keys without a name, as Android's Back, volume and media keys, stay the system's: the recorder does not consume them.
func TestShortcutInputLeavesKeysWithoutANameToTheSystem(t *testing.T) {
	var changes []string
	var view core.View
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		view = base.ShortcutInput{OnChange: func(v string) { changes = append(changes, v) }}.Render(cx).(core.View)
		return view
	}, nsgotest.Environment(core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}))
	if view.OnKeyDown(core.KeyEvent{}) {
		t.Error("it took a key without a name")
	}
	if !view.OnKeyDown(core.KeyEvent{Key: "shift", Modifiers: core.Modifiers{Shift: true}}) {
		t.Error("a modifier alone ran past the recording")
	}
	if len(changes) != 0 {
		t.Errorf("they recorded %q", changes)
	}
}

func TestShortcutInputPlaceholderFunc(t *testing.T) {
	var words *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		words = core.NewSignal(cx, "Record shortcut")
		return base.ShortcutInput{TestID: "shortcut", PlaceholderFunc: words.Get}
	})
	for _, want := range []string{"Record shortcut", "Grabar atajo"} {
		words.Set(want)
		app.Settle()
		if got := app.Find("shortcut").Children[0].Text; got != want {
			t.Errorf("shows %q, want %q", got, want)
		}
	}
}
