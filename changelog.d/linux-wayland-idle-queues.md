### Fixed

- Stop polling Wayland every 50 ms for the frontmost app and every 250 ms for HDR on Linux, so an idle app wakes only when the display has events to dispatch (#4800 by @carvalab).
