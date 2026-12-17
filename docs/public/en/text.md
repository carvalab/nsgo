---
title: Text
description: Show text with spans, fonts, selection and documents.
group: Core concepts
order: 23
---

## A text

`core.Text` is one paragraph, laid out by the platform's text engine. It wraps inside its box.

```go
core.Text{Content: "Hello from NSGo", Style: core.Style{
	FontSize:   15,
	LineHeight: 22,
	FontWeight: core.FontWeightSemibold,
}}
```

- `Content` is fixed; `ContentFunc` follows signals.
- `MaxLines` limits lines, and `EllipsizeMode` places the "…".
- `AdjustsFontSizeToFit` shrinks text to fit, down to `MinimumFontScale`.
- `cx.SetFontScale(1.25)` scales text across the app, overriding the host or system multiplier. `cx.SetFontScale(0)` follows the latest setting again. `cx.Env().FontScale()` reports the effective multiplier. Views that disable font scaling keep their authored size.
- Text inherits `FontSize`, `Color`, `LineHeight` and other text fields from the views around it, as in CSS.

## Runs and links

`Spans` builds a text from runs, each with its own style. A span with `OnPress` is a link.

```go
core.Text{Style: core.Style{FontSize: 15}, Spans: []core.Span{
	{Content: "By continuing you agree to the "},
	{Content: "terms", Style: core.Style{TextDecoration: core.TextDecorationUnderline}, OnPress: openTerms},
	{Content: " and the "},
	{Content: "privacy policy", Style: core.Style{TextDecoration: core.TextDecorationUnderline}, OnPress: openPrivacy},
	{Content: "."},
}}
```

- Set a span's `VerticalAlign` to `core.VerticalAlignSub` or `core.VerticalAlignSuper` (`align-sub`, `align-super`) for subscripts and superscripts. Set its font size separately. For an exact position use `BaselineShift: core.Pt(3)` to raise it three points or `core.Pct(-20)` to lower it by a fifth of its line height.
- Horizontal `Padding` on a text span stays with its text as it wraps. Native underlines clear descenders unless you set `TextUnderlineOffset`.
- `SpansFunc` rebuilds spans as signals change, updating only what differs.
- A span's `Background` and `CornerRadius` draw a box behind its words.
- A span's `Style.Hover`, `OnMouseEnter`, `OnMouseLeave` and `Tooltip` follow the mouse on its words, as one run across the lines it wraps onto.
- `Attachment` puts a view, such as an icon or chip, inside the line. Set `Style.VerticalAlign` (or `align-baseline`, `align-text-top`, `align-text-bottom`, `align-middle`, `align-center`) to position it against the surrounding font; `core.VerticalAlignCenter` centers fixed-height chips on the font's ascent/descent box rather than CSS `middle`'s x-height midpoint (the web approximates `VerticalAlignCenter` as CSS `middle`):

```go
core.Text{Style: core.Style{FontSize: 17, LineHeight: 24}, Spans: []core.Span{
	{Content: "Search with "},
	{Attachment: core.Icon{SVG: lucide.Search, Style: core.Style{FontSize: 17}}},
	{Content: " NSGo"},
}}
```

## Fonts

`FontFamily` takes a family or a CSS-style list, each family covering characters the earlier ones lack. `core.FontMonospace` is the system's fixed-pitch font. `FontAxes` and `FontFeatures` set variable axes and OpenType features.

Ship fonts under `resources/` and register them at start, or register bytes later:

```go
func main() { nsgo.Run(Root, nsgo.Fonts("fonts/Inter-Regular.ttf", "fonts/Inter-Bold.ttf")) }

families, err := cx.RegisterFont(data) // TrueType, OpenType, collection, WOFF 1.0 or WOFF2
```

Use the returned names in `Style.FontFamily`. NSGo reads them from the font, not its filename. WOFF2 takes a single face, not a collection. The compressed font stream, decompressed tables and reconstructed font are each limited to 64 MiB. An invalid stream returns an error without replacing registered faces. On the web, text refreshes when the browser finishes loading the face.

`Language` sets a text's language, which picks regional character forms, such as Japanese kanji:

```go
core.Text{Spans: []core.Span{
	{Content: "日本語: "},
	{Content: "直 骨 角", Style: core.Style{Language: "ja"}},
}}
```

Text follows the user's text size unless `NoFontScaling` is set; `MaxFontSizeMultiplier` caps it.

## Selection

`SelectableOn` lets the user select and copy a text. A `View` with `Selectable` selects its texts together, like a web page. `OnTextSelection` reports the selection as text, Markdown and HTML, with `Bounds`, the box of its lines, and `FocusBounds`, the caret where the user's drag ended, both in the view: move them into the surface with the view's `Ref.Bounds` to anchor an `Overlay` beside the selection. `cx.ClearTextSelection` clears any active selectable-text highlight and cancels a selection drag in progress.

On iOS, iPadOS and macOS, `SelectionActions` adds the app's own items, each a `Name` and a `Label`, to the system's selection menu: after Copy and Select All in the edit menu, and at the end of the secondary-click menu. `OnSelectionAction` receives the chosen item's `Name`; the selection it acts on is the one `OnTextSelection` last reported. `SelectionActionsFunc` changes the items with the app's state, and `nsgotest`'s `App.SelectionAction` chooses one in a test. Other targets show no such menu, so offer the same actions there another way, such as an `Overlay` beside the selection.

A double click or a long press selects a word. On macOS and iOS words come from the system's dictionary, which splits Chinese and Japanese into words; elsewhere they follow Unicode's word boundaries. `cx.WordRange` and `cx.NextWord` give the same words for an app's own text handling, in UTF-16 offsets.

`cx.MeasureText` measures a string in a font.

## Documents

`base/textview` shows Markdown or HTML: headings, lists, tables, code, images, formulas and links.

```go
textview.TextView{
	Markdown: "## NSGo\n\nNative views from **Go**.",
	Styles:   ui.TextViewStyles(cx),
	OnLinkPress: func(e textview.LinkPressEvent) {
		if core.CheckLinkURL(e.URL) == nil {
			cx.OpenURL(e.URL, nil)
		}
	},
}
```

- **Formulas and diagrams**: add [NSGo Rich](https://github.com/nsgo-dev/nsgo-rich) (`rich.Plugins()` for both, or `nsgo-rich/formula` / `nsgo-rich/diagram` individually for link isolation) to `Plugins` to draw TeX and Mermaid. Any `textview.Plugin` can draw a code language.
- **Streaming**: `Options.Streaming` shows a document arriving in pieces, such as a chat reply, without flashing half-written Markdown, while `TextView` parses growing `MarkdownFunc` inputs incrementally (checkpointing settled blocks, fenced code and pipe tables). Apps that transform a streaming `Document` before passing it to `TextView` can use `textview.NewMarkdownStream(opts, extensions...)` and call `stream.Update(source)` on each chunk. `FadeIn` fades new characters in. Set `RenderCustomLive` to update custom blocks in place from a reactive `live func() textview.Custom` getter instead of remounting on every change (returning `nil` falls back to `RenderCustom`).
- **Spans and spoilers**: HTML `<span>` and `<font>` elements that ask for a color, or carry `data-*` attributes, read as `textview.Span` with their colors and those attributes, so an app maps its own markup onto it; `textview.Spoiler` hides its content behind a bar in `PartSpoiler` until pressed, `TextView.SpoilerTooltip` states why, and attachments inside a hidden spoiler take no presses.
- **Code blocks**: `CodeBlockMaxLines` caps each code block at that many lines and scrolls the rest vertically inside a fixed height, computed from the code's line height and `PartCodeBlockScroll`'s vertical padding before layout so the block never resizes; without a code line height the blocks are not capped.
- **Search**: a `textview.Search` finds and highlights text across views:

```go
search := textview.NewSearch(cx)
textview.ProvideSearch(cx, search)
search.SetQuery("readme")
search.Open()
```

## Rich text editing

On macOS and Windows a screen reader can query the rich editor's full text and selection, including mentions as displayed. An editor built around a hidden `core.Input` can supply its own `AccessibilityDocument`, with the selection in UTF-16 units and its bounds relative to the input's parent. Masked inputs ignore the override.

`ui/richeditor.View` edits rich text with the theme's look; `base/richeditor` has the unstyled form. On phones, a long press selects and the system's edit menu offers Copy, Cut and Paste. Set `AutoCapitalize` (such as `core.AutoCapitalizeNone` for literal or source text) and `NoAutoCorrect` on `View` to control the editor's hidden input; their zero values match `core.Input`.

Set `ClipboardTextSerializer` on a `base/richeditor` plugin to choose the plain text for Copy and Cut. For a source editor that stores each line in a paragraph, return `slice.Content.TextBetween(0, slice.Content.Size, "\n", "")` to preserve line breaks and blank lines.

For find and replace, add `richeditor.Search(richeditor.SearchOptions{MatchClass: "bg-amber-300/50", ActiveMatchClass: "bg-amber-400"})` to `SessionConfig.Extensions` with the other extensions. `SearchOptions` also takes `InitialQuery` and `InitialRange` to start with a query and range. The classes highlight matches without changing the document; an empty `ActiveMatchClass` uses `MatchClass`, and an empty class draws nothing. Matches cross formatting changes but stop at inline objects and paragraph boundaries.

```go
q := richeditor.SearchQuery{Text: "cedar", Replace: "pine", WholeWord: true}
editor.Dispatch(richeditor.SetSearchState(editor.State().Tr(), q, nil))
editor.Run(richeditor.FindNext)
```

`FindNext` and `FindPrev` wrap, and the `NoWrap` forms stop at the ends. `ReplaceNext` replaces the selected match and selects the next one, or selects the next match when none is selected; `ReplaceNextNoWrap` does not wrap. `ReplaceCurrent` replaces an exactly selected match and keeps its replacement selected. `ReplaceAll` takes one undo step. Run the same commands by name with `Session.RunNamed`: `setSearchState` takes a `query` (a `SearchQuery` or an object with `search`, `replace`, `caseSensitive`, `wholeWord`, `regexp` and `literal`) and an optional `range` (a `SearchRange`, a pointer to one, or an object with `from` and `to`), beside `findNext`, `findNextNoWrap`, `findPrev`, `findPrevNoWrap`, `replaceNext`, `replaceNextNoWrap`, `replaceCurrent` and `replaceAll`. Pass a `*richeditor.SearchRange` instead of `nil` to search part of the document. An empty query clears the highlights. Search ignores case unless `CaseSensitive` is set. Unless `Literal` is set, `\n`, `\r`, `\t` and `\\` in a plain query and in `Replace` are those characters. A plain query reads `\r\n` and `\r` as `\n`. With `Regexp`, Go's regular expression syntax applies. `Replace` expands `$&` (the match) and `$$` always; only `$1`..`$9` take capture groups with `Regexp`, not Go's `${name}` or `$10`. Read `Matches` and `Err` from `richeditor.SearchStateOf(editor.State())`, and call `q.Err()` or `q.Valid()` on a query.

Call `Ref.RevealPosition(pos, center)` on a `base/richeditor.Ref` to scroll a document position into view once layout settles—vertically centered when `center` is true, or at the nearest edge otherwise—without changing selection, focus, undo history or active composition.

For a custom text control, `Ref.OpenEditMenu` opens the system's edit menu over a focused `core.Input`, and `Input.OnCaretDrag` receives `core.CaretDrag` offsets from a software keyboard's trackpad gesture (such as iOS's spacebar drag).

## Code editing

`ui/editor.Editor` edits code in the theme's look (`base/editor.Editor` is the unstyled form) with syntax highlighting, folding, search, diagnostics and decorations.

For custom syntax color schemes or font styles (bold, italic, underline) on large files without copying the whole document, set `LineSpans` to return `[]editor.StyledSpan` (byte offsets in the line's text) synchronously for each mounted line. Set `NoHighlighting: true` when `LineSpans` replaces built-in highlighting while keeping `Language` rules (comments, brackets and indentation). Spans merge over built-in highlighting and under `Decorations` and `Diagnostics`, and signals read inside `LineSpans` update only the mounted rows when they change.
