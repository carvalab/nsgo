package ios

import "github.com/nsgo-dev/nsgo/internal/driver"

// hitTestNeedsRule reports whether a view needs UIKit's Go hitTest: override:
// pointer-events other than auto, hit slop, overflow or transformed children,
// interactive glass, or a selection area or selectable text. Other views keep
// UIKit's own hitTest, which stays in C.
func hitTestNeedsRule(pe driver.PointerEvents, slop driver.Edges, overflow driver.Bounds, transformed, glassInteractive, area bool, selectable driver.Selectable) bool {
	switch pe {
	case driver.PointerEventsNone, driver.PointerEventsBoxNone, driver.PointerEventsBoxOnly:
		return true
	}
	return slop != (driver.Edges{}) || overflow != (driver.Bounds{}) || transformed ||
		glassInteractive || area || selectable == driver.SelectableOn
}
