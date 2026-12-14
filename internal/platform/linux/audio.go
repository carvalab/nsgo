//go:build linux && !android

package linux

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/logging"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
)

type linuxSound struct {
	owner  *window
	cancel context.CancelFunc
	pcm    []byte
}

// linuxAudio is one engine's audio service, on the GTK thread.
type linuxAudio struct {
	root    *window
	sounds  map[uint32]*linuxSound
	players map[uint32]*linuxPlayer
	mixer   *soundMixer
	timer   uint32
	// latencyReads wait for the mixer to reach PLAYING, which configures its latency.
	latencyReads []latencyRead
	// retired holds closed players' pipelines that were seeking: tearing down a flushing seek at once can block or contend with GStreamer's streaming thread, so a seeking pipeline goes once its seek finishes or times out.
	retired []retiredStream
	mono    bool
	// deviceMonitor watches GStreamer's Audio/Sink device provider for route changes.
	deviceMonitor uintptr
	monitorBus    uintptr
	monitorWatch  uint32
}

type retiredStream struct {
	stream uintptr
	bus    uintptr
	until  time.Time
}

// retiredStreamWait bounds how long a closed player's seek may hold its stream.
const retiredStreamWait = 2 * time.Second

// closePlayer closes p, keeping its pipeline until a seek under way ends.
func (a *linuxAudio) closePlayer(p *linuxPlayer) {
	if p.stream != 0 && p.seeking {
		gstElementSetState(p.stream, gstStatePaused)
		a.retired = append(a.retired, retiredStream{p.stream, p.bus, time.Now().Add(retiredStreamWait)})
		p.stream, p.bus, p.seeking, p.streamPlaying = 0, 0, false, false
		a.ensureTick()
	}
	p.close()
}

// releaseRetired frees the retired pipelines whose seek ended or whose wait ran out, reporting whether any remain.
func (a *linuxAudio) releaseRetired(now time.Time) bool {
	a.retired = slices.DeleteFunc(a.retired, func(r retiredStream) bool {
		done := !now.Before(r.until)
		if !done && r.bus != 0 {
			for {
				msg := gstBusPopFiltered(r.bus, gstMessageAny)
				if msg == 0 {
					break
				}
				kind := (*gstMessageHeader)(cPointer(msg)).kind
				gstMiniObjectUnref(msg)
				if kind == gstMessageAsyncDone || kind == gstMessageError || kind == gstMessageEOS {
					done = true
				}
			}
		}
		if !done {
			return false
		}
		freePlayerPipeline(r.stream, r.bus)
		return true
	})
	return len(a.retired) > 0
}

type latencyRead struct {
	owner *window
	id    uint32
	until time.Time
}

func (w *window) audioRoot() *window {
	for w.opener != nil {
		w = w.opener
	}
	return w
}

func (w *window) audioCommand(id uint32, req *driver.AudioRequest) {
	if w.closing.Load() || req == nil {
		return
	}
	if !loadSound() {
		switch req.Command {
		case driver.AudioLoad, driver.AudioOpen:
			w.audioReport(id, driver.AudioEvent{Phase: driver.AudioFailure, Error: driver.AudioUnavailable})
		case driver.AudioReadLatency:
			w.audioReport(id, driver.AudioEvent{Phase: driver.AudioLatency})
		case driver.AudioPlay:
			w.audioReport(id, driver.AudioEvent{Phase: driver.AudioPlaybackEnded, Playback: req.Playback})
		}
		return
	}
	root := w.audioRoot()
	if root.closing.Load() {
		return
	}
	if root.audio == nil {
		root.audio = &linuxAudio{root: root, sounds: map[uint32]*linuxSound{}, players: map[uint32]*linuxPlayer{}}
	}
	a := root.audio
	switch req.Command {
	case driver.AudioSetMono:
		a.setMono(req.Mono)
	case driver.AudioObserve:
		a.watchRoute()
	case driver.AudioLoad:
		a.load(w, id, *req)
	case driver.AudioPlay:
		a.play(id, req)
	case driver.AudioPlaybackSet, driver.AudioPlaybackStop, driver.AudioPlaybackPause, driver.AudioPlaybackResume:
		if a.mixer != nil {
			a.mixer.control(id, req)
		}
	case driver.AudioReadLatency:
		a.readLatency(w, id)
	case driver.AudioStop:
		if a.mixer != nil {
			a.mixer.sweep(time.Now(), id)
		}
	case driver.AudioUnload:
		a.unload(id)
	case driver.AudioOpen:
		a.players[id] = &linuxPlayer{owner: w, audio: a, id: id, source: req.Source, interval: req.ProgressInterval,
			volume: req.Volume, loop: req.Loop, loopStart: req.LoopStart, position: req.Position, pendingSeek: req.Position > 0}
		warnAudioRate(req.Rate)
	case driver.AudioClose:
		if p := a.players[id]; p != nil {
			delete(a.players, id)
			a.closePlayer(p)
		}
	default:
		if p := a.players[id]; p != nil {
			p.command(req)
			a.ensureTick()
		}
	}
}

func (w *window) audioReport(id uint32, r driver.AudioEvent) {
	w.engine.Dispatch(driver.Event{Kind: driver.EventAudio, Count: id, Data: &r})
}

func (a *linuxAudio) load(w *window, id uint32, req driver.AudioRequest) {
	ctx, cancel := context.WithCancel(context.Background())
	sound := &linuxSound{owner: w, cancel: cancel}
	a.sounds[id] = sound
	go func() {
		defer cancel()
		b, code, message := readSoundBytes(ctx, req.Source, req.MaxBytes)
		var pcm []byte
		var cut, large bool
		if code == "" {
			pcm, cut, large, message = decodeSound(ctx, b, req.MaxDuration, cmp.Or(req.MaxDecodedBytes, driver.MaxDecodedBytes))
			switch {
			case large:
				code, message = driver.AudioQuotaExceeded, "the sound exceeds its decoded size limit"
			case message != "":
				code = driver.AudioDecode
			}
		}
		if ctx.Err() != nil {
			return
		}
		w.post(func() {
			if a.sounds[id] != sound {
				return
			}
			sound.cancel = nil
			if code != "" {
				delete(a.sounds, id)
				w.audioReport(id, driver.AudioEvent{Phase: driver.AudioFailure, Error: code, Message: message})
				return
			}
			if !cut {
				sound.pcm = pcm
			}
			w.audioReport(id, driver.AudioEvent{Phase: driver.AudioLoaded, Duration: soundDuration(pcm),
				Bytes: int64(len(pcm)), Cut: cut})
		})
	}()
}

func readSoundBytes(owner context.Context, src driver.ImageSource, maxBytes int64) ([]byte, string, string) {
	ctx, cancel := context.WithCancel(owner)
	defer cancel()
	var large atomic.Bool
	progress := func(loaded, total int64) {
		if loaded > maxBytes || total > maxBytes {
			large.Store(true)
			cancel()
		}
	}
	data, err := soundSourceBytes(ctx, src, maxBytes, progress)
	if large.Load() || int64(len(data)) > maxBytes {
		return nil, driver.AudioQuotaExceeded, fmt.Sprintf("the sound exceeds its limit of %d encoded bytes", maxBytes)
	}
	if err != nil {
		code := driver.AudioNotSupported
		if remoteAudio(src.URI) {
			code = driver.AudioNetwork
		}
		return nil, code, err.Error()
	}
	return data, "", ""
}

func soundSourceBytes(ctx context.Context, src driver.ImageSource, limit int64, progress imageload.Progress) ([]byte, error) {
	if len(src.Data) != 0 || remoteAudio(src.URI) || strings.HasPrefix(src.URI, "data:") {
		return imageload.Load(ctx, src, progress)
	}
	if strings.ContainsRune(src.URI, 0) {
		return nil, errors.New("the audio source contains a NUL")
	}
	file := videoFile(src.URI)
	path := filePath(file)
	gObjectUnref(file)
	if path == "" {
		return nil, errors.New("the audio source has no local file")
	}
	in, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	return io.ReadAll(io.LimitReader(in, limit+1))
}

func remoteAudio(uri string) bool {
	scheme, _, ok := strings.Cut(uri, "://")
	return ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https"))
}

func (a *linuxAudio) setMono(on bool) {
	if a.mono == on {
		return
	}
	a.mono = on
	if a.mixer != nil {
		a.mixer.setMono(on)
	}
	for _, p := range a.players {
		p.setMono(on)
	}
}

func (a *linuxAudio) openMixer() *soundMixer {
	if a.mixer == nil {
		a.mixer = newSoundMixer(a.playbackEnded)
		if a.mixer != nil && a.mono {
			a.mixer.setMono(true)
		}
	}
	return a.mixer
}

func (a *linuxAudio) play(id uint32, req *driver.AudioRequest) {
	sound := a.sounds[id]
	if sound == nil || len(sound.pcm) == 0 {
		a.playbackEnded(id, req.Playback)
		return
	}
	a.checkOutput()
	if mixer := a.openMixer(); mixer != nil {
		mixer.play(soundPlayback{id: id, playback: req.Playback, pcm: sound.pcm, volume: req.Volume, rate: req.Rate, pan: req.Pan, startAt: req.StartAt, loop: req.Loop,
			limit: req.MaxPlaybacks, restricted: req.Restricted})
		a.ensureTick()
	} else {
		a.playbackEnded(id, req.Playback)
	}
}

func (a *linuxAudio) playbackEnded(sound, playback uint32) {
	if playback != 0 {
		a.root.audioReport(sound, driver.AudioEvent{Phase: driver.AudioPlaybackEnded, Playback: playback})
	}
}

// readLatency answers with the output pipeline's latency once it plays. A read opens the output as a play does.
func (a *linuxAudio) readLatency(w *window, id uint32) {
	a.checkOutput()
	if a.openMixer() == nil {
		w.audioReport(id, driver.AudioEvent{Phase: driver.AudioLatency})
		return
	}
	now := time.Now()
	a.latencyReads = append(a.latencyReads, latencyRead{owner: w, id: id, until: now.Add(time.Second)})
	a.answerLatency(now)
	a.ensureTick()
}

// answerLatency answers the reads the mixer can answer: all of them once it plays, the late ones unknown, and all of them unknown without a mixer.
func (a *linuxAudio) answerLatency(now time.Time) {
	if len(a.latencyReads) == 0 {
		return
	}
	var latency time.Duration
	playing := a.mixer != nil && a.mixer.playing()
	if playing {
		latency = a.mixer.latency()
	}
	a.latencyReads = slices.DeleteFunc(a.latencyReads, func(r latencyRead) bool {
		if playing || a.mixer == nil || now.After(r.until) {
			r.owner.audioReport(r.id, driver.AudioEvent{Phase: driver.AudioLatency, Latency: latency})
			return true
		}
		return false
	})
}

func (a *linuxAudio) checkOutput() {
	if a.mixer != nil {
		if message := a.mixer.checkOutput(); message != "" {
			logging.Errorf("nsgo: sound output: %v", message)
			a.mixer.close()
			a.mixer = nil
		}
	}
}

func (a *linuxAudio) unload(id uint32) {
	if sound := a.sounds[id]; sound != nil {
		delete(a.sounds, id)
		if sound.cancel != nil {
			sound.cancel()
		}
	}
	if a.mixer != nil {
		a.mixer.sweep(time.Now(), id)
	}
}

var (
	audioTickOnce  sync.Once
	audioTickCB    uintptr
	audioRouteOnce sync.Once
	audioRouteCB   uintptr
)

func audioRouteCallback() uintptr {
	audioRouteOnce.Do(func() { audioRouteCB = purego.NewCallback(audioRouteBusMessage) })
	return audioRouteCB
}

func audioRouteBusMessage(_, msg, handle uintptr) int32 {
	root := windowOf(handle)
	if root == nil || root.closing.Load() || root.audio == nil || msg == 0 {
		return 0
	}
	kind := (*gstMessageHeader)(cPointer(msg)).kind
	switch kind {
	case gstMessageDeviceAdded, gstMessageDeviceChanged:
		root.audioReport(0, driver.AudioEvent{Phase: driver.AudioRouteChanged, RouteChange: driver.AudioRouteNewDevice})
	case gstMessageDeviceRemoved:
		root.audioReport(0, driver.AudioEvent{Phase: driver.AudioRouteChanged, RouteChange: driver.AudioRouteDeviceUnavailable})
	}
	return 1
}

func (a *linuxAudio) watchRoute() {
	if a.deviceMonitor != 0 || gstDeviceMonitorNew == nil {
		return
	}
	mon := gstDeviceMonitorNew()
	if mon == 0 {
		return
	}
	gstDeviceMonitorAddFilter(mon, cstr("Audio/Sink"), 0)
	bus := gstDeviceMonitorGetBus(mon)
	if bus == 0 {
		gstObjectUnref(mon)
		return
	}
	watch := gstBusAddWatch(bus, audioRouteCallback(), a.root.handle)
	if gstDeviceMonitorStart(mon) == 0 {
		if watch != 0 {
			gSourceRemove(watch)
		}
		gstObjectUnref(bus)
		gstObjectUnref(mon)
		return
	}
	a.deviceMonitor, a.monitorBus, a.monitorWatch = mon, bus, watch
}

func (a *linuxAudio) stopRouteWatch() {
	if a.monitorWatch != 0 {
		gSourceRemove(a.monitorWatch)
		a.monitorWatch = 0
	}
	if a.deviceMonitor != 0 {
		gstDeviceMonitorStop(a.deviceMonitor)
		gstObjectUnref(a.deviceMonitor)
		a.deviceMonitor = 0
	}
	if a.monitorBus != 0 {
		gstObjectUnref(a.monitorBus)
		a.monitorBus = 0
	}
}

func audioTickCallback() uintptr {
	audioTickOnce.Do(func() { audioTickCB = purego.NewCallback(audioTick) })
	return audioTickCB
}

func (a *linuxAudio) ensureTick() {
	if a.timer == 0 {
		a.timer = gTimeoutAdd(16, audioTickCallback(), a.root.handle)
	}
}

func audioTick(handle uintptr) int32 {
	root := windowOf(handle)
	if root == nil || root.closing.Load() || root.audio == nil {
		return 0
	}
	a := root.audio
	now := time.Now()
	a.checkOutput()
	if a.mixer != nil {
		a.mixer.sweep(now, 0)
		a.mixer.startPending()
		a.answerLatency(now)
		a.mixer.feed(now)
	}
	a.answerLatency(now)
	// The mixer stays open between plays, as NSH's does: its silent input keeps the pipeline live, so a play only adds a voice, and closing it here would run on the GTK thread. The tick stops once nothing is queued for the mixer.
	busy := a.mixer != nil && (len(a.mixer.voices) > 0 || len(a.mixer.pending) > 0 || len(a.mixer.tracks) > 0 || len(a.latencyReads) > 0)
	active := a.releaseRetired(now) || busy
	for _, p := range a.players {
		if p.tick(now) {
			active = true
		}
	}
	if active {
		return 1
	}
	a.timer = 0
	return 0
}

func (w *window) closeAudio() {
	root := w.audioRoot()
	a := root.audio
	if a == nil {
		return
	}
	for id, sound := range a.sounds {
		if w == root || sound.owner == w {
			a.unload(id)
		}
	}
	for id, p := range a.players {
		if w == root || p.owner == w {
			delete(a.players, id)
			a.closePlayer(p)
		}
	}
	a.latencyReads = slices.DeleteFunc(a.latencyReads, func(r latencyRead) bool { return w == root || r.owner == w })
	if w == root {
		// The tick stops with the window, so the seeks end here: GtkMediaFile learns of them through the main context.
		for deadline := time.Now().Add(retiredStreamWait); a.releaseRetired(time.Now()) && time.Now().Before(deadline); {
			gMainContextIteration(0, 0)
			time.Sleep(time.Millisecond)
		}
		for _, r := range a.retired {
			freePlayerPipeline(r.stream, r.bus)
		}
		a.retired = nil
		a.stopRouteWatch()
		if a.timer != 0 {
			gSourceRemove(a.timer)
		}
		if a.mixer != nil {
			a.mixer.close()
		}
		root.audio = nil
	}
}
