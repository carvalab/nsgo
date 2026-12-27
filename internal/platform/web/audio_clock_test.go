//go:build js && wasm && nsgotest

package web

import (
	"syscall/js"
	"testing"
	"time"
)

// A start scheduled on a stopped clock moves to its time on the running one, even though the audio thread moves currentTime on while Go runs: here by a render quantum at every read.
func TestWebAudioMovesAStartToItsTime(t *testing.T) {
	output := js.Global().Call("eval", `(() => {
		let time = 1;
		const starts = [];
		const source = () => ({connect() {}, disconnect() {}, stop() {}, playbackRate: {value: 1}, start(when) { starts.push(when); }});
		return {state: "running", starts, createBufferSource: source, get currentTime() { return time += 128 / 48000; }};
	})()`)
	a := newWebAudio(js.Global().Get("document"), nil, false)
	a.output = output
	a.clock.Update(time.Now(), 0, false) // the anchor is pending, as on a stopped clock
	voice := &webSoundVoice{
		source: output.Call("createBufferSource"), buffer: js.ValueOf(map[string]any{"duration": 1}), rate: 1,
		startedAt: 100, startAt: time.Now().Add(time.Second), clockPending: true,
	}
	a.voices = []*webSoundVoice{voice}
	a.updateClock()
	defer voice.ended.Release()
	starts := output.Get("starts")
	if n := starts.Length(); n != 1 {
		t.Fatalf("%d starts, want the moved one", n)
	}
	if got, want := starts.Index(0).Float(), a.clock.Time(voice.startAt); got != want {
		t.Errorf("moved to %v, want %v: %.2fms late", got, want, (got-want)*1000)
	}
}
