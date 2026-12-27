---
title: Forms
description: Text fields, focus, the keyboard, choices and validation.
group: Core concepts
order: 28
---

## Text fields

`ui.Input` is the platform's text field. With `Value` and `OnChange`, the app holds the text:

```go
name, email := core.NewSignal(cx, ""), &core.Ref{}

ui.Input{
	Value:         name.Get,
	OnChange:      name.Set,
	Placeholder:   "Your name",
	ReturnKeyType: core.ReturnKeyNext,
	OnSubmit:      func(string) { email.Focus() },
}
```

- `Masked` (`MaskedFunc`) hides characters; `Multiline` wraps and grows.
- `Readonly` (`ReadonlyFunc`) allows selecting but not editing, and Return still runs `OnSubmit`; `Disabled` turns it off.
- `KeyboardType` (`KeyboardTypeFunc`) picks the phone keyboard, such as `core.KeyboardEmail`; `ReturnKeyType` (`ReturnKeyTypeFunc`) and `SubmitBehavior` (`SubmitBehaviorFunc`) update what Return shows and does in place without losing focus or selection.
- `ContinueLists` goes on with a Markdown list as the user breaks the line in a multiline field, and ends it in an item without words; `chat.Composer` has it too.
- `AutoComplete` tells the system what to autofill.
- `MaxLength` caps the length.
- `OnKeyPress` and `OnPaste` hear keys and pastes; with `PasteBehavior: core.PasteReport`, call `Ref.InsertText` to replace the selection or insert at the caret as one edit obeying single-line, `MaxLength`, `Readonly` and `Disabled` rules without firing another paste.
- `OnContextMenu` replaces the platform's edit menu with your own: on a right-click, Control-click or the menu key, and the touch edit menu on iOS 16 and later and Android (`ContextMenuEvent.Anchor` gives the selected lines' or field's vertical band so a menu opens beside the text rather than over it). Selection stays native. `Ref.EditActions` says which of `Cut`, `Copy`, `Paste`, `SelectAll`, `Undo` and `Redo` the field offered, and `Ref` runs them. A field in a `ContextMenu`'s trigger opens that menu instead.
- `Suggest` with a `ui.SuggestList` offers completions after `@` or another trigger.

## Values set while composing

The field holds back a `Value` you set while an input method composes, so it never breaks the composition. If the user cancels, the field shows the last value you set, with no `OnChange`. If they commit text `OnChange` hasn't heard, that edit is newer and your value is dropped. On macOS, iOS, Android and the web `OnChange` hears text as it's composed, so your value stays when that text is committed unchanged. On Windows and Linux `OnChange` hears it only on commit.

## Sending a draft

`Ref.CommitComposition` requests a commit. On Windows, Linux and in headless tests the draft may still lack the word being composed when the call returns. Wait for `OnCompositionChange` with `Composing: false` before reading and clearing the draft. It follows the final `OnChange`. When the user isn't composing, send immediately: there's no event to wait for.

```go
draft, field := core.NewSignal(cx, ""), &core.Ref{}
var composing, pending bool
send := func() {
	if composing {
		pending = true
		field.CommitComposition()
		return
	}
	deliver(draft.GetUntracked())
	draft.Set("")
}
return core.VStack(core.Style{},
	ui.Input{Ref: field, Value: draft.Get, OnChange: draft.Set,
		OnCompositionChange: func(c core.Composition) {
			composing = c.Composing
			if !composing && pending {
				pending = false
				send()
			}
		}},
	ui.Button{Text: "Send", OnPress: send},
)
```

`chat.Composer` waits for the commit for you, including in drafts with inline tokens. Return sends its draft on desktops and breaks the line on phones and tablets, unless `SubmitBehavior` says otherwise; `SubmitBehaviorFunc` follows a "Press Return to send" setting while the user writes. `base.TokenInput.OnCompositionChange` reports the end after updating the token draft.

`Variant: chat.ComposerInline` puts the whole composer in one row, 40 points high with a one-line draft: `Accessory`, the text, `Trailing`, then Send or Stop. The buttons stay beside the last line as the draft grows to `MaxLines`, ten by default, and then scrolls. The default, `chat.ComposerStacked`, keeps the controls in a row below the text.

## Focus and the keyboard

`Ref.Focus()` focuses a field; `cx.DismissKeyboard()` closes the phone keyboard. `OnFocus` and `OnBlur` follow focus.

```go
email := &core.Ref{}
ui.Input{Ref: email, Placeholder: "you@example.com"}
email.Focus()
```

Keep content above the phone keyboard with `core.EnvKeyboard`; it moves with the keyboard's animation, and combines cleanly with `core.EnvSafeArea` without adding an extra bottom safe-area gap:

```go
core.VStack(core.Style{
	Padding:    core.All(16),
	PaddingEnv: core.EnvEdges{Bottom: core.EnvKeyboard},
	Gap:        12,
}, form...)
```

A scroll view can hide the keyboard on drag:

```go
core.Scroll{Behavior: core.ScrollBehavior{
	KeyboardDismissMode:       core.KeyboardDismissOnDrag,
	KeyboardShouldPersistTaps: core.KeyboardTapsHandled,
}, Children: []core.Node{form}}
```

## Choices

- `ui.Switch`: a setting that applies at once.
- `ui.Checkbox`: checked, unchecked or mixed.
- `ui.RadioGroup` and `ui.Radio`: one of a few.
- `ui.Select`: one of many, in a dropdown or sheet.
- `ui.NumberInput`: a number with `Min`, `Max`, `Step` and `Precision`; `Live` reports a number in range as it is typed, before the field is left, and `OnSubmit` reports Return.
- `ui.DatePicker` (`DefaultMonth` is the month an empty one opens on), `ui.TimeField`, `ui.ColorPicker`, `ui.TagInput` and `ui.OtpInput` (`Validation: base.OtpInputAlphanumeric` takes letters as well as digits).
- `ui.ShortcutInput`: records a keyboard shortcut for a settings page. Focused, the next key pressed with its modifiers is its value, a stroke as the keymap binds it (`"ctrl+shift+t"`), and the app's shortcuts do not run; Escape ends the recording and Backspace clears it.

What is typed in a `ui.TagInput` becomes a tag on Return, at a comma or when the field loses focus, and what `Accept` refuses stays as text. `OnDraftChange` hears that text, so Save can stop on it rather than leave it out:

```go
draft := core.NewSignal(cx, "")
ui.TagInput{Label: "Domains", Tags: domains.Get, OnChange: domains.Set, Accept: validDomain, OnDraftChange: draft.Set}
ui.Button{Text: "Save", OnPress: func() {
	if draft.Get() != "" {
		problem.Set("Finish or remove " + draft.Get())
		return
	}
	save(domains.Get())
}}
```

```go
notifications := core.NewSignal(cx, true)
ui.Switch{Checked: notifications.Get, OnChange: notifications.Set, Label: "Notifications"}

size := core.NewSignal(cx, "m")
ui.Select[string]{
	Options:  []ui.Option[string]{{Value: "s", Label: "Small"}, {Value: "m", Label: "Medium"}, {Value: "l", Label: "Large"}},
	Value:    size.Get,
	OnChange: size.Set,
	Label:    "Size",
}
```

```go
gravity := core.NewSignal(cx, 9.81)
ui.NumberInput{Value: gravity.Get, OnChange: gravity.Set, Min: 0, Max: 100, Step: 0.1, Precision: 0.01, Label: "Gravity"}
```

## Grouped rows

`ui.FormSection` puts rows on a card, with a title above and a footer below, and a divider between rows. `ui.FormRow` is one row: a title, a detail, an icon or a control.

- `CardStyle` changes the card; `DividerInset` adjusts dividers.
- `LeadingWidth`, `TileSize` and `MinHeight` size a row.
- For a single choice, wrap the section in `base.RadioGroup` and give rows `Role: core.RoleRadio`.

## Validation

The app owns the rules: keep the error in a signal, set it in `OnSubmit` or `OnBlur`, and show it with `core.Show`:

```go
address := core.NewSignal(cx, "")
err := core.NewSignal(cx, "")
core.VStack(core.Style{Gap: 4},
	ui.Input{
		Value:    address.Get,
		OnChange: func(v string) { address.Set(v); err.Set("") },
		Label:    "Email",
		OnSubmit: func(string) {
			if !strings.Contains(address.Get(), "@") {
				err.Set("Enter an email address.")
			}
		},
	},
	core.Show{
		When: func() bool { return err.Get() != "" },
		Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: err.Get, Style: core.Style{FontSize: 12, Color: core.ColorDanger}}
		},
	},
)
```

`cx.AnimateLayout` animates the message in.
