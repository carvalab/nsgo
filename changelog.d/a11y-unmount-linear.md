### Fixed

- Windows UI Automation sibling navigation reuses a cached ordered child list, and Windows and TUI bulk unmounts detach children in one pass, so large lists and screen-reader traversal take linear time (#4815 by @carvalab).
