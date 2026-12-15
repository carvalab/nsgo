### Fixed

- Draw a view's running keyframe animation in its own snapshot on Linux instead of laying its parent out every frame, where GTK then sent a motion event for the whole window at each refresh and NSGo waited for the engine for a pointer that did not move (#TBD by @carvalab).
