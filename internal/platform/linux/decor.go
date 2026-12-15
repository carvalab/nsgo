//go:build linux && !android

package linux

import (
	"math"
	"slices"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// GSK draws what a style needs past a rounded box: corners of their own
// radii in its rounded rectangles; continuous corners, dashes and outlines
// as paths it fills and strokes; layered and inset shadows, gradients,
// color matrices, blurs, drop shadows and masks as render nodes. It has
// no node that reads what lies behind a widget, so backdrop filters and
// blend modes draw nothing here.

// gskColorStop is GskColorStop.
type gskColorStop struct {
	offset float32
	color  gdkRGBA
}

var (
	gtkSnapshotAppendInset     func(uintptr, *gskRoundedRect, *gdkRGBA, float32, float32, float32, float32)
	gtkSnapshotAppendLinear    func(uintptr, *grapheneRect, *graphenePoint, *graphenePoint, *gskColorStop, uintptr)
	gtkSnapshotAppendRadial    func(uintptr, *grapheneRect, *graphenePoint, float32, float32, float32, float32, *gskColorStop, uintptr)
	gtkSnapshotAppendConic     func(uintptr, *grapheneRect, *graphenePoint, float32, *gskColorStop, uintptr)
	gtkSnapshotPushColorMatrix func(uintptr, unsafe.Pointer, unsafe.Pointer)
	gtkSnapshotPushMask        func(uintptr, int32)
	gtkSnapshotPushFill        func(uintptr, uintptr, int32)
	gtkSnapshotAppendFill      func(uintptr, uintptr, int32, *gdkRGBA)
	gtkSnapshotAppendStroke    func(uintptr, uintptr, uintptr, *gdkRGBA)
	gskPathBuilderNew          func() uintptr
	gskPathBuilderMoveTo       func(uintptr, float32, float32)
	gskPathBuilderLineTo       func(uintptr, float32, float32)
	gskPathBuilderCubicTo      func(uintptr, float32, float32, float32, float32, float32, float32)
	gskPathBuilderClose        func(uintptr)
	gskPathBuilderFreeToPath   func(uintptr) uintptr
	gskPathUnref               func(uintptr)
	gskStrokeNew               func(float32) uintptr
	gskStrokeSetDash           func(uintptr, *float32, uintptr)
	gskStrokeSetLineCap        func(uintptr, int32)
	gskStrokeFree              func(uintptr)
	gskTransformMatrix         func(uintptr, unsafe.Pointer) uintptr
	gskTransformRotate         func(uintptr, float32) uintptr
	gskTransformSkew           func(uintptr, float32, float32) uintptr
	gskTransformScale          func(uintptr, float32, float32) uintptr
)

const (
	maskAlpha    = 0 // GSK_MASK_MODE_ALPHA
	fillWinding  = 0 // GSK_FILL_RULE_WINDING
	fillEvenOdd  = 1
	lineCapRound = 1 // GSK_LINE_CAP_ROUND
	lineCapButt  = 0
)

func bindDecor() {
	gtk := func(fn any, name string) { purego.RegisterLibFunc(fn, gtkLib, name) }
	gtk(&gtkSnapshotAppendInset, "gtk_snapshot_append_inset_shadow")
	gtk(&gtkSnapshotAppendLinear, "gtk_snapshot_append_linear_gradient")
	gtk(&gtkSnapshotAppendRadial, "gtk_snapshot_append_radial_gradient")
	gtk(&gtkSnapshotAppendConic, "gtk_snapshot_append_conic_gradient")
	bindSyscall(&gtkSnapshotPushColorMatrix, gtkLib, "gtk_snapshot_push_color_matrix")
	bindSyscall(&gtkSnapshotPushMask, gtkLib, "gtk_snapshot_push_mask")
	bindSyscall(&gtkSnapshotPushFill, gtkLib, "gtk_snapshot_push_fill")
	gtk(&gtkSnapshotAppendFill, "gtk_snapshot_append_fill")
	gtk(&gtkSnapshotAppendStroke, "gtk_snapshot_append_stroke")
	bindSyscall(&gskPathBuilderNew, gtkLib, "gsk_path_builder_new")
	gtk(&gskPathBuilderMoveTo, "gsk_path_builder_move_to")
	gtk(&gskPathBuilderLineTo, "gsk_path_builder_line_to")
	gtk(&gskPathBuilderCubicTo, "gsk_path_builder_cubic_to")
	bindSyscall(&gskPathBuilderClose, gtkLib, "gsk_path_builder_close")
	bindSyscall(&gskPathBuilderFreeToPath, gtkLib, "gsk_path_builder_free_to_path")
	bindSyscall(&gskPathUnref, gtkLib, "gsk_path_unref")
	gtk(&gskStrokeNew, "gsk_stroke_new")
	gtk(&gskStrokeSetDash, "gsk_stroke_set_dash")
	bindSyscall(&gskStrokeSetLineCap, gtkLib, "gsk_stroke_set_line_cap")
	bindSyscall(&gskStrokeFree, gtkLib, "gsk_stroke_free")
	bindSyscall(&gskTransformMatrix, gtkLib, "gsk_transform_matrix")
	gtk(&gskTransformRotate, "gsk_transform_rotate")
	gtk(&gskTransformSkew, "gsk_transform_skew")
	gtk(&gskTransformScale, "gsk_transform_scale")
}

// aligned16 returns n float32s at a 16-byte boundary, as graphene's SIMD
// matrices and vectors are laid out.
func aligned16(n int) []float32 {
	buf := make([]float32, n+4)
	off := int((16 - uintptr(unsafe.Pointer(&buf[0]))%16) % 16 / 4)
	return buf[off : off+n]
}

// scaleSteps is how finely quantizeScale keeps a scale: 1/512 moves the
// edge of a 512-point box by under half a point.
const scaleSteps = 512.0

// quantizeScale rounds s to a multiple of 1/scaleSteps. GSK draws text under
// a scale with a font Pango makes for that exact scale, and Pango keeps every
// such font for good, in a table whose hash only tells apart whole pixel
// sizes: each new scale an animation passes through makes every later text
// draw slower, until an app that has animated for an hour drops frames.
// Rounded, an animation keeps meeting the same few scales and their glyphs.
func quantizeScale(s float64) float64 {
	return math.Round(s*scaleSteps) / scaleSteps
}

// gskMatrixTransform returns a new GskTransform of m after next. A flat
// m is GSK's own translation, rotation, skew and scale, which keep it a
// 2D transform every renderer draws, Cairo's too; only depth takes a
// matrix.
func gskMatrixTransform(next uintptr, m driver.Matrix3D) uintptr {
	if a, b, c, d, e, f, ok := m.Affine(); ok {
		t := gskTransformTranslate(next, &graphenePoint{float32(e), float32(f)})
		if a == 1 && b == 0 && c == 0 && d == 1 {
			return t
		}
		// The rotation of the first column, then what is left of the
		// columns: a skew and a scale.
		sx := math.Hypot(a, b)
		if sx == 0 {
			return gskTransformScale(t, 0, 0)
		}
		angle := math.Atan2(b, a)
		k := (a*c + b*d) / sx
		sy := (a*d - b*c) / sx
		skew := 0.0
		if sy != 0 {
			skew = math.Atan(k/sy) * 180 / math.Pi
		}
		t = gskTransformRotate(t, float32(angle*180/math.Pi))
		if skew != 0 {
			t = gskTransformSkew(t, float32(skew), 0)
		}
		return gskTransformScale(t, float32(quantizeScale(sx)), float32(quantizeScale(sy)))
	}
	// graphene multiplies row vectors, so its rows are m's columns, the
	// order m keeps them in.
	f := aligned16(16)
	for i := range f {
		f[i] = float32(m[i])
	}
	return gskTransformMatrix(next, unsafe.Pointer(&f[0]))
}

// gskPath returns a new GskPath of segments; the caller unrefs it.
func gskPath(segments []driver.Segment) uintptr {
	b := gskPathBuilderNew()
	for _, s := range segments {
		p := s.P
		switch s.Kind {
		case driver.SegmentMove:
			gskPathBuilderMoveTo(b, float32(p[0][0]), float32(p[0][1]))
		case driver.SegmentLine:
			gskPathBuilderLineTo(b, float32(p[0][0]), float32(p[0][1]))
		case driver.SegmentCubic:
			gskPathBuilderCubicTo(b, float32(p[0][0]), float32(p[0][1]), float32(p[1][0]), float32(p[1][1]),
				float32(p[2][0]), float32(p[2][1]))
		case driver.SegmentClose:
			gskPathBuilderClose(b)
		}
	}
	return gskPathBuilderFreeToPath(b)
}

// shape is a view's box: a rounded rectangle GSK draws natively, or a
// path for continuous corners.
type shape struct {
	w, h       float32
	radii      driver.Corners
	continuous bool
	rect       gskRoundedRect
	// padding is the style whose padding box pushClip clips to, nil for the box itself.
	padding *driver.ViewStyle
}

// continuousPaths caches GskPath handles for continuous rounded rectangles on
// the main thread so GSK preserves its GPU path raster cache across frames and
// widget moves.
var continuousPaths boundedPathCache

func newShape(s *driver.ViewStyle, w, h float32) shape {
	if !s.Rounded() {
		return shape{w: w, h: h, rect: gskRoundedRect{bounds: grapheneRect{0, 0, w, h}}}
	}
	radii := s.Radii(driver.Size{Width: driver.Points(w), Height: driver.Points(h)})
	return shape{w: w, h: h, radii: radii, continuous: s.ContinuousCorners,
		rect: cornersRect(0, 0, w, h, radii)}
}

// cornersRect is a rounded rectangle with fitted corners.
func cornersRect(x, y, w, h float32, c driver.Corners) gskRoundedRect {
	r := c.Array()
	var corner [4]grapheneSize
	for i := range r {
		corner[i] = grapheneSize{float32(r[i]), float32(r[i])}
	}
	return gskRoundedRect{bounds: grapheneRect{x, y, w, h}, corner: corner}
}

// cachedPath returns the box inset by d (outset when negative) as a cached
// GskPath owned by continuousPaths; callers must not unref it.
func (sh *shape) cachedPath(d float32) uintptr {
	inset := sh.radii.Inset(driver.Points(d))
	r := inset.Array()
	key := pathCacheKey{
		x: d, y: d, w: sh.w - 2*d, h: sh.h - 2*d,
		radii:      [4][2]float32{{float32(r[0]), float32(r[0])}, {float32(r[1]), float32(r[1])}, {float32(r[2]), float32(r[2])}, {float32(r[3]), float32(r[3])}},
		continuous: sh.continuous,
	}
	if p, ok := continuousPaths.get(key); ok {
		return p
	}
	dd := float64(d)
	p := gskPath(driver.RoundedRect(nil, dd, dd, float64(sh.w)-2*dd, float64(sh.h)-2*dd,
		inset, sh.continuous, false))
	continuousPaths.put(key, p, gskPathUnref)
	return p
}

// pushClip clips what follows to the box, or its padding box when padding is set, until a pop.
func (sh *shape) pushClip(snap uintptr) {
	if sh.padding != nil && sh.padding.BorderWidths() != (driver.Edges{}) {
		sh.pushClipPadding(snap, sh.padding)
		return
	}
	if !sh.continuous {
		if sh.radii == (driver.Corners{}) {
			gtkSnapshotPushClip(snap, &sh.rect.bounds)
			return
		}
		gtkSnapshotPushRoundedClip(snap, &sh.rect)
		return
	}
	pushFillClip(snap, sh.cachedPath(0), &sh.rect.bounds)
}

// pushClipPadding clips what follows to the box's padding box, inside the border of s, with its inner corners (driver.ViewStyle.ClipBox), until a pop.
func (sh *shape) pushClipPadding(snap uintptr, s *driver.ViewStyle) {
	x, y, w, h, inner := s.ClipBox(driver.Size{Width: driver.Points(sh.w), Height: driver.Points(sh.h)})
	if !sh.continuous {
		if inner == ([4][2]float64{}) {
			box := grapheneRect{float32(x), float32(y), float32(w), float32(h)}
			gtkSnapshotPushClip(snap, &box)
			return
		}
		r := gskRoundedRect{bounds: grapheneRect{float32(x), float32(y), float32(w), float32(h)}}
		for i, c := range inner {
			r.corner[i] = grapheneSize{float32(c[0]), float32(c[1])}
		}
		gtkSnapshotPushRoundedClip(snap, &r)
		return
	}
	var radii [4][2]float32
	for i, c := range inner {
		radii[i] = [2]float32{float32(c[0]), float32(c[1])}
	}
	key := pathCacheKey{x: float32(x), y: float32(y), w: float32(w), h: float32(h), radii: radii, continuous: true}
	p, ok := continuousPaths.get(key)
	if !ok {
		p = gskPath(driver.EllipticRect(nil, x, y, w, h, inner, true, false))
		continuousPaths.put(key, p, gskPathUnref)
	}
	pushFillClip(snap, p, &grapheneRect{float32(x), float32(y), float32(w), float32(h)})
}

// fill paints c inside the box.
func (sh *shape) fill(snap uintptr, c driver.Color) {
	if !sh.continuous {
		fillRounded(snap, &sh.rect, c)
		return
	}
	color := rgba(c)
	gtkSnapshotAppendFill(snap, sh.cachedPath(0), fillWinding, &color)
}

// fillRim paints c inside the box inset by d, under its border.
func (sh *shape) fillRim(snap uintptr, c driver.Color, d driver.Points) {
	color := rgba(c)
	gtkSnapshotAppendFill(snap, sh.cachedPath(float32(d)), fillWinding, &color)
}

// stroke draws a line of width in c along the box inset by inset, dashed
// as style says.
func (sh *shape) stroke(snap uintptr, inset, width driver.Points, c driver.Color, style driver.BorderStyle) {
	p := sh.cachedPath(float32(inset))
	stroke := gskStrokeNew(float32(width))
	if on, off, round, ok := style.Dashes(width); ok {
		dash := []float32{float32(on), float32(off)}
		gskStrokeSetDash(stroke, &dash[0], 2)
		if round {
			gskStrokeSetLineCap(stroke, lineCapRound)
		}
	}
	color := rgba(c)
	gtkSnapshotAppendStroke(snap, p, stroke, &color)
	gskStrokeFree(stroke)
}

// colorStops returns GSK's stops of p.
func colorStops(p *driver.GradientPaint) []gskColorStop {
	out := make([]gskColorStop, len(p.Stops))
	for i, s := range p.Stops {
		out[i] = gskColorStop{s.Offset, rgba(s.Color)}
	}
	return out
}

// appendGradient paints p over a w by h box.
func appendGradient(snap uintptr, p *driver.GradientPaint, w, h float32) {
	stops := colorStops(p)
	if len(stops) < 2 {
		return
	}
	box := grapheneRect{0, 0, w, h}
	switch p.Kind {
	case driver.GradientRadial:
		center := graphenePoint{p.CX * w, p.CY * h}
		gtkSnapshotAppendRadial(snap, &box, &center, max(p.RX*w, 1e-3), max(p.RY*h, 1e-3), 0, 1, &stops[0], uintptr(len(stops)))
	case driver.GradientConic:
		center := graphenePoint{p.CX * w, p.CY * h}
		gtkSnapshotAppendConic(snap, &box, &center, p.Angle, &stops[0], uintptr(len(stops)))
	default:
		start, end := graphenePoint{p.X0 * w, p.Y0 * h}, graphenePoint{p.X1 * w, p.Y1 * h}
		gtkSnapshotAppendLinear(snap, &box, &start, &end, &stops[0], uintptr(len(stops)))
	}
}

// pushFilters wraps what follows in the filters, the first applied
// first, and returns how many to pop.
func pushFilters(snap uintptr, filters []driver.Filter) int {
	for _, f := range slices.Backward(filters) {
		switch f.Kind {
		case driver.FilterBlur:
			// GSK's radius is twice CSS's standard deviation.
			gtkSnapshotPushBlur(snap, float64(2*f.Amount))
		case driver.FilterDropShadow:
			sh := gskShadow{rgba(f.Shadow.Color), float32(f.Shadow.Offset.X), float32(f.Shadow.Offset.Y), float32(f.Shadow.Blur)}
			gtkSnapshotPushShadow(snap, &sh, 1)
		default:
			m, _ := f.Matrix()
			// graphene multiplies row vectors: row i holds what input i
			// gives each output.
			mat, offset := aligned16(16), aligned16(4)
			for in := range 4 {
				for out := range 4 {
					mat[in*4+out] = m[out*5+in]
				}
				offset[in] = m[in*5+4]
			}
			gtkSnapshotPushColorMatrix(snap, unsafe.Pointer(&mat[0]), unsafe.Pointer(&offset[0]))
		}
	}
	return len(filters)
}

// keyframe returns the step of v's keyframe animation now, and whether
// one runs.
func (v *view) keyframe() (driver.Keyframe, bool) {
	a := v.style.Animation
	if !a.Active() || (v.win != nil && v.win.motionReduced()) {
		return driver.Keyframe{Opacity: 1, Scale: 1}, false
	}
	k, _ := a.At(time.Since(v.keyframeStart))
	return k, true
}

// drawKeyframe reports whether v's running keyframe animation is applied
// inside v's own snapshot instead of its parent's allocation, as NSH's
// draw-time extra transform is (uses_draw_extra, nsh-platform-linux
// view.rs): its keyframe is its only transform and it hosts nothing, so it
// queues just its own draw. Its parent is then not laid out each frame: a
// GTK layout of the window makes GTK request a motion event for the window
// (gtk_window_native_layout, gtk/gtkwindow.c), which the platform answers
// with an engine pass for a pointer that did not move. Hit testing is
// unchanged: it follows v's placement, keyframe included.
func (v *view) drawKeyframe() bool {
	if v.widget == 0 {
		// A view with no widget draws nowhere.
		return false
	}
	// The predicate is what keyframe() (and so placement()) applies: a style
	// naming keyframes, not reduced motion. Animation.Active() stays true
	// after a finite animation's last iteration: At then returns its last
	// frame with running false, and the matrix still applies. So a resting
	// keyframe still draws in the snapshot until a style change drops it.
	if !v.style.Animation.Active() || (v.win != nil && v.win.motionReduced()) {
		return false
	}
	if v.transition != nil {
		// A running transition's style is in the allocation's matrix.
		return false
	}
	if v.entry != 0 || v.hint != 0 || v.textView != 0 || v.buffer != 0 || v.vadj != 0 ||
		v.web != nil || v.video != nil || v.native != nil || v.shader != nil || v.gpu != nil || v.fx != nil ||
		v.fxArea != 0 || len(v.parts) > 0 {
		// Hosted GTK widgets, editors, GL areas and effects are allocated or
		// rendered from the allocation, not drawn in the snapshot.
		return false
	}
	if v.animated != nil && v.animated.Set&driver.AnimatedTransformMask != 0 {
		// An animated transform stays in the allocation, as NSH keeps it.
		return false
	}
	if l := v.layout; l != nil && l.fade != nil && l.fade.Property == driver.LayoutScale {
		// A layout animation's scale is in the allocation's matrix.
		return false
	}
	if p := v.parent; p != nil {
		if p.style.ChildPerspective > 0 || p.transition != nil && p.transition.shown.ChildPerspective > 0 {
			// The parent's perspective is in the allocation's matrix.
			return false
		}
		if p.kind == driver.KindScroll && p.zoomScale() != 1 {
			// The scroll view's zoom is in the allocation's matrix.
			return false
		}
	}
	s := &v.style
	if s.Transform != (driver.Transform{}) {
		// A style transform stays in the allocation, as NSH keeps it.
		return false
	}
	if s.ContinuousCorners {
		// A continuous-corner path is not built for a draw-time transform,
		// as NSH refuses it.
		return false
	}
	if s.ShadowColor&0xff != 0 && (s.ShadowRadius > 0 || s.ShadowOffset != driver.Point{}) {
		// An outer shadow draws outside the view's box, as NSH refuses it.
		return false
	}
	if s.Effects != nil {
		for _, b := range s.Effects.Shadows {
			if !b.Inset && b.Color&0xff != 0 {
				// An outer box shadow draws outside the view's box, as NSH
				// refuses it (view.rs uses_draw_extra).
				return false
			}
		}
	}
	if v.props.PointerEvents != driver.PointerEventsNone && (len(v.children) > 0 || v.events != 0) {
		// As NSH: with pointer events, the view's box and what it holds must
		// stay where GTK places and picks them; a box-none view's children
		// and events are hit-tested by placement, which draws here.
		return false
	}
	return true
}

// placement returns the matrix hit tests and accessibility use for v in its
// parent: its frame's place less the parent's scroll offset ox, oy, the
// parent's perspective, its keyframes, then its transform with a layout
// animation's scale.
func (v *view) placement(ox, oy float32) driver.Matrix3D {
	return v.placementFor(ox, oy, true)
}

// placedMatrix returns the matrix the platform allocates and composes v with:
// its placement without the keyframe while v draws it in its own snapshot
// (drawKeyframe), as NSH's transform() leaves out its extra transform.
func (v *view) placedMatrix(ox, oy float32) driver.Matrix3D {
	return v.placementFor(ox, oy, !v.drawKeyframe())
}

func (v *view) placementFor(ox, oy float32, keyframe bool) driver.Matrix3D {
	f := v.shownFrame()
	at := driver.Point{X: f.Origin.X - driver.Points(ox), Y: f.Origin.Y - driver.Points(oy)}
	m := driver.Translate3D(float64(at.X), float64(at.Y), 0)
	if p := v.parent; p != nil {
		if d := p.shownStyle().ChildPerspective; d > 0 {
			m = m.Mul(driver.ChildPerspective(d, p.shownFrame().Size, at))
		}
	}
	if keyframe {
		if k, ok := v.keyframe(); ok {
			m = m.Mul(k.Matrix(f.Size))
		}
	}
	vs := *v.shownStyle()
	if ls := v.layoutScale(); ls != 1 {
		sx, sy := vs.Transform.Scales()
		vs.Transform.Scale, vs.Transform.ScaleX, vs.Transform.ScaleY = 0, sx*ls, sy*ls
	}
	return m.Mul(vs.Matrix(f.Size))
}

// facingAway reports whether m turns a box's back to the viewer.
func facingAway(m driver.Matrix3D) bool {
	x0, y0 := m.Apply(0, 0)
	x1, y1 := m.Apply(1, 0)
	x2, y2 := m.Apply(0, 1)
	return (x1-x0)*(y2-y0)-(y1-y0)*(x2-x0) < 0
}

// pushFillClip clips what follows to path, whose box is bounds, until a pop.
// GSK bounds a fill node by its child, and when it diffs two frames it keeps
// only the damage inside the old node's bounds: content that grows past what
// the clip held last frame would stay unpainted on screen. A clear color node
// over the whole box keeps the fill's bounds the path's own.
func pushFillClip(snap, path uintptr, bounds *grapheneRect) {
	gtkSnapshotPushFill(snap, path, fillWinding)
	gtkSnapshotAppendColor(snap, &gdkRGBA{}, bounds)
}
