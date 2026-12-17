# Public API stability

NSGo classifies every package in `github.com/nsgo-dev/nsgo` into one of three stability tiers so app authors, component libraries and companion tools know which surfaces are settled and which may still evolve. The source of truth for all public library packages is [`api-stability.yaml`](../../api-stability.yaml) at the repository root.

## Tiers

| Tier | Scope | Source marker | Compatibility guarantee |
| --- | --- | --- | --- |
| **Stable** | Core runtime, components, styling, localization, testing, established platform APIs and shared tool contracts listed as `stable` in `api-stability.yaml` | No `Experimental:` package marker | Pre-1.0: breaking changes are allowed only in minor releases with a `Breaking:` entry in `changelog.d/`. Post-1.0: no breaking changes within a major version (`v1.x.y`). |
| **Experimental** | Early-stage or experimental-target packages listed as `experimental` in `api-stability.yaml` (`automation`, `camera`, `devtools`, `devtools/locales`, `gpu`, `gpu/headless`, `keyboard`, `miniprogram`, `nativeext`, `screencapture`) | Package doc comment includes a paragraph starting with `Experimental:` | May change or break across minor or patch releases without a deprecation window. Exempt from the `Breaking:` changelog gate, though notable changes may still be recorded in `changelog.d/`. |
| **Internal** | Packages under `internal/...` or `*/internal/...` (enforced by Go's compiler), plus non-library packages under `cmd/...`, `tools/...`, `examples/...` and `testdata/...` | Directory path (`internal/`, `cmd/`, `tools/`, `examples/`, `testdata/`) | No external compatibility guarantee; may change or be removed at any time. |

Every non-internal library package in the module must appear in `api-stability.yaml`. `internal/moduletest/stability_test.go` and `tools/apidiff validate` fail if a new public package is unclassified, if `api-stability.yaml` names a removed or internal package, or if a package's `Experimental:` doc comment disagrees with its declared tier.

## Versioning and compatibility

### Pre-1.0 (`v0.x.y`)

While NSGo is on `v0.x.y`, keeping the API clean and concise takes priority over preserving legacy shapes ([principles](../../AGENTS.md#principles)):

- **Stable packages** may take intentional breaking changes when that produces a simpler, clearer design, **provided**:
  1. Every breaking change is recorded under `### Changed` or `### Removed` with a `Breaking:` prefix in a `changelog.d/` fragment naming the replacement.
  2. Breaking changes ship in minor releases (`v0.(Y+1).0`), never in patch releases (`v0.Y.(Z+1)`), which carry only backwards-compatible bug fixes and internal improvements.
- **Additive changes** (new exported functions, types, methods, struct fields, constants, variables, or methods added to sealed interfaces) are compatible and require no `Breaking:` entry.
- **Experimental packages** may iterate freely without a `Breaking:` entry.
- **Downgrading** a `stable` package to `experimental` or removing a `stable` package is a breaking change and requires a `Breaking:` entry.
- **Promoting** an `experimental` package to `stable` is a compatible change: change its tier in `api-stability.yaml`, remove its `Experimental:` package doc marker, and record the promotion under `### Changed` in `changelog.d/`.

### Post-1.0 (`v1.0.0` and later)

Once NSGo tags `v1.0.0`, Stable packages follow strict Semantic Versioning 2.0.0 and Go module import compatibility:

- **Major releases (`vN.0.0`, module path `/vN`)**: may remove previously deprecated symbols or make incompatible changes to Stable packages, accompanied by `Breaking:` entries and migration notes.
- **Minor releases (`v1.(Y+1).0`)**: backwards-compatible additions, performance improvements, new deprecations, and promotions from Experimental to Stable.
- **Patch releases (`v1.Y.(Z+1)`)**: backwards-compatible bug fixes and security fixes only.

## Deprecation policy

When a Stable symbol is superseded (for post-1.0 releases, or whenever a gradual transition helps pre-1.0 adopters):

1. **Doc comment marker**: add a paragraph starting with `Deprecated:` to the symbol's Go doc comment naming the replacement and, when known, the target removal version:

   ```go
   // Deprecated: Use NewHelper instead.
   ```

2. **Changelog notice**: record the deprecation under `### Deprecated` in `changelog.d/` referencing the replacement.
3. **Deprecation window (post-1.0)**: a deprecated Stable symbol remains exported and compiles cleanly for **at least two minor releases and at least 90 days** before it may be removed in the next major version (`v2+`).
4. **Migration notes**: record each `Breaking:` bullet on one line under `### Changed` or `### Removed` naming the replacement ([`changelog.d/README.md`](../../changelog.d/README.md)); releases collect them under `### Breaking` with diffs under `### Migrating`.

## Automated enforcement

Three layers enforce this policy automatically:

1. **Manifest and marker tests (`internal/moduletest/stability_test.go`)**: run on every `go tool nsgo test ./internal/moduletest`. Verifies `api-stability.yaml` is valid and complete for every public package and that `Experimental:` package doc markers match the manifest.
2. **Public API diff tool (`tools/apidiff`)**: parses exported declarations (functions, methods, generic type parameters, structs and exported/embedded fields, open and sealed interfaces, defined types, aliases, constants and variables across build-tagged files) and compares a base Git revision against `HEAD` or the working tree:
   - `go run ./tools/apidiff validate` checks `api-stability.yaml` and `Experimental:` doc markers.
   - `go run ./tools/apidiff diff -base origin/main` reports breaking and additive changes per package.
   - `go run ./tools/apidiff check -base origin/main` validates the manifest and fails if any `stable` package has an incompatible change (or was removed or downgraded) without a newly added `Breaking:` bullet in `changelog.d/`.
3. **CI gate (`.github/workflows/quality.yml`)**: the `Public API stability` job runs `NSGO_APIDIFF_BASE=<base_sha> go tool nsgo test -run '^TestRepositoryAPIDiff$' ./tools/apidiff` on every merge queue batch.
