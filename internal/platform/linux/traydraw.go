//go:build linux && !android

package linux

import (
	"bytes"
	"math"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// A tray icon's view (TrayConfig.View) is a hidden surface whose tree is drawn into the StatusNotifierItem's IconPixmap, as Windows draws it into the notification icon. GTK neither allocates nor snapshots the widgets of a window it never maps, so drawTray walks the views itself, each where its frame places it, into a render node that a Cairo renderer, which needs no surface, rasterizes at every size in trayIconSizes. Hosts pick the pixmap that fits their panel. A batch, an image that loads or anything else that changes what a view draws queues the drawing again, and the item says NewIcon when its pixels changed.

// trayIconSizes are the heights, in pixels at a scale of 1, a tray's view is drawn at: the sizes StatusNotifierItem hosts' panels use. Each is multiplied by the display's scale, and the width keeps the view's aspect.
var trayIconSizes = [...]int{16, 22, 24, 32, 48}

var (
	gskCairoRendererNew          func() uintptr
	gskRendererRealizeForDisplay func(renderer, display uintptr, err *uintptr) int32
	trayRendererBind             = sync.OnceFunc(func() {
		purego.RegisterLibFunc(&gskCairoRendererNew, gtkLib, "gsk_cairo_renderer_new")
		purego.RegisterLibFunc(&gskRendererRealizeForDisplay, gtkLib, "gsk_renderer_realize_for_display")
	})
	trayGSK, trayGSKDisplay uintptr
)

// trayRenderer is the renderer tray icons are rasterized with, realized for the default display; 0 when it cannot be.
func trayRenderer() uintptr {
	display := gdkDisplayGetDefault()
	if display == 0 {
		return 0
	}
	if trayGSK != 0 && trayGSKDisplay == display {
		return trayGSK
	}
	trayRendererBind()
	r := gskCairoRendererNew()
	if r == 0 {
		return 0
	}
	var err uintptr
	if gskRendererRealizeForDisplay(r, display, &err) == 0 {
		if err != 0 {
			gErrorFree(err)
		}
		gObjectUnref(r)
		return 0
	}
	trayGSK, trayGSKDisplay = r, display
	return r
}

// queueTrayDraw has a tray icon's surface draw its icon once the main loop is idle, coalescing the changes made before then. It does nothing for other surfaces, or a nil w.
func (w *window) queueTrayDraw() {
	if w == nil || w.kind != driver.SurfaceTrayIcon || w.trayDrawPending || w.closing.Load() {
		return
	}
	w.trayDrawPending = true
	w.post(func() {
		w.trayDrawPending = false
		if !w.closing.Load() {
			w.drawTray()
		}
	})
}

// drawTray rasterizes the tree into its tray's pixmaps, and tells hosts when they changed.
func (w *window) drawTray() {
	app := w.opener
	if app == nil || app.closing.Load() || w.trayID == 0 {
		return
	}
	tr := app.trays[w.trayID]
	root := w.view(w.root)
	if tr == nil || tr.cfg.View != w.surfaceID || root == nil {
		return
	}
	size := root.shownFrame().Size
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	renderer := trayRenderer()
	if renderer == 0 {
		return
	}
	bindEffects()
	scale := float64(w.env.PixelRatio)
	if scale <= 0 {
		scale = 1
	}
	maxPH := max(1, int(math.Round(float64(trayIconSizes[len(trayIconSizes)-1])*scale)))
	snap := gtkSnapshotNew()
	w.trayWalk = true
	w.trayScale = float64(maxPH) / float64(size.Height)
	w.walkView(root, root.placedMatrix(0, 0), snap)
	w.trayWalk = false
	w.trayScale = 0
	node := gtkSnapshotFreeToNode(snap)
	if node != 0 {
		defer gskRenderNodeUnref(node)
	}
	drawn := make([]trayPixmap, 0, len(trayIconSizes))
	for _, side := range trayIconSizes {
		ph := max(1, int(math.Round(float64(side)*scale)))
		k := float64(ph) / float64(size.Height)
		pw := max(1, int(math.Round(float64(size.Width)*k)))
		pix := make([]byte, pw*ph*4)
		if node != 0 && !renderTrayPixmap(renderer, node, k, pw, ph, pix) {
			return
		}
		drawn = append(drawn, trayPixmap{w: pw, h: ph, pix: argbFromPremultipliedBGRA(pix)})
	}
	if samePixmaps(tr.drawn, drawn) {
		return
	}
	tr.drawn = drawn
	// Hosts read the pixmaps again only as these signals say; the tooltip carries the icon too.
	tr.emit(trayItemPath, trayItemInterface, "NewIcon", 0)
	tr.emit(trayItemPath, trayItemInterface, "NewToolTip", 0)
}

// renderTrayPixmap draws node, scaled by k, into pix: w by h pixels as GDK downloads them, Cairo's native-endian premultiplied ARGB32.
func renderTrayPixmap(renderer, node uintptr, k float64, w, h int, pix []byte) bool {
	snap := gtkSnapshotNew()
	gtkSnapshotScale(snap, float32(k), float32(k))
	gtkSnapshotAppendNode(snap, node)
	scaled := gtkSnapshotFreeToNode(snap)
	if scaled == 0 {
		return false
	}
	defer gskRenderNodeUnref(scaled)
	tex := gskRendererRenderTexture(renderer, scaled, &grapheneRect{0, 0, float32(w), float32(h)})
	if tex == 0 {
		return false
	}
	defer gObjectUnref(tex)
	if int(gdkTextureGetWidth(tex)) != w || int(gdkTextureGetHeight(tex)) != h {
		return false
	}
	gdkTextureDownload(tex, unsafe.Pointer(&pix[0]), uintptr(w*4))
	return true
}

// walkView draws v into snap through m, its placement in its parent.
func (w *window) walkView(v *view, m driver.Matrix3D, snap uintptr) {
	gtkSnapshotSave(snap)
	if t := gskMatrixTransform(0, m); t != 0 {
		gtkSnapshotTransform(snap, t)
		gskTransformUnref(t)
	}
	w.snapshotView(v, snap)
	gtkSnapshotRestore(snap)
}

// walkChild draws child v of parent where GTK would allocate it (place): less parent's scroll offset, and scaled by its zoom.
func (w *window) walkChild(parent, v *view, snap uintptr) {
	ox, oy := float32(math.Round(float64(parent.offset.X))), float32(math.Round(float64(parent.offset.Y)))
	m := v.placedMatrix(ox, oy)
	if parent.kind == driver.KindScroll && parent.zoomScale() != 1 {
		z := parent.zoomScale()
		m = driver.Translate3D(-float64(ox), -float64(oy), 0).
			Mul(driver.Matrix3D{z, 0, 0, 0, 0, z, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}).
			Mul(v.placedMatrix(0, 0))
	}
	w.walkView(v, m, snap)
}

// argbFromPremultipliedBGRA converts little-endian Cairo pixels, B, G, R and premultiplied A, to a StatusNotifierItem's: A, R, G and B in network order with straight alpha.
func argbFromPremultipliedBGRA(src []byte) []byte {
	out := make([]byte, len(src))
	for i := 0; i+3 < len(src); i += 4 {
		b, g, r, a := src[i], src[i+1], src[i+2], src[i+3]
		if a != 0 && a != 255 {
			r, g, b = unpremultiply(r, a), unpremultiply(g, a), unpremultiply(b, a)
		}
		out[i], out[i+1], out[i+2], out[i+3] = a, r, g, b
	}
	return out
}

func unpremultiply(c, a byte) byte {
	return byte(min((int(c)*255+int(a)/2)/int(a), 255))
}

// samePixmaps reports whether a and b hold the same pixels.
func samePixmaps(a, b []trayPixmap) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].w != b[i].w || a[i].h != b[i].h || !bytes.Equal(a[i].pix, b[i].pix) {
			return false
		}
	}
	return true
}
