### Breaking

- `richeditor.Search` returns an `Extension`: pass it with the other extensions instead of `SessionConfig.Plugins` (#4814 by @carvalab).

### Added

- Add `Literal`, `$&` replacement expansion, no-wrap and replace-next search commands, named search commands and default match classes to `richeditor.Search` (#4814 by @carvalab).

### Fixed

- Match whole words in `richeditor.Search` with Unicode alphanumerics and `_` as NSH does (#4814 by @carvalab).
