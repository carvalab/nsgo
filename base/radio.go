package base

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// Radio is one option of a set the user picks exactly one of, in a
// RadioGroup with the others. Its children are the app's indicator and
// label; a GroupStyle under Style.Group follows the radio's Checked.
type Radio struct {
	// Ref and LabelledBy are the control view's, as a core.View's.
	Ref        *core.Ref
	LabelledBy []*core.Ref
	// Invalid is core.View.Invalid, for accessibility and aria-invalid styles.
	Invalid  func() bool
	Checked  func() bool
	Disabled func() bool
	// OnChange receives true when an unchecked radio is pressed: the app
	// checks it and unchecks the others. A checked radio reports nothing,
	// as a radio cannot uncheck itself.
	OnChange  func(checked bool)
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	Children  []core.Node
	Label     string
	LabelFunc func() string
	Hint      string
	HintFunc  func() string
	TestID    string
	// HitSlop is how far outside the radio presses count.
	HitSlop core.Edges
	// OnLayout, OnFocusIn, OnFocusOut and Tooltip are its view's, as a core.View's.
	OnLayout              func(core.Bounds)
	OnFocusIn, OnFocusOut func()
	Tooltip               core.Node
}

// Render implements core.Node.
func (r Radio) Render(cx *core.Scope) core.Node {
	check := func() {
		if r.OnChange != nil && !is(r.Checked) {
			r.OnChange(true)
		}
	}
	invalid := r.Invalid
	// The radios take the focus, not the group, so each reports its
	// group's Invalid too.
	if g := rovingKey.Use(cx); g != nil && g.invalid != nil {
		invalid = func() bool { return is(r.Invalid) || g.invalid() }
	}
	return rovingView(cx, core.View{Class: r.Class, Style: r.Style, StyleFunc: r.StyleFunc, Ref: r.Ref, LabelledBy: r.LabelledBy, Role: core.RoleRadio, Label: r.Label, LabelFunc: r.LabelFunc, Hint: r.Hint, HintFunc: r.HintFunc, TestID: r.TestID, OnLayout: r.OnLayout, OnFocusIn: r.OnFocusIn, OnFocusOut: r.OnFocusOut, Tooltip: r.Tooltip, HitSlop: r.HitSlop,
		// Checked and selected both: some screen readers read one, some
		// the other, as gpui-base's Radio states toggled and selected.
		Disabled: r.Disabled, Invalid: invalid, Checked: r.Checked, Selected: r.Checked,
		OnPress:  func(core.PressEvent) { check() },
		Children: r.Children}, r.Checked, check)
}

// RadioGroup holds a set of Radios, which assistive technology hears as
// one set and the keyboard focus as one Tab stop: the checked radio, else
// the first enabled one. Up and Left, Down and Right move to the previous
// and next enabled radio, around the ends, and check it. It holds no
// value: each radio is told whether it is checked.
type RadioGroup struct {
	// Invalid is core.View.Invalid, for accessibility and aria-invalid
	// styles, on the group and on each of its radios, which take the focus.
	Invalid   func() bool
	Class     string
	Style     core.Style
	StyleFunc func() core.Style
	Children  []core.Node
	Label     string
	LabelFunc func() string
	TestID    string
	// OnLayout, OnFocusIn, OnFocusOut and Tooltip are its view's, as a core.View's.
	OnLayout              func(core.Bounds)
	OnFocusIn, OnFocusOut func()
	Tooltip               core.Node
}

// Render implements core.Node.
func (g RadioGroup) Render(cx *core.Scope) core.Node {
	group := newRoving(cx, false)
	group.invalid = g.Invalid
	return core.View{Class: g.Class, Style: g.Style, StyleFunc: g.StyleFunc, Role: core.RoleRadioGroup, Invalid: g.Invalid, Label: g.Label, LabelFunc: g.LabelFunc, TestID: g.TestID, OnLayout: g.OnLayout, OnFocusIn: g.OnFocusIn, OnFocusOut: g.OnFocusOut, Tooltip: g.Tooltip,
		Children: append(slices.Clip(g.Children), group.keys())}
}
