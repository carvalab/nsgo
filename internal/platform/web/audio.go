//go:build js && wasm

package web

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// webAudio owns one engine's decoded sounds, voices and streamed players. The browser decodes sounds on its audio threads. An offline context can decode before a gesture and never opens the output.
type webAudio struct {
	doc                     js.Value
	dispatch                func(driver.Event)
	activated, mono         bool
	output, master, decoder js.Value
	sounds                  map[uint32]*webSound
	voices                  []*webSoundVoice
	players                 map[uint32]*webAudioPlayer
	// clock anchors the output context's currentTime to the Go clock for scheduled starts; clockWatch updates it on clockTimer while starts wait on a pending anchor.
	clock      driver.AudioClock
	clockWatch js.Func
	clockTimer js.Value
	// outputStateChange observes AudioContext statechange for "interrupted" transitions.
	outputStateChange js.Func
	deviceChange      js.Func
	outputDevice      string
	interrupted       bool
}

type webSound struct {
	buffer js.Value
	cancel context.CancelFunc
}

type webSoundVoice struct {
	sound, playback              uint32
	buffer, source, gain, panner js.Value
	ended                        js.Func
	volume, rate, pan            float32
	loop                         bool
	// loopStart and loopEnd are the region a looping voice repeats, in seconds of its buffer.
	loopStart, loopEnd float64
	startedAt, offset  float64
	pendingDelay       float64
	paused             bool
	// startAt is the scheduled start on the Go clock, and clockPending marks a start scheduled on a pending anchor, which moves once the clock runs.
	startAt      time.Time
	clockPending bool
	// fade is the gain node between source and gain that ramps a voice played with a FadeIn from 0 to 1 over fadeIn seconds, from fadeStart on the context's clock; undefined for a voice without one. fadeDone is how far a paused voice's ramp got, from 0 to 1.
	fade                        js.Value
	fadeIn, fadeStart, fadeDone float64
	// restricted marks a playback of a scope held to core.Access, which counts against driver.MaxSoundVoices among the restricted voices whatever the engine's limit.
	restricted bool
}

func webAudioAvailable() bool {
	g := js.Global()
	return g.Get("AudioContext").Type() == js.TypeFunction &&
		g.Get("OfflineAudioContext").Type() == js.TypeFunction
}

func (s *surface) activateAudio(event js.Value) {
	if !event.Get("isTrusted").Bool() {
		return
	}
	if activation := js.Global().Get("navigator").Get("userActivation"); activation.Truthy() && !activation.Get("isActive").Bool() {
		return
	}
	s.audioGesture = true
	if !s.audioAllowedSent {
		s.audioAllowedSent = true
		s.engine.Dispatch(driver.Event{Kind: driver.EventAudio, Data: &driver.AudioEvent{Phase: driver.AudioAllowed}})
	}
	if s.audio != nil {
		s.audio.activate()
	}
}

func (s *surface) closeAudio() {
	if s.audio != nil {
		s.audio.close()
		s.audio = nil
	}
}

func newWebAudio(doc js.Value, dispatch func(driver.Event), activated bool) *webAudio {
	return &webAudio{doc: doc, dispatch: dispatch, activated: activated,
		sounds: map[uint32]*webSound{}, players: map[uint32]*webAudioPlayer{}}
}

func (a *webAudio) report(id uint32, e driver.AudioEvent) {
	a.dispatch(driver.Event{Kind: driver.EventAudio, Count: id, Data: &e})
}

func (a *webAudio) fail(id uint32, code, message string) {
	a.report(id, driver.AudioEvent{Phase: driver.AudioFailure, Error: code, Message: message})
}

func (a *webAudio) handle(id uint32, r *driver.AudioRequest) {
	switch r.Command {
	case driver.AudioSetMono:
		a.setMono(r.Mono)
	case driver.AudioObserve:
		a.watchDevices()
	case driver.AudioSetOutputDevice:
		a.setOutputDevice(r.Device)
	case driver.AudioLoad:
		a.load(id, r.Source, r.MaxBytes, r.MaxDecodedBytes, r.MaxDuration)
	case driver.AudioPlay:
		a.play(id, r)
	case driver.AudioPlaybackSet, driver.AudioPlaybackStop, driver.AudioPlaybackPause, driver.AudioPlaybackResume:
		a.controlPlayback(id, r)
	case driver.AudioReadLatency:
		a.report(id, driver.AudioEvent{Phase: driver.AudioLatency, Latency: a.outputLatency()})
	case driver.AudioStop:
		a.stop(id)
	case driver.AudioUnload:
		a.unload(id)
	case driver.AudioOpen:
		a.closePlayer(id)
		a.players[id] = &webAudioPlayer{audio: a, id: id, source: r.Source,
			volume: r.Volume, rate: r.Rate, loop: r.Loop, loopStart: r.LoopStart, loopEnd: r.LoopEnd, interval: r.ProgressInterval, position: r.Position}
	case driver.AudioClose:
		a.closePlayer(id)
	default:
		if p := a.players[id]; p != nil {
			p.apply(r)
		}
	}
}

// activate runs in a trusted browser event. It records input before the first sound too, so an app can load its first sound after the gesture.
func (a *webAudio) activate() {
	a.activated = true
	if len(a.sounds) > 0 {
		a.resumeOutput()
	}
}

func (a *webAudio) resumeOutput() {
	// The browser can refuse an output device. A sound has no play callback, so it remains silent in that case.
	defer func() { _ = recover() }()
	if !a.activated {
		return
	}
	if !a.output.Truthy() {
		a.output = js.Global().Get("AudioContext").New()
		a.watchOutputState()
		if a.outputDevice != "" && a.output.Get("setSinkId").Type() == js.TypeFunction {
			catchPromise(a.output.Call("setSinkId", a.outputDevice))
		}
	}
	if a.output.Get("state").String() != "running" {
		then(a.output.Call("resume"), func(js.Value) {}, func(js.Value) {
			for len(a.voices) > 0 {
				a.endVoice(a.voices[0], true)
			}
		})
	}
}

func (a *webAudio) load(id uint32, source driver.ImageSource, bytes, decodedBytes int64, duration time.Duration) {
	a.unload(id)
	ctx, cancel := context.WithCancel(context.Background())
	sound := &webSound{cancel: cancel}
	a.sounds[id] = sound
	a.resumeOutput()
	go func() {
		defer cancel()
		data, code, message := a.soundBytes(ctx, source, bytes)
		if a.sounds[id] != sound {
			return
		}
		if code != "" {
			delete(a.sounds, id)
			a.fail(id, code, message)
			return
		}
		if !a.decoder.Truthy() {
			a.decoder = js.Global().Get("OfflineAudioContext").New(1, 1, 48000)
		}
		buffer, err := await(a.decoder.Call("decodeAudioData", audioBytes(data).Get("buffer")))
		if a.sounds[id] != sound {
			return
		}
		if err != nil {
			delete(a.sounds, id)
			a.fail(id, driver.AudioDecode, err.Error())
			return
		}
		length := mediaTime(buffer.Get("duration"))
		// The browser keeps 32-bit float samples per channel.
		size := int64(buffer.Get("length").Int()) * int64(buffer.Get("numberOfChannels").Int()) * 4
		if size > cmp.Or(decodedBytes, driver.MaxDecodedBytes) {
			delete(a.sounds, id)
			a.fail(id, driver.AudioQuotaExceeded, "the sound exceeds its decoded size limit")
			return
		}
		cut := length > duration
		if !cut {
			sound.buffer = buffer
		}
		a.report(id, driver.AudioEvent{Phase: driver.AudioLoaded, Duration: length, Cut: cut, Bytes: size})
	}()
}

// decodeTrack reads and decodes a looping player's whole track, within driver.MaxGaplessLoopBytes and driver.MaxGaplessLoopDuration. It is undefined when the track is larger or longer, or the browser cannot read or decode it whole, so that the player streams it instead.
func (a *webAudio) decodeTrack(ctx context.Context, source driver.ImageSource) js.Value {
	data, code, _ := a.soundBytes(ctx, source, driver.MaxGaplessLoopBytes)
	if code != "" || len(data) == 0 || ctx.Err() != nil {
		return js.Undefined()
	}
	bytes := audioBytes(data)
	// decodeAudioData decodes the whole file before it tells the length, so a longer track is refused from its metadata first: 32 MiB of compressed audio can decode to most of a gigabyte.
	if length, ok := trackLength(ctx, a.doc, bytes, driver.AudioType(data)); !ok || length > driver.MaxGaplessLoopDuration {
		return js.Undefined()
	}
	if !a.decoder.Truthy() {
		a.decoder = js.Global().Get("OfflineAudioContext").New(1, 1, 48000)
	}
	track, err := await(a.decoder.Call("decodeAudioData", bytes.Get("buffer")))
	if err != nil || mediaTime(track.Get("duration")) > driver.MaxGaplessLoopDuration {
		return js.Undefined()
	}
	return track
}

// trackLengthWait bounds how long trackLength waits for the metadata of a track already in memory.
var trackLengthWait = 5 * time.Second

// trackLength reads an encoded track's duration from its metadata, in a detached audio element that loads only that. It is false when the browser cannot read the metadata or the length is unknown, as for a live stream, and when the metadata does not load within trackLengthWait, as where a browser loads nothing for an element that has not played.
func trackLength(ctx context.Context, doc, bytes js.Value, kind string) (time.Duration, bool) {
	g := js.Global()
	url := g.Get("URL").Call("createObjectURL", g.Get("Blob").New([]any{bytes}, map[string]any{"type": kind}))
	defer g.Get("URL").Call("revokeObjectURL", url)
	el := doc.Call("createElement", "audio")
	el.Set("preload", "metadata")
	read := make(chan bool, 1)
	answer := func(ok bool) {
		select {
		case read <- ok:
		default:
		}
	}
	var ls listeners
	ls.on(el, "loadedmetadata", func(js.Value) { answer(true) })
	ls.on(el, "error", func(js.Value) { answer(false) })
	defer func() {
		ls.release()
		el.Call("removeAttribute", "src")
		el.Call("load")
	}()
	el.Set("src", url)
	el.Call("load")
	wait := time.NewTimer(trackLengthWait)
	defer wait.Stop()
	select {
	case ok := <-read:
		seconds := el.Get("duration").Float()
		if !ok || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
			return 0, false
		}
		return mediaTime(el.Get("duration")), true
	case <-ctx.Done():
		return 0, false
	case <-wait.C:
		return 0, false
	}
}

func (a *webAudio) soundBytes(ctx context.Context, source driver.ImageSource, limit int64) ([]byte, string, string) {
	tooLarge := fmt.Sprintf("the sound exceeds its limit of %d encoded bytes", limit)
	if len(source.Data) > 0 {
		if int64(len(source.Data)) > limit {
			return nil, driver.AudioQuotaExceeded, tooLarge
		}
		return source.Data, "", ""
	}
	url := a.sourceURL(source.URI)
	if url == "" {
		return nil, driver.AudioNotSupported, "the browser cannot read this audio source"
	}
	// Use the browser's Fetch stream directly. Pulling in net/http for this reader would add its client and TLS dependencies to every web app, including those that never load a sound.
	g := js.Global()
	controller := g.Get("AbortController").New()
	stop := context.AfterFunc(ctx, func() { controller.Call("abort") })
	defer stop()
	res, err := await(g.Call("fetch", url, map[string]any{"signal": controller.Get("signal")}))
	if err != nil {
		return nil, driver.AudioNetwork, err.Error()
	}
	if !res.Get("ok").Bool() {
		controller.Call("abort")
		return nil, driver.AudioNetwork, "HTTP " + strconv.Itoa(res.Get("status").Int())
	}
	if n, err := strconv.ParseInt(res.Get("headers").Call("get", "content-length").String(), 10, 64); err == nil && n > limit {
		controller.Call("abort")
		return nil, driver.AudioQuotaExceeded, tooLarge
	}
	var data []byte
	if body := res.Get("body"); body.Truthy() {
		reader := body.Call("getReader")
		defer reader.Call("releaseLock")
		for {
			part, err := await(reader.Call("read"))
			if err != nil {
				return nil, driver.AudioNetwork, err.Error()
			}
			if part.Get("done").Bool() {
				break
			}
			chunk := part.Get("value")
			if int64(chunk.Length()) > limit-int64(len(data)) {
				reader.Call("cancel").Call("catch", ignore)
				return nil, driver.AudioQuotaExceeded, tooLarge
			}
			at := len(data)
			data = slices.Grow(data, chunk.Length())[:at+chunk.Length()]
			js.CopyBytesToGo(data[at:], chunk)
		}
	}
	return data, "", ""
}

func (a *webAudio) sourceURL(uri string) (resolved string) {
	if uri == "" {
		return ""
	}
	if path, ok := strings.CutPrefix(uri, "asset:"); ok {
		path = strings.TrimPrefix(path, "/")
		decoded, err := url.PathUnescape(path)
		if err != nil || decoded == "." || !fs.ValidPath(decoded) || strings.ContainsAny(decoded, ":\\\x00\r\n\t?#") {
			return ""
		}
		uri = resourceURL(path)
	}
	// The URL constructor throws for malformed input.
	defer func() { _ = recover() }()
	u := js.Global().Get("URL").New(uri, a.doc.Get("baseURI"))
	switch u.Get("protocol").String() {
	case "http:", "https:", "blob:", "data:":
		return u.Get("href").String()
	}
	return ""
}

func audioBytes(data []byte) js.Value {
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	return bytes
}

// destination returns the output's master gain node, which mixes stereo down to mono when a.mono is true.
func (a *webAudio) destination() js.Value {
	if !a.master.Truthy() {
		a.master = a.output.Call("createGain")
		a.applyMonoMaster()
		a.master.Call("connect", a.output.Get("destination"))
	}
	return a.master
}

func (a *webAudio) applyMonoMaster() {
	if !a.master.Truthy() {
		return
	}
	if a.mono {
		a.master.Set("channelCount", 1)
		a.master.Set("channelCountMode", "explicit")
		a.master.Set("channelInterpretation", "speakers")
	} else {
		a.master.Set("channelCount", 2)
		a.master.Set("channelCountMode", "max")
		a.master.Set("channelInterpretation", "speakers")
	}
}

func (a *webAudio) setMono(on bool) {
	if a.mono == on {
		return
	}
	a.mono = on
	a.applyMonoMaster()
	for _, voice := range a.voices {
		if voice.panner.Truthy() {
			pan := voice.pan
			if on {
				pan = 0
			}
			voice.panner.Get("pan").Set("value", pan)
		}
	}
	if on {
		for _, p := range a.players {
			if p.el.Truthy() && a.activated {
				p.output()
			}
			p.attachMonoElement()
		}
	}
}

// play starts a playback of sound id. At the request's playback limit the oldest playing voice stops (or oldest paused voice if all eligible voices are paused); a restricted playback past driver.MaxSoundVoices restricted voices stops the oldest eligible restricted one.
func (a *webAudio) play(id uint32, r *driver.AudioRequest) {
	sound := a.sounds[id]
	if sound == nil || !sound.buffer.Truthy() || !a.activated {
		a.playbackEnded(id, r.Playback)
		return
	}
	loopStart, loopEnd, offset, ok := playRegion(sound.buffer, r)
	if !ok {
		a.playbackEnded(id, r.Playback)
		return
	}
	a.resumeOutput()
	if !a.output.Truthy() {
		a.playbackEnded(id, r.Playback)
		return
	}
	if r.Restricted {
		oldestPlaying, oldestPaused, n := -1, -1, 0
		for i, v := range a.voices {
			if v.restricted {
				if v.paused {
					if oldestPaused < 0 {
						oldestPaused = i
					}
				} else if oldestPlaying < 0 {
					oldestPlaying = i
				}
				n++
			}
		}
		if n >= driver.MaxSoundVoices {
			evict := oldestPlaying
			if evict < 0 {
				evict = oldestPaused
			}
			a.endVoice(a.voices[evict], true)
		}
	}
	// A limit lowered while voices play stops the oldest playing voice (or oldest paused voice if all are paused) until the new playback fits.
	for len(a.voices) >= max(1, cmp.Or(r.MaxPlaybacks, driver.MaxSoundVoices)) {
		evict := max(slices.IndexFunc(a.voices, func(v *webSoundVoice) bool { return !v.paused }), 0)
		a.endVoice(a.voices[evict], true)
	}
	source, gain := a.output.Call("createBufferSource"), a.output.Call("createGain")
	voice := &webSoundVoice{
		sound: id, playback: r.Playback, buffer: sound.buffer, source: source, gain: gain,
		volume: r.Volume, rate: r.Rate, pan: r.Pan, loop: r.Loop, restricted: r.Restricted,
		loopStart: loopStart, loopEnd: loopEnd, offset: offset,
	}
	voice.setSource(source)
	gain.Get("gain").Set("value", r.Volume)
	// The ramp has a gain node of its own, so a volume change during it moves where it leads, as the native backends' faded samples do.
	if r.FadeIn > 0 {
		voice.fade, voice.fadeIn = a.output.Call("createGain"), r.FadeIn.Seconds()
		voice.fade.Call("connect", gain)
		source.Call("connect", voice.fade)
	} else {
		source.Call("connect", gain)
	}
	dest := a.destination()
	// Browsers without StereoPannerNode play every voice centered.
	if a.output.Get("createStereoPanner").Type() == js.TypeFunction {
		voice.panner = a.output.Call("createStereoPanner")
		pan := r.Pan
		if a.mono {
			pan = 0
		}
		voice.panner.Get("pan").Set("value", pan)
		gain.Call("connect", voice.panner)
		voice.panner.Call("connect", dest)
	} else {
		gain.Call("connect", dest)
	}
	voice.ended = js.FuncOf(func(js.Value, []js.Value) any {
		a.endVoice(voice, false)
		return nil
	})
	source.Set("onended", voice.ended)
	a.voices = append(a.voices, voice)
	now := a.output.Get("currentTime").Float()
	if !r.StartAt.IsZero() && time.Until(r.StartAt) > 0 {
		when := a.contextTime(r.StartAt)
		voice.startedAt, voice.startAt, voice.clockPending = when, r.StartAt, a.clock.Pending()
		voice.rampFade(when)
		source.Call("start", when, offset)
		if voice.clockPending {
			a.watchClock()
		}
	} else {
		voice.startedAt = now
		voice.rampFade(now)
		source.Call("start", 0, offset)
	}
}

// rampFade schedules what is left of the voice's fade, from fadeDone, to run from when, the context time its source starts at.
func (v *webSoundVoice) rampFade(when float64) {
	if !v.fade.Truthy() {
		return
	}
	param := v.fade.Get("gain")
	param.Call("cancelScheduledValues", 0)
	v.fadeStart = when - v.fadeDone*v.fadeIn
	if v.fadeDone >= 1 {
		param.Set("value", 1)
		return
	}
	param.Set("value", v.fadeDone)
	param.Call("setValueAtTime", v.fadeDone, when)
	param.Call("linearRampToValueAtTime", 1, v.fadeStart+v.fadeIn)
}

// contextTime is the output context's time for t on the Go clock (driver.AudioClock).
func (a *webAudio) contextTime(t time.Time) float64 {
	a.updateClock()
	return a.clock.Time(t)
}

// updateClock updates the clock from the output context's, and once a pending anchor gives way to the running clock, moves each start scheduled on it that has not come yet to its time on the running clock.
func (a *webAudio) updateClock() {
	now, current := time.Now(), a.output.Get("currentTime").Float()
	if !a.clock.Update(now, current, a.output.Get("state").String() == "running") {
		return
	}
	for _, v := range a.voices {
		if !v.clockPending {
			continue
		}
		v.clockPending = false
		if v.paused || current >= v.startedAt {
			continue
		}
		// A source starts only once, so the voice moves as a pause and a resume with the new delay.
		a.pauseVoice(v)
		if v.paused {
			// A time on the context's clock, not a delay: the audio thread moves currentTime on while Go runs, so a delay counted from a later read would start late.
			v.pendingDelay = 0
			a.resumeVoice(v, a.clock.Time(v.startAt))
		}
	}
}

// watchClock checks the output context's clock every few milliseconds while starts wait on a pending anchor, so they move as soon as it runs rather than at the next schedule.
func (a *webAudio) watchClock() {
	if a.clockWatch.Truthy() {
		return
	}
	a.clockWatch = js.FuncOf(func(js.Value, []js.Value) any {
		a.clockTimer = js.Undefined()
		if a.output.Truthy() && a.clock.Pending() && slices.ContainsFunc(a.voices, func(v *webSoundVoice) bool { return v.clockPending }) {
			if a.updateClock(); a.clock.Pending() {
				a.clockTimer = js.Global().Call("setTimeout", a.clockWatch, 5)
				return nil
			}
		}
		a.stopClockWatch()
		return nil
	})
	a.clockTimer = js.Global().Call("setTimeout", a.clockWatch, 5)
}

func (a *webAudio) stopClockWatch() {
	if a.clockTimer.Truthy() {
		js.Global().Call("clearTimeout", a.clockTimer)
		a.clockTimer = js.Undefined()
	}
	if a.clockWatch.Truthy() {
		a.clockWatch.Release()
		a.clockWatch = js.Func{}
	}
}

// outputLatency is the running output's base and output latency, zero when there is no running output or the browser does not report AudioContext.outputLatency.
func (a *webAudio) outputLatency() time.Duration {
	if !a.output.Truthy() || a.output.Get("state").String() != "running" {
		return 0
	}
	out := a.output.Get("outputLatency")
	if out.Type() != js.TypeNumber || !(out.Float() > 0) {
		return 0
	}
	seconds := out.Float()
	if base := a.output.Get("baseLatency"); base.Type() == js.TypeNumber && base.Float() > 0 {
		seconds += base.Float()
	}
	if seconds >= float64(math.MaxInt64)/float64(time.Second) {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

// playRegion is where in buffer a playback of r plays, in seconds: the region it repeats when it loops, from loopStart to loopEnd as driver.AudioLoopFrames keeps them inside it, and the offset it starts at, driver.AudioStartFrame's, which a looping source must start before loopEnd for its first pass to reach the loop. ok is false for a playback that starts past the end of a buffer it does not loop.
func playRegion(buffer js.Value, r *driver.AudioRequest) (loopStart, loopEnd, offset float64, ok bool) {
	rate := buffer.Get("sampleRate").Float()
	if !(rate > 0) {
		return 0, buffer.Get("duration").Float(), 0, true
	}
	total := buffer.Get("length").Int()
	from, to := 0, total
	if r.Loop {
		from, to = driver.AudioLoopFrames(r.LoopStart, r.LoopEnd, total, int(rate))
	}
	start, ok := driver.AudioStartFrame(r.Position, r.Loop, from, to, total, int(rate))
	return float64(from) / rate, float64(to) / rate, float64(start) / rate, ok
}

// setSource plays the voice's buffer on source, a new AudioBufferSourceNode, repeating its region when it loops. The region is set whole, as a loopStart with a loopEnd of 0 would loop the whole buffer from 0.
func (v *webSoundVoice) setSource(source js.Value) {
	source.Set("buffer", v.buffer)
	// A looping source fires onended only once stopped.
	source.Set("loop", v.loop)
	if v.loop {
		source.Set("loopStart", v.loopStart)
		source.Set("loopEnd", v.loopEnd)
	}
	source.Get("playbackRate").Set("value", v.rate)
}

func (v *webSoundVoice) position(now float64) float64 {
	if v.paused || now <= v.startedAt {
		return v.offset
	}
	pos := v.offset + (now-v.startedAt)*float64(v.rate)
	dur := v.buffer.Get("duration").Float()
	if v.loop && v.loopEnd > v.loopStart {
		return driver.AudioLoopAt(pos, v.loopStart, v.loopEnd)
	}
	if dur > 0 && pos > dur {
		return dur
	}
	return pos
}

func (a *webAudio) pauseVoice(voice *webSoundVoice) {
	if voice.paused || !a.output.Truthy() {
		return
	}
	now := a.output.Get("currentTime").Float()
	if now < voice.startedAt {
		voice.pendingDelay = voice.startedAt - now
	} else {
		voice.pendingDelay = 0
		voice.offset = voice.position(now)
	}
	if voice.fade.Truthy() {
		voice.fadeDone = min(max((now-voice.fadeStart)/voice.fadeIn, voice.fadeDone), 1)
	}
	dur := voice.buffer.Get("duration").Float()
	if !voice.loop && dur > 0 && voice.offset >= dur {
		a.endVoice(voice, true)
		return
	}
	if voice.source.Truthy() {
		voice.source.Set("onended", js.Null())
		if voice.ended.Truthy() {
			voice.ended.Release()
			voice.ended = js.Func{}
		}
		func() {
			defer func() { _ = recover() }()
			voice.source.Call("stop")
		}()
		voice.source.Call("disconnect")
		voice.source = js.Undefined()
	}
	voice.paused = true
}

// resumeVoice starts a paused voice again once what is left of its delay has passed, and no earlier than notBefore on the context's clock.
func (a *webAudio) resumeVoice(voice *webSoundVoice, notBefore float64) {
	if !voice.paused {
		return
	}
	a.resumeOutput()
	if !a.output.Truthy() {
		a.endVoice(voice, false)
		return
	}
	source := a.output.Call("createBufferSource")
	voice.setSource(source)
	if voice.fade.Truthy() {
		source.Call("connect", voice.fade)
	} else {
		source.Call("connect", voice.gain)
	}
	voice.source = source
	voice.paused = false
	voice.ended = js.FuncOf(func(js.Value, []js.Value) any {
		a.endVoice(voice, false)
		return nil
	})
	source.Set("onended", voice.ended)
	now := a.output.Get("currentTime").Float()
	when := max(now+voice.pendingDelay, notBefore)
	voice.startedAt = when
	voice.pendingDelay = 0
	voice.rampFade(when)
	if when > now {
		source.Call("start", when, voice.offset)
	} else {
		source.Call("start", 0, voice.offset)
	}
}

func (a *webAudio) controlPlayback(id uint32, r *driver.AudioRequest) {
	if r.Playback == 0 {
		return
	}
	for _, voice := range a.voices {
		if voice.sound == id && voice.playback == r.Playback {
			switch r.Command {
			case driver.AudioPlaybackStop:
				a.endVoice(voice, true)
			case driver.AudioPlaybackPause:
				a.pauseVoice(voice)
			case driver.AudioPlaybackResume:
				a.resumeVoice(voice, 0)
			default:
				if !voice.paused && a.output.Truthy() {
					now := a.output.Get("currentTime").Float()
					if now > voice.startedAt {
						voice.offset = voice.position(now)
						voice.startedAt = now
					}
				}
				voice.volume, voice.rate, voice.pan = r.Volume, r.Rate, r.Pan
				voice.gain.Get("gain").Set("value", r.Volume)
				if voice.source.Truthy() {
					voice.source.Get("playbackRate").Set("value", r.Rate)
				}
				if voice.panner.Truthy() {
					pan := r.Pan
					if a.mono {
						pan = 0
					}
					voice.panner.Get("pan").Set("value", pan)
				}
			}
			return
		}
	}
}

func (a *webAudio) playbackEnded(sound, playback uint32) {
	if playback != 0 {
		a.report(sound, driver.AudioEvent{Phase: driver.AudioPlaybackEnded, Playback: playback})
	}
}

func (a *webAudio) endVoice(voice *webSoundVoice, stop bool) {
	i := slices.Index(a.voices, voice)
	if i < 0 {
		return
	}
	a.voices = slices.Delete(a.voices, i, i+1)
	if voice.source.Truthy() {
		voice.source.Set("onended", js.Null())
		if stop {
			func() {
				defer func() { _ = recover() }()
				voice.source.Call("stop")
			}()
		}
		voice.source.Call("disconnect")
		voice.source = js.Undefined()
	}
	if voice.ended.Truthy() {
		voice.ended.Release()
		voice.ended = js.Func{}
	}
	if voice.fade.Truthy() {
		voice.fade.Call("disconnect")
	}
	voice.gain.Call("disconnect")
	if voice.panner.Truthy() {
		voice.panner.Call("disconnect")
	}
	a.playbackEnded(voice.sound, voice.playback)
}

func (a *webAudio) stop(id uint32) {
	for _, v := range slices.Backward(a.voices) {
		if v.sound == id {
			a.endVoice(v, true)
		}
	}
}

func (a *webAudio) unload(id uint32) {
	a.stop(id)
	if sound := a.sounds[id]; sound != nil {
		sound.cancel()
		delete(a.sounds, id)
	}
}

func (a *webAudio) closePlayer(id uint32) {
	if p := a.players[id]; p != nil {
		delete(a.players, id)
		p.close()
	}
}

func (a *webAudio) close() {
	for id := range a.players {
		a.closePlayer(id)
	}
	for id := range a.sounds {
		a.unload(id)
	}
	if a.master.Truthy() {
		a.master.Call("disconnect")
	}
	if a.deviceChange.Truthy() {
		if nav := js.Global().Get("navigator"); nav.Truthy() {
			if md := nav.Get("mediaDevices"); md.Truthy() && md.Get("removeEventListener").Type() == js.TypeFunction {
				md.Call("removeEventListener", "devicechange", a.deviceChange)
			}
		}
		a.deviceChange.Release()
		a.deviceChange = js.Func{}
	}
	if a.output.Truthy() {
		if a.outputStateChange.Truthy() {
			a.output.Call("removeEventListener", "statechange", a.outputStateChange)
			a.outputStateChange.Release()
			a.outputStateChange = js.Func{}
		}
		a.output.Call("close").Call("catch", ignore)
	}
	a.output, a.master, a.decoder = js.Undefined(), js.Undefined(), js.Undefined()
	a.stopClockWatch()
	a.clock = driver.AudioClock{}
	a.interrupted = false
}

func (a *webAudio) watchDevices() {
	if a.deviceChange.Truthy() {
		return
	}
	nav := js.Global().Get("navigator")
	if !nav.Truthy() {
		return
	}
	md := nav.Get("mediaDevices")
	if !md.Truthy() || md.Get("addEventListener").Type() != js.TypeFunction {
		return
	}
	a.deviceChange = js.FuncOf(func(js.Value, []js.Value) any {
		a.report(0, driver.AudioEvent{Phase: driver.AudioOutputDevicesChanged})
		return nil
	})
	md.Call("addEventListener", "devicechange", a.deviceChange)
}

func (a *webAudio) setOutputDevice(id string) {
	a.outputDevice = id
	if a.output.Truthy() && a.output.Get("setSinkId").Type() == js.TypeFunction {
		catchPromise(a.output.Call("setSinkId", id))
	}
	for _, p := range a.players {
		if p.el.Truthy() && p.el.Get("setSinkId").Type() == js.TypeFunction {
			catchPromise(p.el.Call("setSinkId", id))
		}
	}
}

func (a *webAudio) watchOutputState() {
	if !a.output.Truthy() || a.outputStateChange.Truthy() {
		return
	}
	a.outputStateChange = js.FuncOf(func(js.Value, []js.Value) any {
		if !a.output.Truthy() {
			return nil
		}
		a.handleOutputState(a.output.Get("state").String())
		return nil
	})
	a.output.Call("addEventListener", "statechange", a.outputStateChange)
}

func (a *webAudio) handleOutputState(state string) {
	if state == "interrupted" {
		if a.interrupted {
			return
		}
		a.interrupted = true
		for _, p := range a.players {
			if p.playing || p.wanted {
				p.pauseWith(driver.AudioPauseSystem)
			}
		}
		a.report(0, driver.AudioEvent{
			Phase:        driver.AudioInterrupted,
			Interruption: driver.AudioInterruption{Kind: driver.AudioInterruptionBegan},
		})
		return
	}
	if a.interrupted && (state == "running" || state == "suspended") {
		a.interrupted = false
		a.report(0, driver.AudioEvent{
			Phase:        driver.AudioInterrupted,
			Interruption: driver.AudioInterruption{Kind: driver.AudioInterruptionEnded, ShouldResume: state == "running"},
		})
	}
}
