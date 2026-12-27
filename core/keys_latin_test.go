package core_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// The stroke is one the keymap matches: the name the platform gives the key, or the US keyboard's for a letter of another script and for a digit key that types none.
func TestLatinShortcut(t *testing.T) {
	for _, c := range []struct {
		key, code string
		mods      core.Modifiers
		want      string
	}{
		{key: "c", code: "KeyC", mods: core.Modifiers{Control: true}, want: "ctrl+c"},
		{key: "с", code: "KeyC", mods: core.Modifiers{Control: true}, want: "ctrl+c"},
		{key: "&", code: "Digit1", mods: core.Modifiers{Shift: true}, want: "shift+1"},
		{key: "ß", code: "Minus", want: "ß"},
		{key: "+", code: "NumpadAdd", mods: core.Modifiers{Control: true}, want: "ctrl++"},
		{key: "enter", code: "Enter", mods: core.Modifiers{Platform: true}, want: "meta+enter"},
		{key: "k", code: "KeyK", mods: core.Modifiers{Control: true, Alt: true, Shift: true, Platform: true}, want: "ctrl+alt+shift+meta+k"},
		{key: "shift", code: "ShiftLeft", mods: core.Modifiers{Shift: true}},
		{code: "Digit1"},
	} {
		if got := (core.KeyEvent{Key: c.key, Code: c.code, Modifiers: c.mods}).LatinShortcut(); got != c.want {
			t.Errorf("%q at %s gives %q, want %q", c.key, c.code, got, c.want)
		} else if got != "" && core.KeyLabel(got, core.OSLinux, false, "") == "" {
			t.Errorf("%q has no label", got)
		}
	}
	if got := core.KeyLabel("ctrl++", core.OSLinux, false, ""); got != "Ctrl++" {
		t.Errorf("ctrl++ shows %q", got)
	}
}
