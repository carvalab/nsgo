### Fixed

- Screen readers on Windows step between sibling views without rebuilding the parent's child list each time, and removing many views at once on Windows and in the TUI takes one pass over each parent's children, except in a batch that animates its deletes (#4815 by @carvalab).
