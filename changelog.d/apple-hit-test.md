### Changed

- Pick views under the pointer on macOS once from the root in Go and keep UIKit's own hit testing for plain iOS views, so AppKit and UIKit no longer call Go for each view they test (#4739 by @carvalab).
