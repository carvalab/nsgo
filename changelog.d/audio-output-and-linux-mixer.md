### Fixed

- Enable audio before a pull PCM output opens, so `core.NewAudioOutput` gets its stream on Android instead of waiting for a reply the runtime never dispatches.
