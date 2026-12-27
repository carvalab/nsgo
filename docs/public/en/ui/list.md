---
title: List
description: Any number of rows, built only in view, with selection.
group: Components
order: 48
---

`ui.List` shows rows on a native scroll view and builds only those near the screen.

```go preview=list/basic height=280
ui.List{
	Count:         func() int { return len(items) },
	Key:           func(i int) any { return items[i].ID },
	EstimatedSize: 44,
	Row: func(cx *core.Scope, row core.ListRow) core.Node {
		return core.Text{ContentFunc: func() string { return items[row.Index()].Title }, Style: core.Style{FontSize: 13}}
	},
}
```

## Rows

`Count` gives the row count. Use a stable item ID as the `Key` when rows can move.

`Row` builds each cell once. When the list reuses a cell, `ContentFunc` reads `row.Index()` again and returns the new title.

Rows may differ in height; `EstimatedSize` is a guess for the ones not built yet.

`Header`, `Footer` and `Empty` add content around the rows; `Gap` and `Columns` lay them out.

## Selection

`ui.NewSelection(cx, multiple)` makes a selection. Arrow keys move it, Shift extends it, and Return or a double click calls `OnActivate`.

```go preview=list/selection height=320
selected := ui.NewSelection(cx, true)
rowTitle := func(i int) string { return items[i].Title }
ui.List{
	Count:      count,
	Key:        func(i int) any { return items[i].ID },
	Selection:  selected,
	OnActivate: func(i int) { open(items[i]) },
	RowLabel:   rowTitle,
	Row: func(cx *core.Scope, row core.ListRow) core.Node {
		return core.Text{ContentFunc: func() string { return rowTitle(row.Index()) }, Style: core.Style{FontSize: 13}}
	},
}
```

- `OnSelectionChange` runs when the user changes the selection, not when the app does.
- `TapSelects` makes a tap select instead of open, on phones.
- `RowLabel` names a row for screen readers and typeahead.

## Loading and scrolling

`OnLoadMore` runs near the end. `OnLoadMoreAtStart` runs near the start, for the rows before the first, once the user or a scroll moved the list, or as the keys reach a first row already in view; `LoadMoreAtStartThreshold` says how near, in viewports. Give `Key` with it, so the rows in view stay put as earlier ones arrive. `OnRefresh` and `Refreshing` add pull to refresh. `Ref` scrolls with `ScrollToIndex` and `ScrollToEnd`. More in [Lists and scrolling](../lists.md).

## Two-line rows

`ui.ListRow` draws a compact one- or two-line row for `ui.List`, `core.List`, `ui.Sidebar` or custom lists: line 1 shows `Icon` (or `Leading`), a single-line truncated `Title` and `Trailing`; line 2 centers `SubtitleIcon` (or `SubtitleLeading`) directly under line 1's leading column, followed by a single-line truncated `Subtitle` and `SubtitleTrailing`.

```go
ui.ListRow{
	Icon:             lucide.Folder,
	Title:            task.Title,
	Trailing:         core.Text{Content: task.Age, Style: core.Style{FontSize: 11, Color: core.ColorTextMuted}},
	SubtitleIcon:     lucide.GitBranch,
	Subtitle:         task.Branch,
	SubtitleTrailing: core.Text{Content: task.Status, Style: core.Style{FontSize: 11, Color: core.ColorTextMuted}},
	Dimmed:           task.Done.Get,
}
```

- When `Selected` or `OnPress` is set, `ui.ListRow` adds row padding, selection fill and press handling; otherwise it renders the row content alone so `ui.List` or `ui.Sidebar` supplies the row's selection and focus.
- `Dimmed` fades the row's content for completed or muted items while keeping it selectable.

## Swipe actions

Wrap a row in `ui.SwipeActions` (or `base.SwipeActions` for custom styling) to reveal leading or trailing actions on horizontal swipe, with full-swipe execution for `ui.SwipeActionDanger` (or `FullSwipeLeading` / `FullSwipeTrailing`), custom accessibility actions for VoiceOver and TalkBack, and a secondary-click / long-press context menu unless `NoContextMenu` is set:

```go
group := ui.NewSwipeActionsGroup()
core.List{
	Count: count, Key: func(i int) any { return items[i].ID },
	Row: func(cx *core.Scope, row core.ListRow) core.Node {
		return ui.SwipeActions{
			Group:    group,
			ResetKey: func() any { return items[row.Index()].ID },
			TrailingFunc: func() []ui.SwipeAction {
				item := items[row.Index()]
				return []ui.SwipeAction{{
					Label:   "Delete",
					Icon:    lucide.Trash,
					Variant: ui.SwipeActionDanger,
					OnPress: func() { remove(item.ID) },
				}}
			},
			Child: rowContent(cx, row),
		}
	},
}
```

Share one `ui.NewSwipeActionsGroup()` across a list so revealing one row closes any other open row, and pass `ResetKey` inside recycled `core.List` cells so a reused cell snaps closed. Screen readers read the row as one element, so in a list that selects rows pass `Selected` as well as the look its `Child` gives a chosen row. In tests, drive swipe rows with `app.SwipeAction(selector, name)` or `app.AccessibilityAction(selector, name)`.
