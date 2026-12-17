// Command apidiff validates NSGo's public API stability manifest and detects
// incompatible public Go API changes in stable packages across Git revisions.
//
//	go run ./tools/apidiff validate [-manifest api-stability.yaml]
//	go run ./tools/apidiff diff -base REV [-head REV] [-manifest api-stability.yaml] [-fail-on-breaking]
//	go run ./tools/apidiff check -base REV [-head REV] [-manifest api-stability.yaml]
//
// validate checks api-stability.yaml completeness and Experimental: doc markers.
// diff reports breaking and additive public API changes between -base and -head (or the working tree).
// check runs validate and diff, and fails if any breaking change in a stable package lacks a new Breaking: entry in changelog.d/.
package main

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func main() {
	if err := run(".", os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() error {
	return errors.New("usage: apidiff validate [-manifest PATH] | diff -base REV [-head REV] [-manifest PATH] [-fail-on-breaking] | check -base REV [-head REV] [-manifest PATH]")
}

func run(root string, args []string, out io.Writer) error {
	if len(args) == 0 {
		return usage()
	}
	switch cmd, rest := args[0], args[1:]; cmd {
	case "validate":
		fs := flag.NewFlagSet("validate", flag.ContinueOnError)
		manifest := fs.String("manifest", defaultManifestPath, "path to api-stability.yaml")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return usage()
		}
		m, err := validateManifest(root, *manifest)
		if err != nil {
			return err
		}
		stable, exp := countTiers(m)
		fmt.Fprintf(out, "valid %s: %d stable, %d experimental public packages\n", *manifest, stable, exp)
		return nil

	case "diff":
		fs := flag.NewFlagSet("diff", flag.ContinueOnError)
		base := fs.String("base", "", "base git revision to compare against")
		head := fs.String("head", "", "head git revision (empty compares the working tree)")
		manifest := fs.String("manifest", defaultManifestPath, "path to api-stability.yaml")
		failOnBreaking := fs.Bool("fail-on-breaking", false, "exit non-zero when breaking changes in stable packages are detected")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() != 0 || *base == "" {
			return usage()
		}
		rep, err := compareRepo(root, *base, *head, *manifest)
		if err != nil {
			return err
		}
		printReport(out, rep)
		if *failOnBreaking && len(rep.Diff.Breaking) > 0 {
			return fmt.Errorf("detected %d breaking change(s) in stable packages", len(rep.Diff.Breaking))
		}
		return nil

	case "check":
		fs := flag.NewFlagSet("check", flag.ContinueOnError)
		base := fs.String("base", "", "base git revision to compare against")
		head := fs.String("head", "", "head git revision (empty compares the working tree)")
		manifest := fs.String("manifest", defaultManifestPath, "path to api-stability.yaml")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if fs.NArg() != 0 || *base == "" {
			return usage()
		}
		if *head == "" {
			if _, err := validateManifest(root, *manifest); err != nil {
				return err
			}
		}
		rep, err := compareRepo(root, *base, *head, *manifest)
		if err != nil {
			return err
		}
		printReport(out, rep)
		return enforcePolicy(rep)
	}
	return usage()
}

func countTiers(m *Manifest) (stable, experimental int) {
	for _, tier := range m.Packages {
		if tier == TierStable {
			stable++
		} else {
			experimental++
		}
	}
	return stable, experimental
}

// RepoDiffReport holds the result of comparing two revisions of a repository.
type RepoDiffReport struct {
	Base               string
	Head               string
	Diff               DiffResult
	NewBreakingEntries []string
}

func printReport(out io.Writer, rep *RepoDiffReport) {
	if len(rep.Diff.Breaking) == 0 && len(rep.Diff.Additive) == 0 && len(rep.Diff.Experimental) == 0 {
		fmt.Fprintln(out, "no public API changes")
		return
	}
	for _, c := range rep.Diff.Breaking {
		fmt.Fprintln(out, c.String())
	}
	for _, c := range rep.Diff.Additive {
		fmt.Fprintln(out, c.String())
	}
	for _, c := range rep.Diff.Experimental {
		fmt.Fprintln(out, c.String())
	}
}

func enforcePolicy(rep *RepoDiffReport) error {
	if len(rep.Diff.Breaking) == 0 {
		return nil
	}
	if len(rep.NewBreakingEntries) > 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "detected %d breaking public API change(s) in stable packages without a new \"Breaking:\" entry in changelog.d/:\n", len(rep.Diff.Breaking))
	for _, c := range rep.Diff.Breaking {
		fmt.Fprintf(&b, "  - %s: %s\n", c.Package, c.Message)
	}
	b.WriteString("Record each breaking change under \"### Changed\" or \"### Removed\" with a \"Breaking:\" prefix in changelog.d/<slug>.md (see docs/architecture/api-stability.md and changelog.d/README.md).")
	return errors.New(b.String())
}

// compareRepo diffs public packages changed between base and head (or the
// working tree when head is empty) and inspects changelog.d/ for new Breaking
// entries.
func compareRepo(root, base, head, manifestPath string) (*RepoDiffReport, error) {
	baseSHA, err := gitOutput(root, "rev-parse", "--verify", "--end-of-options", base+"^{commit}")
	if err != nil {
		return nil, err
	}
	baseSHA = strings.TrimSpace(baseSHA)

	headSHA := ""
	if head != "" {
		h, err := gitOutput(root, "rev-parse", "--verify", "--end-of-options", head+"^{commit}")
		if err != nil {
			return nil, err
		}
		headSHA = strings.TrimSpace(h)
	}

	headManifest, err := loadManifestAtRev(root, headSHA, manifestPath)
	if err != nil {
		return nil, err
	}
	// Base may predate api-stability.yaml (for example, the PR introducing it).
	baseManifest, baseHasManifest, err := loadOptionalManifestAtRev(root, baseSHA, manifestPath)
	if err != nil {
		return nil, err
	}

	changedFiles, err := gitChangedFiles(root, baseSHA, headSHA)
	if err != nil {
		return nil, err
	}

	touchedPkgs := map[string]bool{}
	for _, file := range changedFiles {
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			continue
		}
		dir := path.Dir(file)
		pkg := normalizePkgPath(dir)
		if isPublicPackagePath(pkg) {
			touchedPkgs[pkg] = true
		}
	}

	var diff DiffResult

	// Check tier transitions and removed stable packages when base had a manifest.
	if baseHasManifest {
		for _, pkg := range sortedKeys(baseManifest.Packages) {
			baseTier := baseManifest.Packages[pkg]
			if baseTier != TierStable {
				continue
			}
			headTier, ok := headManifest.Packages[pkg]
			if !ok {
				diff.Breaking = append(diff.Breaking, Change{
					Package:  pkg,
					Tier:     TierStable,
					Breaking: true,
					Message:  "removed stable package",
				})
				continue
			}
			if headTier != TierStable {
				diff.Breaking = append(diff.Breaking, Change{
					Package:  pkg,
					Tier:     TierStable,
					Breaking: true,
					Message:  fmt.Sprintf("downgraded package tier from %s to %s", baseTier, headTier),
				})
			}
		}
	}

	// Diff all touched public packages present in headManifest (or previously stable).
	for _, pkg := range sortedKeys(touchedPkgs) {
		tier, inHead := headManifest.Packages[pkg]
		if !inHead {
			if baseHasManifest && baseManifest.Packages[pkg] == TierStable {
				// Already reported above as removed stable package.
				continue
			}
			continue
		}
		oldFiles, err := readPackageFilesAtRev(root, baseSHA, pkg)
		if err != nil {
			return nil, fmt.Errorf("read %s at %s: %w", pkg, baseSHA, err)
		}
		newFiles, err := readPackageFilesAtRev(root, headSHA, pkg)
		if err != nil {
			return nil, fmt.Errorf("read %s at head: %w", pkg, err)
		}
		// A brand-new package has no files at base; all symbols are additive.
		oldAPI, err := extractPackageAPI(oldFiles)
		if err != nil {
			return nil, fmt.Errorf("extract %s at %s: %w", pkg, baseSHA, err)
		}
		newAPI, err := extractPackageAPI(newFiles)
		if err != nil {
			return nil, fmt.Errorf("extract %s at head: %w", pkg, err)
		}
		br, ad := diffPackageAPI(pkg, tier, oldAPI, newAPI)
		if tier == TierExperimental {
			diff.Experimental = append(diff.Experimental, br...)
			diff.Experimental = append(diff.Experimental, ad...)
		} else {
			diff.Breaking = append(diff.Breaking, br...)
			diff.Additive = append(diff.Additive, ad...)
		}
	}
	diff.sort()

	baseChangelog, err := readChangelogFilesAtRev(root, baseSHA)
	if err != nil {
		return nil, err
	}
	headChangelog, err := readChangelogFilesAtRev(root, headSHA)
	if err != nil {
		return nil, err
	}
	newBreaking := newBreakingBullets(baseChangelog, headChangelog)

	return &RepoDiffReport{
		Base:               baseSHA,
		Head:               headSHA,
		Diff:               diff,
		NewBreakingEntries: newBreaking,
	}, nil
}

func loadManifestAtRev(root, rev, manifestPath string) (*Manifest, error) {
	if rev == "" {
		return readManifest(root, manifestPath)
	}
	data, ok, err := gitReadFile(root, rev, filepath.ToSlash(manifestPath))
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%s not found at %s", manifestPath, rev)
	}
	return parseManifest(data)
}

func loadOptionalManifestAtRev(root, rev, manifestPath string) (*Manifest, bool, error) {
	data, ok, err := gitReadFile(root, rev, filepath.ToSlash(manifestPath))
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, false, nil
	}
	m, err := parseManifest(data)
	if err != nil {
		return nil, false, err
	}
	return m, true, nil
}

func gitChangedFiles(root, baseSHA, headSHA string) ([]string, error) {
	args := []string{"diff", "--name-only", "--no-renames", "-z", baseSHA}
	if headSHA != "" {
		args = append(args, headSHA)
	}
	out, err := gitOutput(root, args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for f := range strings.SplitSeq(out, "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	// Include untracked Go files when comparing against the working tree.
	if headSHA == "" {
		untracked, err := gitOutput(root, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		for f := range strings.SplitSeq(untracked, "\x00") {
			if f != "" {
				files = append(files, f)
			}
		}
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

func readPackageFilesAtRev(root, rev, relPkg string) (map[string][]byte, error) {
	files := map[string][]byte{}
	if rev == "" {
		dir := root
		if relPkg != "." {
			dir = filepath.Join(root, filepath.FromSlash(relPkg))
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, err
			}
			files[e.Name()] = data
		}
		return files, nil
	}

	treeSpec := rev
	if relPkg != "." {
		treeSpec = rev + ":" + relPkg
	}
	return gitReadTreeFiles(root, treeSpec, func(name string) bool {
		return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	})
}

func readChangelogFilesAtRev(root, rev string) (map[string][]byte, error) {
	files := map[string][]byte{}
	if rev == "" {
		dir := filepath.Join(root, changelogDir)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !isFragmentFile(e.Name()) {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, err
			}
			files[e.Name()] = data
		}
		return files, nil
	}

	return gitReadTreeFiles(root, rev+":"+changelogDir, isFragmentFile)
}

// gitReadTreeFiles reads all direct blob entries matching match in treeSpec
// using one git ls-tree call and one git cat-file --batch call.
func gitReadTreeFiles(root, treeSpec string, match func(name string) bool) (map[string][]byte, error) {
	files := map[string][]byte{}
	out, err := gitOutput(root, "ls-tree", "-z", treeSpec)
	if err != nil {
		// Missing tree at rev (e.g. brand-new package or changelog.d not yet created).
		return files, nil
	}
	type blobRef struct {
		name string
		sha  string
	}
	var refs []blobRef
	for entry := range strings.SplitSeq(out, "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok || !match(name) {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) < 3 || fields[1] != "blob" {
			continue
		}
		refs = append(refs, blobRef{name: name, sha: fields[2]})
	}
	if len(refs) == 0 {
		return files, nil
	}
	var stdin bytes.Buffer
	for _, r := range refs {
		stdin.WriteString(r.sha)
		stdin.WriteByte('\n')
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = root
	cmd.Stdin = &stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git cat-file --batch (%s): %v: %s", treeSpec, err, strings.TrimSpace(stderr.String()))
	}
	br := bufio.NewReader(&stdout)
	for _, r := range refs {
		header, err := br.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("read git batch header for %s: %w", r.name, err)
		}
		parts := strings.Fields(header)
		if len(parts) < 3 || parts[1] != "blob" {
			return nil, fmt.Errorf("unexpected git batch header for %s: %q", r.name, strings.TrimSpace(header))
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil {
			return nil, fmt.Errorf("parse git blob size for %s: %w", r.name, err)
		}
		buf := make([]byte, size)
		if _, err := io.ReadFull(br, buf); err != nil {
			return nil, fmt.Errorf("read git blob %s: %w", r.name, err)
		}
		// Consume trailing newline emitted by git cat-file --batch.
		if _, err := br.ReadByte(); err != nil {
			return nil, fmt.Errorf("read git batch separator for %s: %w", r.name, err)
		}
		files[r.name] = buf
	}
	return files, nil
}

func gitReadFile(root, rev, gitPath string) ([]byte, bool, error) {
	spec := rev + ":" + gitPath
	if _, err := gitOutput(root, "cat-file", "-e", spec); err != nil {
		return nil, false, nil
	}
	cmd := exec.Command("git", "show", spec)
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, false, fmt.Errorf("git show %s: %v: %s", spec, err, strings.TrimSpace(stderr.String()))
	}
	return out, true, nil
}

func gitOutput(dir string, args ...string) (string, error) {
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
