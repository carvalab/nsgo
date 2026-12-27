// Package diff is base's DiffView, a port of NSH's: the changes between
// two texts, or the files of a patch, side by side or one over the other,
// the words changed within lines marked, the unchanged lines between
// changes collapsed into separators that expand, and the text colored by
// the Editor's highlighting. It has no look of its own: Styles gives every
// part, the added and deleted tints among them, its look.
//
// It is a package of its own because its highlighting links chroma's
// lexers.
package diff

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"path"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"

	"github.com/nsgo-dev/nsgo/base/internal/syntax"
	"github.com/nsgo-dev/nsgo/base/locales"
	"github.com/nsgo-dev/nsgo/core"
)

// Indicators is how changed lines are marked beside their numbers.
type Indicators uint8

const (
	// IndicatorBars is a bar at the gutter's left edge.
	IndicatorBars Indicators = iota
	// IndicatorClassic is + and −.
	IndicatorClassic
	IndicatorNone
)

// Highlighter is the app's highlighting of a language, in place of the
// built-in one, as the Editor takes it.
type Highlighter = syntax.Highlighter

// Token is a run of a line a Highlighter colors.
type Token = syntax.Token

// Side is a side of a diff.
type Side uint8

const (
	Old Side = iota
	New
)

// Hunk is a change: its index, its file's index in a patch (0 for two
// texts), and its lines as 1-based numbers and counts on each side.
type Hunk struct {
	Index, File                            int
	OldStart, OldLines, NewStart, NewLines int
}

// Stats is the lines added and deleted and the number of changes.
type Stats struct{ Added, Deleted, Hunks int }

// File is a file of a patch: its index among the patch's files, its
// paths (OldPath for renames and copies), status, counts, its changes from
// FirstHunk, and whether it is collapsed.
type File struct {
	Index            int
	Path, OldPath    string
	Status           FileStatus
	Binary           bool
	Added, Deleted   int
	Hunks, FirstHunk int
	Collapsed        bool
}

// Separator is what RenderSeparator draws: the gap of unchanged lines it
// collapses (0 before the first change, i between changes i-1 and i), the
// lines it hides (0 for a patch's hunk header), whether it is before the
// first change or after the last, and a patch's hunk header.
type Separator struct {
	Gap, Lines  int
	First, Last bool
	Header      string
}

// Expansion is which of a separator's lines Ref.Expand shows.
type Expansion uint8

const (
	// ExpandEvery shows every line it hides.
	ExpandEvery Expansion = iota
	// ExpandUp shows the lines just above the change below it.
	ExpandUp
	// ExpandDown shows the lines just below the change above it.
	ExpandDown
)

// Styles are the styles of a DiffView's parts, its whole look.
type Styles struct {
	// Side is each side (split) or the one column (unified); Gutter a
	// side's numbers and indicators; LineNumber every number, with
	// LineNumberAdded and LineNumberDeleted after it on changed lines.
	Side, Gutter, LineNumber, LineNumberAdded, LineNumberDeleted core.Style
	// Content is a side's text beside its gutter; Line every row, with
	// LineAdded and LineDeleted after it, on a changed row's gutter too;
	// Filler the empty half of a split row beside a line the other side
	// lacks, its Color hatching it.
	Content, Line, LineAdded, LineDeleted, Filler core.Style
	// WordAdded and WordDeleted mark the words changed within lines, a
	// box a line tall behind them, whose Background and CornerRadius the
	// words' text leaves to it.
	WordAdded, WordDeleted core.Style
	// IndicatorAdded and IndicatorDeleted are the bars, or the + and −.
	IndicatorAdded, IndicatorDeleted core.Style
	// Separator is a separator of collapsed lines or a patch's hunk
	// header; HunkActions the box of the app's actions on a change;
	// FileHeader a patch's file's header.
	Separator, HunkActions, FileHeader core.Style
	// LineSelected is over the selected lines' rows of their side, gutter
	// and text; Annotation the box of an annotation; AddAnnotation the box
	// of the add control, the gutter's width and a line tall.
	LineSelected, Annotation, AddAnnotation core.Style
	// Region frames the lines RenderRegionActions acts on.
	Region core.Style
}

// Classes are Tailwind classes of a DiffView's parts, by Styles' names,
// each under its part's style.
type Classes struct {
	Side, Gutter, LineNumber, LineNumberAdded, LineNumberDeleted string
	Content, Line, LineAdded, LineDeleted, Filler                string
	WordAdded, WordDeleted                                       string
	IndicatorAdded, IndicatorDeleted                             string
	Separator, HunkActions, FileHeader                           string
	LineSelected, Annotation, AddAnnotation, Region              string
}

// DiffView shows the changes between OldValue and NewValue, or the files
// of Patch when they are nil.
type DiffView struct {
	OldValue, NewValue func() string
	// Patch is a unified diff of one file or several: git diff's, git
	// format-patch's, diff -u's. Each hunk shows under a separator of its
	// header, its lines numbered as in the file.
	Patch func() string
	// Language colors the text; a patch's files by their paths without
	// it.
	Language string
	// LanguageFunc replaces Language and updates syntax highlighting when
	// the signals it reads change.
	LanguageFunc func() string
	// Highlighter gives the app's highlighter for a language's name or a
	// file's path, nil for the built-in one.
	Highlighter func(language string) Highlighter
	// NoHighlighting disables built-in syntax highlighting and skips lexing so
	// the app's Decorations color the text alone.
	NoHighlighting bool
	// NoHighlightingFunc replaces NoHighlighting and toggles highlighting in
	// place when the signals it reads change.
	NoHighlightingFunc func() bool
	// Decorations are the app's per-side text and row styles (its own
	// highlighter, semantic tokens, or marked symbols).
	Decorations func() []Decoration
	// IgnoreWhitespace ignores ASCII spaces, tabs, form feeds and \r when
	// diffing lines, keeping missing final line breaks as changes.
	IgnoreWhitespace bool
	// Unified shows one column, the deleted lines over the added ones,
	// rather than two sides.
	Unified bool
	// UnifiedFunc replaces Unified and switches between unified and split
	// layout in place when the signals it reads change.
	UnifiedFunc func() bool
	Inline      Inline
	Indicators  Indicators
	// ContextLines is the unchanged lines shown around each change: 3 when
	// 0, none when negative. ExpandAll shows every one.
	ContextLines int
	ExpandAll    bool
	// NoLineNumbers hides the numbers; SoftWrap wraps long lines at the
	// side's width.
	NoLineNumbers, SoftWrap bool
	// SoftWrapFunc replaces SoftWrap and wraps or unwraps in place when the
	// signals it reads change: the line at the top of the view stays there,
	// and expanded gaps, selected lines and annotations stay.
	SoftWrapFunc func() bool
	// FitContent sizes the view to its rows, the annotations under them,
	// their wrapping and the gaps expanded included, and leaves scrolling
	// to the scroll views around it, so several views stack in one
	// scroll: it has no vertical scroll view of its own, and every row is
	// made, as it cannot see which of them the scroll view around it
	// shows. GoToHunk, NextHunk, PreviousHunk, ScrollToFile and
	// SetScrollOffset then reveal their row in those scroll views instead,
	// through Ref.RevealBox.
	FitContent bool
	// Selectable lets the user select and copy each column's text, its
	// numbers and separators left out.
	Selectable bool
	// FontFamily (the monospaced font when empty), FontSize (13) and LineHeight (20). SeparatorHeight is the height of separators and file headers, LineHeight when 0. The three sizes follow the user's text size as a core.Text's do.
	// FontSizeFunc and LineHeightFunc replace FontSize and LineHeight while set.
	// They are tracked, and a change lays the mounted view out again with the
	// new size, keeping its place.
	FontFamily                            string
	FontSize, LineHeight, SeparatorHeight core.Points
	FontSizeFunc, LineHeightFunc          func() core.Points
	// RenderFileHeader draws a patch's file headers, a header above a
	// patch of one file too; its controls call Ref.ToggleFile. Without it
	// a header shows the file's path and counts, and a press toggles it.
	RenderFileHeader func(cx *core.Scope, f File) core.Node
	// RenderSeparator draws the separators of collapsed lines and a
	// patch's hunk headers; its controls call Ref.Expand. Without it a
	// separator says what it hides, and a press shows every line.
	RenderSeparator func(cx *core.Scope, s Separator) core.Node
	// RenderHunkActions draws the app's actions on a change (revert,
	// keep), at its first row's right.
	RenderHunkActions func(cx *core.Scope, h Hunk) core.Node
	// RenderRegionActions draws the app's actions on lines (stage, discard)
	// in a frame around them, at its top right: the change the pointer is
	// over, or the whole lines the text selection touches or those selected
	// on the numbers, which take its place while they last. The text is
	// selectable with it.
	RenderRegionActions func(cx *core.Scope, r Region) core.Node
	// Annotations are the app's content under lines, each drawn by
	// RenderAnnotation across its line's side (the view unified).
	Annotations      func() []Annotation
	RenderAnnotation func(cx *core.Scope, a Annotation) core.Node
	// RenderAddAnnotation draws the app's control to add an annotation,
	// beside the line the pointer is over and the last selected one: lines
	// are the selected ones when its line is one of them, else its line.
	RenderAddAnnotation func(cx *core.Scope, lines LineRange) core.Node
	// Classes go under Styles, and Class under Style.
	Classes    Classes
	Styles     Styles
	StylesFunc func() Styles
	Class      string
	Style      core.Style
	StyleFunc  func() core.Style
	Ref        *Ref
	TestID     string
	// OnLayout, EdgeEffects and Tooltip are its root scroll view's (or view's
	// with FitContent).
	OnLayout    func(core.Bounds)
	EdgeEffects core.EdgeEffects
	Tooltip     core.Node

	// OnChange receives the texts after a change was reverted or kept.
	OnChange          func(Change)
	OnLineNumberPress func(Line)
	// OnLinePress receives a press on a line's text, all its wrapped lines
	// one target, as OnLineNumberPress does one on its number. It selects no
	// line, and a press that scrolls or selects text is none. The lines of
	// a side are one Tab stop, between which Up and Down move.
	OnLinePress func(Line)
	// OnLineSelectionChange receives the lines selected on the numbers, nil
	// for none: a press selects a line, a Shift-press extends to it, and a
	// mouse drag over the numbers selects those it goes over.
	OnLineSelectionChange func(lines *LineRange)
	// OnStatsChange receives the counts once and whenever a diff counts
	// otherwise.
	OnStatsChange func(Stats)
	OnFileToggle  func(File)
	// OnScroll receives the rows' scroll position from the first layout
	// on, with each scroll, resize or relayout that changes it.
	OnScroll func(core.ScrollEvent)
	// OnHunkBoundsChange receives each change's box when one moves.
	OnHunkBoundsChange func([]HunkBounds)
	// OnVisibleRangeChange receives the lines in view, as
	// Ref.VisibleRange, from the first layout on, and again when a scroll,
	// a resize or other rows change them, for an app that decorates only
	// those.
	OnVisibleRangeChange func(VisibleRange)
	// OnError receives a patch that cannot be read.
	OnError func(error)
}

// Ref is a DiffView's methods, bound once it mounts.
type Ref struct {
	v  *dv
	vs *core.Ref
}

// Scroll returns the vertical scroll view's core.Ref, for a bar over it
// (core.View.EdgeBar) or scroll-ref consumers. Calling it before DiffView
// mounts returns the same Ref that the mounted scroll view binds to.
func (r *Ref) Scroll() *core.Ref {
	if r == nil {
		return nil
	}
	if r.vs == nil {
		r.vs = &core.Ref{}
	}
	return r.vs
}

// rowKind is what a row shows.
type rowKind uint8

const (
	rowEqual rowKind = iota
	rowModified
	rowDeleted
	rowAdded
	rowSeparator
	rowFile
)

// row is a row of the view: lines of each side (-1 for none), or a
// separator of a gap or a hunk's header, or a file's header.
type row struct {
	kind     rowKind
	old, new int
	hunk     int // the change a line is in, -1 for none
	gap      int // a separator's gap
	hidden   int
	header   string
	// pair is the line on the other side a unified row's changed words
	// are against, -1 for none.
	pair int
	file int
	// first and last mark a separator before the first change or after
	// the last.
	first, last bool
}

type hlState uint8

const (
	hlIdle hlState = iota
	hlPending
	hlDone
)

type hlChunk struct {
	state  hlState
	cancel context.CancelFunc
}

// segment is a file's part of the joined texts.
type segment struct {
	file             File
	oldAt, newAt     int
	oldLen, newLen   int
	hunk0, hunk1     int
	row0, row1       int // [row0, row1) rows in dv.rows
	oldNums, newNums []int
	starts           [][2]int // a patch's hunks' first lines, file-local
	headers          []string
	lexer            chroma.Lexer
	app              Highlighter
	patch            bool
	hlState          hlState
	hlCancel         context.CancelFunc
	hlOldChunks      []hlChunk
	hlNewChunks      []hlChunk
	oldStripped      []string
	newStripped      []string
}

func (s *segment) chunked(fitContent bool) bool {
	return !fitContent && (s.oldLen > hlChunkLines || s.newLen > hlChunkLines)
}

type dv struct {
	// looks are the parts' styles, Styles or what StylesFunc returns.
	looks        *core.Memo[*Styles]
	p            DiffView
	cx           *core.Scope
	m            *model
	segs         []segment
	rows         []row
	inl          map[[2]int][2][][2]int
	hlOld, hlNew [][]syntax.Tok
	expand       map[int][2]int
	collapsed    map[string]bool
	rev, hlRev   *core.Signal[int]
	scrollY      *core.Signal[core.Points]
	viewport     *core.Signal[core.Size]
	vs           *core.Ref
	window       *core.Memo[[2]int]
	font         core.Font
	// metrics is what the view laid out with, and scale is the user's text size, at which charW, lh and sepH, the height of separators and file headers, are laid out. font stays as the app wrote it, which core scales as it lays texts out.
	metrics                fontMetrics
	scale, charW, lh, sepH float32
	// widest is the widest line's columns; wide is the columns of each
	// character past ASCII measured so far.
	widest float32
	wide   map[rune]float32
	// maxNum is the widest line number the numbers show, read once when the
	// text changes.
	maxNum   int
	stats    Stats
	reported bool
	nav      *nav
	job      int
	ctx      context.Context
	hl       *hlJob
	// decorations are the app's decorations and their resolved per-line pieces.
	decorations []Decoration
	decoOld     []decoPiece
	decoNew     []decoPiece
	hasLineDeco *core.Signal[bool]
	noHighlight bool
	// rowGeo holds every row's height in a Fenwick tree; geo counts moves
	// of the rows; wrapCols is the columns lines wrap at.
	rowGeo          rowGeometry
	geo             *core.Signal[int]
	geoPending      bool
	geoBumpCount    int
	layoutRowsCount int
	wrapCols        int
	// oldRow and newRow are the row showing each line, -1 for none;
	// hunkRow is the first row showing each change, -1 when hidden.
	oldRow, newRow []int
	hunkRow        []int
	// The split sides' horizontal scroll views and where they are.
	hs      []*core.Ref
	scrollX float32
	// The lines selected on the numbers and the press they extend from.
	sel    *LineRange
	anchor int
	selRev *core.Signal[int]
	// gutterRow is one more than the row whose number a press is on, 0 for
	// none (dragsNumbers).
	gutterRow int
	// lines are the keyboard focus's lines of each column while the app
	// takes presses on their text.
	lines   [2]*lineStop
	hovered *core.Signal[LineRange]
	// rowSel is the rows the text selection touches. onActions says the
	// pointer is on the region's actions, which a press on would clear
	// the selection under, and cleared that it did.
	rowSel             *core.Signal[[2]int]
	onActions, cleared bool
	// reveal is a RevealLine waiting for the first layout.
	reveal *lineReveal
	// hoverStop ends the hover a moment after the pointer left.
	hoverStop   func() bool
	annotations []Annotation
	annH        map[string]float32
	annIdx      map[string]int
	annRow      []int
	annRelOff   []float32
	rowAnns     map[int][]int
	lang        string
	unified     bool
	unifiedSig  *core.Signal[bool]
	// wraps says long lines wrap: SoftWrap, or what SoftWrapFunc returns.
	wraps bool
}

// Render implements core.Node.
func (p DiffView) Render(cx *core.Scope) core.Node {
	vs := &core.Ref{}
	if p.Ref != nil {
		vs = p.Ref.Scroll()
	}
	v := &dv{p: p, cx: cx, looks: stylesMemo(cx, p.Styles, p.StylesFunc), rev: core.NewSignal(cx, 0), hlRev: core.NewSignal(cx, 0),
		scrollY: core.NewSignal(cx, core.Points(0)), viewport: core.NewSignal(cx, core.Size{}), vs: vs,
		expand: map[int][2]int{}, collapsed: map[string]bool{}, m: &model{},
		geo: core.NewSignal(cx, 0), selRev: core.NewSignal(cx, 0), hovered: core.NewSignal(cx, LineRange{Start: -1, End: -1}),
		rowSel: core.NewSignal(cx, noRows), hasLineDeco: core.NewSignal(cx, false),
		annH: map[string]float32{}}
	v.font = core.Font{Family: p.FontFamily, Size: p.FontSize}
	if v.font.Family == "" {
		v.font.Family = core.FontMonospace
	}
	if v.font.Size == 0 {
		v.font.Size = 13
	}
	var m fontMetrics
	cx.Untrack(func() { m = v.readMetrics() })
	v.setMetrics(m)
	v.ctx = cx.Context()
	cx.Cleanup(v.cancelHighlight)
	if p.Ref != nil {
		p.Ref.v = v
	}
	// Read highlighting state before loading texts so NoHighlighting skips
	// initial lexing.
	v.noHighlight = p.NoHighlighting
	if p.NoHighlightingFunc != nil {
		cx.Untrack(func() { v.noHighlight = p.NoHighlightingFunc() })
	}
	initialUnified := p.Unified
	if p.UnifiedFunc != nil {
		cx.Untrack(func() { initialUnified = p.UnifiedFunc() })
	}
	v.unified = initialUnified
	v.unifiedSig = core.NewSignal(cx, initialUnified)
	v.wraps = p.SoftWrap
	if p.SoftWrapFunc != nil {
		v.wraps = core.Untracked(cx, p.SoftWrapFunc)
	}
	v.window = core.NewMemo(cx, v.measureWindow)
	if p.OnLinePress != nil {
		v.lines = [2]*lineStop{v.newLineStop(int(Old)), v.newLineStop(int(New))}
	}
	v.followMetrics()
	v.followWidth()
	if p.Annotations != nil {
		cx.Effect(func() {
			list := p.Annotations()
			cx.Untrack(func() {
				if slices.Equal(v.annotations, list) {
					return
				}
				v.annotations = slices.Clone(list)
				v.annRow = nil
				if v.rows != nil {
					v.relayout()
					v.reaim()
				}
			})
		})
	}
	if p.Decorations != nil {
		cx.Effect(func() {
			list := p.Decorations()
			cx.Untrack(func() {
				if decorationsEqual(v.decorations, list) {
					return
				}
				v.decorations = slices.Clone(list)
				if v.m != nil {
					v.resolveDecorations()
					v.hlRev.Update(func(n int) int { return n + 1 })
				}
			})
		})
	}
	if p.NoHighlightingFunc != nil {
		cx.Effect(func() {
			off := p.NoHighlightingFunc()
			cx.Untrack(func() {
				if off == v.noHighlight {
					return
				}
				v.noHighlight = off
				if off {
					v.cancelHighlight()
					v.hlOld, v.hlNew = make([][]syntax.Tok, len(v.m.old)), make([][]syntax.Tok, len(v.m.new))
					v.hlRev.Update(func(n int) int { return n + 1 })
					return
				}
				v.highlight()
			})
		})
	}
	// What the values read may change more often than they do, and loading
	// makes every row again, which ends a text selection in them.
	texts := core.NewMemo(cx, func() (t [4]string) {
		if p.OldValue != nil || p.NewValue != nil {
			if p.OldValue != nil {
				t[0] = p.OldValue()
			}
			if p.NewValue != nil {
				t[1] = p.NewValue()
			}
		} else if p.Patch != nil {
			t[2] = p.Patch()
		}
		if p.LanguageFunc != nil {
			t[3] = p.LanguageFunc()
		} else {
			t[3] = p.Language
		}
		return t
	})
	var loaded bool
	var prev [3]string
	cx.Effect(func() {
		t := texts.Get()
		cx.Untrack(func() {
			cur := [3]string{t[0], t[1], t[2]}
			if !loaded || cur != prev {
				loaded, prev = true, cur
				v.lang = t[3]
				v.load(t[0], t[1], t[2])
				return
			}
			if t[3] != v.lang {
				v.setLanguage(t[3])
			}
		})
	})
	v.followHighlight()
	if p.UnifiedFunc != nil {
		cx.Effect(func() {
			u := p.UnifiedFunc()
			cx.Untrack(func() {
				if u == v.unified {
					return
				}
				v.unified = u
				v.scrollX = 0
				v.fitWrap()
				cx.Batch(func() {
					v.unifiedSig.Set(u)
					if v.m != nil {
						v.build()
					}
				})
			})
		})
	}
	if p.SoftWrapFunc != nil {
		cx.Effect(func() {
			on := p.SoftWrapFunc()
			cx.Untrack(func() { v.setSoftWrap(on) })
		})
	}
	v.reportPosition()
	v.reportVisibleRange()
	v.followReveal()
	if p.FitContent {
		return core.View{
			Class: p.Class, Style: p.Style, StyleFunc: p.StyleFunc, TestID: p.TestID, OnLayout: p.OnLayout, Tooltip: p.Tooltip,
			Children: []core.Node{core.View{
				// The rows size it, with no scroll view of its own to fill:
				// the one around it scrolls them, revealing a row in its box.
				Ref:      v.vs,
				OnLayout: func(b core.Bounds) { v.viewport.Set(b.Size) },
				StyleFunc: func() core.Style {
					v.rev.Get()
					v.geo.Get()
					return core.Style{Height: core.Pt(core.Points(v.height()))}
				},
				Children: []core.Node{v.box()},
			}},
		}
	}
	testID := p.TestID
	if testID == "" {
		testID = "diff-scroll"
	}
	return core.Scroll{
		Ref:         v.vs,
		Class:       p.Class,
		Style:       p.Style,
		StyleFunc:   p.StyleFunc,
		EdgeEffects: p.EdgeEffects,
		TestID:      testID,
		Tooltip:     p.Tooltip,
		OnScroll: func(e core.ScrollEvent) {
			v.scrollY.Set(e.Offset.Y)
			v.scrolledTo(float32(e.Offset.Y))
		},
		OnLayout: func(b core.Bounds) {
			v.viewport.Set(b.Size)
			if p.OnLayout != nil {
				p.OnLayout(b)
			}
		},
		Children: []core.Node{v.box()},
	}
}

func merge(styles ...core.Style) core.Style {
	var out core.Style
	for _, s := range styles {
		out = out.Merge(s)
	}
	return out
}

// load diffs the texts, or the patch's files, joined into two texts.
func (v *dv) load(oldText, newText, patch string) {
	// Other texts clear the selected lines.
	v.setSelection(nil, true)
	v.segs = nil
	v.expand = map[int][2]int{}
	v.nav = nil
	var oldLines, newLines []string
	var hunks []hunk
	add := func(s segment, old, new []string, ops []op) {
		s.oldAt, s.newAt, s.oldLen, s.newLen = len(oldLines), len(newLines), len(old), len(new)
		oldLines, newLines = append(oldLines, old...), append(newLines, new...)
		s.hunk0 = len(hunks)
		i, j := 0, 0
		for k := 0; k < len(ops); {
			if ops[k] == opEqual {
				i, j, k = i+1, j+1, k+1
				continue
			}
			h := hunk{oldStart: i, newStart: j}
			for k < len(ops) && ops[k] != opEqual {
				if ops[k] == opDelete {
					i++
				} else {
					j++
				}
				k++
			}
			h.oldEnd, h.newEnd = i, j
			h.pairs = pair(old[h.oldStart:h.oldEnd], new[h.newStart:h.newEnd], s.oldAt+h.oldStart, s.newAt+h.newStart)
			h.oldStart, h.oldEnd, h.newStart, h.newEnd = h.oldStart+s.oldAt, h.oldEnd+s.oldAt, h.newStart+s.newAt, h.newEnd+s.newAt
			hunks = append(hunks, h)
			s.file.Added += h.newEnd - h.newStart
			s.file.Deleted += h.oldEnd - h.oldStart
		}
		s.hunk1 = len(hunks)
		s.file.Hunks, s.file.FirstHunk = s.hunk1-s.hunk0, s.hunk0
		v.segs = append(v.segs, s)
	}
	if patch == "" {
		old, new := splitLines(oldText), splitLines(newText)
		add(segment{lexer: syntax.Lexer(v.lang), app: v.appHighlighter(v.lang)}, old, new, diffLineOps(old, new, v.p.IgnoreWhitespace))
	} else {
		files, err := parsePatch(patch)
		if err != nil && v.p.OnError != nil {
			v.p.OnError(err)
		}
		for i, f := range files {
			oldT, newT, on, nn := f.texts()
			oldSplit, newSplit := splitLines(oldT), splitLines(newT)
			var ops []op
			var starts [][2]int
			var headers []string
			oi, ni := 0, 0
			for _, h := range f.hunks {
				starts = append(starts, [2]int{oi, ni})
				headers = append(headers, h.header)
				o0, n0 := oi, ni
				var hunkOps []op
				for _, l := range h.lines {
					switch l[0] {
					case '-':
						hunkOps = append(hunkOps, opDelete)
						oi++
					case '+':
						hunkOps = append(hunkOps, opInsert)
						ni++
					default:
						hunkOps = append(hunkOps, opEqual)
						oi, ni = oi+1, ni+1
					}
				}
				if v.p.IgnoreWhitespace {
					ops = append(ops, diffLineOps(oldSplit[o0:oi], newSplit[n0:ni], true)...)
				} else {
					ops = append(ops, hunkOps...)
				}
			}
			lang := v.lang
			if lang == "" {
				lang = path.Base(f.path)
			}
			file := File{Index: i, Path: f.path, OldPath: f.oldPath, Status: f.status, Binary: f.binary, Collapsed: v.collapsed[f.path]}
			if file.OldPath == file.Path {
				file.OldPath = ""
			}
			add(segment{file: file, oldNums: on, newNums: nn, starts: starts, headers: headers, patch: true,
				lexer: syntax.Lexer(lang), app: v.appHighlighter(lang)}, oldSplit, newSplit, ops)
		}
		maps.DeleteFunc(v.collapsed, func(path string, _ bool) bool {
			return !slices.ContainsFunc(v.segs, func(s segment) bool { return s.file.Path == path })
		})
	}
	v.m = &model{old: oldLines, new: newLines, hunks: hunks}
	v.resolveDecorations()
	v.maxNum = max(len(v.m.old), len(v.m.new))
	for _, s := range v.segs {
		if len(s.oldNums) > 0 {
			v.maxNum = max(v.maxNum, slices.Max(s.oldNums))
		}
		if len(s.newNums) > 0 {
			v.maxNum = max(v.maxNum, slices.Max(s.newNums))
		}
	}
	v.inl = map[[2]int][2][][2]int{}
	v.widest = 0
	if !v.wraps {
		v.measureWidest()
	}
	v.build()
	v.highlight()
	st := v.m.stats()
	if (!v.reported || st != v.stats) && v.p.OnStatsChange != nil {
		v.p.OnStatsChange(st)
	}
	v.stats, v.reported = st, true
}

// measureWidest measures the widest line, which only unwrapped lines need.
func (v *dv) measureWidest() {
	for _, lines := range [][]string{v.m.old, v.m.new} {
		for _, l := range lines {
			v.widest = max(v.widest, v.lineColumns(l))
		}
	}
}

// appHighlighter is the app's highlighter for lang, nil for none.
func (v *dv) appHighlighter(lang string) Highlighter {
	if v.p.Highlighter == nil {
		return nil
	}
	return v.p.Highlighter(lang)
}

// columns is a line's width in columns, tabs as 4.
func columns(l string) int {
	n := 0
	for _, r := range strings.TrimSuffix(l, "\n") {
		if r == '\t' {
			n += 4
		} else {
			n++
		}
	}
	return n
}

// lineColumns is a line's width in the font's columns: ASCII's one each
// and tabs four, and what the font gives a character past ASCII, such as
// about two for a Chinese one.
func (v *dv) lineColumns(l string) float32 {
	l = strings.TrimSuffix(l, "\n")
	if len(l) == utf8.RuneCountInString(l) {
		return float32(columns(l))
	}
	n := float32(0)
	for _, r := range l {
		n += v.runeColumns(r)
	}
	return n
}

// runeColumns is the columns r takes in the font, measured once for each
// character past ASCII.
func (v *dv) runeColumns(r rune) float32 {
	switch {
	case r == '\t':
		return 4
	case r < utf8.RuneSelf:
		return 1
	}
	if c, ok := v.wide[r]; ok {
		return c
	}
	var c float32
	v.cx.Untrack(func() { c = v.measureText(string(r)).Width / v.charW })
	if v.wide == nil {
		v.wide = map[rune]float32{}
	}
	v.wide[r] = c
	return c
}

// context is the unchanged lines shown around a change.
func (v *dv) context() int {
	switch {
	case v.p.ContextLines < 0:
		return 0
	case v.p.ContextLines == 0:
		return 3
	}
	return v.p.ContextLines
}

// build makes the rows: file headers, separators and lines.
func (v *dv) build() {
	var rows []row
	many := len(v.segs) > 1
	gap := 0
	for fi := range v.segs {
		s := &v.segs[fi]
		s.row0 = len(rows)
		if many || s.patch && v.p.RenderFileHeader != nil {
			rows = append(rows, row{kind: rowFile, file: fi, old: -1, new: -1, hunk: -1})
		}
		if !s.file.Collapsed {
			if s.patch {
				rows = v.patchRows(rows, *s, &gap)
			} else {
				rows = v.textRows(rows, *s, &gap)
			}
		}
		s.row1 = len(rows)
	}
	v.rows = rows
	v.oldRow, v.newRow = lineRows(v.oldRow, len(v.m.old)), lineRows(v.newRow, len(v.m.new))
	v.hunkRow = lineRows(v.hunkRow, len(v.m.hunks))
	for i, r := range rows {
		if r.kind == rowSeparator || r.kind == rowFile {
			continue
		}
		if r.old >= 0 {
			v.oldRow[r.old] = i
		}
		if r.new >= 0 {
			v.newRow[r.new] = i
		}
		if r.hunk >= 0 && v.hunkRow[r.hunk] < 0 {
			v.hunkRow[r.hunk] = i
		}
	}
	v.layoutRows()
	v.cx.Batch(func() {
		v.rowSel.Set(noRows)
		v.rev.Update(func(n int) int { return n + 1 })
		v.geo.Update(func(n int) int { return n + 1 })
	})
}

// hunkRows are a change's rows: side by side in pairs, or the deleted
// lines over the added ones.
func (v *dv) hunkRows(rows []row, h hunk, index int) []row {
	if v.unified {
		rows = slices.Grow(rows, (h.oldEnd-h.oldStart)+(h.newEnd-h.newStart))
		// h.pairs is strictly increasing in both sides' line indices.
		pi := 0
		for i := h.oldStart; i < h.oldEnd; i++ {
			for pi < len(h.pairs) && h.pairs[pi][0] < i {
				pi++
			}
			pair := -1
			if pi < len(h.pairs) && h.pairs[pi][0] == i {
				pair = h.pairs[pi][1]
				pi++
			}
			rows = append(rows, row{kind: rowDeleted, old: i, new: -1, hunk: index, pair: pair})
		}
		pj := 0
		for j := h.newStart; j < h.newEnd; j++ {
			for pj < len(h.pairs) && h.pairs[pj][1] < j {
				pj++
			}
			pair := -1
			if pj < len(h.pairs) && h.pairs[pj][1] == j {
				pair = h.pairs[pj][0]
				pj++
			}
			rows = append(rows, row{kind: rowAdded, old: -1, new: j, hunk: index, pair: pair})
		}
		return rows
	}
	h.walk(func(o, n int) {
		kind := rowModified
		if n < 0 {
			kind = rowDeleted
		} else if o < 0 {
			kind = rowAdded
		}
		rows = append(rows, row{kind: kind, old: o, new: n, hunk: index, pair: -1})
	})
	return rows
}

// textRows are two texts' rows: the changes with their context, and
// separators for the unchanged lines between them, as the user expanded
// them.
func (v *dv) textRows(rows []row, s segment, gap *int) []row {
	ctx := v.context()
	equal := func(o, n int) row { return row{kind: rowEqual, old: o, new: n, hunk: -1} }
	oi, ni := s.oldAt, s.newAt
	for hi := s.hunk0; hi <= s.hunk1; hi++ {
		// The unchanged lines before change hi (or after the last).
		endO := s.oldAt + s.oldLen
		if hi < s.hunk1 {
			endO = v.m.hunks[hi].oldStart
		}
		count := endO - oi
		top, bottom := ctx, ctx
		if hi == s.hunk0 {
			top = 0
		}
		if hi == s.hunk1 {
			bottom = 0
		}
		if e, ok := v.expand[*gap]; ok {
			top, bottom = top+e[0], bottom+e[1]
		}
		if v.p.ExpandAll || top+bottom >= count-1 {
			top, bottom = count, 0
		}
		for k := range min(top, count) {
			rows = append(rows, equal(oi+k, ni+k))
		}
		if hidden := count - top - bottom; hidden > 0 {
			rows = append(rows, row{kind: rowSeparator, gap: *gap, hidden: hidden, old: oi + top, new: ni + top, hunk: -1,
				first: hi == s.hunk0, last: hi == s.hunk1})
		}
		for k := max(count-bottom, top); k < count; k++ {
			rows = append(rows, equal(oi+k, ni+k))
		}
		*gap++
		oi, ni = oi+count, ni+count
		if hi < s.hunk1 {
			h := v.m.hunks[hi]
			rows = v.hunkRows(rows, h, hi)
			oi, ni = h.oldEnd, h.newEnd
		}
	}
	return rows
}

// patchRows are a patched file's rows: each hunk under a separator of its
// header, every line shown.
func (v *dv) patchRows(rows []row, s segment, gap *int) []row {
	hi := s.hunk0
	oi, ni := s.oldAt, s.newAt
	next := 0
	for oi < s.oldAt+s.oldLen || ni < s.newAt+s.newLen {
		if next < len(s.starts) && oi-s.oldAt == s.starts[next][0] && ni-s.newAt == s.starts[next][1] {
			rows = append(rows, row{kind: rowSeparator, gap: *gap, header: s.headers[next], old: oi, new: ni, hunk: -1, first: next == 0})
			*gap++
			next++
		}
		if hi < s.hunk1 && v.m.hunks[hi].oldStart == oi && v.m.hunks[hi].newStart == ni {
			h := v.m.hunks[hi]
			rows = v.hunkRows(rows, h, hi)
			oi, ni, hi = h.oldEnd, h.newEnd, hi+1
			continue
		}
		rows = append(rows, row{kind: rowEqual, old: oi, new: ni, hunk: -1})
		oi, ni = oi+1, ni+1
	}
	return rows
}

// setLanguage updates syntax highlighting in place without reloading rows,
// preserving line selection, expanded gaps and scroll position.
func (v *dv) setLanguage(lang string) {
	v.lang = lang
	for i := range v.segs {
		segLang := lang
		if segLang == "" && v.segs[i].patch {
			segLang = path.Base(v.segs[i].file.Path)
		}
		v.segs[i].lexer = syntax.Lexer(segLang)
		v.segs[i].app = v.appHighlighter(segLang)
	}
	v.highlight()
}

const (
	hlMaxWorkers      = 4
	hlFlushInterval   = 16 * time.Millisecond
	hlMinOverscanRows = 16
	hlChunkLines      = 128
	hlLookBackLines   = 32
)

type hlTaskKey struct {
	seg   int
	side  int // -1 for whole segment, int(Old) or int(New) for chunked side
	chunk int
}

type hlTask struct {
	seg          int
	side         int // -1 for whole segment (old+new), int(Old) or int(New) for chunked side
	chunk        int
	ctx          context.Context
	oldAt, newAt int
	old, new     []string
	lines        []string
	from, to     int
	trim         int
	lexer        chroma.Lexer
	app          Highlighter
}

type hlResult struct {
	seg          int
	side         int
	chunk        int
	oldAt, newAt int
	old, new     [][]syntax.Tok
}

type hlJob struct {
	v         *dv
	id        int
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	queue     []hlTask
	workers   int
	pending   []hlResult
	flushSent bool
	lastFlush time.Time
}

func highlightWorkers(tasks int) int {
	w := max(min(runtime.GOMAXPROCS(0), hlMaxWorkers), 1)
	return min(w, tasks)
}

func (v *dv) cancelHighlight() {
	v.job++
	if v.hl != nil {
		v.hl.cancel()
		v.hl = nil
	}
	for i := range v.segs {
		s := &v.segs[i]
		s.hlCancel = nil
		s.hlState = hlIdle
		s.hlOldChunks = nil
		s.hlNewChunks = nil
		s.oldStripped = nil
		s.newStripped = nil
	}
}

func (v *dv) cancelSegmentHighlight(seg int) {
	s := &v.segs[seg]
	changed := false
	if s.hlState == hlPending {
		if s.hlCancel != nil {
			s.hlCancel()
			s.hlCancel = nil
		}
		s.hlState = hlIdle
		changed = true
	}
	for i := range s.hlOldChunks {
		if s.hlOldChunks[i].state == hlPending {
			if s.hlOldChunks[i].cancel != nil {
				s.hlOldChunks[i].cancel()
				s.hlOldChunks[i].cancel = nil
			}
			s.hlOldChunks[i].state = hlIdle
			changed = true
		}
	}
	for i := range s.hlNewChunks {
		if s.hlNewChunks[i].state == hlPending {
			if s.hlNewChunks[i].cancel != nil {
				s.hlNewChunks[i].cancel()
				s.hlNewChunks[i].cancel = nil
			}
			s.hlNewChunks[i].state = hlIdle
			changed = true
		}
	}
	if changed && v.hl != nil {
		v.hl.remove(seg)
	}
}

func (v *dv) ensureHighlightJob() *hlJob {
	if v.hl == nil {
		parent := v.ctx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		v.hl = &hlJob{
			v:         v,
			id:        v.job,
			ctx:       ctx,
			cancel:    cancel,
			lastFlush: time.Now(),
		}
	}
	return v.hl
}

func (v *dv) highlightActive() bool {
	if v.hl == nil {
		return false
	}
	v.hl.mu.Lock()
	active := v.hl.workers > 0 || len(v.hl.queue) > 0 || len(v.hl.pending) > 0 || v.hl.flushSent
	v.hl.mu.Unlock()
	return active
}

func (j *hlJob) remove(seg int) {
	j.mu.Lock()
	n := 0
	for _, t := range j.queue {
		if t.seg != seg {
			j.queue[n] = t
			n++
		}
	}
	clear(j.queue[n:])
	j.queue = j.queue[:n]
	j.mu.Unlock()
}

func (j *hlJob) enqueue(tasks []hlTask, keep func(hlTaskKey) bool) (evicted []hlTaskKey) {
	j.mu.Lock()
	if len(j.queue) > 0 {
		kept := j.queue[:0]
		for _, t := range j.queue {
			key := hlTaskKey{seg: t.seg, side: t.side, chunk: t.chunk}
			if keep(key) {
				kept = append(kept, t)
			} else {
				evicted = append(evicted, key)
			}
		}
		clear(j.queue[len(kept):])
		j.queue = kept
	}
	// Place newly scheduled tasks (ordered visible-first) ahead of any older
	// overscan tasks still waiting in the queue.
	if len(j.queue) == 0 {
		j.queue = append(j.queue, tasks...)
	} else {
		combined := make([]hlTask, len(tasks)+len(j.queue))
		copy(combined, tasks)
		copy(combined[len(tasks):], j.queue)
		j.queue = combined
	}
	if j.workers == 0 {
		j.lastFlush = time.Now()
	}
	want := highlightWorkers(len(j.queue) + j.workers)
	spawn := max(want-j.workers, 0)
	j.workers += spawn
	j.mu.Unlock()

	for range spawn {
		go j.runWorker()
	}
	return evicted
}

func (j *hlJob) postFlush() {
	j.v.cx.Post(func() {
		j.mu.Lock()
		batch := j.pending
		j.pending = nil
		j.flushSent = false
		j.mu.Unlock()
		v := j.v
		if v.job != j.id || j.ctx.Err() != nil || len(batch) == 0 {
			return
		}
		applied := false
		for _, r := range batch {
			if r.seg < 0 || r.seg >= len(v.segs) {
				continue
			}
			s := &v.segs[r.seg]
			if s.file.Collapsed {
				continue
			}
			if r.side < 0 {
				if s.hlState != hlPending {
					continue
				}
				if s.hlCancel != nil {
					s.hlCancel()
					s.hlCancel = nil
				}
				s.hlState = hlDone
				copy(v.hlOld[r.oldAt:], r.old)
				copy(v.hlNew[r.newAt:], r.new)
				applied = true
				continue
			}
			var chunks []hlChunk
			if r.side == int(Old) {
				chunks = s.hlOldChunks
			} else {
				chunks = s.hlNewChunks
			}
			if r.chunk < 0 || r.chunk >= len(chunks) || chunks[r.chunk].state != hlPending {
				continue
			}
			if chunks[r.chunk].cancel != nil {
				chunks[r.chunk].cancel()
				chunks[r.chunk].cancel = nil
			}
			chunks[r.chunk].state = hlDone
			if r.side == int(Old) {
				copy(v.hlOld[r.oldAt:], r.old)
			} else {
				copy(v.hlNew[r.newAt:], r.new)
			}
			applied = true
		}
		if applied {
			v.hlRev.Update(func(n int) int { return n + 1 })
		}
	})
}

func (j *hlJob) runWorker() {
	for {
		j.mu.Lock()
		if j.ctx.Err() != nil || len(j.queue) == 0 {
			j.workers--
			needFlush := j.workers == 0 && len(j.pending) > 0 && !j.flushSent && j.ctx.Err() == nil
			if needFlush {
				j.flushSent = true
				j.lastFlush = time.Now()
			}
			j.mu.Unlock()
			if needFlush {
				j.postFlush()
			}
			return
		}
		t := j.queue[0]
		copy(j.queue, j.queue[1:])
		j.queue[len(j.queue)-1] = hlTask{}
		j.queue = j.queue[:len(j.queue)-1]
		j.mu.Unlock()

		if t.ctx.Err() != nil {
			continue
		}

		var res hlResult
		if t.side < 0 {
			var o, n [][]syntax.Tok
			var ok bool
			if t.app != nil {
				o, ok = highlightAppContext(t.ctx, t.app, t.old)
				if !ok {
					continue
				}
				n, ok = highlightAppContext(t.ctx, t.app, t.new)
				if !ok {
					continue
				}
			} else {
				o, ok = syntax.LexLinesContext(t.ctx, t.lexer, t.old, maxLineHighlightBytes)
				if !ok {
					continue
				}
				n, ok = syntax.LexLinesContext(t.ctx, t.lexer, t.new, maxLineHighlightBytes)
				if !ok {
					continue
				}
			}
			res = hlResult{seg: t.seg, side: -1, oldAt: t.oldAt, newAt: t.newAt, old: o, new: n}
		} else {
			var toks [][]syntax.Tok
			var ok bool
			if t.app != nil {
				toks, ok = highlightAppRangeContext(t.ctx, t.app, t.lines, t.from, t.to)
				if !ok {
					continue
				}
			} else {
				toks, ok = syntax.LexLinesContext(t.ctx, t.lexer, t.lines, maxLineHighlightBytes)
				if !ok {
					continue
				}
				if t.trim > 0 {
					if t.trim <= len(toks) {
						toks = toks[t.trim:]
					} else {
						toks = nil
					}
				}
			}
			res = hlResult{seg: t.seg, side: t.side, chunk: t.chunk, oldAt: t.oldAt, newAt: t.newAt}
			if t.side == int(Old) {
				res.old = toks
			} else {
				res.new = toks
			}
		}
		if t.ctx.Err() != nil {
			continue
		}

		j.mu.Lock()
		if j.ctx.Err() == nil && t.ctx.Err() == nil {
			j.pending = append(j.pending, res)
		}
		needFlush := !j.flushSent && len(j.pending) > 0 && time.Since(j.lastFlush) >= hlFlushInterval
		if needFlush {
			j.flushSent = true
			j.lastFlush = time.Now()
		}
		j.mu.Unlock()
		if needFlush {
			j.postFlush()
		}
	}
}

func highlightAppContext(ctx context.Context, app Highlighter, lines []string) ([][]syntax.Tok, bool) {
	return highlightAppRangeContext(ctx, app, lines, 0, len(lines))
}

func highlightAppRangeContext(ctx context.Context, app Highlighter, lines []string, from, to int) ([][]syntax.Tok, bool) {
	if ctx.Err() != nil {
		return nil, false
	}
	if from >= to {
		return nil, true
	}
	const chunk = 512
	out := make([][]syntax.Tok, to-from)
	for start := from; start < to; start += chunk {
		if ctx.Err() != nil {
			return nil, false
		}
		end := min(start+chunk, to)
		part := syntax.HighlightLines(app, lines, start, end)
		for i, ts := range part {
			out[start-from+i] = flattenToks(ts)
		}
	}
	if ctx.Err() != nil {
		return nil, false
	}
	return out, true
}

// flattenToks guarantees sorted non-overlapping token ranges, giving later
// tokens precedence on overlaps to match the original spans semantics.
func flattenToks(toks []syntax.Tok) []syntax.Tok {
	if len(toks) <= 1 {
		return toks
	}
	disjoint := true
	for i := 1; i < len(toks); i++ {
		if toks[i].Start < toks[i-1].End {
			disjoint = false
			break
		}
	}
	if disjoint {
		return toks
	}
	cuts := make([]int, 0, len(toks)*2)
	for _, t := range toks {
		if t.Start < t.End {
			cuts = append(cuts, t.Start, t.End)
		}
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)
	out := make([]syntax.Tok, 0, len(cuts))
	type activeTok struct {
		idx int
		tok syntax.Tok
	}
	var active []activeTok
	ti := 0
	for i := 0; i+1 < len(cuts); i++ {
		a, b := cuts[i], cuts[i+1]
		for ti < len(toks) && toks[ti].Start <= a {
			if toks[ti].End > a {
				active = append(active, activeTok{ti, toks[ti]})
			}
			ti++
		}
		n := 0
		best := -1
		var bestKind syntax.Kind
		for _, act := range active {
			if act.tok.End > a {
				active[n] = act
				n++
				if act.idx > best {
					best = act.idx
					bestKind = act.tok.Kind
				}
			}
		}
		active = active[:n]
		if best >= 0 {
			out = append(out, syntax.Tok{Start: a, End: b, Kind: bestKind})
		}
	}
	return out
}

// followHighlight schedules highlighting for expanded segments as layout,
// scrolling, or row structure brings them near the viewport.
func (v *dv) followHighlight() {
	v.cx.Effect(func() {
		v.rev.Get()
		v.geo.Get()
		v.viewport.Get()
		v.scrollY.Get()
		v.cx.Untrack(func() {
			v.scheduleHighlight(false)
		})
	})
}

// highlight resets cached tokens and schedules highlighting for visible
// non-collapsed segments when built-in highlighting is enabled.
func (v *dv) highlight() {
	v.hlOld, v.hlNew = make([][]syntax.Tok, len(v.m.old)), make([][]syntax.Tok, len(v.m.new))
	v.cancelHighlight()
	if v.noHighlight {
		v.hlRev.Update(func(n int) int { return n + 1 })
		return
	}
	v.scheduleHighlight(true)
}

func stripTrailingNewlines(lines []string) []string {
	if len(lines) == 0 {
		return nil
	}
	needsStrip := false
	for _, l := range lines {
		if len(l) > 0 && l[len(l)-1] == '\n' {
			needsStrip = true
			break
		}
	}
	if !needsStrip {
		return lines
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimSuffix(l, "\n")
	}
	return out
}

// highlightRowWindow returns the visible row range [visFirst, visLast) and the
// overscan range [winFirst, winLast) around the viewport.
func (v *dv) highlightRowWindow() (visFirst, visLast, winFirst, winLast int) {
	n := len(v.rows)
	if n == 0 {
		return 0, 0, 0, 0
	}
	if v.p.FitContent {
		return 0, n, 0, n
	}
	vp := v.viewport.GetUntracked()
	if vp.Height <= 0 {
		return 0, 0, 0, 0
	}
	y := float32(v.scrollY.GetUntracked())
	h := float32(vp.Height)
	visFirst = v.rowAt(y)
	visLast = min(v.rowAt(y+h)+1, n)
	overscan := max(h, float32(hlMinOverscanRows)*v.lh)
	winFirst = v.rowAt(max(y-overscan, 0))
	winLast = min(v.rowAt(y+h+overscan)+1, n)
	return visFirst, visLast, winFirst, winLast
}

// scheduleHighlight lexes expanded segments (or line chunks for large
// scrollable segments) intersecting the viewport and a nearby overscan buffer
// that have not been scheduled yet under the current highlight job,
// prioritizing visible work first and deferring far-offscreen lines until
// scrolling brings them near the viewport.
func (v *dv) scheduleHighlight(bumpIfEmpty bool) {
	if v.noHighlight {
		return
	}
	visFirst, visLast, winFirst, winLast := v.highlightRowWindow()
	if winFirst >= winLast {
		if bumpIfEmpty {
			v.hlRev.Update(func(n int) int { return n + 1 })
		}
		return
	}

	type hlCandidate struct {
		key  hlTaskKey
		dist int
	}
	var visible, overscan []hlCandidate
	var neededBuf [16]hlTaskKey
	neededChunks := neededBuf[:0]

	firstSeg := sort.Search(len(v.segs), func(i int) bool { return v.segs[i].row1 > winFirst })
	for i := firstSeg; i < len(v.segs) && v.segs[i].row0 < winLast; i++ {
		s := &v.segs[i]
		if s.file.Collapsed || (s.lexer == nil && s.app == nil) || (s.oldLen == 0 && s.newLen == 0) {
			continue
		}
		if !s.chunked(v.p.FitContent) {
			if s.hlState != hlIdle {
				continue
			}
			key := hlTaskKey{seg: i, side: -1}
			if s.row1 > visFirst && s.row0 < visLast {
				visible = append(visible, hlCandidate{key: key})
			} else {
				dist := 0
				if s.row1 <= visFirst {
					dist = visFirst - s.row1
				} else if s.row0 >= visLast {
					dist = s.row0 - visLast
				}
				overscan = append(overscan, hlCandidate{key: key, dist: dist})
			}
			continue
		}

		if s.oldLen > 0 && s.hlOldChunks == nil {
			s.hlOldChunks = make([]hlChunk, (s.oldLen+hlChunkLines-1)/hlChunkLines)
		}
		if s.newLen > 0 && s.hlNewChunks == nil {
			s.hlNewChunks = make([]hlChunk, (s.newLen+hlChunkLines-1)/hlChunkLines)
		}

		type seenChunk struct {
			key     hlTaskKey
			visible bool
			dist    int
		}
		var seenBuf [16]seenChunk
		seen := seenBuf[:0]
		record := func(side, line, base, length int, vis bool, dist int) {
			if line < base || line >= base+length {
				return
			}
			ci := (line - base) / hlChunkLines
			key := hlTaskKey{seg: i, side: side, chunk: ci}
			for j := range seen {
				if seen[j].key == key {
					if vis {
						seen[j].visible = true
						seen[j].dist = 0
					} else if !seen[j].visible && dist < seen[j].dist {
						seen[j].dist = dist
					}
					return
				}
			}
			seen = append(seen, seenChunk{key: key, visible: vis, dist: dist})
		}

		r0 := max(winFirst, s.row0)
		r1 := min(winLast, s.row1)
		for ri := r0; ri < r1; ri++ {
			r := v.rows[ri]
			if r.kind == rowFile || r.kind == rowSeparator {
				continue
			}
			vis := ri >= visFirst && ri < visLast
			dist := 0
			if ri < visFirst {
				dist = visFirst - ri
			} else if ri >= visLast {
				dist = ri - visLast + 1
			}
			record(int(Old), r.old, s.oldAt, s.oldLen, vis, dist)
			record(int(New), r.new, s.newAt, s.newLen, vis, dist)
		}

		for _, sc := range seen {
			neededChunks = append(neededChunks, sc.key)
			var chunks []hlChunk
			if sc.key.side == int(Old) {
				chunks = s.hlOldChunks
			} else {
				chunks = s.hlNewChunks
			}
			if chunks[sc.key.chunk].state != hlIdle {
				continue
			}
			if sc.visible {
				visible = append(visible, hlCandidate{key: sc.key})
			} else {
				overscan = append(overscan, hlCandidate{key: sc.key, dist: sc.dist})
			}
		}
	}

	total := len(visible) + len(overscan)
	if total == 0 {
		if bumpIfEmpty {
			v.hlRev.Update(func(n int) int { return n + 1 })
		}
		return
	}

	if len(overscan) > 1 {
		slices.SortFunc(overscan, func(a, b hlCandidate) int {
			if a.dist != b.dist {
				return a.dist - b.dist
			}
			if a.key.seg != b.key.seg {
				return a.key.seg - b.key.seg
			}
			if a.key.chunk != b.key.chunk {
				return a.key.chunk - b.key.chunk
			}
			return a.key.side - b.key.side
		})
	}

	job := v.ensureHighlightJob()
	tasks := make([]hlTask, 0, total)
	addTask := func(key hlTaskKey) {
		s := &v.segs[key.seg]
		taskCtx, taskCancel := context.WithCancel(job.ctx)
		if key.side < 0 {
			s.hlState = hlPending
			s.hlCancel = taskCancel
			tasks = append(tasks, hlTask{
				seg:   key.seg,
				side:  -1,
				ctx:   taskCtx,
				oldAt: s.oldAt,
				newAt: s.newAt,
				old:   stripTrailingNewlines(v.m.old[s.oldAt : s.oldAt+s.oldLen]),
				new:   stripTrailingNewlines(v.m.new[s.newAt : s.newAt+s.newLen]),
				lexer: s.lexer,
				app:   s.app,
			})
			return
		}
		cStart := key.chunk * hlChunkLines
		var cEnd, dstAt int
		var raw []string
		var stripped *[]string
		var chunks []hlChunk
		if key.side == int(Old) {
			cEnd = min(cStart+hlChunkLines, s.oldLen)
			dstAt = s.oldAt + cStart
			raw = v.m.old[s.oldAt : s.oldAt+s.oldLen]
			stripped = &s.oldStripped
			chunks = s.hlOldChunks
		} else {
			cEnd = min(cStart+hlChunkLines, s.newLen)
			dstAt = s.newAt + cStart
			raw = v.m.new[s.newAt : s.newAt+s.newLen]
			stripped = &s.newStripped
			chunks = s.hlNewChunks
		}
		chunks[key.chunk].state = hlPending
		chunks[key.chunk].cancel = taskCancel
		t := hlTask{
			seg:   key.seg,
			side:  key.side,
			chunk: key.chunk,
			ctx:   taskCtx,
			lexer: s.lexer,
			app:   s.app,
		}
		if key.side == int(Old) {
			t.oldAt = dstAt
		} else {
			t.newAt = dstAt
		}
		if s.app != nil {
			if *stripped == nil && len(raw) > 0 {
				*stripped = stripTrailingNewlines(raw)
			}
			t.lines = *stripped
			t.from = cStart
			t.to = cEnd
		} else {
			lexStart := max(cStart-hlLookBackLines, 0)
			t.lines = stripTrailingNewlines(raw[lexStart:cEnd])
			t.trim = cStart - lexStart
		}
		tasks = append(tasks, t)
	}
	for _, c := range visible {
		addTask(c.key)
	}
	for _, c := range overscan {
		addTask(c.key)
	}

	evicted := job.enqueue(tasks, func(key hlTaskKey) bool {
		if key.seg < 0 || key.seg >= len(v.segs) {
			return false
		}
		s := v.segs[key.seg]
		if s.file.Collapsed {
			return false
		}
		if key.side < 0 {
			return s.row1 > winFirst && s.row0 < winLast
		}
		return slices.Contains(neededChunks, key)
	})
	for _, key := range evicted {
		s := &v.segs[key.seg]
		if key.side < 0 {
			if s.hlState == hlPending {
				if s.hlCancel != nil {
					s.hlCancel()
					s.hlCancel = nil
				}
				s.hlState = hlIdle
			}
			continue
		}
		var chunks []hlChunk
		if key.side == int(Old) {
			chunks = s.hlOldChunks
		} else {
			chunks = s.hlNewChunks
		}
		if key.chunk >= 0 && key.chunk < len(chunks) && chunks[key.chunk].state == hlPending {
			if chunks[key.chunk].cancel != nil {
				chunks[key.chunk].cancel()
				chunks[key.chunk].cancel = nil
			}
			chunks[key.chunk].state = hlIdle
		}
	}
}

// marks is the words changed in row r's line on a side, in bytes: a
// modified row's, or a unified row's against its pair.
func (v *dv) marks(r row, isOld bool) [][2]int {
	o, n := r.old, r.new
	switch r.kind {
	case rowModified:
	case rowDeleted:
		n = r.pair
	case rowAdded:
		o = r.pair
	default:
		return nil
	}
	if o < 0 || n < 0 {
		return nil
	}
	in := v.inlineOf(o, n)
	if isOld {
		return in[0]
	}
	return in[1]
}

// inlineOf is a modified row's changed ranges, computed once.
func (v *dv) inlineOf(o, n int) [2][][2]int {
	k := [2]int{o, n}
	if r, ok := v.inl[k]; ok {
		return r
	}
	a, b := inline(v.m.old[o], v.m.new[n], v.p.Inline)
	v.inl[k] = [2][][2]int{a, b}
	return v.inl[k]
}

// windowRows is the rows made (tracked).
func (v *dv) windowRows() (int, int) {
	w := v.window.Get()
	return w[0], w[1]
}

// measureWindow is the rows in view and half a viewport each way, at
// least 8: the window slides with the view, so a scroll makes only the
// rows coming into it, a few a frame, where a window moved a page ahead
// at a time would make them all in one. Rows are kept by index, not
// reused as a table's slots are, since each kind of row has parts of its
// own. None until the view has its size, so the first rows are made once,
// wrapped at its width.
func (v *dv) measureWindow() [2]int {
	v.rev.Get()
	v.geo.Get()
	vp := v.viewport.Get()
	n := len(v.rows)
	if n == 0 || vp.Width <= 0 {
		return [2]int{}
	}
	if v.p.FitContent {
		// The scroll view around the view shows rows it cannot see, so
		// every row is made.
		return [2]int{0, n}
	}
	if vp.Height <= 0 {
		return [2]int{}
	}
	y := float32(v.scrollY.Get())
	first := v.rowAt(y)
	last := min(v.rowAt(y+float32(vp.Height))+1, n)
	reach := max((last-first)/2, 8)
	return [2]int{max(first-reach, 0), min(last+reach, n)}
}

// numberWidth is the number column's width, for three digits at least.
func (v *dv) numberWidth() float32 {
	if v.p.NoLineNumbers {
		return 0
	}
	return float32(max(len(strconv.Itoa(v.maxNum)), 3))*v.charW + v.charW*1.5 + 4
}

// gutterWidth is a side's gutter: its numbers and the indicator.
func (v *dv) gutterWidth() float32 {
	return v.numberWidth() + v.indicatorWidth()
}

// indicatorWidth is the indicator column's width.
func (v *dv) indicatorWidth() float32 {
	switch v.p.Indicators {
	case IndicatorBars:
		return barWidth + 2
	case IndicatorClassic:
		return v.charW + 4
	}
	return 0
}

// viewWidth is the view's width; halfWidth a split side's.
func (v *dv) viewWidth() float32 { return float32(v.viewport.Get().Width) }

func (v *dv) halfWidth() float32 { return float32(math.Floor(float64(v.viewWidth() / 2))) }

// sideWidth is a side's width: half the view split, all of it unified.
func (v *dv) sideWidth() float32 {
	if v.unifiedSig.Get() {
		return v.viewWidth()
	}
	return v.halfWidth()
}

// textWidth is a side's text's width, past the gutter: the widest line's
// without soft wrap, at least the room the side leaves.
func (v *dv) textWidth() float32 {
	v.rev.Get()
	room := v.sideWidth() - v.gutterWidth()
	if v.wraps {
		return room
	}
	return max(v.widest*v.charW+16, room)
}

// colsIn is the columns lines wrap at in a side w wide.
func (v *dv) colsIn(w float32) int { return max(int((w-v.gutterWidth()-16)/v.charW), 8) }

// fontMetrics is what the view lays its rows out with: the font's size, the user's text size, the line height and the font's character width at it.
type fontMetrics struct {
	scale, charW         float32
	fontSize, lineHeight core.Points
}

// fontSize is the view's font size before the user's text size (tracked).
func (v *dv) fontSize() core.Points {
	size := v.p.FontSize
	if v.p.FontSizeFunc != nil {
		size = v.p.FontSizeFunc()
	}
	if size == 0 {
		size = 13
	}
	return size
}

// lineHeight is the view's line height before the user's text size (tracked).
func (v *dv) lineHeight() core.Points {
	lh := v.p.LineHeight
	if v.p.LineHeightFunc != nil {
		lh = v.p.LineHeightFunc()
	}
	return cmp.Or(lh, 20)
}

// readMetrics is the user's text size and the font's size and character width at it (tracked).
func (v *dv) readMetrics() fontMetrics {
	scale := v.cx.Env().FontScale()
	fontSize, lh := v.fontSize(), v.lineHeight()
	font := v.font
	font.Size = fontSize
	font.Size *= core.Points(scale)
	return fontMetrics{scale: scale, charW: max(v.cx.MeasureText("0000000000", font).Width/10, 1), fontSize: fontSize, lineHeight: lh}
}

func (v *dv) setMetrics(m fontMetrics) {
	v.metrics = m
	v.font.Size = m.fontSize
	v.scale, v.charW, v.wide = m.scale, m.charW, nil
	v.lh = float32(m.lineHeight) * m.scale
	v.sepH = v.lh
	if v.p.SeparatorHeight != 0 {
		v.sepH = float32(v.p.SeparatorHeight) * m.scale
	}
}

// measureText measures text in the view's font as core lays it out, at the user's text size.
func (v *dv) measureText(text string) core.TextMetrics {
	font := v.font
	font.Size *= core.Points(v.scale)
	return v.cx.MeasureText(text, font)
}

// styleHeight is the line height a style gives a text for core to lay it out h tall.
func (v *dv) styleHeight(h float32) core.Points { return core.Points(h / v.scale) }

// followMetrics lays the rows out again as the user's text size, the font sizes or the fonts available change, keeping the first row on show.
func (v *dv) followMetrics() {
	v.cx.Effect(func() {
		m := v.readMetrics()
		v.cx.Untrack(func() {
			if m == v.metrics {
				return
			}
			y := float32(v.scrollY.GetUntracked())
			row := v.rowAt(y)
			offset := y - v.rowTop(row)
			v.setMetrics(m)
			v.fitWrap()
			v.cx.Batch(func() {
				v.rev.Update(func(n int) int { return n + 1 })
				v.relayout()
				if !v.p.FitContent {
					y = max(min(v.rowTop(row)+offset, max(v.height()-float32(v.viewport.GetUntracked().Height), 0)), 0)
					if v.nav != nil {
						v.nav.y = y
					}
					v.vs.ScrollTo(core.Point{Y: core.Points(y)}, false)
					v.scrollY.Set(core.Points(y))
				}
			})
		})
	})
}

// followWidth wraps the lines at the text's width while they wrap.
func (v *dv) followWidth() {
	if !v.p.SoftWrap && v.p.SoftWrapFunc == nil {
		return
	}
	v.cx.Effect(func() {
		v.viewport.Get()
		v.cx.Untrack(func() {
			if v.fitWrap() {
				v.relayout()
			}
		})
	})
}

// fitWrap sets the columns wrapped lines take to those a side has room for,
// once the view has a width, and says whether they changed.
func (v *dv) fitWrap() bool {
	if !v.wraps || v.viewWidth() <= 0 {
		return false
	}
	w := v.halfWidth()
	if v.unified {
		w = v.viewWidth()
	}
	cols := v.colsIn(w)
	if cols == v.wrapCols {
		return false
	}
	v.wrapCols = cols
	return true
}

// setSoftWrap wraps or unwraps the lines in place, the row at the top of the
// view staying there.
func (v *dv) setSoftWrap(on bool) {
	if on == v.wraps {
		return
	}
	y := float32(v.scrollY.GetUntracked())
	row := v.rowAt(y)
	y -= v.rowTop(row)
	lines := v.linesHeight(row)
	v.cx.Batch(func() {
		v.wraps = on
		if on {
			v.fitWrap()
			v.scrollX = 0
			for _, r := range v.hs {
				r.ScrollTo(core.Point{}, false)
			}
		} else if v.widest == 0 {
			v.measureWidest()
		}
		v.relayout()
		if v.p.FitContent {
			// The scroll view around it holds the reader's place.
			return
		}
		switch now := v.linesHeight(row); {
		case y >= lines:
			// In the annotations under the lines.
			y += now - lines
		case now != lines:
			y = float32(math.Mod(float64(y), float64(v.lh)))
		}
		y = max(min(v.rowTop(row)+y, v.height()-float32(v.viewport.GetUntracked().Height)), 0)
		if v.nav != nil {
			v.nav.y = y
		}
		v.vs.ScrollTo(core.Point{Y: core.Points(y)}, false)
		v.scrollY.Set(core.Points(y))
	})
}

// linesHeight is row i's height without its annotations.
func (v *dv) linesHeight(i int) float32 {
	if i >= v.rowGeo.n {
		return 0
	}
	return v.rowGeo.base[i]
}

// relayout places the rows again: wrapping or the annotation list changed.
func (v *dv) relayout() {
	v.geoPending = false
	v.layoutRows()
	v.geoBumpCount++
	v.geo.Update(func(n int) int { return n + 1 })
}

// scheduleGeoBump coalesces incremental annotation height updates within one
// layout pass into a single geo signal bump.
func (v *dv) scheduleGeoBump() {
	if v.geoPending {
		return
	}
	v.geoPending = true
	v.cx.Post(func() {
		if !v.geoPending {
			return
		}
		v.geoPending = false
		v.geoBumpCount++
		v.geo.Update(func(n int) int { return n + 1 })
		v.reaim()
	})
}

func (v *dv) box() core.Node {
	sides := core.Show{
		When: v.unifiedSig.Get,
		Then: func(*core.Scope) core.Node {
			v.hs = nil
			return v.side(-1)
		},
		Else: func(*core.Scope) core.Node {
			v.hs = nil
			return core.Group{v.side(int(Old)), v.side(int(New))}
		},
	}
	return core.View{
		StyleFunc: func() core.Style {
			v.rev.Get()
			v.geo.Get()
			return core.Style{Width: core.Pt(core.Points(v.viewWidth())), Height: core.Pt(core.Points(v.height())), Direction: core.Row}
		},
		Children: []core.Node{sides, v.bands(), v.actions(), v.annotationsView(), v.addControls(), v.region()},
	}
}

// barWidth is an indicator bar's width.
const barWidth = 4

// rowsOf is the rows in the window, made by piece in a column of a side.
func (v *dv) rowsOf(piece func(cx *core.Scope, i int, r row) core.Node) core.Node {
	return core.Each(func() []int {
		s, e := v.windowRows()
		out := make([]int, e-s)
		for i := range out {
			out[i] = s + i
		}
		return out
	}, func(i int) int { return i }, func(cx *core.Scope, i func() int, _ func() int) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			v.rev.Get()
			v.geo.Get()
			if i() >= len(v.rows) || v.rows[i()].kind == rowSeparator || v.rows[i()].kind == rowFile {
				return core.Group{}
			}
			return piece(cx, i(), v.rows[i()])
		})
	})
}

// place is row i's box in a column: its top and its lines' height.
func (v *dv) place(i int, r row) core.Style {
	return core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(core.Points(v.rowTop(i))),
		Height: core.Pt(core.Points(float32(v.lineCount(r)) * v.lh))}
}

// side is a side's column: its gutter beside its text, the text scrolling
// sideways on its own (side -1: unified's one column).
func (v *dv) side(side int) core.Node {
	desktop := core.Untracked(v.cx, v.cx.Env().Desktop)
	gutter := core.View{
		Class: v.p.Classes.Gutter,
		StyleFunc: func() core.Style {
			v.rev.Get()
			return merge(core.Style{Width: core.Pt(core.Points(v.gutterWidth())), FlexShrink: core.NoShrink}, v.styles().Gutter)
		},
		Children: []core.Node{v.rowsOf(func(_ *core.Scope, i int, r row) core.Node { return v.gutterPiece(i, r, side) })},
	}
	if desktop {
		// A drag over the numbers selects the lines it goes over. The touch
		// starts before its press is reported, so its start forgets the
		// press before.
		gutter.Responder = &core.Responder{
			Claims: []core.TouchClaim{
				{Capture: true, Ask: func(core.ResponderEvent) bool { v.gutterRow = 0; return false }},
				{OnMove: true, Ask: v.dragsNumbers}},
			OnMove: func(ev core.ResponderEvent) { v.dragLines(float32(ev.Position.Y)) }}
	}
	rows := core.View{
		TestID:     "diff-rows",
		Selectable: v.selectable(),
		StyleFunc: func() core.Style {
			v.geo.Get()
			return core.Style{Width: core.Pt(core.Points(v.textWidth())), Height: core.Pt(core.Points(v.height()))}
		},
		Children: []core.Node{v.rowsOf(func(cx *core.Scope, i int, r row) core.Node { return v.textPiece(cx, i, r, side) })},
	}
	if v.p.RenderRegionActions != nil {
		rows.OnTextSelection = v.textSelected
	}
	var text core.Node
	if v.p.SoftWrap && v.p.SoftWrapFunc == nil {
		text = core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: []core.Node{rows}}
	} else {
		ref := &core.Ref{}
		v.hs = append(v.hs, ref)
		text = core.Scroll{Horizontal: true, Ref: ref, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
			// Wrapped lines are as wide as the side: they scroll as the View they have with SoftWrap, not at all.
			BehaviorFunc: func() core.ScrollBehavior {
				v.geo.Get()
				return core.ScrollBehavior{NoScroll: v.wraps}
			},
			OnScroll: func(e core.ScrollEvent) { v.scrolledX(ref, float32(e.Offset.X)) }, Children: []core.Node{rows}}
	}
	return core.View{
		Class: v.p.Classes.Side,
		StyleFunc: func() core.Style {
			v.geo.Get()
			return merge(core.Style{Width: core.Pt(core.Points(v.sideWidth())), Height: core.Pt(core.Points(v.height())),
				Direction: core.Row, FontFamily: v.font.Family, FontSize: v.font.Size}, v.styles().Side)
		},
		Children: []core.Node{gutter, text},
	}
}

// scrolledX keeps the split sides scrolled sideways together: a side's
// scroll scrolls the other, a move under half a point ending the echo.
func (v *dv) scrolledX(from *core.Ref, x float32) {
	if math.Abs(float64(x-v.scrollX)) < 0.5 {
		return
	}
	v.scrollX = x
	for _, r := range v.hs {
		if r != from {
			r.ScrollTo(core.Point{X: core.Points(x)}, false)
		}
	}
}

// pieceSide is the side row r's piece in column side shows: the column's,
// or unified the row's.
func (r row) pieceSide(side int) (Side, int) {
	switch {
	case side == int(Old), side < 0 && r.kind == rowDeleted:
		return Old, r.old
	}
	return New, r.new
}

// rowSelected reports whether row r is selected in column side (tracked).
func (v *dv) rowSelected(r row, side int) bool {
	if side >= 0 {
		return v.selected(Side(side), r.lineOf(Side(side)))
	}
	return v.selected(Old, r.old) || v.selected(New, r.new)
}

// tinted is the row style of a line added or deleted.
func (v *dv) tinted(added, deleted bool) core.Style {
	st := v.styles().Line
	switch {
	case added:
		st = merge(st, v.styles().LineAdded)
	case deleted:
		st = merge(st, v.styles().LineDeleted)
	}
	return st
}

// tints are the row's changed state in column side.
func (v *dv) tints(r row, side int) (added, deleted bool) {
	isOld := side == int(Old) || side < 0 && r.kind == rowDeleted
	if _, line := r.pieceSide(side); line < 0 {
		return false, false
	}
	added = r.kind == rowAdded || r.kind == rowModified && !isOld
	deleted = r.kind == rowDeleted || r.kind == rowModified && isOld
	if side < 0 && r.kind == rowModified {
		added, deleted = false, false
	}
	return added, deleted
}

// hoverable sets the handlers that follow the pointer over row r, for the
// add control and the change it is on.
func (v *dv) hoverable(view *core.View, r row, side int) {
	if v.p.RenderAddAnnotation == nil && v.p.RenderRegionActions == nil {
		return
	}
	sd, line := r.pieceSide(side)
	if line < 0 {
		// A filler: the row's line on the other side.
		sd, line = New-sd, r.lineOf(New-sd)
	}
	view.OnMouseEnter = func(core.MouseEvent) { v.hover(sd, line) }
	view.OnMouseLeave = func(core.MouseEvent) { v.hover(sd, -1) }
}

// gutterPiece is row r's number and indicator in column side, on the
// tint of its line.
func (v *dv) gutterPiece(i int, r row, side int) core.Node {
	s, c := v.styles, &v.p.Classes
	added, deleted := v.tints(r, side)
	numClass, tint, class := c.LineNumber, "", c.Line
	switch {
	case added:
		numClass, tint, class = joinClasses(numClass, c.LineNumberAdded), c.IndicatorAdded, joinClasses(class, c.LineAdded)
	case deleted:
		numClass, tint, class = joinClasses(numClass, c.LineNumberDeleted), c.IndicatorDeleted, joinClasses(class, c.LineDeleted)
	}
	numPlace := core.Style{Width: core.Pt(core.Points(v.numberWidth())), TextAlign: core.TextAlignEnd,
		Padding: core.Edges{Right: core.Points(4 + v.charW/2)}, LineHeight: v.styleHeight(v.lh)}
	numStyle := func() core.Style {
		st := s().LineNumber
		if added {
			st = merge(st, s().LineNumberAdded)
		} else if deleted {
			st = merge(st, s().LineNumberDeleted)
		}
		return st
	}
	var number core.Node = core.Group{}
	if !v.p.NoLineNumbers {
		text := ""
		if sd, at := r.pieceSide(side); at >= 0 {
			text = strconv.Itoa(v.number(sd, at))
		}
		number = core.Text{Content: text, MaxLines: 1, Class: numClass, Style: numPlace, StyleFunc: numStyle}
	}
	children := []core.Node{number}
	switch v.p.Indicators {
	case IndicatorBars:
		st := func() core.Style {
			switch {
			case added:
				return s().IndicatorAdded
			case deleted:
				return s().IndicatorDeleted
			}
			return core.Style{}
		}
		children = []core.Node{core.View{Style: core.Style{Width: core.Pt(core.Points(v.indicatorWidth()))},
			Children: []core.Node{core.View{Class: tint, Style: core.Style{Width: core.Pt(barWidth), FlexGrow: 1}, StyleFunc: st}}}, number}
	case IndicatorClassic:
		mark := " "
		if added {
			mark = "+"
		} else if deleted {
			mark = "−"
		}
		st := func() core.Style {
			switch {
			case added:
				return s().IndicatorAdded
			case deleted:
				return s().IndicatorDeleted
			}
			return core.Style{}
		}
		children = append(children, core.Text{Content: mark, Class: tint, Style: core.Style{Width: core.Pt(core.Points(v.indicatorWidth())),
			LineHeight: v.styleHeight(v.lh)}, StyleFunc: st})
	}
	desktop := core.Untracked(v.cx, v.cx.Env().Desktop)
	sd, line := r.pieceSide(side)
	press := func(ev core.PressEvent) {
		v.gutterRow = i + 1
		v.selectLine(sd, line, ev.Modifiers.Shift)
	}
	view := core.View{
		Class:     class,
		ClassFunc: v.selectedClass(r, side),
		StyleFunc: func() core.Style {
			st := merge(v.place(i, r), core.Style{Direction: core.Row}, v.tinted(added, deleted))
			if v.rowSelected(r, side) {
				st = merge(st, s().LineSelected)
			}
			return st
		},
		NoFocus:  true,
		Children: children,
		OnPress: func(ev core.PressEvent) {
			if !desktop {
				press(ev)
			}
			if line >= 0 && v.p.OnLineNumberPress != nil {
				file, at := v.fileLine(sd, line)
				v.p.OnLineNumberPress(Line{File: file, Side: sd, Line: at})
			}
		},
	}
	if desktop {
		view.OnPressDown = press
	}
	v.hoverable(&view, r, side)
	return view
}

// textPiece is row r's text in column side: a Text per wrapped line.
func (v *dv) textPiece(cx *core.Scope, i int, r row, side int) core.Node {
	s, c := v.styles, &v.p.Classes
	sd, line := r.pieceSide(side)
	added, deleted := v.tints(r, side)
	class := c.Line
	switch {
	case line < 0:
		class = joinClasses(class, c.Filler)
	case added:
		class = joinClasses(class, c.LineAdded)
	case deleted:
		class = joinClasses(class, c.LineDeleted)
	}
	lineStyle := func() core.Style {
		if line < 0 {
			return merge(s().Line, s().Filler)
		}
		return v.tinted(added, deleted)
	}
	var texts []core.Node
	if line >= 0 {
		isOld := sd == Old
		texts = append(texts, core.Show{
			When: v.hasLineDeco.Get,
			Then: func(*core.Scope) core.Node {
				return core.Dynamic(func(*core.Scope) core.Node {
					v.hlRev.Get()
					look := v.lineDecoLook(isOld, line)
					if look.isEmpty() {
						return core.Group{}
					}
					return core.View{
						PointerEvents: core.PointerEventsNone,
						Class:         look.class,
						Style: merge(core.Style{
							Position: core.Absolute,
							Left:     core.Pt(0),
							Top:      core.Pt(0),
							Right:    core.Pt(0),
							Bottom:   core.Pt(0),
						}, look.style),
					}
				})
			},
		})
		starts := []int{0}
		if v.wraps {
			starts = v.wrapped(isOld, line)
		}
		full := len(strings.TrimSuffix(v.lineText(isOld, line), "\n"))
		for k, a := range starts {
			b := full
			if k+1 < len(starts) {
				b = starts[k+1]
			}
			text := core.Text{
				MaxLines:      1,
				ContinuesText: k > 0,
				Style: core.Style{
					WhiteSpace: core.WhiteSpaceNoWrap,
					LineHeight: v.styleHeight(v.lh),
					Height:     core.Pt(core.Points(v.lh)),
				},
				SpansFunc: func() []core.Span { return v.spans(r, isOld, line, a, b) },
			}
			if v.p.OnLinePress != nil && v.selectable() {
				// The web selects no text of a pressable view otherwise.
				text.Selectable = core.SelectableOn
			}
			texts = append(texts, v.wordBoxes(r, isOld, line, a, b, text))
		}
	}
	if line < 0 {
		texts = []core.Node{v.hatching(v.rowTop(i))}
	}
	view := core.View{
		Class:     joinClasses(class, c.Content),
		ClassFunc: v.selectedClass(r, side),
		StyleFunc: func() core.Style {
			st := merge(v.place(i, r), core.Style{Padding: core.Edges{Left: 4, Right: 8}}, lineStyle(), s().Content)
			if v.rowSelected(r, side) {
				st = merge(st, s().LineSelected)
			}
			return st
		},
		Children: texts,
	}
	v.pressableLine(cx, &view, i, r, side)
	v.hoverable(&view, r, side)
	return view
}

// hatching is a filler's lines at 45°, up to the right, every 8 points
// along a row, in Filler's Color. They run on across the rows, from
// where a row whose top is at top starts in them.
func (v *dv) hatching(top float32) core.Node {
	const every = 8
	return core.Canvas{
		Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)},
		Draw: func(d *core.Drawing, size core.Size) {
			c := v.styles().Filler.Color
			if c == 0 {
				return
			}
			w, h := float32(size.Width), float32(size.Height)
			d.SetStrokeColor(c).SetLineWidth(1).BeginPath()
			first := -float32(math.Mod(float64(top), every))
			for x := first; x < w+h; x += every {
				d.MoveTo(x, 0).LineTo(x-h, h)
			}
			d.Stroke()
		},
	}
}

// wordBoxes puts text, bytes from to to of a line, over a box behind each
// word changed in them, which runs over the tokens the word crosses and is
// as tall as the line, where a span's background is a box a token and a
// font tall.
func (v *dv) wordBoxes(r row, isOld bool, line, from, to int, text core.Text) core.Node {
	marks := v.marks(r, isOld)
	if len(marks) == 0 {
		return text
	}
	style, class := func() core.Style { return v.styles().WordAdded }, v.p.Classes.WordAdded
	if isOld {
		style, class = func() core.Style { return v.styles().WordDeleted }, v.p.Classes.WordDeleted
	}
	full := v.lineText(isOld, line)
	var children []core.Node
	mi := sort.Search(len(marks), func(i int) bool { return marks[i][1] > from })
	for ; mi < len(marks) && marks[mi][0] < to; mi++ {
		m := marks[mi]
		a, b := max(m[0], from), min(m[1], to)
		if a >= b {
			continue
		}
		left, right := v.widthOf(full[from:a]), v.widthOf(full[from:b])
		children = append(children, core.View{Class: class, StyleFunc: func() core.Style {
			return merge(style(), core.Style{Position: core.Absolute, Left: core.Pt(core.Points(left)), Width: core.Pt(core.Points(right - left)),
				Top: core.Pt(0), Bottom: core.Pt(0)})
		}})
	}
	return core.View{Style: core.Style{Height: core.Pt(core.Points(v.lh))}, Children: append(children, text)}
}

// widthOf is the width s takes in a line, tabs as four spaces: columns of
// the font, unless a character in it may be wider.
func (v *dv) widthOf(s string) float32 {
	if len(s) == utf8.RuneCountInString(s) {
		return float32(columns(s)) * v.charW
	}
	// The 0 keeps the white space that ends s.
	return v.measureText(strings.ReplaceAll(s, "\t", "    ")+"0").Width - v.charW
}

// selectedClass is LineSelected's class while row r is selected in
// column side.
func (v *dv) selectedClass(r row, side int) func() string {
	if v.p.Classes.LineSelected == "" {
		return nil
	}
	return func() string {
		if v.rowSelected(r, side) {
			return v.p.Classes.LineSelected
		}
		return ""
	}
}

// joinClasses returns a's classes then b's, which win.
func joinClasses(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " " + b
}

// lineText is a line of a side.
func (v *dv) lineText(isOld bool, line int) string {
	if isOld {
		return v.m.old[line]
	}
	return v.m.new[line]
}

// bands are the rows across the view in the window: separators of
// collapsed lines or a patch's hunk headers, and files' headers.
func (v *dv) bands() core.Node {
	return core.Each(func() []int {
		// The rows change under a window that stays.
		v.rev.Get()
		s, e := v.windowRows()
		var out []int
		for i := s; i < e && i < len(v.rows); i++ {
			if k := v.rows[i].kind; k == rowSeparator || k == rowFile {
				out = append(out, i)
			}
		}
		return out
	}, func(i int) int { return i }, func(cx *core.Scope, i func() int, _ func() int) core.Node {
		return core.Dynamic(func(cx *core.Scope) core.Node {
			v.rev.Get()
			v.geo.Get()
			v.viewport.Get()
			if i() >= len(v.rows) || v.rows[i()].kind != rowSeparator && v.rows[i()].kind != rowFile {
				return core.Group{}
			}
			return v.band(cx, i(), v.rows[i()])
		})
	})
}

// band is separator or file header row r at index i: the app's, or a
// press toggling the file or showing the gap's lines.
func (v *dv) band(cx *core.Scope, i int, r row) core.Node {
	s, c := v.styles, &v.p.Classes
	place := core.Style{Position: core.Absolute, Left: core.Pt(0), Right: core.Pt(0), Top: core.Pt(core.Points(v.rowTop(i))),
		Bottom: core.Pt(core.Points(v.height() - v.rowBottom(i))), Direction: core.Row, AlignItems: core.AlignCenter}
	if r.kind == rowFile {
		seg := v.segs[r.file]
		f := seg.file
		if v.p.RenderFileHeader != nil {
			return core.View{Class: c.FileHeader, Style: place, StyleFunc: func() core.Style { return s().FileHeader },
				Children: []core.Node{v.p.RenderFileHeader(cx, f)}}
		}
		name := f.Path
		if f.OldPath != "" && f.OldPath != f.Path {
			name = f.OldPath + " → " + f.Path
		}
		mark := "▾ "
		if f.Collapsed {
			mark = "▸ "
		}
		return core.View{Class: c.FileHeader, Style: place, StyleFunc: func() core.Style { return s().FileHeader }, Role: core.RoleButton, Label: name,
			OnPress: func(core.PressEvent) { v.toggleFile(f.Path) },
			Children: []core.Node{core.Text{MaxLines: 1, Spans: []core.Span{{Content: mark + name + "  "},
				{Content: fmt.Sprintf("+%d", f.Added), StyleFunc: func() core.Style { return core.Style{Color: s().IndicatorAdded.Color} }}, {Content: " "},
				{Content: fmt.Sprintf("−%d", f.Deleted), StyleFunc: func() core.Style { return core.Style{Color: s().IndicatorDeleted.Color} }}}}}}
	}
	if v.p.RenderSeparator != nil {
		return core.View{Class: c.Separator, Style: place, StyleFunc: func() core.Style { return s().Separator },
			Children: []core.Node{v.p.RenderSeparator(cx, Separator{Gap: r.gap, Lines: r.hidden, First: r.first, Last: r.last,
				Header: r.header})}}
	}
	label := r.header
	if label == "" {
		label = "⋯ " + locales.DiffUnchangedLines(cx, r.hidden)
	}
	gap := r.gap
	return core.View{Class: c.Separator, Style: place, StyleFunc: func() core.Style { return s().Separator }, Role: core.RoleButton, Label: label,
		OnPress: func(core.PressEvent) {
			if r.header == "" {
				v.expandGap(gap, math.MaxInt32, math.MaxInt32)
			}
		},
		Children: []core.Node{core.Text{Content: label, MaxLines: 1}}}
}

// number is line at's number on side: as in the file for a patch,
// counted in its file otherwise.
func (v *dv) number(side Side, at int) int {
	for _, s := range v.segs {
		if side == Old && at >= s.oldAt && at < s.oldAt+s.oldLen {
			if s.oldNums != nil {
				return s.oldNums[at-s.oldAt]
			}
			return at - s.oldAt + 1
		}
		if side == New && at >= s.newAt && at < s.newAt+s.newLen {
			if s.newNums != nil {
				return s.newNums[at-s.newAt]
			}
			return at - s.newAt + 1
		}
	}
	return at + 1
}

// spans is bytes from to to of a line in runs of one token and one inline
// state, tabs as four spaces, with the app's decorations layered over them.
func (v *dv) spans(r row, isOld bool, line, from, to int) []core.Span {
	v.hlRev.Get()
	palette := syntax.Palette(v.cx)
	text, toks, word := v.lineText(isOld, line), []syntax.Tok(nil), v.styles().WordDeleted
	if isOld {
		if !v.noHighlight && line < len(v.hlOld) {
			toks = v.hlOld[line]
		}
	} else {
		if !v.noHighlight && line < len(v.hlNew) {
			toks = v.hlNew[line]
		}
		word = v.styles().WordAdded
	}
	// The word's box draws these (wordBoxes).
	word.Background, word.Gradients, word.CornerRadius = 0, nil, 0
	text = strings.TrimSuffix(text, "\n")
	if pieces := v.lineDecorations(isOld, line); len(pieces) > 0 {
		return buildDecoratedSpans(text, toks, v.marks(r, isOld), pieces, v.decorations, palette, word, from, to)
	}
	return buildSpans(text, toks, v.marks(r, isOld), palette, word, from, to)
}

// buildSpans merges sorted non-overlapping syntax tokens and inline diff
// marks across [from, to) in O(log(T+M) + k) time.
func buildSpans(text string, toks []syntax.Tok, marks [][2]int, palette *[syntax.Kinds]core.Style, word core.Style, from, to int) []core.Span {
	from = max(from, 0)
	to = min(to, len(text))
	if from >= to {
		return []core.Span{{Content: ""}}
	}
	ti0 := sort.Search(len(toks), func(i int) bool { return toks[i].End > from })
	mi0 := sort.Search(len(marks), func(i int) bool { return marks[i][1] > from })
	if (ti0 >= len(toks) || toks[ti0].Start >= to) && (mi0 >= len(marks) || marks[mi0][0] >= to) {
		return []core.Span{{Content: expandTabs(text[from:to])}}
	}

	// Pass 1: count spans so []core.Span is allocated once (core.Span embeds
	// core.Style, so avoiding slice growth avoids megabytes of copies).
	count := 0
	ti, mi := ti0, mi0
	for pos := from; pos < to; {
		for ti < len(toks) && toks[ti].End <= pos {
			ti++
		}
		for mi < len(marks) && marks[mi][1] <= pos {
			mi++
		}
		next := to
		if ti < len(toks) {
			if toks[ti].Start <= pos {
				next = min(next, toks[ti].End)
			} else {
				next = min(next, toks[ti].Start)
			}
		}
		if mi < len(marks) {
			if marks[mi][0] <= pos {
				next = min(next, marks[mi][1])
			} else {
				next = min(next, marks[mi][0])
			}
		}
		count++
		pos = next
	}

	out := make([]core.Span, count)
	wordZero := word.IsZero()
	var merged [syntax.Kinds]core.Style
	var mergedOK [syntax.Kinds]bool

	ti, mi = ti0, mi0
	idx := 0
	for pos := from; pos < to; {
		for ti < len(toks) && toks[ti].End <= pos {
			ti++
		}
		for mi < len(marks) && marks[mi][1] <= pos {
			mi++
		}
		inTok := ti < len(toks) && toks[ti].Start <= pos
		inMark := mi < len(marks) && marks[mi][0] <= pos
		next := to
		if inTok {
			next = min(next, toks[ti].End)
		} else if ti < len(toks) {
			next = min(next, toks[ti].Start)
		}
		if inMark {
			next = min(next, marks[mi][1])
		} else if mi < len(marks) {
			next = min(next, marks[mi][0])
		}

		sp := &out[idx]
		sp.Content = expandTabs(text[pos:next])
		if inMark && !wordZero {
			kind := syntax.Plain
			if inTok {
				kind = toks[ti].Kind
			}
			if !mergedOK[kind] {
				merged[kind] = palette[kind].Merge(word)
				mergedOK[kind] = true
			}
			sp.Style = merged[kind]
		} else if inTok {
			// syntax.Light and syntax.Dark only populate Color, FontStyle and
			// FontWeight; writing those fields avoids copying all of core.Style.
			p := &palette[toks[ti].Kind]
			sp.Style.Color = p.Color
			sp.Style.FontStyle = p.FontStyle
			sp.Style.FontWeight = p.FontWeight
		}
		idx++
		pos = next
	}
	return out
}

func expandTabs(s string) string {
	if strings.IndexByte(s, '\t') < 0 {
		return s
	}
	return strings.ReplaceAll(s, "\t", "    ")
}

// actions are the app's actions on each change in view, at its first
// row's right.
func (v *dv) actions() core.Node {
	if v.p.RenderHunkActions == nil {
		return core.Group{}
	}
	return core.Each(func() []int {
		v.rev.Get()
		s, e := v.windowRows()
		var out []int
		for i := s; i < e && i < len(v.rows); i++ {
			r := v.rows[i]
			if r.hunk >= 0 && (i == 0 || v.rows[i-1].hunk != r.hunk) {
				out = append(out, r.hunk)
			}
		}
		return out
	}, func(h int) int { return h }, func(cx *core.Scope, h func() int, _ func() int) core.Node {
		hk := v.publicHunk(core.Untracked(cx, h))
		return core.View{
			PointerEvents: core.PointerEventsBoxNone,
			Class:         v.p.Classes.HunkActions,
			StyleFunc: func() core.Style {
				v.rev.Get()
				v.geo.Get()
				top := float32(0)
				if hi := h(); hi >= 0 && hi < len(v.hunkRow) {
					if row := v.hunkRow[hi]; row >= 0 && row < v.rowGeo.n {
						top = v.rowTop(row)
					}
				}
				return merge(core.Style{Position: core.Absolute, Left: core.Pt(0), Width: core.Pt(core.Points(v.viewWidth() - 8)),
					Top: core.Pt(core.Points(top)), Direction: core.Row, JustifyContent: core.JustifyEnd}, v.styles().HunkActions)
			},
			Children: []core.Node{v.p.RenderHunkActions(cx, hk)},
		}
	})
}

func (v *dv) publicHunk(i int) Hunk {
	h := v.m.hunks[i]
	file := 0
	for fi, s := range v.segs {
		if i >= s.hunk0 && i < s.hunk1 {
			file = fi
		}
	}
	return Hunk{Index: i, File: file, OldStart: v.number(Old, min(h.oldStart, max(len(v.m.old)-1, 0))), OldLines: h.oldEnd - h.oldStart,
		NewStart: v.number(New, min(h.newStart, max(len(v.m.new)-1, 0))), NewLines: h.newEnd - h.newStart}
}

// lineRows is a slice of n rows, every one -1.
func lineRows(buf []int, n int) []int {
	if cap(buf) < n {
		buf = make([]int, n)
	}
	buf = buf[:n]
	for i := range buf {
		buf[i] = -1
	}
	return buf
}

func (v *dv) expandGap(gap, up, down int) {
	e := v.expand[gap]
	v.expand[gap] = [2]int{min(e[0]+up, math.MaxInt32), min(e[1]+down, math.MaxInt32)}
	v.build()
}

func (v *dv) toggleFile(path string) {
	v.collapsed[path] = !v.collapsed[path]
	for i := range v.segs {
		if v.segs[i].file.Path == path {
			v.segs[i].file.Collapsed = v.collapsed[path]
			if v.collapsed[path] {
				v.cancelSegmentHighlight(i)
			}
			if v.p.OnFileToggle != nil {
				v.p.OnFileToggle(v.segs[i].file)
			}
		}
	}
	v.build()
	v.scheduleHighlight(false)
}

// nav is the change or line gone to last, while the view stays where it
// went: y is where, and reached whether the view got there.
type nav struct {
	hunk    int // -1 for a line
	line    *lineAim
	y       float32
	reached bool
}

// goTo scrolls row i to the top, as far as the rows go, going to change
// hunk (-1 for none).
func (v *dv) goTo(i, hunk int) {
	// The last jump wins.
	v.reveal = nil
	rowTop := v.rowTop(i)
	if v.p.FitContent {
		v.nav = nil
		if hunk >= 0 {
			v.nav = &nav{hunk: hunk, y: rowTop, reached: true}
		}
		v.revealRow(i)
		return
	}
	y := min(rowTop, max(v.height()-float32(v.viewport.GetUntracked().Height), 0))
	y = max(y, 0)
	v.nav = nil
	if hunk >= 0 {
		v.nav = &nav{hunk: hunk, y: y, reached: math.Abs(float64(float32(v.scrollY.GetUntracked())-y)) < 1}
	}
	v.vs.ScrollTo(core.Point{Y: core.Points(y)}, false)
	v.scrollY.Set(core.Points(y))
}

// revealRow reveals row i in the scroll views around a fitted view, which
// has none of its own, and reports the row's offset in the rows, which
// ScrollOffset and OnScroll follow.
func (v *dv) revealRow(i int) {
	if i < 0 || i >= v.rowGeo.n {
		return
	}
	top, bottom := v.rowTop(i), v.rowBottom(i)
	box := core.Bounds{Origin: core.Point{Y: core.Points(top)}, Size: core.Size{Width: 1, Height: core.Points(bottom - top)}}
	v.vs.RevealBox(box, core.RevealOptions{Vertical: core.ScrollAlignStart})
	v.scrollY.Set(core.Points(top))
}

// scrolledTo follows the view to y: a change gone to was reached, or the
// user scrolled away from it once there, or far on the way.
func (v *dv) scrolledTo(y float32) {
	n := v.nav
	if n == nil {
		return
	}
	off := math.Abs(float64(n.y - y))
	switch {
	case off < 1:
		n.reached = true
	case n.reached || off > math.Max(float64(v.viewport.GetUntracked().Height), 1):
		v.nav = nil
	}
}

// span is a change's rows: from its first row's top to its last's bottom.
type span struct {
	hunk        int
	top, bottom float32
}

// hunkSpans are the shown changes' spans, in order.
func (v *dv) hunkSpans() []span {
	var out []span
	y := 0.0
	for i, r := range v.rows {
		top := float32(y)
		y += float64(v.rowGeo.base[i]) + float64(v.rowGeo.extra[i])
		if r.hunk < 0 || r.kind == rowSeparator || r.kind == rowFile {
			continue
		}
		bottom := float32(y)
		if n := len(out); n > 0 && out[n-1].hunk == r.hunk {
			out[n-1].bottom = bottom
			continue
		}
		out = append(out, span{r.hunk, top, bottom})
	}
	return out
}

// navFrom is the change by places after the one gone to, while the view
// stays there.
func (v *dv) navFrom(spans []span, by int) int {
	if v.nav == nil || len(spans) == 0 {
		return -1
	}
	at := slices.IndexFunc(spans, func(s span) bool { return s.hunk == v.nav.hunk })
	if at < 0 {
		return -1
	}
	n := len(spans)
	return spans[((at+by)%n+n)%n].hunk
}

// currentHunk is the change gone to while the view stays there, else the
// one at the top of the view, else the first starting in view.
func (v *dv) currentHunk() int {
	spans := v.hunkSpans()
	if h := v.navFrom(spans, 0); h >= 0 {
		return h
	}
	y, height := float32(v.scrollY.GetUntracked()), float32(v.viewport.GetUntracked().Height)
	for _, s := range spans {
		if s.top <= y && y < s.bottom {
			return s.hunk
		}
	}
	for _, s := range spans {
		if s.top >= y && s.top < y+height {
			return s.hunk
		}
	}
	return -1
}

// Hunks returns the changes, in order.
func (r *Ref) Hunks() []Hunk {
	if r.v == nil {
		return nil
	}
	out := make([]Hunk, len(r.v.m.hunks))
	for i := range out {
		out[i] = r.v.publicHunk(i)
	}
	return out
}

// Stats returns the lines added and deleted and the number of changes.
func (r *Ref) Stats() Stats {
	if r.v == nil {
		return Stats{}
	}
	return r.v.stats
}

// GoToHunk scrolls change i's first row to the top, expanding a collapsed
// file first.
func (r *Ref) GoToHunk(i int) {
	v := r.v
	if v == nil || i < 0 || i >= len(v.m.hunks) {
		return
	}
	for _, s := range v.segs {
		if i >= s.hunk0 && i < s.hunk1 && s.file.Collapsed {
			v.toggleFile(s.file.Path)
		}
	}
	if i < len(v.hunkRow) && v.hunkRow[i] >= 0 {
		v.goTo(v.hunkRow[i], i)
	}
}

// NextHunk scrolls the next change to the top and returns its index,
// after the last the first; false without changes. It goes on from the
// change gone to while the view stays there, else from the top of the
// view.
func (r *Ref) NextHunk() (int, bool) { return found(r.step(1)) }

// PreviousHunk scrolls the previous change to the top and returns its
// index, before the first the last.
func (r *Ref) PreviousHunk() (int, bool) { return found(r.step(-1)) }

// CurrentHunk returns the change gone to while the view stays there,
// else the one at the top of the view or the first in view; false for
// none in view.
func (r *Ref) CurrentHunk() (int, bool) {
	if r.v == nil {
		return -1, false
	}
	return found(r.v.currentHunk())
}

func found(i int) (int, bool) { return i, i >= 0 }

// Change is the texts after a change was reverted or kept.
type Change struct{ OldValue, NewValue string }

// Line is a line number pressed: Line of Side, from 0, and with Patch the file it is in, counted as a LineRange's.
type Line struct {
	File string
	Side Side
	Line int
}

func (r *Ref) step(d int) int {
	v := r.v
	if v == nil {
		return -1
	}
	spans := v.hunkSpans()
	if len(spans) == 0 {
		return -1
	}
	next := v.navFrom(spans, d)
	if next < 0 {
		y := float32(v.scrollY.GetUntracked())
		if d > 0 {
			next = spans[0].hunk
			for _, s := range spans {
				if s.top > y+1 {
					next = s.hunk
					break
				}
			}
		} else {
			next = spans[len(spans)-1].hunk
			for _, s := range slices.Backward(spans) {
				if s.top < y-1 {
					next = s.hunk
					break
				}
			}
		}
	}
	r.GoToHunk(next)
	return next
}

// RevertHunk puts change i's old lines back into the new text and reports
// the texts.
func (r *Ref) RevertHunk(i int) {
	if v := r.v; v != nil && i >= 0 && i < len(v.m.hunks) && v.p.OnChange != nil {
		o, n := v.m.revert(v.m.hunks[i])
		v.load(o, n, "")
		v.p.OnChange(Change{OldValue: o, NewValue: n})
	}
}

// AcceptHunk makes change i's new lines the old text's and reports the
// texts.
func (r *Ref) AcceptHunk(i int) {
	if v := r.v; v != nil && i >= 0 && i < len(v.m.hunks) && v.p.OnChange != nil {
		o, n := v.m.accept(v.m.hunks[i])
		v.load(o, n, "")
		v.p.OnChange(Change{OldValue: o, NewValue: n})
	}
}

// Expand shows lines separator gap hides: every one, or lines (20 when
// 0) up or down.
func (r *Ref) Expand(gap int, how Expansion, lines int) {
	v := r.v
	if v == nil {
		return
	}
	if lines <= 0 {
		lines = 20
	}
	switch how {
	case ExpandUp:
		v.expandGap(gap, 0, lines)
	case ExpandDown:
		v.expandGap(gap, lines, 0)
	default:
		v.expandGap(gap, math.MaxInt32, math.MaxInt32)
	}
}

// ExpandAll shows every unchanged line; CollapseAll collapses them again.
func (r *Ref) ExpandAll() {
	if v := r.v; v != nil {
		for g := 0; g <= len(v.m.hunks)+len(v.segs); g++ {
			v.expand[g] = [2]int{math.MaxInt32, math.MaxInt32}
		}
		v.build()
	}
}

// CollapseAll collapses the unchanged lines again.
func (r *Ref) CollapseAll() {
	if v := r.v; v != nil {
		v.expand = map[int][2]int{}
		v.build()
	}
}

// Files returns a patch's files, in order.
func (r *Ref) Files() []File {
	if r.v == nil {
		return nil
	}
	var out []File
	for _, s := range r.v.segs {
		if s.patch {
			out = append(out, s.file)
		}
	}
	return out
}

// ToggleFile collapses the file at path, or expands it.
func (r *Ref) ToggleFile(path string) {
	if r.v != nil {
		r.v.toggleFile(path)
	}
}

// CollapseFile shows only the header of the file at path.
func (r *Ref) CollapseFile(path string) {
	if r.v != nil && !r.v.collapsed[path] {
		r.v.toggleFile(path)
	}
}

// ExpandFile shows the lines of the file at path again.
func (r *Ref) ExpandFile(path string) {
	if r.v != nil && r.v.collapsed[path] {
		r.v.toggleFile(path)
	}
}

// ScrollToFile scrolls the header of the file at path to the top.
func (r *Ref) ScrollToFile(path string) {
	if v := r.v; v != nil {
		for i, x := range v.rows {
			if x.kind == rowFile && v.segs[x.file].file.Path == path {
				v.goTo(i, -1)
				return
			}
		}
	}
}

// decorationsEqual reports whether a and b describe the same decorations,
// treating nil and empty slices as equal with zero allocations.
func decorationsEqual(a, b []Decoration) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) == 0 {
		return true
	}
	return reflect.DeepEqual(a, b)
}

// stylesMemo holds the parts' styles: styles, or what fn returns as it
// changes. Reading it is tracked, so a part's style follows.
func stylesMemo(cx *core.Scope, styles Styles, fn func() Styles) *core.Memo[*Styles] {
	return core.NewMemoFunc(cx, func() *Styles {
		if fn == nil {
			return &styles
		}
		return new(fn())
	}, nil)
}

// styles are the parts' styles, read where a part is styled.
func (v *dv) styles() *Styles { return v.looks.Get() }
