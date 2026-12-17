package apple

// underlineRun is one run's underline: the top edge below the baseline and
// thickness in the same units, the decoration style, and whether the run
// takes the default position and thickness (no explicit underlineOffset or
// textDecorationThickness).
type underlineRun struct {
	top, thickness float64
	style          int
	defaultPos     bool
}

// joinUnderlines returns the top edge below the baseline and thickness each
// run draws: neighboring runs with the default position and thickness in one
// style share one line at the lowest top and the thickest thickness, as NSH's
// line_underlines does. Other runs keep their own.
func joinUnderlines(runs []underlineRun) (tops, thicknesses []float64) {
	tops = make([]float64, len(runs))
	thicknesses = make([]float64, len(runs))
	for i, r := range runs {
		tops[i], thicknesses[i] = r.top, r.thickness
	}
	for i := 0; i < len(runs); {
		if !runs[i].defaultPos {
			i++
			continue
		}
		j := i + 1
		for j < len(runs) && runs[j].defaultPos && runs[j].style == runs[i].style {
			j++
		}
		if j-i > 1 {
			top, thick := runs[i].top, runs[i].thickness
			for _, r := range runs[i+1 : j] {
				top = max(top, r.top)
				thick = max(thick, r.thickness)
			}
			for k := i; k < j; k++ {
				tops[k], thicknesses[k] = top, thick
			}
		}
		i = j
	}
	return tops, thicknesses
}
