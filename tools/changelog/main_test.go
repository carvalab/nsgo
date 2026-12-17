package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sample = `# Changelog

## [0.2.0] - 2026-11-19

- Add something released.
`

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// isolateGit makes the test's git commands, the tool's included, read no system, global or XDG configuration, so a user's excludes file, such as one ignoring *.jar, or other settings cannot change what a fixture commits (#3077).
func isolateGit(t *testing.T) {
	t.Helper()
	empty := t.TempDir()
	write(t, filepath.Join(empty, "gitconfig"), "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(empty, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", empty)
}

// repo makes a changelog and fragments in a temporary directory, with an nsgo that names no command's release, and isolates the test's git commands from the user's configuration.
func repo(t *testing.T, changelog string, frags map[string]string) string {
	t.Helper()
	isolateGit(t)
	root := t.TempDir()
	write(t, filepath.Join(root, changelogFile), changelog)
	write(t, filepath.Join(root, filepath.FromSlash(delegateFile)), "package main\n\nvar commandReleases = map[string]string{}\n")
	write(t, filepath.Join(root, fragmentDir, readme), "# Changelog fragments\n\n### Not a fragment\n")
	for name, data := range frags {
		write(t, filepath.Join(root, fragmentDir, name), data)
	}
	return root
}

func TestParseFragment(t *testing.T) {
	f, err := parseFragment("x.md", []byte("### Fixed\r\n\r\n- Fix one. (#1 by @alice)\n- Fix two.  \n\n### Added\n- Add `foo; bar. Baz` support. (#2, #3 by @bob, @carol)\n\n### Removed\n- Breaking: Remove `Chip` in favor of `Switch`. (#4 by @alice)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.bullets[kindIndex("Fixed")], "|"); got != "- Fix one. (#1 by @alice)|- Fix two." {
		t.Errorf("fixed bullets %q", got)
	}
	if got := strings.Join(f.bullets[kindIndex("Added")], "|"); got != "- Add `foo; bar. Baz` support. (#2, #3 by @bob, @carol)" {
		t.Errorf("added bullets %q", got)
	}
	if got := strings.Join(f.breaking, "|"); got != "- Remove `Chip` in favor of `Switch`. (#4 by @alice)" {
		t.Errorf("breaking bullets %q", got)
	}
	if len(f.bullets[kindIndex("Removed")]) != 0 {
		t.Errorf("breaking bullet duplicated in Removed: %v", f.bullets[kindIndex("Removed")])
	}

	// Trailing references do not count toward the 120-character body limit.
	body120 := strings.Repeat("a", 120)
	if _, err := parseFragment("x.md", []byte("### Added\n- "+body120+" (#123, #456 by @alice, @bob)\n")); err != nil {
		t.Errorf("120-char body with references rejected: %v", err)
	}

	for data, want := range map[string]string{
		"- No heading.\n":                                        "under a ### <Kind> heading",
		"### Breaking\n- Something.\n":                           "one of Added, Changed",
		"### Improved\n- Something.\n":                           "one of Added, Changed",
		"### fixed\n- Something.\n":                              "one of Added, Changed",
		"## Fixed\n- Something.\n":                               "one of Added, Changed",
		"### Fixed\n- One line\n  continued\n":                   "only ### <Kind> headings",
		"### Changed\n- Breaking: Rename `A`.\n  ```go\n  ```\n": "only ### <Kind> headings",
		"### Added\n- Breaking: Not allowed under Added.\n":      "under ### Changed or ### Removed",
		"### Changed\n- Breaking:   \n":                          "must describe the breaking change",
		"### Fixed\n- " + strings.Repeat("a", 121) + "\n":        "limit 120",
		"### Fixed\n- Fix one; fix two.\n":                       "contains a semicolon",
		"### Fixed\n- Fix one. Fix two.\n":                       "has multiple sentences",
		"### Fixed\n":                                            "no bullets",
		"### Fixed\n-\n":                                         "only ### <Kind> headings",
		"":                                                       "no bullets",
	} {
		if _, err := parseFragment("x.md", []byte(data)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want an error containing %q", data, err, want)
		}
	}
}

func TestReadFragmentsReportsEveryBadFile(t *testing.T) {
	root := repo(t, sample, map[string]string{
		"good.md":      "### Fixed\n- Fix.\n",
		"Bad_Name.md":  "### Fixed\n- Fix.\n",
		"notes.txt":    "### Fixed\n- Fix.\n",
		"no-kind.md":   "- Fix.\n",
		"also-good.md": "### Added\n- Add.\n",
	})
	frags, err := readFragments(root)
	if err == nil {
		t.Fatal("accepted invalid fragments")
	}
	for _, want := range []string{"Bad_Name.md", "notes.txt", "no-kind.md"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	if len(frags) != 2 {
		t.Errorf("read %d valid fragments, want 2", len(frags))
	}
	if frags, err := readFragments(t.TempDir()); err != nil || frags != nil {
		t.Errorf("a missing directory: %v, %v", frags, err)
	}
}

func TestRelease(t *testing.T) {
	root := repo(t, "# Changelog\n", map[string]string{"new.md": "### Added\n- Add new.\n"})
	if err := run(root, []string{"release", "-no-runtime", "-date", "2026-12-01", "0.3.0"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	want := `# Changelog

## [0.3.0] - 2026-12-01

### Highlights

### Added

- Add new.
`
	if got := read(t, filepath.Join(root, changelogFile)); got != want {
		t.Errorf("changelog:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(filepath.Join(root, fragmentDir, "new.md")); !os.IsNotExist(err) {
		t.Errorf("fragment kept: %v", err)
	}
}

// A release emits one flat level of Keep a Changelog headings with Breaking: bullets hoisted into ### Breaking.
func TestReleaseFlatSectionsAndBreaking(t *testing.T) {
	root := repo(t, sample, map[string]string{
		"a.md": "### Fixed\n- Fix a.\n\n### Security\n- Escape a.\n\n### Changed\n- Breaking: Rename `A` to `B`.\n- Improve `C`.\n",
		"b.md": "### Removed\n- Breaking: Drop `D`.\n- Remove old flag.\n\n### Added\n- Add b.\n",
	})
	if err := run(root, []string{"release", "-no-runtime", "-date", "2026-12-01", "0.3.0"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	want := `# Changelog

## [0.3.0] - 2026-12-01

### Highlights

### Breaking

- Rename ` + "`A`" + ` to ` + "`B`" + `.
- Drop ` + "`D`" + `.

### Added

- Add b.

### Changed

- Improve ` + "`C`" + `.

### Removed

- Remove old flag.

### Fixed

- Fix a.

### Security

- Escape a.

## [0.2.0] - 2026-11-19

- Add something released.
`
	if got := read(t, filepath.Join(root, changelogFile)); got != want {
		t.Errorf("changelog:\n%s\nwant:\n%s", got, want)
	}
}

func TestReleaseDefaultsToToday(t *testing.T) {
	root := repo(t, sample, map[string]string{"new.md": "### Fixed\n- Fix one.\n"})
	if err := run(root, []string{"release", "-no-runtime", "0.3.0-rc.1"}, time.Date(2026, 12, 2, 23, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(root, changelogFile)); !strings.Contains(got, "\n## [0.3.0-rc.1] - 2026-12-02\n\n### Highlights\n\n### Fixed\n\n- Fix one.\n") {
		t.Errorf("changelog:\n%s", got)
	}
}

func TestReleaseRefusesBeforeTouchingFragments(t *testing.T) {
	for _, tc := range []struct {
		changelog string
		args      []string
		want      string
	}{
		{sample, []string{"release", "-no-runtime", "0.2.0"}, "already has"},
		{sample, []string{"release", "-no-runtime", "v0.3.0"}, "is not X.Y.Z"},
		{sample, []string{"release", "-no-runtime", "-date", "12/01/2026", "0.3.0"}, "is not YYYY-MM-DD"},
		{"# Changelog\n\n## [Unreleased]\n", []string{"release", "-no-runtime", "0.3.0"}, "must not have a ## [Unreleased]"},
		{"No heading\n", []string{"release", "-no-runtime", "0.3.0"}, `has no "# Changelog"`},
	} {
		root := repo(t, tc.changelog, map[string]string{"new.md": "### Added\n- Add new.\n"})
		if err := run(root, tc.args, time.Now()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v, want %q", tc.args, err, tc.want)
		}
		if got := read(t, filepath.Join(root, changelogFile)); got != tc.changelog {
			t.Errorf("%v rewrote the changelog", tc.args)
		}
		if _, err := os.Stat(filepath.Join(root, fragmentDir, "new.md")); err != nil {
			t.Errorf("%v removed the fragment: %v", tc.args, err)
		}
	}
	empty := repo(t, "# Changelog\n", nil)
	if err := run(empty, []string{"release", "-no-runtime", "0.3.0"}, time.Now()); err == nil || !strings.Contains(err.Error(), "nothing to release") {
		t.Errorf("empty release: %v", err)
	}
}

// A release refuses while nsgo names, for a command, a release that is neither tagged nor this one, which would send users to a version without the command.
func TestReleaseChecksCommandReleases(t *testing.T) {
	root := repo(t, sample, map[string]string{"new.md": "### Added\n- Add new.\n"})
	for _, args := range [][]string{{"init", "-q"}, {"commit", "-q", "--allow-empty", "-m", "base"}, {"tag", "v0.2.0"}} {
		config := []string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false"}
		if out, err := exec.Command("git", append(config, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	commands := func(releases string) {
		write(t, filepath.Join(root, filepath.FromSlash(delegateFile)), "package main\n\nvar commandReleases = map[string]string{"+releases+"}\n")
	}
	for _, tc := range []struct{ releases, version, want string }{
		{`"add": "v0.2.5", "old": "v0.2.0"`, "0.3.0", "names releases that are neither tagged nor v0.3.0 (add: v0.2.5): set them to v0.3.0"},
		{`"add": "v0.3.0"`, "0.3.1", "(add: v0.3.0)"},
	} {
		commands(tc.releases)
		if err := run(root, []string{"release", "-no-runtime", tc.version}, time.Now()); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s at %s: %v, want %q", tc.releases, tc.version, err, tc.want)
		}
		if got := read(t, filepath.Join(root, changelogFile)); got != sample {
			t.Errorf("%s at %s rewrote the changelog", tc.releases, tc.version)
		}
	}
	// A tagged release, this one and the one a pre-release leads to pass.
	commands(`"add": "v0.3.0", "old": "v0.2.0"`)
	if err := run(root, []string{"release", "-no-runtime", "-date", "2026-12-01", "0.3.0-rc.1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := checkCommandReleases(root, "0.3.0"); err != nil {
		t.Error(err)
	}
}

// The repository's commandReleases is read as the release reads it.
func TestRepositoryCommandReleases(t *testing.T) {
	root := filepath.Join("..", "..")
	err := checkCommandReleases(root, "999.0.0")
	if err != nil && !strings.Contains(err.Error(), "neither tagged nor") {
		t.Fatal(err)
	}
}

// TestRepositoryFragments keeps the repository's own fragments valid, so a malformed one fails the pull request that adds it rather than the release.
func TestRepositoryFragments(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, changelogFile)); err != nil {
		t.Skipf("no source checkout: %v", err)
	}
	if _, err := readFragments(root); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(root, fragmentDir, readme)); err != nil {
		t.Error(err)
	}
	if _, _, err := splitChangelog(read(t, filepath.Join(root, changelogFile))); err != nil {
		t.Error(err)
	}
}
