### Fixed

- Enable audio before a pull PCM output opens, so `core.NewAudioOutput` gets its stream on Android instead of waiting for a reply the runtime never dispatches (#4516 by @carvalab).
- Keep the Linux sound mixer open between plays, as NSH does, instead of closing it on the GTK thread where PipeWire can block the window, and keep its silence as zeros rather than gaps, which a sink drops and which cuts the start of the next play (#4516 by @carvalab).
