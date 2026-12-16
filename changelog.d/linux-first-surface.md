### Fixed

- On Linux, start a GTK app without waiting for a desktop portal that does not run: GTK asks it synchronously while it starts, and where it is only activatable each ask waits for the bus to start it, about 70 ms of `gtk_init` in the benchmark's session (by @carvalab).
