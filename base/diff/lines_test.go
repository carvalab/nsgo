package diff

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// longTexts are 200 lines, lines 50 and 150 changed: three gaps of
// unchanged lines around two changes.
func longTexts() (string, string) {
	var old, new strings.Builder
	for i := range 200 {
		fmt.Fprintf(&old, "line %d\n", i)
		if i == 50 || i == 150 {
			fmt.Fprintf(&new, "changed %d\n", i)
		} else {
			fmt.Fprintf(&new, "line %d\n", i)
		}
	}
	return old.String(), new.String()
}

// startLong mounts a diff of longTexts five rows tall, unified when asked.
func startLong(t *testing.T, p DiffView) (*nsgotest.App, *Ref) {
	t.Helper()
	old, new := longTexts()
	ref := &Ref{}
	p.Ref = ref
	p.OldValue, p.NewValue = func() string { return old }, func() string { return new }
	app := nsgotest.Start(t, func(*core.Scope) core.Node { return p }, nsgotest.Size(600, 100))
	app.Settle()
	return app, ref
}

// shows reports whether line of side is within a run of runs.
func shows(runs []LineRange, line int) bool {
	for _, r := range runs {
		if r.Start <= line && line <= r.End {
			return true
		}
	}
	return false
}

func TestRevealLinePlacesAShownLine(t *testing.T) {
	app, ref := startLong(t, DiffView{ExpandAll: true})
	lh := core.Points(ref.v.lh)
	offset := func() core.Points { return app.Find("id:diff-scroll").Offset.Y }
	reveal := func(line int, align core.ScrollAlignment) core.Points {
		t.Helper()
		ref.RevealLine(Line{Side: New, Line: line}, RevealOptions{Vertical: align})
		app.Settle()
		if got := ref.ScrollOffset(); got != offset() {
			t.Fatalf("ScrollOffset is %v, the view is at %v", got, offset())
		}
		return offset()
	}
	// A shown line stays put.
	if got := reveal(2, core.ScrollAlignDefault); got != 0 {
		t.Errorf("revealing a shown line scrolled to %v", got)
	}
	// One below comes in at the bottom, one above at the top. The change's
	// rows are paired, so line n is row n.
	if got, want := reveal(100, core.ScrollAlignDefault), 101*lh-100; got != want {
		t.Errorf("nearest below is at %v, want %v", got, want)
	}
	if got, want := reveal(40, core.ScrollAlignNearest), 40*lh; got != want {
		t.Errorf("nearest above is at %v, want %v", got, want)
	}
	if got, want := reveal(100, core.ScrollAlignStart), 100*lh; got != want {
		t.Errorf("start is at %v, want %v", got, want)
	}
	if got, want := reveal(100, core.ScrollAlignCenter), 100*lh+lh/2-50; got != want {
		t.Errorf("center is at %v, want %v", got, want)
	}
	if got, want := reveal(100, core.ScrollAlignEnd), 101*lh-100; got != want {
		t.Errorf("end is at %v, want %v", got, want)
	}
	// A line the diff does not have does nothing.
	before := offset()
	for _, l := range []Line{{Side: New, Line: 200}, {Side: Old, Line: -1}, {File: "x", Side: New, Line: 3}} {
		ref.RevealLine(l, RevealOptions{Vertical: core.ScrollAlignStart})
		app.Settle()
		if got := offset(); got != before {
			t.Errorf("RevealLine(%+v) scrolled to %v", l, got)
		}
	}
}

func TestRevealLineExpandsTheLinesAroundACollapsedLine(t *testing.T) {
	for _, unified := range []bool{false, true} {
		for _, side := range []Side{Old, New} {
			t.Run(fmt.Sprintf("unified=%v side=%d", unified, side), func(t *testing.T) {
				app, ref := startLong(t, DiffView{Unified: unified})
				// The collapsed lines: each gap, near its ends and its
				// middle, and the rows revealing one adds: those from the
				// separator's nearer end to it, with its context. The
				// first gap expands only up to the file's start, and the
				// last only down.
				for _, c := range []struct{ line, added int }{{0, 46}, {20, 30}, {60, 10}, {100, 50}, {140, 10}, {160, 10}, {199, 45}} {
					line := c.line
					ref.CollapseAll()
					app.Settle()
					if ref.v.rowOfLine(side, line) >= 0 {
						t.Fatalf("line %d shows before", line)
					}
					rows := len(ref.v.rows)
					ref.RevealLine(Line{Side: side, Line: line}, RevealOptions{Vertical: core.ScrollAlignCenter})
					app.Settle()
					if !shows(ref.VisibleRange().of(side), line) {
						t.Errorf("line %d is not in view: %+v", line, ref.VisibleRange())
					}
					// Its context past it shows too, away from the near end.
					for d := range 3 {
						for _, l := range []int{line - d - 1, line + d + 1} {
							if l >= 0 && l < 200 && ref.v.rowOfLine(side, l) < 0 {
								t.Errorf("line %d, next to %d, is still collapsed", l, line)
							}
						}
					}
					if added := len(ref.v.rows) - rows; added != c.added {
						t.Errorf("line %d expanded %d rows, want %d", line, added, c.added)
					}
				}
				// What was expanded stays.
				ref.CollapseAll()
				ref.Expand(1, ExpandDown, 30)
				rows := len(ref.v.rows)
				ref.RevealLine(Line{Side: side, Line: 60}, RevealOptions{})
				app.Settle()
				if len(ref.v.rows) != rows {
					t.Errorf("revealing an expanded line made %d rows of %d", len(ref.v.rows), rows)
				}
			})
		}
	}
}

// of is side's runs.
func (r VisibleRange) of(side Side) []LineRange {
	if side == Old {
		return r.Old
	}
	return r.New
}

func TestRevealLineInAPatchExpandsItsFile(t *testing.T) {
	var toggled []string
	ref := &Ref{}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return DiffView{Ref: ref, Patch: func() string { return patch }, Unified: true,
			OnFileToggle: func(f File) { toggled = append(toggled, fmt.Sprint(f.Path, f.Collapsed)) }}
	}, nsgotest.Size(600, 60))
	app.Settle()
	files := ref.Files()
	last := files[len(files)-1].Path
	ref.CollapseFile(last)
	app.Settle()
	toggled = nil
	// A line outside the hunks, or with no file, is not in the diff.
	for _, l := range []Line{{File: last, Side: New, Line: 1000}, {Side: New, Line: 0}, {File: "gone", Side: New, Line: 0}} {
		ref.RevealLine(l, RevealOptions{})
		app.Settle()
	}
	if toggled != nil || ref.ScrollOffset() != 0 {
		t.Fatalf("revealing lines the patch lacks toggled %v, scrolled to %v", toggled, ref.ScrollOffset())
	}
	ref.RevealLine(Line{File: last, Side: New, Line: 0}, RevealOptions{Vertical: core.ScrollAlignStart})
	app.Settle()
	if want := []string{last + "false"}; !reflect.DeepEqual(toggled, want) {
		t.Fatalf("toggled %v, want %v", toggled, want)
	}
	if got := ref.VisibleRange().New; len(got) == 0 || got[0].File != last || got[0].Start != 0 {
		t.Fatalf("in view %+v, want %s from line 0", got, last)
	}
}

func TestRevealLineBeforeTheFirstLayout(t *testing.T) {
	old, new := longTexts()
	ref := &Ref{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() {
			cx.Untrack(func() {
				ref.RevealLine(Line{Side: New, Line: 100}, RevealOptions{Vertical: core.ScrollAlignStart, Animated: true})
			})
		})
		return core.Group{DiffView{Ref: ref, ExpandAll: true,
			OldValue: func() string { return old }, NewValue: func() string { return new }}}
	}, nsgotest.Size(600, 100))
	app.Settle()
	if got, want := app.Find("id:diff-scroll").Offset.Y, core.Points(100*ref.v.lh); got != want {
		t.Fatalf("the view is at %v, want %v", got, want)
	}
}

func TestRevealLineInAFittedView(t *testing.T) {
	old, new := longTexts()
	ref := &Ref{}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.Scroll{TestID: "page", Style: core.Style{Height: core.Pt(100)}, Children: []core.Node{
			DiffView{Ref: ref, FitContent: true, OldValue: func() string { return old }, NewValue: func() string { return new }}}}
	}, nsgotest.Size(600, 100))
	app.Settle()
	ref.RevealLine(Line{Side: New, Line: 100}, RevealOptions{Vertical: core.ScrollAlignStart})
	app.Settle()
	want := core.Points(ref.v.rowTop(ref.v.rowOfLine(New, 100)))
	if got := app.Find("id:page").Offset.Y; got != want || want == 0 {
		t.Fatalf("the page is at %v, want %v", got, want)
	}
}

func TestVisibleRange(t *testing.T) {
	var reports []VisibleRange
	app, ref := startLong(t, DiffView{OnVisibleRangeChange: func(r VisibleRange) { reports = append(reports, r) }})
	run := func(side Side, start, end int) LineRange { return LineRange{Side: side, Start: start, End: end} }
	// The first gap's separator, then the lines before the change.
	want := VisibleRange{Old: []LineRange{run(Old, 47, 50)}, New: []LineRange{run(New, 47, 50)}}
	if len(reports) != 1 || !reflect.DeepEqual(reports[0], want) || !reflect.DeepEqual(ref.VisibleRange(), want) {
		t.Fatalf("reports %+v, VisibleRange %+v, want %+v", reports, ref.VisibleRange(), want)
	}
	// A scroll within the same rows reports nothing.
	reports = nil
	app.Scroll("id:diff-scroll", 1)
	app.Scroll("id:diff-scroll", 1)
	app.Settle()
	if len(reports) != 1 {
		// The one for the row partly shown.
		t.Fatalf("scrolls by a point reported %+v", reports)
	}
	// A sliver of a row, as a platform's rounding leaves, is not in view.
	ref.SetScrollOffset(core.Points(ref.v.rowTop(2)) - 0.25)
	app.Settle()
	first := ref.v.rows[2]
	if got := ref.VisibleRange().New; len(got) == 0 || got[0].Start != first.new {
		t.Fatalf("a quarter point above a row, in view %+v, want from line %d", got, first.new)
	}
	ref.SetScrollOffset(0)
	app.Settle()
	// The middle separator splits the runs.
	reports = nil
	ref.SetScrollOffset(core.Points(ref.v.rowTop(ref.v.rowOfLine(New, 53))))
	app.Settle()
	got := ref.VisibleRange().New
	if len(got) != 2 || got[0] != run(New, 53, 53) || got[1].Start != 147 {
		t.Fatalf("across the separator, in view %+v", got)
	}
	if len(reports) != 1 {
		t.Fatalf("a scroll reported %d times", len(reports))
	}
	// Expanding the separator joins them, and reports it.
	reports = nil
	ref.ExpandAll()
	app.Settle()
	if len(reports) != 1 || len(reports[0].New) != 1 {
		t.Fatalf("after ExpandAll reported %+v", reports)
	}
}

func TestVisibleRangeOfAPatchNamesItsFiles(t *testing.T) {
	ref := &Ref{}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return DiffView{Ref: ref, Patch: func() string { return patch }, Unified: true}
	}, nsgotest.Size(600, 1000))
	app.Settle()
	var files []string
	for _, f := range ref.Files() {
		files = append(files, f.Path)
	}
	got := ref.VisibleRange()
	seen := map[string]bool{}
	for _, runs := range [][]LineRange{got.Old, got.New} {
		for _, r := range runs {
			seen[r.File] = true
			// Every run is a line the diff shows.
			for l := r.Start; l <= r.End; l++ {
				if ref.v.lineAt(r.File, r.Side, l) < 0 {
					t.Errorf("run %+v holds line %d, which the diff does not show", r, l)
				}
			}
		}
	}
	for _, f := range files {
		if !seen[f] {
			t.Errorf("no run of %s in %+v", f, got)
		}
	}
}

// A fitted view shows every line it has, and a line under a note the view
// scrolled past is not in view.
func TestVisibleRangeFittedAndUnderAnAnnotation(t *testing.T) {
	ref := &Ref{}
	var reports []VisibleRange
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return core.Scroll{Style: core.Style{Height: core.Pt(100)}, Children: []core.Node{
			DiffView{Ref: ref, FitContent: true, OldValue: func() string { return oldGo }, NewValue: func() string { return newGo },
				OnVisibleRangeChange: func(r VisibleRange) { reports = append(reports, r) }}}}
	}, nsgotest.Size(600, 100))
	app.Settle()
	want := []LineRange{{Side: New, Start: 2, End: 9}}
	if got := ref.VisibleRange().New; len(reports) != 1 || !reflect.DeepEqual(got, want) {
		t.Fatalf("a fitted view reports %+v, shows %+v", reports, got)
	}

	app2, ref2 := startLong(t, DiffView{ExpandAll: true,
		Annotations: func() []Annotation { return []Annotation{{ID: "a", Side: New, Line: 0}} },
		RenderAnnotation: func(*core.Scope, Annotation) core.Node {
			return core.Group{core.View{Style: core.Style{Height: core.Pt(300)}}}
		}})
	app2.Settle()
	app2.Scroll("id:diff-scroll", 100)
	app2.Settle()
	if got := ref2.VisibleRange(); got.New != nil || got.Old != nil {
		t.Fatalf("inside a note, in view %+v", got)
	}
}

// noteOnLine60 is a diff of longTexts with a 300pt annotation on New line 60, which the first change's gap collapses.
func noteOnLine60() DiffView {
	return DiffView{
		Annotations: func() []Annotation { return []Annotation{{ID: "a", Side: New, Line: 60}} },
		RenderAnnotation: func(*core.Scope, Annotation) core.Node {
			return core.Group{core.View{Style: core.Style{Height: core.Pt(300)}}}
		},
	}
}

// An annotation above the revealed line takes its height only once it shows: the view keeps the line where it put it, until the user scrolls.
func TestRevealLineKeepsTheLineAsAnnotationsAboveShow(t *testing.T) {
	for _, c := range []struct {
		align core.ScrollAlignment
		above func(lh float32) float32 // from the view's top to the line's
	}{
		{core.ScrollAlignDefault, func(lh float32) float32 { return 100 - lh }},
		{core.ScrollAlignStart, func(float32) float32 { return 0 }},
		{core.ScrollAlignCenter, func(lh float32) float32 { return 50 - lh/2 }},
	} {
		app, ref := startLong(t, noteOnLine60())
		ref.RevealLine(Line{Side: New, Line: 90}, RevealOptions{Vertical: c.align})
		app.Settle()
		app.Settle()
		if got := ref.VisibleRange().New; !shows(got, 90) {
			t.Fatalf("align %v: New line 90 is out of view, which shows %+v", c.align, got)
		}
		row := ref.v.rowOfLine(New, 90)
		if got, want := float32(app.Find("id:diff-scroll").Offset.Y), ref.v.rowTop(row)-c.above(ref.v.lh); got != want {
			t.Errorf("align %v: the view is at %v, want %v", c.align, got, want)
		}
	}
}

func TestRevealLineAimEndsAsTheUserScrolls(t *testing.T) {
	var notes *core.Signal[int]
	list := []Annotation{{ID: "a", Side: New, Line: 60}, {ID: "b", Side: New, Line: 61}}
	old, new := longTexts()
	ref := &Ref{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		notes = core.NewSignal(cx, 0)
		p := noteOnLine60()
		p.Ref, p.ExpandAll = ref, true
		p.Annotations = func() []Annotation { return list[:notes.Get()] }
		p.OldValue, p.NewValue = func() string { return old }, func() string { return new }
		return p
	}, nsgotest.Size(600, 100))
	app.Settle()
	offset := func() core.Points { return app.Find("id:diff-scroll").Offset.Y }
	ref.RevealLine(Line{Side: New, Line: 90}, RevealOptions{Vertical: core.ScrollAlignStart})
	app.Settle()
	// A note the app adds above moves the rows: the line stays.
	notes.Set(1)
	app.Settle()
	app.Settle()
	if got, want := offset(), core.Points(ref.v.rowTop(ref.v.rowOfLine(New, 90))); got != want {
		t.Fatalf("with a note added above, the view is at %v, want %v", got, want)
	}
	app.Scroll("id:diff-scroll", -20)
	app.Settle()
	at := offset()
	notes.Set(2)
	app.Settle()
	app.Settle()
	if got := offset(); got != at {
		t.Errorf("after the user scrolled, a note added above moved the view from %v to %v", at, got)
	}
}

// A RevealLine before the first layout keeps its line too, as the annotations above it lay out after it.
func TestRevealLineBeforeTheFirstLayoutKeepsTheLineUnderAnnotations(t *testing.T) {
	old, new := longTexts()
	ref := &Ref{}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() {
			cx.Untrack(func() { ref.RevealLine(Line{Side: New, Line: 90}, RevealOptions{}) })
		})
		p := noteOnLine60()
		p.Ref = ref
		p.OldValue, p.NewValue = func() string { return old }, func() string { return new }
		return core.Group{p}
	}, nsgotest.Size(600, 100))
	app.Settle()
	app.Settle()
	if got := ref.VisibleRange().New; !shows(got, 90) {
		t.Fatalf("New line 90 is out of view, which shows %+v", got)
	}
}

// A reveal of a line in view neither scrolls nor forgets the change gone to.
func TestRevealLineOfAShownLineKeepsTheCurrentHunk(t *testing.T) {
	// Changes at lines 17 and 19 of 20: the view cannot bring the last to its top.
	old := strings.Repeat("a\n", 17) + "b\nc\nd\n"
	ref := &Ref{}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return DiffView{Ref: ref, ExpandAll: true,
			OldValue: func() string { return old }, NewValue: func() string { return strings.Replace(strings.Replace(old, "b\n", "B\n", 1), "d\n", "D\n", 1) }}
	}, nsgotest.Size(600, 100))
	app.Settle()
	ref.GoToHunk(1)
	app.Settle()
	ref.RevealLine(Line{Side: New, Line: 19}, RevealOptions{})
	app.Settle()
	if i, ok := ref.CurrentHunk(); !ok || i != 1 {
		t.Errorf("after revealing a shown line, the current change is %d, %v; want 1", i, ok)
	}
}

// A wrapped line taller than the view, covering it, stays put under nearest.
func TestRevealLineLeavesALineCoveringTheView(t *testing.T) {
	text := strings.Repeat("a\n", 10) + strings.Repeat("word ", 400) + "\n" + strings.Repeat("b\n", 10)
	ref := &Ref{}
	app := nsgotest.Start(t, func(*core.Scope) core.Node {
		return DiffView{Ref: ref, ExpandAll: true, SoftWrap: true,
			OldValue: func() string { return text }, NewValue: func() string { return text + "c\n" }}
	}, nsgotest.Size(600, 100))
	app.Settle()
	app.Settle()
	row := ref.v.rowOfLine(New, 10)
	top, height := ref.v.rowTop(row), ref.v.linesHeight(row)
	if height < 200 {
		t.Fatalf("the long line is %v tall", height)
	}
	app.Scroll("id:diff-scroll", core.Points(top+50))
	app.Settle()
	at := app.Find("id:diff-scroll").Offset.Y
	ref.RevealLine(Line{Side: New, Line: 10}, RevealOptions{})
	app.Settle()
	if got := app.Find("id:diff-scroll").Offset.Y; got != at {
		t.Errorf("the view moved from %v to %v inside the line", at, got)
	}
}
