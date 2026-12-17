// Command changelog validates changelog.d fragments and cuts a release section in CHANGELOG.md: each pull request adds a file to changelog.d instead of editing CHANGELOG.md so branches do not conflict, and a release folds the fragments into CHANGELOG.md.
//
//	go run ./tools/changelog check
//	go run ./tools/changelog release [-date YYYY-MM-DD] [-no-runtime] X.Y.Z
//
// check validates the fragments; release folds them into a flat `## [X.Y.Z] - YYYY-MM-DD` section under `# Changelog` and deletes them, once every release nsgo names for a command (commandReleases in cmd/nsgo/delegate.go) is a tag or this release, and after replacing a stale Android runtime with one the android-runtime.yml workflow builds on main (runtime.go), unless -no-runtime.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	changelogFile = "CHANGELOG.md"
	fragmentDir   = "changelog.d"
	// readme explains the directory to contributors; it is not a fragment and keeps the directory in Git when no fragment is left.
	readme            = "README.md"
	changelogHeading  = "# Changelog"
	highlightsHeading = "### Highlights"
	breakingPrefix    = "Breaking:"
	bulletLimit       = 120
)

// kinds are Keep a Changelog's six fragment types, in the order a release lists their sections.
var kinds = []string{"Added", "Changed", "Deprecated", "Removed", "Fixed", "Security"}

var (
	fragmentName    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	versionRE       = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	referencesRE    = regexp.MustCompile(`\s*\((?:[\w./-]*#\d+|@[\w-]+|by|[,\s])+\)\.?$`)
	semicolonRE     = regexp.MustCompile(`;\s`)
	multiSentenceRE = regexp.MustCompile(`[.!?]\s+[A-Z]`)
	unreleasedRE    = regexp.MustCompile(`(?i)^##\s+\[Unreleased\]\s*$`)
)

// fragment is one file of changelog.d: its Breaking: bullets and its non-breaking bullets by kind.
type fragment struct {
	name     string
	breaking []string
	bullets  [][]string
}

func main() {
	if err := run(".", os.Args[1:], time.Now()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() error {
	return errors.New("usage: changelog check | release [-date YYYY-MM-DD] [-no-runtime] X.Y.Z")
}

func run(root string, args []string, now time.Time) error {
	if len(args) == 0 {
		return usage()
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "check":
		if len(rest) != 0 {
			return usage()
		}
		frags, err := readFragments(root)
		if err != nil {
			return err
		}
		fmt.Printf("%d changelog fragments\n", len(frags))
		return nil
	case "release":
		fs := flag.NewFlagSet("release", flag.ContinueOnError)
		date := fs.String("date", now.UTC().Format(time.DateOnly), "the release's date")
		noRuntime := fs.Bool("no-runtime", false, "leave the Android runtime as committed rather than rebuilding it when its Java changed")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return usage()
		}
		var rt *rebuild
		if !*noRuntime {
			rt = newRebuild()
		}
		return release(root, fs.Arg(0), *date, rt)
	}
	return usage()
}

func kindIndex(name string) int {
	return slices.Index(kinds, name)
}

// stripInlineCode removes inline backtick spans so punctuation checks ignore code literals.
func stripInlineCode(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != '`' {
			b.WriteByte(s[i])
			i++
			continue
		}
		end := i
		for end < len(s) && s[end] == '`' {
			end++
		}
		ticks := s[i:end]
		if closeIdx := strings.Index(s[end:], ticks); closeIdx >= 0 {
			i = end + closeIdx + len(ticks)
			continue
		}
		b.WriteString(ticks)
		i = end
	}
	return b.String()
}

func validateBullet(location, text string) error {
	body := strings.TrimSpace(referencesRE.ReplaceAllString(text, ""))
	if n := utf8.RuneCountInString(body); n > bulletLimit {
		return fmt.Errorf("%s: fragment entry has %d characters (limit %d); state only the user-visible outcome", location, n, bulletLimit)
	}
	plain := stripInlineCode(body)
	if semicolonRE.MatchString(plain) {
		return fmt.Errorf("%s: fragment entry contains a semicolon; keep each bullet to one short sentence", location)
	}
	if multiSentenceRE.MatchString(plain) {
		return fmt.Errorf("%s: fragment entry has multiple sentences; keep each bullet to one short sentence", location)
	}
	return nil
}

// parseFragment reads a fragment: "### <Kind>" headings, each followed by single-line "- " bullets.
// Breaking changes appear under ### Changed or ### Removed with a "Breaking:" prefix.
func parseFragment(name string, data []byte) (fragment, error) {
	f := fragment{name: name, bullets: make([][]string, len(kinds))}
	kind, count := -1, 0
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			continue
		}
		loc := fmt.Sprintf("%s:%d", name, i+1)
		switch {
		case strings.HasPrefix(line, "#"):
			title, ok := strings.CutPrefix(line, "### ")
			kind = -1
			if ok {
				kind = kindIndex(title)
			}
			if kind < 0 {
				return f, fmt.Errorf("%s: heading must be ### followed by one of %s", loc, strings.Join(kinds, ", "))
			}
		case strings.HasPrefix(line, "- ") && strings.TrimSpace(line[2:]) != "":
			if kind < 0 {
				return f, fmt.Errorf("%s: bullet must appear under a ### <Kind> heading", loc)
			}
			text := strings.TrimSpace(line[2:])
			if err := validateBullet(loc, text); err != nil {
				return f, err
			}
			if rest, ok := strings.CutPrefix(text, breakingPrefix); ok {
				if kinds[kind] != "Changed" && kinds[kind] != "Removed" {
					return f, fmt.Errorf("%s: Breaking: bullets belong under ### Changed or ### Removed", loc)
				}
				rest = strings.TrimSpace(rest)
				if rest == "" {
					return f, fmt.Errorf("%s: Breaking: bullet must describe the breaking change", loc)
				}
				f.breaking = append(f.breaking, "- "+rest)
			} else {
				f.bullets[kind] = append(f.bullets[kind], "- "+text)
			}
			count++
		default:
			return f, fmt.Errorf("%s: a fragment holds only ### <Kind> headings and single-line \"- \" bullets", loc)
		}
	}
	if count == 0 {
		return f, fmt.Errorf("%s: no bullets", name)
	}
	return f, nil
}

// readFragments reads changelog.d in name order, reporting every invalid file at once.
func readFragments(root string) ([]fragment, error) {
	entries, err := os.ReadDir(filepath.Join(root, fragmentDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var frags []fragment
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if name == readme {
			continue
		}
		if e.IsDir() || !fragmentName.MatchString(name) {
			errs = append(errs, fmt.Errorf("%s/%s: a fragment is a file named in kebab case ending in .md, such as keep-caret-after-paste.md", fragmentDir, name))
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, fragmentDir, name))
		if err != nil {
			return nil, err
		}
		f, err := parseFragment(fragmentDir+"/"+name, data)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		frags = append(frags, f)
	}
	return frags, errors.Join(errs...)
}

// splitChangelog validates that CHANGELOG.md starts with "# Changelog" and has no "## [Unreleased]" heading,
// returning the header text before the first "## " section and the remaining text from that section onward.
func splitChangelog(text string) (head, tail string, err error) {
	lines := strings.SplitAfter(text, "\n")
	hasTitle := false
	firstRelease := len(lines)
	for i, l := range lines {
		trimmed := strings.TrimRight(l, " \t\r\n")
		if trimmed == changelogHeading {
			hasTitle = true
		}
		if unreleasedRE.MatchString(trimmed) {
			return "", "", fmt.Errorf("%s must not have a ## [Unreleased] heading; record unreleased changes in %s/", changelogFile, fragmentDir)
		}
		if firstRelease == len(lines) && strings.HasPrefix(l, "## ") {
			firstRelease = i
		}
	}
	if !hasTitle {
		return "", "", fmt.Errorf("%s has no %q heading", changelogFile, changelogHeading)
	}
	return strings.TrimRight(strings.Join(lines[:firstRelease], ""), " \t\r\n"), strings.Join(lines[firstRelease:], ""), nil
}

// removeFragments deletes the fragments a changelog now holds.
func removeFragments(root string, frags []fragment) error {
	for _, f := range frags {
		if err := os.Remove(filepath.Join(root, f.name)); err != nil {
			return err
		}
	}
	return nil
}

// releaseNotes builds one flat level of Keep a Changelog sections from the fragments:
// an empty ### Highlights, then non-empty ### Breaking, ### Added, ### Changed,
// ### Deprecated, ### Removed, ### Fixed, and ### Security.
func releaseNotes(frags []fragment) (notes []string, bullets int) {
	notes = []string{highlightsHeading}
	var breakingLines []string
	for _, f := range frags {
		breakingLines = append(breakingLines, f.breaking...)
	}
	if len(breakingLines) > 0 {
		bullets += len(breakingLines)
		notes = append(notes, "", "### Breaking", "")
		notes = append(notes, breakingLines...)
	}
	for k, kind := range kinds {
		var lines []string
		for _, f := range frags {
			lines = append(lines, f.bullets[k]...)
		}
		if len(lines) == 0 {
			continue
		}
		bullets += len(lines)
		notes = append(notes, "", "### "+kind, "")
		notes = append(notes, lines...)
	}
	return notes, bullets
}

// cut inserts a new "## [version] - date" section under "# Changelog" built from frags.
func cut(text, version, date string, frags []fragment) (string, error) {
	if !versionRE.MatchString(version) {
		return "", fmt.Errorf("version %q is not X.Y.Z or X.Y.Z-suffix", version)
	}
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "", fmt.Errorf("date %q is not YYYY-MM-DD", date)
	}
	heading := "## [" + version + "]"
	for l := range strings.SplitSeq(text, "\n") {
		l = strings.TrimRight(l, " \t\r")
		if l == heading || strings.HasPrefix(l, heading+" ") {
			return "", fmt.Errorf("%s already has a %s section", changelogFile, heading)
		}
	}
	head, tail, err := splitChangelog(text)
	if err != nil {
		return "", err
	}
	notes, n := releaseNotes(frags)
	if n == 0 {
		return "", fmt.Errorf("%s has no fragments: nothing to release", fragmentDir)
	}
	var b strings.Builder
	b.WriteString(head)
	b.WriteString("\n\n")
	b.WriteString(heading + " - " + date + "\n\n")
	b.WriteString(strings.Join(notes, "\n") + "\n")
	if tail != "" {
		b.WriteString("\n")
		b.WriteString(tail)
	}
	return b.String(), nil
}

// release cuts the version's section; with rt, it first brings the Android runtime up to date with its Java, so the release's pull request carries the files release.yml checks.
func release(root, version, date string, rt *rebuild) error {
	path := filepath.Join(root, changelogFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Cut a copy first, so a bad version or an existing section leaves the fragments in place.
	frags, err := readFragments(root)
	if err != nil {
		return err
	}
	text, err := cut(string(data), version, date, frags)
	if err != nil {
		return err
	}
	if err := checkCommandReleases(root, version); err != nil {
		return err
	}
	if rt != nil {
		if err := rt.refresh(root); err != nil {
			return err
		}
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return err
	}
	if err := removeFragments(root, frags); err != nil {
		return err
	}
	fmt.Printf("collected %d fragments and wrote the %s section of %s; edit for clarity, write highlights and migration notes if needed, then merge and run release.yml with %s\n", len(frags), version, changelogFile, version)
	return nil
}

// delegateFile holds commandReleases, the release in which each of nsgo's newer commands first ships, which an installed nsgo names to a module that pins an older one.
const delegateFile = "cmd/nsgo/delegate.go"

// checkCommandReleases refuses a release while commandReleases names a release that neither is tagged nor is this one, X.Y.Z or the X.Y.Z a pre-release leads to: a command added for one release and shipped in another would send users to a version without it.
func checkCommandReleases(root, version string) error {
	path := filepath.Join(root, filepath.FromSlash(delegateFile))
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return err
	}
	var releases map[string]string
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || spec.Names[0].Name != "commandReleases" || len(spec.Values) != 1 {
			return true
		}
		if lit, ok := spec.Values[0].(*ast.CompositeLit); ok {
			releases = map[string]string{}
			for _, elt := range lit.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				k, kerr := stringLiteral(kv.Key)
				v, verr := stringLiteral(kv.Value)
				if kerr == nil && verr == nil {
					releases[k] = v
				}
			}
		}
		return false
	})
	if releases == nil {
		return fmt.Errorf("%s has no commandReleases map literal", delegateFile)
	}
	this, _, _ := strings.Cut(version, "-")
	var stale []string
	for cmd, release := range releases {
		if release == "v"+version || release == "v"+this {
			continue
		}
		if _, err := git(root, "rev-parse", "-q", "--verify", "refs/tags/"+release+"^{commit}"); err == nil {
			continue
		}
		stale = append(stale, fmt.Sprintf("%s: %s", cmd, release))
	}
	if len(stale) == 0 {
		return nil
	}
	slices.Sort(stale)
	return fmt.Errorf("%s's commandReleases names releases that are neither tagged nor v%s (%s): set them to v%s, or fetch the tags with git fetch --tags", delegateFile, this, strings.Join(stale, ", "), this)
}

// stringLiteral is the value of the Go string literal e.
func stringLiteral(e ast.Expr) (string, error) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", errors.New("not a string literal")
	}
	return strconv.Unquote(lit.Value)
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}
