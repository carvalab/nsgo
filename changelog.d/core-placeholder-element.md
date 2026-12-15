### Added

- Add `core.NewPlaceholder`, which returns a detached `Element` standing in for a row a script renderer has not built yet: core sizes it by the rows built beside it and calls its ask function once, in a batch with the other rows of that commit, when a culling scroll view brings it near the viewport, or at once where nothing culls it (#4683 by @carvalab).
