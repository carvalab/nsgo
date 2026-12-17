//go:build linux && !android

package linux

import "github.com/nsgo-dev/nsgo/internal/driver"

// decoPiece is one run's piece of a decoration line on a line, in drawing
// order, with the run whose text in several fonts makes one line.
type decoPiece struct {
	d   decorationLine
	run int
}

// appendDecorations appends pieces to l.over, joining the pieces of one run
// side by side into one line so its dashes run on across its fonts.
func (l *textLayout) appendDecorations(pieces []decoPiece) {
	driver.DecorationStrokes(pieces,
		func(p decoPiece) (int, float64, float64) { return p.run, p.d.x, p.d.x + p.d.w },
		func(run []decoPiece, left, right float64) {
			for _, p := range run {
				p.d.wholeX, p.d.wholeW = left, right-left
				l.over = append(l.over, p.d)
			}
		})
}
