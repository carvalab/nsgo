//go:build linux && !android

package linux

import "testing"

// TestAppendDecorationsGroupsRunPieces checks that the pieces of one span's
// line in several fonts share the line's bounds, so its dashes run across
// them, and different spans keep their own.
func TestAppendDecorationsGroupsRunPieces(t *testing.T) {
	l := &textLayout{}
	l.appendDecorations([]decoPiece{
		{decorationLine{x: 0, w: 20}, 0},
		{decorationLine{x: 20, w: 15.5}, 0},
		{decorationLine{x: 35.5, w: 14.5}, 1},
	})
	if len(l.over) != 3 {
		t.Fatalf("got %d lines, want 3", len(l.over))
	}
	for i, want := range []struct{ x, wholeX, wholeW float64 }{
		{0, 0, 35.5}, {20, 0, 35.5}, {35.5, 35.5, 14.5},
	} {
		got := l.over[i]
		if got.x != want.x || got.wholeX != want.wholeX || got.wholeW != want.wholeW {
			t.Errorf("line %d = x %v whole %v+%v, want x %v whole %v+%v", i, got.x, got.wholeX, got.wholeW,
				want.x, want.wholeX, want.wholeW)
		}
	}
}
