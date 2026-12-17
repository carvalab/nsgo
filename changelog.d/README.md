# Changelog fragments

Each pull request with a user-visible change adds a kebab-case file here (such as `keep-caret-after-paste.md`) instead of editing `CHANGELOG.md`, so concurrent branches never conflict. `CHANGELOG.md` has no `## [Unreleased]` section.

```markdown
### Fixed

- Keep the caret after a paste on Linux. (#12 by @alice)
```

## Rules

- Use only Keep a Changelog `###` headings: `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, and `Security`. A fragment holds only those headings and single-line `- ` bullets.
- Write one short sentence per bullet (≤120 characters excluding trailing references), starting with a verb, with no semicolons, multiple sentences, or continuation lines. State only the user-visible outcome.
- End each bullet with its issue/PR numbers and contributor handles, such as `(#12 by @alice)` or `(#38, #40 by @bob, @carol)`.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`, naming at most the replacement (for example, `- Breaking: Remove Chip in favor of Switch. (#34 by @alice)`). Put short migration diffs in `### Migrating from <version>` at release time rather than in fragments.
- Run `go run ./tools/changelog check` (also run by `go tool nsgo test ./tools/changelog`) to validate fragments.

## Releasing

Run `go run ./tools/changelog release X.Y.Z` on a `chore/release-X.Y.Z` branch from an up-to-date `main`. It folds all fragments into a flat `## [X.Y.Z] - YYYY-MM-DD` section under `# Changelog`, deletes the fragments, checks `commandReleases`, and rebuilds the Android runtime via `android-runtime.yml` when its Java inputs changed (`-no-runtime` skips the rebuild).

Before merging the release PR, edit the generated section for clarity: add a one-sentence opening summary, write 2–4 `### Highlights` bullets (without repeating them below), merge related bullets into concise user outcomes, and add `### Migrating from <previous>` for breaking changes. After merging, run `gh workflow run release.yml -f version=X.Y.Z` to test, tag `vX.Y.Z`, and publish the release. Once published, remove the version section from `CHANGELOG.md`, leaving only `# Changelog` since published history lives on [Releases](https://github.com/nsgo-dev/nsgo/releases).
