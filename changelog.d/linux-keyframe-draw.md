### Fixed

- On Linux, a running keyframe animation no longer lays its parent out every frame, which made GTK send a motion event at each refresh and cost CPU while the pointer was still (#TBD by @carvalab).
