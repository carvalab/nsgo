//go:build linux && !android

package linux

import (
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/logging"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
	"github.com/nsgo-dev/nsgo/internal/platform/videoalpha"
	"github.com/nsgo-dev/nsgo/internal/platform/videoplay"
)

// video is a video view's player: a GtkMediaStream shown by a GtkPicture, or by a GtkVideo with GTK's playback controls when Controls is set, hosted as web views are. The stream is the backend's own NsgoMediaStream over GstPlay when GstPlay and scaletempo load, which applies Rate at the current position for seekable sources; otherwise it is GTK's GtkMediaFile, which plays at 1× (warned once) and reports RateChangeable false. A looping stream starts over without ending, so EventEnd comes only for videos that do not repeat. A stream GStreamer cannot play reports EventError, with a hint when a plug-in is missing, and never EventLoad. A file that declares alpha keeps it, as GTK composites the picture over what is behind it, where GStreamer decodes it (VP8 and VP9 with alpha, with the codecalpha plug-in), and reports EventError where it cannot rather than show the picture opaque.
type video struct {
	hosted
	stream uintptr // GtkMediaStream, 0 without a source
	player *gstVideo
	config driver.VideoConfig
	made   bool
	// What the stream reported so far.
	loaded, failed, buffering   bool
	firstFrameReady, firstFrame bool
	// playing was asked for, applied again once the stream is prepared.
	playing  bool
	playback videoplay.State
	// timer reports EventProgress; timerData finds the view.
	timer     uint32
	timerData uintptr
	// loadTimer fails a stream that stalls before prerolling; loadTimerData finds the view.
	loadTimer     uint32
	loadTimerData uintptr
	controls      bool // the widget is a GtkVideo
	alpha         bool // source declares an alpha channel
}

// videoPrerollTimeout is how long a Linux video waits without preroll progress
// before reporting a load error through EventError. Tests may override it.
var videoPrerollTimeout = 30 * time.Second

const videoPrerollTimeoutMessage = "video timed out waiting to preroll"

// rateWarned is the warning, once, that Rate does not apply.
var rateWarned sync.Once

// configureVideo applies a video's configuration, opening its source
// again when that changed.
func (w *window) configureVideo(v *view, c *driver.VideoConfig) {
	if v.video == nil {
		v.video = &video{}
		w.keyframeChanged(v)
	}
	vd := v.video
	old, first := vd.config, !vd.made
	vd.config, vd.made = *c, true
	reopened := first || c.Source != old.Source || c.Headers != old.Headers
	if reopened {
		w.openVideo(v)
	}
	if reopened || c.Controls != old.Controls {
		w.showVideo(v)
	}
	if vd.player == nil && c.Rate != 1 && vd.stream != 0 {
		rateWarned.Do(func() { logging.Warnf("nsgo: Video Rate is not supported on Linux: it plays at 1×") })
	}
	if s := vd.stream; s != 0 {
		gtkMediaStreamSetMuted(s, boolInt(c.Muted))
		gtkMediaStreamSetVolume(s, float64(min(max(c.Volume, 0), 1)))
		gtkMediaStreamSetLoop(s, boolInt(c.Repeat))
		if vd.playback.Configure(reopened || c.Paused != old.Paused) {
			vd.playing = !c.Paused
			if vd.playing && vd.playback.Completed {
				vd.playback.Completed = false
				vd.applyRate()
				gtkMediaStreamSeek(s, 0)
			}
			vd.playback.Applied(vd.playing && !vd.failed)
			gtkMediaStreamSetPlaying(s, boolInt(vd.playing && !vd.failed))
			w.videoBuffer(v, vd.playing && !vd.loaded && !vd.failed)
		}
		vd.applyRate()
	}
	if vd.child != 0 {
		if vd.controls {
			gtkVideoSetLoop(vd.child, boolInt(c.Repeat))
		} else {
			gtkPictureSetContentFit(vd.child, contentFit(c.ResizeMode))
		}
	}
	if reopened || c.ProgressInterval != old.ProgressInterval {
		w.observeVideo(v)
	}
}

func (vd *video) applyRate() {
	p := vd.player
	if p == nil || p.play == 0 || vd.playback.Completed || p.rate == vd.config.Rate || gtkMediaStreamIsSeekable(vd.stream) == 0 {
		return
	}
	p.rate = vd.config.Rate
	videoGST.rate(p.play, float64(p.rate))
}

// contentFit is GTK's fit for a resize mode.
func contentFit(m driver.ResizeMode) int32 {
	switch m {
	case driver.Cover:
		return gtkContentFitCover
	case driver.Stretch:
		return gtkContentFitFill
	// GtkPicture has no natural-size fit: Center shrinks too.
	case driver.Center, driver.ScaleDown:
		return gtkContentFitScaleDown
	}
	return gtkContentFitContain
}

// videoFile resolves a media source to a GFile: "asset:" paths in the app's
// resources, URIs and file paths. Returns 0 for an invalid or escaping asset path.
func videoFile(source string) uintptr {
	if driver.HasSchemePrefix(source, "asset") {
		path, err := driver.ResolveAssetPath(imageload.ResourceRoot, source)
		if err != nil {
			return 0
		}
		return gFileNewForPath(cstr(path))
	}
	if strings.HasPrefix(source, "file:") || strings.Contains(source, "://") {
		return gFileNewForURI(cstr(source))
	}
	return gFileNewForPath(cstr(source))
}

// openVideo opens v's source, or nothing.
func (w *window) openVideo(v *view) {
	vd := v.video
	w.closeStream(v)
	vd.loaded, vd.failed, vd.buffering, vd.playing, vd.alpha = false, false, false, false, false
	vd.firstFrameReady, vd.firstFrame = false, false
	vd.playback = videoplay.State{}
	source := vd.config.Source
	if source == "" {
		return
	}
	alpha := videoalpha.Source(source, imageload.ResourceRoot)
	if msg := alphaRefused(alpha); msg != "" {
		vd.failed = true
		logging.Errorf("nsgo: video %s: %s", source, msg)
		w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: source + ": " + msg, Index: driver.VideoErrorAlphaUnsupported})
		return
	}
	file := videoFile(source)
	if file == 0 {
		vd.failed = true
		w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: source + ": cannot resolve the video's location"})
		return
	}
	defer gObjectUnref(file)
	vd.alpha = alpha != videoalpha.None
	w.report(v, driver.Event{Kind: driver.EventLoadStart, ID: v.id})
	var headers *driver.VideoHeaders
	if videoHTTPSource(source) {
		headers = vd.config.Headers
	}
	vd.player = openGSTVideo(w, v, file, headers)
	if vd.player != nil {
		vd.stream = vd.player.stream
	} else if headers.Len() > 0 {
		vd.failed = true
		w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: "Video.Headers requires GstPlay and the GStreamer scaletempo filter on Linux."})
		return
	} else if gtkMediaUsesGST() && gstLacks("playbin3") {
		// GTK's GStreamer backend builds a GstPlay as it creates the stream, which aborts the process through g_error without playbin3.
		const msg = "GStreamer has no playbin3 element to play videos with"
		vd.failed = true
		logging.Errorf("nsgo: video %s: %s", source, msg)
		w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: source + ": " + msg, Index: driver.VideoErrorNoPlayer})
		return
	} else {
		vd.stream = gtkMediaFileNewForFile(file)
	}
	w.connect(v, vd.stream, "notify::prepared", cbVideoPrepared)
	// The picture's size is known with the first frame, which may come
	// after it is prepared.
	w.connect(v, vd.stream, "invalidate-size", cbVideoSize)
	w.connect(v, vd.stream, "invalidate-contents", cbVideoContents)
	w.connect(v, vd.stream, "notify::playing", cbVideoPlaying)
	w.connect(v, vd.stream, "notify::ended", cbVideoEnded)
	w.connect(v, vd.stream, "notify::error", cbVideoError)
	w.startLoadTimeout(v)
}

// closeStream stops and drops v's stream.
func (w *window) closeStream(v *view) {
	vd := v.video
	w.stopProgress(vd)
	w.stopLoadTimeout(vd)
	if vd.stream == 0 {
		return
	}
	h := &vd.hosted
	kept := h.signals[:0]
	for _, s := range h.signals {
		if s.instance == vd.stream {
			gSignalHandlerDisconnect(s.instance, s.id)
		} else {
			kept = append(kept, s)
		}
	}
	h.signals = kept
	delete(w.natives, vd.stream)
	gtkMediaStreamSetPlaying(vd.stream, 0)
	if vd.player != nil {
		vd.player.close()
		vd.player = nil
	} else {
		gtkMediaFileClear(vd.stream)
	}
	if vd.child != 0 {
		w.setStreamOf(vd.child, vd.controls, 0)
	}
	gObjectUnref(vd.stream)
	vd.stream = 0
}

// showVideo shows the stream with GTK's controls or without.
func (w *window) showVideo(v *view) {
	vd := v.video
	controls := vd.config.Controls
	var child uintptr
	if controls {
		child = gtkVideoNew()
		if vd.alpha {
			bindLook()
			addLookCSS()
			gtkWidgetAddCSSClass(child, cstr("nsgo-video"))
		}
		// The app drives playback (Paused), not the widget.
		gtkVideoSetAutoplay(child, 0)
	} else {
		child = gtkPictureNew()
		gtkPictureSetCanShrink(child, 1)
	}
	w.setStreamOf(child, controls, vd.stream)
	w.host(v, &vd.hosted, child, controls)
	vd.controls = controls
}

func (w *window) setStreamOf(child uintptr, controls bool, stream uintptr) {
	if controls {
		gtkVideoSetMediaStream(child, stream)
	} else {
		gtkPictureSetPaintable(child, stream)
	}
}

// observeVideo reports EventProgress every ProgressInterval while the
// video plays.
func (w *window) observeVideo(v *view) {
	vd := v.video
	w.stopProgress(vd)
	if vd.stream == 0 {
		return
	}
	vd.timerData = registerVideo(w, v)
	vd.timer = gTimeoutAdd(uint32(max(vd.config.ProgressInterval, 16*time.Millisecond).Milliseconds()),
		cbVideoProgress, vd.timerData)
}

func (w *window) stopProgress(vd *video) {
	if vd.timer != 0 {
		gSourceRemove(vd.timer)
		vd.timer = 0
	}
	if vd.timerData != 0 {
		videoTimers.Delete(vd.timerData)
		vd.timerData = 0
	}
}

// startLoadTimeout arms or resets the preroll stall timer for a loading video.
func (w *window) startLoadTimeout(v *view) {
	vd := v.video
	if w.closing.Load() || v.deleted || v.dying || vd == nil || vd.stream == 0 || vd.loaded || vd.failed {
		return
	}
	w.stopLoadTimeout(vd)
	d := videoPrerollTimeout
	if d <= 0 {
		return
	}
	ms := uint32(max(d.Milliseconds(), 1))
	vd.loadTimerData = registerVideo(w, v)
	vd.loadTimer = gTimeoutAdd(ms, cbVideoLoadTimeout, vd.loadTimerData)
}

func (w *window) stopLoadTimeout(vd *video) {
	if vd.loadTimer != 0 {
		gSourceRemove(vd.loadTimer)
		vd.loadTimer = 0
	}
	if vd.loadTimerData != 0 {
		videoTimers.Delete(vd.loadTimerData)
		vd.loadTimerData = 0
	}
}

// seek moves the video to t if its stream can seek.
func (vd *video) seek(t time.Duration) {
	if vd.stream != 0 && gtkMediaStreamIsSeekable(vd.stream) != 0 {
		t = max(t, 0)
		replay := vd.playback.Completed && t < micros(gtkMediaStreamGetDuration(vd.stream))
		if replay {
			vd.playback.Completed, vd.playing = false, !vd.config.Paused
			vd.applyRate()
		}
		gtkMediaStreamSeek(vd.stream, t.Microseconds())
		if replay {
			vd.playback.Applied(vd.playing)
			gtkMediaStreamSetPlaying(vd.stream, boolInt(vd.playing))
		}
	}
}

// closeVideo stops v's video and lets its widget go.
func (w *window) closeVideo(v *view) {
	vd := v.video
	w.stopProgress(vd)
	w.stopLoadTimeout(vd)
	w.closeStream(v)
	w.unhost(v, &vd.hosted)
	v.video = nil
	w.keyframeChanged(v)
}

// videoBuffer reports whether the video waits for data when that changed.
func (w *window) videoBuffer(v *view, on bool) {
	if v.video.buffering == on {
		return
	}
	v.video.buffering = on
	w.report(v, driver.Event{Kind: driver.EventBuffer, ID: v.id, Buffering: on})
}

// videoLoaded reports the load once the stream is prepared and its size
// is known.
func (w *window) videoLoaded(v *view) {
	vd := v.video
	s := vd.stream
	// A stream that failed (GStreamer prepares one with no streams when it
	// has no plug-in for them) never loads.
	if vd.loaded || vd.failed || gtkMediaStreamIsPrepared(s) == 0 {
		return
	}
	hasVideo := gtkMediaStreamHasVideo(s) != 0
	if !hasVideo && gtkMediaStreamHasAudio(s) == 0 {
		return
	}
	width, height := gdkPaintableGetIntrinsicWidth(s), gdkPaintableGetIntrinsicHeight(s)
	if hasVideo && width <= 0 {
		return
	}
	vd.loaded = true
	w.stopLoadTimeout(vd)
	vd.applyRate()
	// Playing asked for before the pipeline was ready.
	if vd.playing && gtkMediaStreamGetPlaying(s) == 0 {
		gtkMediaStreamSetPlaying(s, 1)
	}
	w.videoBuffer(v, false)
	w.report(v, driver.Event{Kind: driver.EventLoad, ID: v.id, Duration: micros(gtkMediaStreamGetDuration(s)),
		Size:           driver.Size{Width: driver.Points(width), Height: driver.Points(height)},
		RateChangeable: vd.player != nil && gtkMediaStreamIsSeekable(s) != 0})
	w.emitVideoFirstFrame(v)
}

// videoFrameReady records that the stream's paintable has its first video
// frame ready to draw and emits EventFirstFrame once EventLoad has fired.
func (w *window) videoFrameReady(v *view) {
	vd := v.video
	s := vd.stream
	if vd.failed || vd.firstFrame || s == 0 {
		return
	}
	if gdkPaintableGetIntrinsicWidth(s) <= 0 || gdkPaintableGetIntrinsicHeight(s) <= 0 {
		return
	}
	vd.firstFrameReady = true
	w.emitVideoFirstFrame(v)
}

func (w *window) emitVideoFirstFrame(v *view) {
	vd := v.video
	if !vd.loaded || vd.failed || !vd.firstFrameReady || vd.firstFrame || vd.stream == 0 || gtkMediaStreamHasVideo(vd.stream) == 0 {
		return
	}
	vd.firstFrame = true
	w.report(v, driver.Event{Kind: driver.EventFirstFrame, ID: v.id})
}

// micros turns GTK's microseconds into a duration.
func micros(us int64) time.Duration { return time.Duration(us) * time.Microsecond }

// videoOf returns the live video stream p belongs to.
func videoOf(data, p uintptr) (*window, *view) {
	w, v := nativeOf(data, p)
	if v == nil || v.video == nil || v.video.stream != p {
		return nil, nil
	}
	return w, v
}

func videoPreparedCallback(stream, pspec uintptr, data uintptr) {
	if w, v := videoOf(data, stream); v != nil {
		w.videoLoaded(v)
	}
}

func videoPlayingCallback(stream, pspec, data uintptr) {
	w, v := videoOf(data, stream)
	if v == nil || v.video.failed {
		return
	}
	vd := v.video
	if gtkMediaStreamGetEnded(stream) != 0 {
		vd.playback.Ended(false, micros(gtkMediaStreamGetTimestamp(stream)))
		vd.playing = false
		return
	}
	vd.playing = gtkMediaStreamGetPlaying(stream) != 0
	if ev, ok := vd.playback.Changed(vd.playing, vd.config.Paused, driver.VideoPauseControls); ok {
		ev.ID = v.id
		w.report(v, ev)
	}
}

func videoEndedCallback(stream, pspec uintptr, data uintptr) {
	w, v := videoOf(data, stream)
	if v == nil {
		return
	}
	if gtkMediaStreamGetEnded(stream) == 0 {
		// The stream left its end: a seek, or GtkVideo's controls playing it again, which a later configuration must not stop.
		v.video.playback.Completed = false
		return
	}
	v.video.playback.Ended(false, micros(gtkMediaStreamGetTimestamp(stream)))
	v.video.playing = false
	w.report(v, driver.Event{Kind: driver.EventEnd, ID: v.id})
}

func videoErrorCallback(stream, pspec uintptr, data uintptr) {
	w, v := videoOf(data, stream)
	if v == nil {
		return
	}
	vd := v.video
	e := gtkMediaStreamGetError(stream)
	if e == 0 || vd.failed {
		return
	}
	w.failVideo(v, mediaError(goString((*gError)(cPointer(e)).message)))
}

func (w *window) failVideo(v *view, msg string) {
	vd := v.video
	if vd == nil || vd.failed {
		return
	}
	w.stopLoadTimeout(vd)
	vd.failed = true
	// Nothing plays: no progress, and the app hears it stopped.
	if vd.stream != 0 {
		gtkMediaStreamSetPlaying(vd.stream, 0)
	}
	logging.Errorf("nsgo: video %s: %s", vd.config.Source, msg)
	w.videoBuffer(v, false)
	w.report(v, driver.Event{Kind: driver.EventError, ID: v.id, Text: msg})
}

func (w *window) failVideoLoadTimeout(v *view) {
	vd := v.video
	if vd == nil || vd.loaded || vd.failed || vd.stream == 0 {
		return
	}
	if vd.player != nil {
		// Retire the stalled GstPlay pipeline off the GTK thread while keeping
		// vd.player non-nil so closeStream treats vd.stream as NsgoMediaStream.
		vd.player.close()
	}
	// Mark failed before setting GTK's stream error or clearing GtkMediaFile
	// so GTK's notify::playing cannot report a spurious controls pause.
	w.failVideo(v, videoPrerollTimeoutMessage)
	if vd.player != nil {
		if videoGST.gtkError != nil && videoGST.newError != nil && videoGST.ioErrorQuark != nil && gtkMediaStreamGetError(vd.stream) == 0 {
			const ioErrorTimedOut = 24 // G_IO_ERROR_TIMED_OUT
			videoGST.gtkError(vd.stream, videoGST.newError(videoGST.ioErrorQuark(), ioErrorTimedOut, cstr(videoPrerollTimeoutMessage)))
		}
	} else {
		gtkMediaFileClear(vd.stream)
	}
}

func videoLoadTimeoutCallback(data uintptr) int32 {
	t, ok := videoTimers.LoadAndDelete(data)
	if !ok {
		return 0 // G_SOURCE_REMOVE
	}
	w, v := t.(videoTimer).w, t.(videoTimer).v
	if w.closing.Load() || v.deleted || v.dying || v.video == nil {
		return 0
	}
	vd := v.video
	if vd.loadTimerData != data {
		return 0
	}
	// Returning 0 removes this GLib source; clear its ID before failing.
	vd.loadTimer = 0
	vd.loadTimerData = 0
	w.failVideoLoadTimeout(v)
	return 0 // G_SOURCE_REMOVE
}

func videoSizeCallback(stream uintptr, data uintptr) {
	if w, v := videoOf(data, stream); v != nil {
		w.videoLoaded(v)
	}
}

func videoContentsCallback(stream uintptr, data uintptr) {
	if w, v := videoOf(data, stream); v != nil {
		w.videoFrameReady(v)
	}
}

// videoTimers find a progress timer's view by its data.
var (
	videoTimers sync.Map // uintptr -> videoTimer
	nextTimer   uintptr
)

type videoTimer struct {
	w *window
	v *view
}

func registerVideo(w *window, v *view) uintptr {
	nextTimer++
	videoTimers.Store(nextTimer, videoTimer{w, v})
	return nextTimer
}

func videoProgressCallback(data uintptr) int32 {
	t, ok := videoTimers.Load(data)
	if !ok {
		return 0 // G_SOURCE_REMOVE
	}
	w, v := t.(videoTimer).w, t.(videoTimer).v
	if w.closing.Load() || v.deleted || v.video == nil {
		return 0
	}
	if s := v.video.stream; s != 0 && gtkMediaStreamGetPlaying(s) != 0 && gtkMediaStreamIsPrepared(s) != 0 {
		position := micros(gtkMediaStreamGetTimestamp(s))
		if p := v.video.player; p != nil && p.play != 0 {
			if nanos := videoGST.position(p.play); nanos != ^uint64(0) {
				position = time.Duration(nanos)
			}
		}
		w.report(v, driver.Event{Kind: driver.EventProgress, ID: v.id,
			Time: position, Duration: micros(gtkMediaStreamGetDuration(s))})
	}
	return 1 // G_SOURCE_CONTINUE
}

// alphaRefused says why a video whose file declares alpha c cannot keep it, or "" when it can or declares none: GStreamer's codecalpha plug-in (gst-plugins-bad) decodes VP8 and VP9 with alpha, and nothing decodes HEVC's alpha layer. Played without it, the picture would show opaque.
func alphaRefused(c videoalpha.Codec) string {
	var decoder string
	switch c {
	case videoalpha.None:
		return ""
	case videoalpha.VP8:
		decoder = "vp8alphadecodebin"
	case videoalpha.VP9:
		decoder = "vp9alphadecodebin"
	default:
		return "GStreamer cannot decode the alpha channel of " + c.String() + "; use VP9 with alpha in WebM on Linux."
	}
	if gstFeature(decoder) {
		return ""
	}
	return c.String() + " needs GStreamer's codecalpha plug-in (" + decoder + ", in gst-plugins-bad) to keep its alpha channel."
}

// mediaError is what GStreamer's error says, for apps: its first line
// without the element path (GstPlay puts the debug details on further
// lines), and a hint when a plug-in is missing.
func mediaError(message string) string {
	line, _, _ := strings.Cut(message, "\n")
	line = strings.TrimSpace(line)
	if rest, ok := strings.CutPrefix(line, "Error from element "); ok {
		line = rest
		if _, m, ok := strings.Cut(rest, ": "); ok {
			line = m
		}
	}
	if strings.Contains(message, "missing a plug-in") || strings.Contains(message, "No suitable plugins") {
		return line + " No installed GStreamer plug-in can play this format" +
			" (H.264 / AAC need gst-libav or gst-plugins-ugly / -bad)."
	}
	return line
}
