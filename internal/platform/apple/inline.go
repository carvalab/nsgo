//go:build darwin

package apple

import (
	"slices"
	"structs"
	"sync"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Run delegates size inline attachments. NSGo draws span backgrounds and decorations from the positioned CoreText lines.

var (
	ctRunDelegateCreate             func(callbacks *runDelegateCallbacks, refCon uintptr) uintptr
	ctFontGetXHeight                func(uintptr) float64
	ctFontGetUnderlineThick         func(uintptr) float64
	ctFontGetUnderlinePos           func(uintptr) float64
	ctFontGetGlyphsForCharacters    func(font uintptr, chars, glyphs *uint16, count int) bool
	ctFontGetBoundingRectsForGlyphs func(font uintptr, orientation uint32, glyphs *uint16, rects *CGRect, count int) CGRect
	cgContextSetLineDash            func(ctx uintptr, phase float64, lengths *float64, count uintptr)

	attrRunDelegate uintptr
)

func loadInline(ct, cg uintptr) {
	reg := purego.RegisterLibFunc
	reg(&ctRunDelegateCreate, ct, "CTRunDelegateCreate")
	reg(&ctFontGetXHeight, ct, "CTFontGetXHeight")
	reg(&ctFontGetUnderlineThick, ct, "CTFontGetUnderlineThickness")
	reg(&ctFontGetUnderlinePos, ct, "CTFontGetUnderlinePosition")
	reg(&ctFontGetGlyphsForCharacters, ct, "CTFontGetGlyphsForCharacters")
	reg(&ctFontGetBoundingRectsForGlyphs, ct, "CTFontGetBoundingRectsForGlyphs")
	reg(&cgContextSetLineDash, cg, "CGContextSetLineDash")
	attrRunDelegate = constant(ct, "kCTRunDelegateAttributeName")
	delegateCallbacks = runDelegateCallbacks{
		version:    1, // kCTRunDelegateVersion1
		dealloc:    purego.NewCallback(func(ref uintptr) { extents.Delete(ref) }),
		getAscent:  purego.NewCallback(func(ref uintptr) cgFloat { return cgFloat{V: extentOf(ref).above} }),
		getDescent: purego.NewCallback(func(ref uintptr) cgFloat { return cgFloat{V: extentOf(ref).below} }),
		getWidth:   purego.NewCallback(func(ref uintptr) cgFloat { return cgFloat{V: extentOf(ref).width} }),
	}
}

// runDelegateCallbacks is CTRunDelegateCallbacks. It lives in a global, so
// the collector never moves it.
type runDelegateCallbacks struct {
	_                                        structs.HostLayout
	version                                  int
	dealloc, getAscent, getDescent, getWidth uintptr
}

var delegateCallbacks runDelegateCallbacks

// cgFloat returns a CGFloat from a callback: purego returns floats from
// callbacks only inside structs, which the ABI returns in a float
// register.
type cgFloat struct {
	_ structs.HostLayout
	V float64
}

// extents holds each run delegate's metrics by its refCon, until
// CoreText deallocates the delegate.
var (
	extents    sync.Map // uintptr → extent
	nextExtent uintptr
	extentMu   sync.Mutex
)

type extent struct{ above, below, width float64 }

func extentOf(ref uintptr) extent {
	e, _ := extents.Load(ref)
	x, _ := e.(extent)
	return x
}

// runDelegate returns a new CTRunDelegate of e. The caller releases it.
func runDelegate(e extent) uintptr {
	extentMu.Lock()
	nextExtent++
	ref := nextExtent
	extentMu.Unlock()
	extents.Store(ref, e)
	return ctRunDelegateCreate(&delegateCallbacks, ref)
}

// fontExtent returns the metrics an attachment is placed against in st's
// font.
func fontExtent(st driver.TextStyle) driver.FontExtent {
	f := Font(st.Font)
	defer Release(f)
	return driver.FontExtent{
		Ascent:  driver.Points(ctFontGetAscent(f)),
		Descent: driver.Points(ctFontGetDescent(f)),
		XHeight: driver.Points(ctFontGetXHeight(f)),
	}
}

// decoration is a span background, strikethrough or underline over a UTF-16 range.
type decoration struct {
	start, end int
	color      driver.Color
	strike     bool
	style      driver.TextDecorationStyle
	background driver.TextBackground
	// ascent and descent bound a background; offset is a strike's height
	// above the baseline and thickness its width.
	ascent, descent, offset, thickness float64
	// underline marks an underline; place() takes its offset and thickness
	// from the fonts of the line's runs, with textStyle's offset and thickness.
	underline bool
	textStyle driver.TextStyle
}

// latinDescenders caches, by CTFont, how far the ink of g j p q y in that
// font reaches below the baseline. The cache retains each font so its
// address cannot be reused while the entry lives.
var latinDescenders struct {
	sync.Mutex
	byFont map[uintptr]float64
}

// latinDescender returns how far the ink of g j p q y in font reaches below
// the baseline, 0 when the font has none of them, as a color emoji font.
func latinDescender(font uintptr) float64 {
	if font == 0 {
		return 0
	}
	latinDescenders.Lock()
	if d, ok := latinDescenders.byFont[font]; ok {
		latinDescenders.Unlock()
		return d
	}
	latinDescenders.Unlock()
	d := measureLatinDescender(font)
	latinDescenders.Lock()
	defer latinDescenders.Unlock()
	if latinDescenders.byFont == nil {
		latinDescenders.byFont = make(map[uintptr]float64, 16)
	}
	if kept, ok := latinDescenders.byFont[font]; ok {
		return kept
	}
	if len(latinDescenders.byFont) >= 256 {
		for f := range latinDescenders.byFont {
			Release(f)
		}
		clear(latinDescenders.byFont)
	}
	Retain(font)
	latinDescenders.byFont[font] = d
	return d
}

// measureLatinDescender measures the ink of g j p q y in font from its glyph
// bounding rects, in font space (y up), a character the font lacks mapping to
// glyph 0 whose rect is skipped.
func measureLatinDescender(font uintptr) float64 {
	chars := [5]uint16{'g', 'j', 'p', 'q', 'y'}
	var glyphs [5]uint16
	var rects [5]CGRect
	ctFontGetGlyphsForCharacters(font, &chars[0], &glyphs[0], len(chars))
	// kCTFontOrientationHorizontal is 1.
	ctFontGetBoundingRectsForGlyphs(font, 1, &glyphs[0], &rects[0], len(glyphs))
	deepest := 0.0
	for i, g := range glyphs {
		if g != 0 {
			deepest = max(deepest, -rects[i].Origin.Y)
		}
	}
	return deepest
}

// underlineRunSpan is one run's part of an underline over [start, end),
// global UTF-16 offsets, with the top edge below the baseline and thickness
// joinUnderlines gives it, and whether it takes the default underline.
type underlineRunSpan struct {
	start, end     int
	top, thickness float64
	defaultPos     bool
}

// underlineRuns returns the runs of line crossing underline decoration d over
// global UTF-16 range [a, b), with the line's run string ranges starting at
// base: each run measures its own font's underline, then joinUnderlines gives
// neighboring default runs one line.
func underlineRuns(line uintptr, a, b, base int, d decoration) []underlineRunSpan {
	st := d.textStyle
	_, explicitOffset := st.UnderlineOffset.Points()
	defaultPos := !explicitOffset && st.DecorationThickness <= 0
	runs := ctLineGetGlyphRuns(line)
	var spans []underlineRunSpan
	var joined []underlineRun
	for k := range cfArrayGetCount(runs) {
		run := cfArrayGetValueAtIndex(runs, k)
		sr := ctRunGetStringRange(run)
		start, end := sr.Location+base, sr.Location+sr.Length+base
		if end <= a || start >= b {
			continue
		}
		start, end = max(start, a), min(end, b)
		font := cfDictionaryGetValue(ctRunGetAttributes(run), attrFont)
		if font == 0 {
			continue
		}
		t := max(ctFontGetUnderlineThick(font), 1)
		if st.DecorationThickness > 0 {
			t = float64(st.DecorationThickness)
		}
		top := st.UnderlineTop(-ctFontGetUnderlinePos(font)-t/2, t, latinDescender(font))
		spans = append(spans, underlineRunSpan{start: start, end: end, defaultPos: defaultPos})
		joined = append(joined, underlineRun{top: top, thickness: t, style: int(st.DecorationStyle), defaultPos: defaultPos})
	}
	tops, thicknesses := joinUnderlines(joined)
	for i := range spans {
		spans[i].top, spans[i].thickness = tops[i], thicknesses[i]
	}
	return spans
}

// decorations lists what t's spans draw besides glyphs, in UTF-16
// offsets.
func decorations(t *driver.AttributedText, toUTF16 []int) []decoration {
	type run struct {
		start, end int
		style      driver.TextStyle
		background driver.TextBackground
	}

	var runs []run
	at := 0
	for _, sp := range t.Spans {
		start, end := min(max(sp.Start, at), len(t.Text)), min(max(sp.End, at), len(t.Text))
		if start > at {
			runs = append(runs, run{at, start, t.Style, driver.TextBackground{}})
		}
		if !sp.Hidden && end > start {
			runs = append(runs, run{start, end, sp.Style, sp.Background})
		}
		at = max(at, end)
	}
	if at < len(t.Text) {
		runs = append(runs, run{at, len(t.Text), t.Style, driver.TextBackground{}})
	}
	var out []decoration
	for _, r := range runs {
		start, end := min(max(r.start, 0), len(t.Text)), min(max(r.end, 0), len(t.Text))
		strike := r.style.Decoration&driver.TextDecorationLineThrough != 0
		under := r.style.Decoration&driver.TextDecorationUnderline != 0
		if end <= start || (!strike && !under && r.background.Color == 0) {
			continue
		}
		f := Font(r.style.Font)
		d := decoration{start: toUTF16[start], end: toUTF16[end],
			ascent: ctFontGetAscent(f), descent: ctFontGetDescent(f)}
		if r.background.Color != 0 {
			bg := d
			bg.ascent += float64(r.style.BaselineShift)
			bg.descent -= float64(r.style.BaselineShift)
			bg.background = r.background
			out = append(out, bg)
		}
		lineColor := r.style.Color
		if r.style.DecorationColor != 0 {
			lineColor = r.style.DecorationColor
		}
		d.strike, d.color, d.style = true, lineColor, r.style.DecorationStyle
		d.thickness = max(ctFontGetUnderlineThick(f), 1)
		if t := r.style.DecorationThickness; t > 0 {
			d.thickness = float64(t)
		}
		if strike {
			d.offset = ctFontGetXHeight(f)/2 + float64(r.style.BaselineShift)
			out = append(out, d)
		}
		if under {
			d.underline = true
			d.textStyle = r.style
			top := r.style.UnderlineTop(-ctFontGetUnderlinePos(f)-d.thickness/2, d.thickness, latinDescender(f))
			d.offset = float64(r.style.BaselineShift) - top - d.thickness/2
			out = append(out, d)
		}
		Release(f)
	}
	return out
}

// box is a decoration placed in a text's box: from its top left.
type box struct {
	rect   CGRect
	color  driver.Color
	radius float64
	style  driver.TextDecorationStyle
}

// place puts l's decorations on its lines, and its attachments.
func (l *Layout) place(decos []decoration, atts []driver.TextAttachment, fonts []driver.FontExtent, toUTF16 []int) {
	lines, baselines, bases := l.placed()
	for _, d := range decos {
		for i, line := range lines {
			r := ctLineGetStringRange(line)
			from, to := r.Location+bases[i], r.Location+r.Length+bases[i]
			a, b := max(d.start, from), min(d.end, to)
			// Hanging spaces and breaks at a line's end are not painted.
			for b > a && l.blankAt(b-1) {
				b--
			}
			if a >= b {
				continue
			}
			o := baselines[i]
			runSpans := []underlineRunSpan(nil)
			if d.underline {
				runSpans = underlineRuns(line, a, b, bases[i], d)
			}
			offset, thickness := d.offset, d.thickness
			if len(runSpans) > 0 {
				top, thick := runSpans[0].top, runSpans[0].thickness
				for _, rs := range runSpans[1:] {
					top, thick = max(top, rs.top), max(thick, rs.thickness)
				}
				offset, thickness = float64(d.textStyle.BaselineShift)-top-thick/2, thick
			}
			if len(runSpans) > 0 && !runSpans[0].defaultPos {
				// A run with an explicit offset or thickness keeps its own;
				// touching pieces at one place still make one line, so dashes run on.
				type piece struct{ left, right, top, thickness float64 }
				var pieces []piece
				for _, rs := range runSpans {
					var segs [][2]float64
					if line == l.truncated && l.ellipsized {
						segs = truncatedLineSegments(line, rs.start-bases[i], rs.end-bases[i])
					} else {
						x0 := ctLineOffsetForIndex(line, rs.start-bases[i], nil)
						x1 := ctLineOffsetForIndex(line, rs.end-bases[i], nil)
						if x1 < x0 {
							x0, x1 = x1, x0
						}
						if x1 > x0 {
							segs = [][2]float64{{x0, x1}}
						}
					}
					for _, seg := range segs {
						left, right := o.X+seg[0], o.X+seg[1]
						if line == l.truncated && l.clip > 0 {
							left, right = max(left, 0), min(right, l.clip)
						}
						if right > left {
							pieces = append(pieces, piece{left, right, rs.top, rs.thickness})
						}
					}
				}
				driver.DecorationStrokes(pieces,
					func(p piece) ([2]float64, float64, float64) { return [2]float64{p.top, p.thickness}, p.left, p.right },
					func(run []piece, left, right float64) {
						l.over = append(l.over, box{rect: Rect(left, o.Y-float64(d.textStyle.BaselineShift)+run[0].top, right-left, run[0].thickness),
							color: d.color, style: d.style})
					})
				continue
			}
			var segs [][2]float64
			if line == l.truncated && l.ellipsized {
				segs = truncatedLineSegments(line, a-bases[i], b-bases[i])
			} else {
				x0 := ctLineOffsetForIndex(line, a-bases[i], nil)
				x1 := ctLineOffsetForIndex(line, b-bases[i], nil)
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				if x1 > x0 {
					segs = [][2]float64{{x0, x1}}
				}
			}
			for _, seg := range segs {
				left, right := o.X+seg[0], o.X+seg[1]
				if line == l.truncated && l.clip > 0 {
					left, right = max(left, 0), min(right, l.clip)
				}
				w := right - left
				if w <= 0 {
					continue
				}
				if d.strike {
					l.over = append(l.over, box{rect: Rect(left, o.Y-offset-thickness/2, w, thickness),
						color: d.color, style: d.style})
					continue
				}
				bg := d.background
				top, bottom := bg.VerticalBounds(driver.Points(d.ascent + d.descent))
				if h := float64(bottom - top); h > 0 {
					l.under = append(l.under, box{rect: Rect(left, o.Y-d.ascent+float64(top), w, h),
						color: bg.Color, radius: max(0, min(float64(bg.Radius), h/2))})
				}
			}
		}
	}
	l.attachments = make([]attachmentBox, len(atts))
	for k, at := range atts {
		idx := toUTF16[at.Offset]
		for i, line := range lines {
			r := ctLineGetStringRange(line)
			if idx < r.Location+bases[i] || idx >= r.Location+r.Length+bases[i] {
				continue
			}
			var x float64
			if line == l.truncated && l.ellipsized {
				segs := truncatedLineSegments(line, idx-bases[i], idx-bases[i]+1)
				if len(segs) == 0 {
					break // behind the ellipsis
				}
				x = segs[0][0]
			} else {
				var asc, desc, lead float64
				width := ctLineGetTypographicBounds(line, &asc, &desc, &lead)
				x = ctLineOffsetForIndex(line, idx-bases[i], nil)
				if x+float64(at.Size.Width) > width+0.5 {
					break // behind the ellipsis
				}
			}
			o := baselines[i]
			top := o.Y - float64(at.Ascent(fonts[k]))
			l.attachments[k] = attachmentBox{driver.Bounds{
				Origin: driver.Point{X: driver.Points(o.X + x), Y: driver.Points(top)}, Size: at.Size}, true}
			break
		}
	}
}

// truncatedLineSegments returns sorted, merged horizontal intervals [x0, x1] in
// line-local coordinates for the visible glyphs of [start, end) in a line built
// by CTLineCreateTruncatedLine, skipping the ellipsis token and omitted text.
func truncatedLineSegments(line uintptr, start, end int) [][2]float64 {
	if start >= end {
		return nil
	}
	runs := ctLineGetGlyphRuns(line)
	var segs [][2]float64
	for k := range cfArrayGetCount(runs) {
		run := cfArrayGetValueAtIndex(runs, k)
		if cfDictionaryGetValue(ctRunGetAttributes(run), attrTruncToken) != 0 {
			continue
		}
		sr := ctRunGetStringRange(run)
		runStart, runEnd := sr.Location, sr.Location+sr.Length
		if runEnd <= start || runStart >= end {
			continue
		}
		n := ctRunGetGlyphCount(run)
		if n == 0 {
			continue
		}
		indices := make([]int, n)
		positions := make([]CGPoint, n)
		advances := make([]CGSize, n)
		ctRunGetStringIndices(run, cfRange{}, &indices[0])
		ctRunGetPositions(run, cfRange{}, &positions[0])
		ctRunGetAdvances(run, cfRange{}, &advances[0])
		starts := slices.Clone(indices)
		slices.Sort(starts)
		starts = slices.Compact(starts)
		for g := range n {
			idx := indices[g]
			pos, _ := slices.BinarySearch(starts, idx)
			gEnd := runEnd
			if pos+1 < len(starts) {
				gEnd = starts[pos+1]
			}
			if idx >= end || gEnd <= start {
				continue
			}
			w := advances[g].Width
			if w <= 0 {
				continue
			}
			segs = append(segs, [2]float64{positions[g].X, positions[g].X + w})
		}
	}
	if len(segs) <= 1 {
		return segs
	}
	slices.SortFunc(segs, func(a, b [2]float64) int {
		switch {
		case a[0] < b[0]:
			return -1
		case a[0] > b[0]:
			return 1
		}
		return 0
	})
	merged := segs[:1]
	for _, s := range segs[1:] {
		last := &merged[len(merged)-1]
		if s[0] <= last[1]+0.5 {
			last[1] = max(last[1], s[1])
		} else {
			merged = append(merged, s)
		}
	}
	return merged
}

type attachmentBox struct {
	box   driver.Bounds
	shown bool
}

// blankAt reports whether UTF-16 offset i is a space or a line break.
func (l *Layout) blankAt(i int) bool {
	if i < 0 || i >= l.utf16Units() {
		return false
	}
	c := l.text[l.byteAt(i)]
	return c == ' ' || c == '\n' || c == '\r' || c == '\t'
}

// Attachment implements core.AttachmentLayout.
func (l *Layout) Attachment(i int) (driver.Bounds, bool) {
	if l == nil || i < 0 || i >= len(l.attachments) {
		return driver.Bounds{}, false
	}
	return l.attachments[i].box, l.attachments[i].shown
}

// DrawBackgrounds fills the backgrounds of l's spans in box of a flipped
// context, behind the selection and the glyphs.
func (l *Layout) DrawBackgrounds(ctx uintptr, at CGRect) {
	if l == nil || ctx == 0 {
		return
	}
	fillBoxes(ctx, l.under, at)
}

// drawLines draws decoration lines, each in its box's style: a solid box
// is the line, and the others are drawn along its middle.
func drawLines(ctx uintptr, lines []box, at CGRect) {
	for _, b := range lines {
		r := b.rect
		r.Origin.X += at.Origin.X
		r.Origin.Y += at.Origin.Y
		t := r.Size.Height
		x0, x1, y := r.Origin.X, r.Origin.X+r.Size.Width, r.Origin.Y+t/2
		color := CGColor(b.color)
		cgContextSaveGState(ctx)
		cgContextSetFillColor(ctx, color)
		cgContextSetStrokeColor(ctx, color)
		cgContextSetLineWidth(ctx, t)
		switch b.style {
		case driver.DecorationDouble:
			cgContextAddRect(ctx, Rect(x0, y-1.5*t, x1-x0, t))
			cgContextAddRect(ctx, Rect(x0, y+0.5*t, x1-x0, t))
			cgContextFillPath(ctx)
		case driver.DecorationDotted, driver.DecorationDashed:
			dash := [2]float64{t, t}
			if b.style == driver.DecorationDashed {
				dash[0], dash[1] = driver.DecorationDashes(x1-x0, t)
			}
			cgContextSetLineDash(ctx, 0, &dash[0], 2)
			cgContextMoveToPoint(ctx, x0, y)
			cgContextAddLineToPoint(ctx, x1, y)
			cgContextStrokePath(ctx)
		case driver.DecorationWavy:
			amp, step := max(t, 1), 2*max(t, 1)
			cgContextMoveToPoint(ctx, x0, y)
			up := true
			for x := x0; x < x1; x += step {
				dy := amp
				if up {
					dy = -amp
				}
				cgContextAddQuadCurve(ctx, x+step/2, y+2*dy, min(x+step, x1), y)
				up = !up
			}
			cgContextStrokePath(ctx)
		default:
			cgContextAddRect(ctx, r)
			cgContextFillPath(ctx)
		}
		cgContextRestoreGState(ctx)
		Release(color)
	}
}

func fillBoxes(ctx uintptr, boxes []box, at CGRect) {
	for _, b := range boxes {
		r := b.rect
		r.Origin.X += at.Origin.X
		r.Origin.Y += at.Origin.Y
		color := CGColor(b.color)
		cgContextSaveGState(ctx)
		cgContextSetFillColor(ctx, color)
		if b.radius > 0 {
			path := cgPathCreateWithRoundedRect(r, b.radius, b.radius, 0)
			cgContextAddPath(ctx, path)
			Release(path)
		} else {
			cgContextAddRect(ctx, r)
		}
		cgContextFillPath(ctx)
		cgContextRestoreGState(ctx)
		Release(color)
	}
}
