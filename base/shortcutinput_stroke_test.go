package base

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

// A recorded stroke is one the keymap matches: the name the platform gives the key, or the US keyboard's for a letter of another script and for a digit key that types none.
func TestRecordedStroke(t *testing.T) {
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
	} {
		if got := recordedStroke(core.KeyEvent{Key: c.key, Code: c.code, Modifiers: c.mods}); got != c.want {
			t.Errorf("%q at %s recorded as %q, want %q", c.key, c.code, got, c.want)
		} else if label := core.KeyLabel(got, core.OSLinux, false, ""); label == "" {
			t.Errorf("%q has no label", got)
		}
	}
	if got := core.KeyLabel("ctrl++", core.OSLinux, false, ""); got != "Ctrl++" {
		t.Errorf("ctrl++ shows %q", got)
	}
}
