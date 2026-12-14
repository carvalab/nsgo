### Fixed

- `core.Scroll` no longer creates native views for rows far out of sight and releases the native views of rows that scroll far away, keeping their Go nodes, refs, focus and scroll state (`core/pace.go`); a 1,000-row `Scroll` now makes only the rows near its viewport instead of all of them over many frames
