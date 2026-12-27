package ui

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// ShortcutInput records a keyboard shortcut in a bordered field, its rim in
// the accent while it records and its placeholder faint: base.ShortcutInput
// with a field's look.
type ShortcutInput struct {
	// Invalid is core.View.Invalid, for accessibility and aria-invalid styles.
	Invalid func() bool
	// Value makes the shortcut controlled; DefaultValue starts its own.
	Value        func() string
	DefaultValue string
	Placeholder  string
	// PlaceholderFunc binds a changing Placeholder.
	PlaceholderFunc func() string
	Disabled        func() bool
	// OnChange receives the shortcut the user recorded, or "" once cleared.
	OnChange func(value string)
	// OnFocus and OnBlur say that it starts and stops recording.
	OnFocus, OnBlur func()
	// Label names the command for assistive technology.
	Label string
	// LabelFunc binds a changing Label.
	LabelFunc func() string
	Ref       *core.Ref
	TestID    string
	Style     core.Style
}

// Render implements core.Node.
func (s ShortcutInput) Render(cx *core.Scope) core.Node {
	return base.ShortcutInput{Invalid: s.Invalid, Value: s.Value, DefaultValue: s.DefaultValue, Placeholder: s.Placeholder, PlaceholderFunc: s.PlaceholderFunc, Disabled: s.Disabled,
		OnChange: s.OnChange, OnFocus: s.OnFocus, OnBlur: s.OnBlur, Label: s.Label, LabelFunc: s.LabelFunc, Ref: s.Ref, TestID: s.TestID,
		Style: TypeBody.Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, AlignSelf: core.AlignStart,
			Height: core.Pt(fieldHeight(cx)), MinWidth: core.Pt(140), Padding: core.Symmetric(0, 10), CornerRadius: RadiusControl, BorderCurve: core.BorderCurveContinuous, BorderWidth: 1,
			Color: core.ColorText, Background: ColorField, BorderColor: ColorFieldBorder, Transition: quick,
			Hover: &core.Style{BorderColor: Mix(ColorFieldBorder, core.ColorText, 0.25)}, Focus: &core.Style{BorderColor: core.ColorAccent},
			AriaInvalid: invalidRim(), Disabled: disabledField(s.Style),
			Data: []core.DataStyle{{Name: "empty", Style: &core.Style{Color: ColorFaint}}}}).Merge(s.Style)}
}
