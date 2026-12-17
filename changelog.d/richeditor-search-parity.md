### Added

- Add rich editor search no-wrap and replace-next commands, named commands, a literal mode and a starting query. (#4857 by @carvalab)

### Changed

- Breaking: Return `richeditor.Search` as an `Extension` for `SessionConfig.Extensions`. (#4857 by @carvalab)
- Breaking: Read `\n`, `\r`, `\t` and `\\` in search text and replacements unless `SearchQuery.Literal` is set. (#4857 by @carvalab)
- Breaking: Expand `$&`, `$$` and `$1` to `$9` in every search replacement, in place of Go's `${name}` syntax. (#4857 by @carvalab)
