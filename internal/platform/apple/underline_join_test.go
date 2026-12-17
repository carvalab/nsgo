package apple

import "testing"

// TestJoinUnderlines checks NSH's line_underlines rule: neighboring runs with
// the default position and thickness in one style share one line at the
// lowest top and thickest thickness, while a run with an explicit offset or
// thickness, a different style, or a gap keeps its own.
func TestJoinUnderlines(t *testing.T) {
	runs := []underlineRun{
		{top: 5, thickness: 1.5, style: 0, defaultPos: true},
		{top: 7, thickness: 2.5, style: 0, defaultPos: true},
		{top: 4, thickness: 1, style: 0, defaultPos: false},
		{top: 2, thickness: 3, style: 0, defaultPos: false},
		{top: 6, thickness: 2, style: 0, defaultPos: true},
		{top: 9, thickness: 3, style: 1, defaultPos: true},
		{top: 3, thickness: 4, style: 1, defaultPos: true},
		{top: 8, thickness: 1, style: 0, defaultPos: true},
		{top: 8, thickness: 1, style: 0, defaultPos: true},
	}
	wantTops := []float64{7, 7, 4, 2, 6, 9, 9, 8, 8}
	wantThicknesses := []float64{2.5, 2.5, 1, 3, 2, 4, 4, 1, 1}
	tops, thicknesses := joinUnderlines(runs)
	if len(tops) != len(wantTops) || len(thicknesses) != len(wantThicknesses) {
		t.Fatalf("got %d tops and %d thicknesses, want %d and %d", len(tops), len(thicknesses), len(wantTops), len(wantThicknesses))
	}
	for i := range runs {
		if tops[i] != wantTops[i] || thicknesses[i] != wantThicknesses[i] {
			t.Errorf("run %d = top %v thickness %v, want top %v thickness %v", i, tops[i], thicknesses[i], wantTops[i], wantThicknesses[i])
		}
	}
	if tops, thicknesses := joinUnderlines(nil); len(tops) != 0 || len(thicknesses) != 0 {
		t.Errorf("empty = %v, %v, want empty", tops, thicknesses)
	}
}
