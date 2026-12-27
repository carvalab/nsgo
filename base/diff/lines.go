package diff

import (
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/nsgo/core"
)

// VisibleRange is the lines of each side in view, as runs of consecutive
// lines in the order of their rows, each a LineRange of its side and, with
// Patch, of its file. A run never covers lines the view does not show:
// collapsed lines and file headers between rows start a new one.
type VisibleRange struct{ Old, New []LineRange }

// RevealOptions say where RevealLine puts a line.
type RevealOptions struct {
	// Vertical is where the line goes in the view: core.ScrollAlignDefault,
	// as core.ScrollAlignNearest, scrolls the least that shows it, and not
	// at all while it shows.
	Vertical core.ScrollAlignment
	Animated bool
}

// lineReveal is a RevealLine waiting for the view's first layout.
type lineReveal struct {
	line Line
	opts RevealOptions
}

// lineAim is the line RevealLine went to, which the view keeps where it put
// it (dv.reaim).
type lineAim struct {
	side     Side
	at       int     // the line in its side's text
	above    float32 // from the view's top down to the line's
	animated bool
}

// RevealLine scrolls line l into view, showing it first: unchanged lines
// collapsed around it expand from their separator's nearer end until it
// shows with its context past it, and a collapsed file expands, which
// OnFileToggle reports. A line the diff does not have does nothing. Before
// the view is laid out it waits, and then scrolls at once. The view keeps
// the line where it put it as annotations above take their heights, until
// the user scrolls or goes elsewhere; a fitted view does not.
func (r *Ref) RevealLine(l Line, opts RevealOptions) {
	v := r.v
	if v == nil {
		return
	}
	if v.viewport.GetUntracked() == (core.Size{}) {
		opts.Animated = false
		v.reveal = &lineReveal{l, opts}
		return
	}
	v.revealLine(l, opts)
}

// VisibleRange returns the lines in view, the rows partly shown included,
// none before the view is laid out. A fitted view, which cannot see what
// the scroll views around it show, returns every line it shows.
func (r *Ref) VisibleRange() VisibleRange {
	v := r.v
	if v == nil || v.viewport.GetUntracked() == (core.Size{}) {
		return VisibleRange{}
	}
	return v.visibleLines(v.rowsInView(float32(v.scrollY.GetUntracked()), float32(v.viewport.GetUntracked().Height)))
}

// followReveal runs a RevealLine that waited for the first layout.
func (v *dv) followReveal() {
	v.cx.Effect(func() {
		if v.viewport.Get() == (core.Size{}) {
			return
		}
		v.cx.Untrack(func() {
			if p := v.reveal; p != nil {
				v.reveal = nil
				v.revealLine(p.line, p.opts)
			}
		})
	})
}

func (v *dv) revealLine(l Line, opts RevealOptions) {
	at := v.lineAt(l.File, l.Side, l.Line)
	if at < 0 {
		return
	}
	expanded := v.showLine(l.Side, at)
	row := v.rowOfLine(l.Side, at)
	if row < 0 {
		return
	}
	if opts.Vertical == core.ScrollAlignDefault {
		opts.Vertical = core.ScrollAlignNearest
	}
	// The line's own annotations are under it, and left out.
	top, height := v.rowTop(row), v.linesHeight(row)
	if v.p.FitContent {
		v.nav = nil
		box := core.Bounds{Origin: core.Point{Y: core.Points(top)}, Size: core.Size{Width: 1, Height: core.Points(height)}}
		v.vs.RevealBox(box, core.RevealOptions{Vertical: opts.Vertical, Animated: opts.Animated})
		v.scrollY.Set(core.Points(top))
		return
	}
	view := float32(v.viewport.GetUntracked().Height)
	y := float32(v.scrollY.GetUntracked())
	// above is from the view's top down to the line's, where the reveal puts it.
	var above float32
	switch opts.Vertical {
	case core.ScrollAlignCenter:
		above = (view - height) / 2
	case core.ScrollAlignEnd:
		above = view - height
	case core.ScrollAlignNearest:
		switch {
		case top >= y && top+height <= y+view, top <= y && top+height >= y+view:
			// It shows, or covers the view. Lines expanded for it may yet
			// bring annotations that would push it away.
			if expanded {
				v.nav = &nav{hunk: -1, line: &lineAim{side: l.Side, at: at, above: top - y}, y: y, reached: true}
			}
			return
		case top > y && height <= view:
			above = view - height
		}
	}
	to := v.offsetWithin(top - above)
	v.nav = &nav{hunk: -1, line: &lineAim{side: l.Side, at: at, above: above, animated: opts.Animated}, y: to, reached: math.Abs(float64(y-to)) < 1}
	v.scrollAim(to, opts.Animated)
}

// offsetWithin is y within the offsets the view scrolls to.
func (v *dv) offsetWithin(y float32) float32 {
	return max(min(y, v.height()-float32(v.viewport.GetUntracked().Height)), 0)
}

func (v *dv) scrollAim(y float32, animated bool) {
	v.vs.ScrollTo(core.Point{Y: core.Points(y)}, animated)
	// An animated scroll reports where it is as it goes.
	if !animated {
		v.scrollY.Set(core.Points(y))
	}
}

// reaim keeps the line RevealLine went to where it put it, as annotations
// above it take their heights.
func (v *dv) reaim() {
	n := v.nav
	if n == nil || n.line == nil {
		return
	}
	row := v.rowOfLine(n.line.side, n.line.at)
	if row < 0 {
		// The line is collapsed again.
		v.nav = nil
		return
	}
	y := v.offsetWithin(v.rowTop(row) - n.line.above)
	if math.Abs(float64(y-n.y)) < 0.5 {
		return
	}
	// An animation on its way goes to the line's new place as one.
	animated := n.line.animated && !n.reached
	n.y, n.reached = y, false
	v.scrollAim(y, animated)
}

// showLine shows line at of side, and reports whether lines had to expand: its file, collapsed, expands, and so do
// the unchanged lines it is among, from their separator's nearer end until
// it shows with its context past it, the first separator's only upward and
// the last's only downward, as they expand when pressed.
func (v *dv) showLine(side Side, at int) (expanded bool) {
	if v.rowOfLine(side, at) >= 0 {
		return false
	}
	for _, s := range v.segs {
		start, n := s.newAt, s.newLen
		if side == Old {
			start, n = s.oldAt, s.oldLen
		}
		if at >= start && at < start+n && s.file.Collapsed {
			v.toggleFile(s.file.Path)
			expanded = true
			break
		}
	}
	// Only two texts collapse unchanged lines: a patch shows all of its.
	if v.rowOfLine(side, at) >= 0 || len(v.segs) != 1 || v.segs[0].patch {
		return expanded
	}
	bounds := func(h hunk) (int, int) {
		if side == Old {
			return h.oldStart, h.oldEnd
		}
		return h.newStart, h.newEnd
	}
	hunks := v.m.hunks
	// Gap i is the unchanged lines before change i.
	gap := sort.Search(len(hunks), func(i int) bool { _, end := bounds(hunks[i]); return end > at })
	from, to := 0, v.segs[0].newLen
	if side == Old {
		to = v.segs[0].oldLen
	}
	if gap > 0 {
		_, from = bounds(hunks[gap-1])
	}
	if gap < len(hunks) {
		to, _ = bounds(hunks[gap])
	}
	first, last := gap == 0, gap == len(hunks)
	above, below := at-from, to-at-1
	e := v.expand[gap]
	if !last && (first || below < above) {
		e[1] = max(e[1], below+1)
	} else {
		lines := above + 1
		if first {
			// No context shows yet at this end.
			lines += v.context()
		}
		e[0] = max(e[0], lines)
	}
	v.expand[gap] = e
	v.build()
	return true
}

// rowsInView is the rows [first, last) whose lines a view height tall
// shows scrolled to y, those partly shown included.
func (v *dv) rowsInView(y, height float32) [2]int {
	if v.p.FitContent {
		return [2]int{0, len(v.rows)}
	}
	// A platform rounds offsets to its pixels: a row showing under half a
	// point is not in view.
	top, bottom := y+0.5, y+height-0.5
	if len(v.rows) == 0 || height <= 0 || top >= v.height() {
		return [2]int{}
	}
	first, last := v.rowAt(max(top, 0)), v.rowAt(bottom)
	// A row starting at the bottom edge is not in view.
	if last > first && v.rowTop(last) >= bottom {
		last--
	}
	// Of the first row only its annotations may show.
	if v.rowTop(first)+v.linesHeight(first) <= top {
		first++
	}
	return [2]int{first, last + 1}
}

// visibleLines lists the lines of rows [rows[0], rows[1]).
func (v *dv) visibleLines(rows [2]int) VisibleRange {
	var out VisibleRange
	for _, r := range v.rows[rows[0]:rows[1]] {
		for _, side := range []Side{Old, New} {
			at := r.lineOf(side)
			if at < 0 {
				continue
			}
			file, line := v.fileLine(side, at)
			runs := &out.Old
			if side == New {
				runs = &out.New
			}
			if n := len(*runs) - 1; n >= 0 && (*runs)[n].File == file && (*runs)[n].End+1 == line {
				(*runs)[n].End = line
				continue
			}
			*runs = append(*runs, LineRange{File: file, Side: side, Start: line, End: line})
		}
	}
	return out
}

// reportVisibleRange reports the lines in view from the first layout on,
// and again as they change.
func (v *dv) reportVisibleRange() {
	if v.p.OnVisibleRangeChange == nil {
		return
	}
	var (
		last VisibleRange
		rows [2]int
		rev  = -1
		seen bool
	)
	v.cx.Effect(func() {
		made := v.rev.Get()
		v.geo.Get()
		y, size := v.scrollY.Get(), v.viewport.Get()
		if size == (core.Size{}) {
			return
		}
		in := v.rowsInView(float32(y), float32(size.Height))
		// The same rows, unless made again, hold the same lines.
		if made == rev && in == rows {
			return
		}
		rev, rows = made, in
		now := v.visibleLines(in)
		if seen && slices.Equal(now.Old, last.Old) && slices.Equal(now.New, last.New) {
			return
		}
		seen, last = true, now
		v.cx.Untrack(func() { v.p.OnVisibleRangeChange(now) })
	})
}
