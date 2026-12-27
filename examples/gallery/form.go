package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/nsgo/examples/gallery/locales"
	"github.com/nsgo-dev/nsgo/ui"
)

// fieldProps are a labelled input's: api names the property it shows,
// hint is a plain note and next is the input return focuses.
type fieldProps struct {
	label, api string
	hint       func() string
	next       *core.Ref
}

// formField is a labelled ui.Input: the label, the property it shows and a
// note above it.
func formField(p fieldProps, in base.Input) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		if p.next != nil {
			in.ReturnKeyType = core.ReturnKeyNext
			in.OnSubmit = func(string) { p.next.Focus() }
		} else if in.ReturnKeyType == 0 {
			in.ReturnKeyType = core.ReturnKeyDone
		}
		head := core.HStack(
			core.Style{AlignItems: core.AlignBaseline, Gap: 8},
			core.Text{Content: p.label, Style: core.Style{FlexGrow: 1, FontSize: 13, FontWeight: core.FontWeightMedium, Color: core.ColorTextMuted}},
		)
		if p.api != "" {
			head.Children = append(head.Children, API{Text: p.api})
		}
		if p.hint != nil {
			head.Children = append(head.Children, core.Text{ContentFunc: p.hint, Style: core.Style{FontSize: 13, Color: ui.ColorFaint}})
		}
		return core.VStack(core.Style{Gap: 6}, head, ui.Input(in))
	})
}

// pair is two nodes side by side, equal widths.
func pair(a, b core.Node) core.Node {
	return core.HStack(core.Style{AlignItems: core.AlignStretch, Gap: 8}, ui.Cell{Child: a}, ui.Cell{Child: b})
}

// keepOnly is an OnChange that holds value to what filter keeps of the
// typed text, as a field whose KeyboardType only picks a software keyboard
// takes anything a hardware keyboard types. A field whose binding sends only
// what differs from its last text takes the typed text before it goes back.
func keepOnly(cx *core.Scope, value *core.Signal[string], filter func(string) string) func(string) {
	return func(typed string) {
		kept := filter(typed)
		if kept == typed || kept != value.GetUntracked() {
			value.Set(kept)
			return
		}
		value.Set(typed)
		cx.Post(func() { value.Set(kept) })
	}
}

// halfWidth is r with a full-width form, such as an IME's digits, folded
// to ASCII.
func halfWidth(r rune) rune {
	if r >= '！' && r <= '～' {
		return r - '！' + '!'
	}
	return r
}

// digitText is the ASCII digits of s.
func digitText(s string) string {
	return strings.Map(func(r rune) rune {
		if r = halfWidth(r); r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// decimalText is the digits of s and its first point.
func decimalText(s string) string {
	point := false
	return strings.Map(func(r rune) rune {
		switch r = halfWidth(r); {
		case r >= '0' && r <= '9':
			return r
		case r == '.' && !point:
			point = true
			return r
		}
		return -1
	}, s)
}

// phoneText is what of s a phone number writes: digits, a plus, spaces,
// hyphens and parentheses.
func phoneText(s string) string {
	return strings.Map(func(r rune) rune {
		if r = halfWidth(r); r >= '0' && r <= '9' || strings.ContainsRune("+ -()", r) {
			return r
		}
		return -1
	}, s)
}

// autoGrow is a multiline input that grows with its text
// (OnContentSizeChange), up to 5 lines.
func autoGrow() core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		tr := locales.For(cx)
		height := core.NewSignal(cx, core.Points(0))
		size := core.NewSignal(cx, "–")
		return formField(fieldProps{label: tr.FormGrowsWithItsText(), hint: size.Get},
			base.Input{Multiline: true, Placeholder: tr.FormTypeSeveralLines(),
				OnContentSizeChange: func(s core.Size) {
					size.Set(fmt.Sprintf("%d×%d", int(s.Width+0.5), int(s.Height+0.5)))
					height.Set(min(s.Height, 110))
				},
				StyleFunc: func() core.Style { return core.Style{Height: core.Pt(max(height.Get(), 20) + 14)} }})
	})
}

// plainTitle is a title that reads as plain text but is a ui.Field with
// its box turned off.
func plainTitle() core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		tr := locales.For(cx)
		return core.VStack(
			core.Style{Gap: 6},
			APILine{Label: tr.FormPlainTitle(), Names: "ui.Field, core.Zero"},
			ui.Field{TestID: "plain-title", DefaultValue: tr.FormUntitledDocument(), Placeholder: tr.FormUntitledDocument(), ReturnKeyType: core.ReturnKeyDone,
				Style: core.Style{Height: core.Pt(36), FontSize: 24, FontWeight: ui.Bold, LetterSpacing: -0.4,
					Background: core.Transparent, BorderWidth: core.Zero}},
		)
	})
}

// inputDemo is ui's text fields: ui.Input and its base form, ui.Field,
// the fields for numbers, tags, codes and shortcuts, ui.Input's options and its
// selection.
func inputDemo(cx *core.Scope) core.Node {
	return demoPage(cx, pageProps{}, inputPlayground, fieldCard, numberInputCard, tagInputCard, otpInputCard, shortcutInputCard, keyboardTypesCard, autofillCard, textCard, inputSelectionCard)
}

// fieldCard is ui.Field, sized by its Style.
func fieldCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	value := core.NewSignal(cx, "")
	multiline, disabled := core.NewSignal(cx, false), core.NewSignal(cx, false)
	return Playground{Title: "Field", UIOnly: true, Fill: true, Stage: func() core.Node {
		style := core.Style{Height: core.Pt(36), Padding: core.Symmetric(0, 12)}
		if multiline.Get() {
			style = core.Style{Height: core.Pt(100), Padding: core.Symmetric(10, 12)}
		}
		return ui.Field{TestID: "field", Value: value.Get, OnChange: value.Set, Placeholder: tr.CompTypeHere(), Multiline: multiline.Get(), Disabled: disabled.Get, Style: style}
	}, Knobs: []core.Node{boolKnob("Multiline", multiline), boolKnob("Disabled", disabled)}}
}

// shortcutInputCard is ui.ShortcutInput under its base form, both recording
// the one shortcut.
func shortcutInputCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	shortcut, disabled := core.NewSignal(cx, "mod+t"), core.NewSignal(cx, false)
	return Playground{Title: "ShortcutInput", Adapt: adaptTouch, Event: shortcut.Get, Base: baseShortcutInputForm(cx, shortcut, disabled), Stage: func() core.Node {
		return ui.ShortcutInput{TestID: "shortcut", Label: tr.LibShortcut(), Placeholder: tr.LibRecordShortcut(), Value: shortcut.Get, OnChange: shortcut.Set, Disabled: disabled.Get}
	}, BaseKnobs: []core.Node{boolKnob("Disabled", disabled)}}
}

// keyboardTypesCard is a field for each KeyboardType, which picks the
// on-screen keyboard and what a hardware one may type.
func keyboardTypesCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	code, phone := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	age, amount := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	return Section{Title: tr.FormKeyboardTypes(), Note: "KeyboardType", Children: []core.Node{
		formField(fieldProps{label: tr.FormEMail(), api: "KeyboardEmail"},
			base.Input{KeyboardType: core.KeyboardEmail, AutoCapitalize: core.AutoCapitalizeNone, NoAutoCorrect: true, Placeholder: "ada@example.com"}),
		formField(fieldProps{label: tr.FormPhone(), api: "KeyboardPhone"}, base.Input{Value: phone.Get, OnChange: keepOnly(cx, phone, phoneText), KeyboardType: core.KeyboardPhone, Placeholder: "+1 555 0100"}),
		formField(fieldProps{label: tr.FormWebsite(), api: "KeyboardURL"},
			base.Input{KeyboardType: core.KeyboardURL, AutoCapitalize: core.AutoCapitalizeNone, NoAutoCorrect: true, Placeholder: "https://"}),
		pair(
			formField(fieldProps{label: tr.FormAge(), api: "KeyboardNumber"}, base.Input{Value: age.Get, OnChange: keepOnly(cx, age, digitText), KeyboardType: core.KeyboardNumber, MaxLength: 3, Placeholder: "36"}),
			formField(fieldProps{label: tr.FormAmount(), api: "KeyboardDecimal"}, base.Input{Value: amount.Get, OnChange: keepOnly(cx, amount, decimalText), KeyboardType: core.KeyboardDecimal, Placeholder: "$0.00"}),
		),
		formField(fieldProps{label: tr.FormOffset(), hint: label(tr.FormDarkKeyboardIos())},
			base.Input{IOS: core.IOSInputProps{KeyboardAppearance: core.KeyboardAppearanceDark}, Placeholder: "-12.5"}),
		formField(fieldProps{label: tr.FormVerificationCode(), hint: func() string { return fmt.Sprintf("%d/6", len(code.Get())) }},
			base.Input{TestID: "code", Value: code.Get, OnChange: keepOnly(cx, code, digitText), KeyboardType: core.KeyboardNumber, MaxLength: 6, Placeholder: "000000",
				Style: core.Style{Height: core.Pt(44), LetterSpacing: 10, FontSize: 22, FontWeight: ui.Medium, TextAlign: core.TextAlignCenter}}),
	}}
}

// autofillCard is a field for each kind of AutoComplete, which the
// platform fills from what it has saved.
func autofillCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	return Section{Title: tr.FormAutofill(), Note: "AutoComplete", Children: []core.Node{
		formField(fieldProps{label: tr.FormName(), api: "AutoCompleteName"},
			base.Input{AutoComplete: core.AutoCompleteName, AutoCapitalize: core.AutoCapitalizeWords, Placeholder: "Ada Lovelace"}),
		formField(fieldProps{label: tr.FormPassword(), api: "Masked"},
			base.Input{Masked: true, AutoComplete: core.AutoCompleteNewPassword, Placeholder: tr.FormAtLeast8Characters()}),
		formField(fieldProps{label: tr.FormStreet(), api: "AutoCompleteStreetAddress"},
			base.Input{AutoComplete: core.AutoCompleteStreetAddress, Placeholder: "12 Analytical Way"}),
		pair(
			formField(fieldProps{label: tr.FormCity()}, base.Input{AutoComplete: core.AutoCompleteCity, Placeholder: "London"}),
			formField(fieldProps{label: tr.FormPostalCode()}, base.Input{AutoComplete: core.AutoCompletePostalCode, AutoCapitalize: core.AutoCapitalizeCharacters, Placeholder: "SW1A 1AA"}),
		),
		formField(fieldProps{label: tr.FormCountry()}, base.Input{AutoComplete: core.AutoCompleteCountry, Placeholder: "United Kingdom"}),
		formField(fieldProps{label: tr.FormOneTimeCode(), api: "AutoCompleteOneTimeCode"},
			base.Input{KeyboardType: core.KeyboardNumber, AutoComplete: core.AutoCompleteOneTimeCode, MaxLength: 6, Placeholder: "123456"}),
	}}
}

// textCard is ui.Input's options.
func textCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	shout, notes := core.NewSignal(cx, ""), core.NewSignal(cx, "")
	refs := []*core.Ref{{}, {}, {}}
	return Section{Title: tr.FormText(), Note: tr.FormInputOptions(), Children: []core.Node{
		formField(fieldProps{label: tr.FormControlled(), hint: label(tr.FormUppercasedAsYouType()), next: refs[1]},
			base.Input{Ref: refs[0], TestID: "shout", Value: shout.Get, OnChange: func(t string) { shout.Set(strings.ToUpper(t)) }, Placeholder: tr.FormTypeInLowerCase()}),
		formField(fieldProps{label: tr.FormReadOnly(), api: "Readonly"}, base.Input{Value: label(tr.FormNotEditable()), Readonly: true}),
		formField(fieldProps{label: tr.FormCustomColors(), api: "PlaceholderColor, SelectionColor", next: refs[2]},
			base.Input{Ref: refs[1], Placeholder: tr.FormABluePlaceholderAnAmber(),
				Style: core.Style{PlaceholderColor: ui.ColorInfo, SelectionColor: core.ColorWarning}}),
		core.VStack(
			core.Style{Gap: 8},
			formField(fieldProps{label: tr.FormNotes(), hint: func() string { return fmt.Sprintf("%d/280", len([]rune(notes.Get()))) }},
				base.Input{Ref: refs[2], Multiline: true, MaxLength: 280, Value: notes.Get, OnChange: notes.Set, Placeholder: tr.FormReturnAddsALine(),
					Style: core.Style{Height: core.Pt(100)}}),
			ui.Meter{Value: func() float64 { return float64(len([]rune(notes.Get()))) / 280 }, Variant: ui.MeterAccent},
		),
		autoGrow(),
		formField(fieldProps{label: tr.FormNoCaret(), api: "HideCaret"}, base.Input{HideCaret: true, DefaultValue: tr.FormNoCaretHere()}),
		formField(fieldProps{label: tr.FormNoPadding(), api: "core.Zero"},
			base.Input{DefaultValue: tr.FormNoPaddingHere(), Style: core.Style{Padding: core.All(core.Zero)}}),
		plainTitle(),
	}}
}

// inputSelectionCard is a field's selection and keys.
func inputSelectionCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	return Section{Title: tr.FormSelectionAndKeys(), Note: "OnSelectionChange", Children: []core.Node{selectionDemo()}}
}

// selectionDemo is OnSelectionChange, OnKeyPress, SelectedRange and
// Ref.SetSelection.
func selectionDemo() core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		tr := locales.For(cx)
		fin := ui.FinOf(cx)
		value := core.NewSignal(cx, tr.FormSelectPartOfThisText())
		rng := core.NewSignal(cx, core.TextRange{})
		keys := core.NewSignalFunc(cx, []string(nil), slices.Equal)
		// Every Set selects again, even the range set last.
		sel := core.NewSignalFunc[core.TextRange](cx, core.TextRange{}, nil)
		input := &core.Ref{}
		selected := func() string {
			// The range is in UTF-16 units; the demo's text is ASCII
			// until the user types otherwise.
			u := []rune(value.Get())
			r := rng.Get()
			if r.Start < 0 || r.End > len(u) || r.Start > r.End {
				return ""
			}
			return string(u[r.Start:r.End])
		}
		return core.VStack(
			core.Style{Gap: 12},
			formField(fieldProps{label: tr.FormText(), hint: func() string { r := rng.Get(); return fmt.Sprintf("%d–%d", r.Start, r.End) }},
				base.Input{Ref: input, Value: value.Get, OnChange: value.Set, SelectedRange: sel.Get, OnSelectionChange: rng.Set, TestID: "selection",
					OnKeyPress: func(k string) {
						keys.Update(func(ks []string) []string {
							ks = append(slices.Clone(ks), k)
							return ks[max(0, len(ks)-8):]
						})
					}, AutoComplete: core.AutoCompleteOff}),
			Caption{Label: tr.FormSelected(), Note: func() string { return fmt.Sprintf("%q", selected()) }},
			core.HStack(
				core.Style{Wrap: core.Wrap, Gap: 6, MinHeight: core.Pt(28)},
				core.Dynamic(func(*core.Scope) core.Node {
					ks := keys.Get()
					if len(ks) == 0 {
						return core.Text{Content: tr.FormKeysYouPressShowHere(), Style: core.Style{FontSize: 13, Color: ui.ColorFaint}}
					}
					var chips []core.Node
					for _, k := range ks {
						if k == " " {
							k = "␣"
						}
						chips = append(chips, core.View{
							Style:     core.Style{MinWidth: core.Pt(28), Height: core.Pt(28), Padding: core.Symmetric(0, 8), CornerRadius: 7, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Background: ui.ColorRaised, BorderWidth: 1, BorderColor: core.ColorBorder},
							StyleFunc: func() core.Style { return fin.Raised().Style() },
							Children:  []core.Node{core.Text{Content: k, Style: core.Style{FontSize: 13, Color: core.ColorText}}},
						})
					}
					return core.Group(chips)
				}),
			),
			pair(
				ui.Button{Text: tr.FormSelectAll(), OnPress: func() {
					input.Focus()
					sel.Set(core.TextRange{Start: 0, End: core.UTF16Len(value.GetUntracked())})
				}},
				ui.Button{Text: tr.FormCaretToStart(), Variant: ui.ButtonSecondary, OnPress: func() {
					input.Focus()
					input.SetSelection(0, 0)
				}},
			),
		)
	})
}

// inputPlayground is ui.Input under its base form, with their props to set.
func inputPlayground(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	value := core.NewSignal(cx, "")
	multiline, masked, readonly, disabled := core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal(cx, false), core.NewSignal(cx, false)
	return Playground{Title: "Input", Adapt: adaptTouch, Fill: true, Base: baseInputForm(cx, value, multiline, masked, readonly, disabled), Stage: func() core.Node {
		return ui.Input{Value: value.Get, OnChange: value.Set, Placeholder: tr.CompTypeHere(), Multiline: multiline.Get(), Masked: masked.Get(),
			ReadonlyFunc: readonly.Get, Disabled: disabled.Get}
	}, BaseKnobs: []core.Node{
		boolKnob("Multiline", multiline),
		boolKnob("Masked", masked),
		boolKnob("Readonly", readonly),
		boolKnob("Disabled", disabled),
	}}
}

// numberInputCard is ui.NumberInput under its base form, with their props to
// set.
func numberInputCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	value, step := core.NewSignal(cx, 12.0), core.NewSignal(cx, 1.0)
	hide, disabled := core.NewSignal(cx, false), core.NewSignal(cx, false)
	return Playground{Title: "NumberInput", Adapt: adaptTouch, Base: baseNumberInputForm(cx, value, step, disabled), Stage: func() core.Node {
		return ui.NumberInput{Label: tr.LibFontSize(), Value: value.Get, OnChange: value.Set, Min: 0, Max: 100, Step: step.Get(), HideSteppers: hide.Get(),
			LeadingText: "#", Disabled: disabled.Get}
	}, BaseKnobs: []core.Node{numberKnob("Step", step, 1, 10, 1), boolKnob("Disabled", disabled)}, Knobs: []core.Node{boolKnob("HideSteppers", hide)}}
}

// tagInputCard is ui.TagInput with its props to set.
func tagInputCard(cx *core.Scope) core.Node {
	tr := locales.For(cx)
	tags := core.NewSignalFunc(cx, []string{tr.LibApple(), tr.LibBanana()}, slices.Equal)
	disabled := core.NewSignal(cx, false)
	return Playground{Title: "TagInput", Adapt: adaptTouch, UIOnly: true, Fill: true, Stage: func() core.Node {
		return ui.TagInput{Label: tr.LibFruit(), Tags: tags.Get, OnChange: tags.Set, Placeholder: tr.LibPickFruit(), Disabled: disabled.Get}
	}, Knobs: []core.Node{boolKnob("Disabled", disabled)}}
}
