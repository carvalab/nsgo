### Breaking

- `richeditor.Search` returns an `Extension`: pass it with the other extensions instead of `SessionConfig.Plugins` (#4814 by @carvalab).
- `richeditor.Search` draws `bg-amber-400/30` and `bg-amber-400/70` when its classes are empty, and an empty `ActiveMatchClass` no longer copies `MatchClass` (#4814 by @carvalab): before, empty options drew nothing. Set `ActiveMatchClass` (such as to `MatchClass`) to keep the old look.

### Added

- Add `SearchQuery.Literal`, `$&` replacement expansion, no-wrap and replace-next search commands, named search commands and default match classes to `richeditor.Search` (#4814 by @carvalab).

### Fixed

- Match whole words in `richeditor.Search` with Unicode alphanumerics and `_` as NSH does (#4814 by @carvalab).
