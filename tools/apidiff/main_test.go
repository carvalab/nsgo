package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mustExtract(t *testing.T, src string) *PackageAPI {
	t.Helper()
	api, err := extractPackageAPI(map[string][]byte{"pkg.go": []byte(src)})
	if err != nil {
		t.Fatalf("extractPackageAPI: %v", err)
	}
	return api
}

func TestDiffBreakingAndAdditiveSymbols(t *testing.T) {
	baseSrc := `package demo

import t "time"

type Mode uint8

const (
	ModeAuto Mode = iota
	ModeDark
)

var DefaultTimeout t.Duration

type Button struct {
	Label string
	Count int
	state bool
}

func (b Button) Render() string { return b.Label }
func (b *Button) Reset()        {}

type OpenHandler interface {
	Handle(name string) error
}

type SealedView interface {
	Title() string
	isView()
}

type Box[T comparable] struct {
	Value T
}

func (b *Box[T]) Get() T { return b.Value }

func Parse(input string, limit int) (int, error) { return 0, nil }
func Clone[T any](v T) T                         { return v }
`

	t.Run("compatible refactors produce zero breaking changes", func(t *testing.T) {
		headSrc := `package demo

import "time"

type Mode byte

const (
	ModeAuto Mode = iota
	ModeDark
	ModeLight
)

var DefaultTimeout time.Duration
var DefaultRetries int

type Button struct {
	Label    string
	Count    int
	Disabled bool
	extra    int
}

func (b Button) Render() string { return b.Label }
func (b Button) Reset()         {} // widened *Button -> Button is compatible

type OpenHandler interface {
	Handle(renamed string) error
}

type SealedView interface {
	Title() string
	Subtitle() string
	isView()
}

type Box[V comparable] struct {
	Value V
}

func (b *Box[V]) Get() V { return b.Value }

func Parse(raw string, maxItems int) (n int, err error) { return 0, nil }
func Clone[V interface{}](item V) V                     { return item }
func Added(x int) int                                   { return x }
`
		br, ad := diffPackageAPI("demo", TierStable, mustExtract(t, baseSrc), mustExtract(t, headSrc))
		if len(br) != 0 {
			t.Fatalf("unexpected breaking changes: %v", br)
		}
		if len(ad) == 0 {
			t.Fatal("expected additive changes to be recorded")
		}
	})

	t.Run("removed symbols", func(t *testing.T) {
		headSrc := `package demo

type Button struct {
	Label string
}
`
		br, _ := diffPackageAPI("demo", TierStable, mustExtract(t, baseSrc), mustExtract(t, headSrc))
		joined := joinChanges(br)
		for _, want := range []string{
			"removed func Parse",
			"removed func Clone",
			"removed type Mode",
			"removed type OpenHandler",
			"removed type SealedView",
			"removed type Box",
			"removed method Button.Render",
			"removed method Button.Reset",
			"removed method Box.Get",
			"removed var DefaultTimeout",
			"removed const ModeAuto",
			"removed const ModeDark",
			"removed field Button.Count",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("missing breaking diagnostic %q in:\n%s", want, joined)
			}
		}
	})

	t.Run("changed signatures fields and receivers", func(t *testing.T) {
		headSrc := `package demo

import "time"

type Mode int

const (
	ModeAuto Mode = iota
	ModeDark
)

var DefaultTimeout int64

type Button struct {
	Label string
	Count int64
}

func (b *Button) Render() string { return b.Label } // value -> pointer breaks
func (b *Button) Reset() error   { return nil }     // return type changed

type OpenHandler interface {
	Handle(name string) error
	Close() error // adding to open interface breaks implementors
}

type SealedView interface {
	Title() int // return type changed
	isView()
}

type Box[T any] struct { // constraint changed comparable -> any
	Value T
}

func (b *Box[T]) Get() (T, bool) { return b.Value, true }

func Parse(input []byte, limit int) (int, error) { return 0, nil }
func Clone[T any](v T) T                         { return v }
`
		br, _ := diffPackageAPI("demo", TierStable, mustExtract(t, baseSrc), mustExtract(t, headSrc))
		joined := joinChanges(br)
		for _, want := range []string{
			"changed type Mode: uint8 -> int",
			"changed var DefaultTimeout:",
			"changed field Button.Count: int -> int64",
			"changed method Button.Render receiver from value (Button) to pointer (*Button)",
			"changed method Button.Reset:",
			"added method OpenHandler.Close to open interface OpenHandler",
			"changed interface method SealedView.Title: () string -> () int",
			"changed type parameters of Box: [T0 comparable] -> [T0 any]",
			"changed method Box.Get:",
			"changed func Parse:",
		} {
			if !strings.Contains(joined, want) {
				t.Errorf("missing breaking diagnostic %q in:\n%s", want, joined)
			}
		}
	})
}

func joinChanges(changes []Change) string {
	lines := make([]string, len(changes))
	for i, c := range changes {
		lines[i] = c.String()
	}
	return strings.Join(lines, "\n")
}

func isolateGit(t *testing.T) {
	t.Helper()
	empty := t.TempDir()
	writeTestFile(t, filepath.Join(empty, "gitconfig"), "")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(empty, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", empty)
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initFixtureRepo(t *testing.T) (root string, baseSHA string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	isolateGit(t)
	root = t.TempDir()
	writeTestFile(t, filepath.Join(root, "go.mod"), "module example.com/testmod\n\ngo 1.27.5\n")
	writeTestFile(t, filepath.Join(root, "api-stability.yaml"), `version: 1
packages:
  stablepkg: stable
  exppkg: experimental
`)
	writeTestFile(t, filepath.Join(root, "stablepkg/stable.go"), `// Package stablepkg is stable.
package stablepkg

type Config struct {
	Name string
	Port int
}

func Start(cfg Config) error { return nil }
`)
	writeTestFile(t, filepath.Join(root, "exppkg/exp.go"), `// Package exppkg is experimental.
//
// Experimental: subject to change.
package exppkg

func Run(x int) {}
`)
	writeTestFile(t, filepath.Join(root, "changelog.d/README.md"), "# Changelog fragments\n")
	writeTestFile(t, filepath.Join(root, "changelog.d/old-break.md"), "### Changed\n\n- Breaking: Pre-existing unrelated breaking entry on main.\n")

	runGit(t, root, "init", "-q", "-b", "main")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "initial")
	baseSHA = runGit(t, root, "rev-parse", "HEAD")
	return root, baseSHA
}

func TestCheckEndToEnd(t *testing.T) {
	t.Run("additive change to stable package passes", func(t *testing.T) {
		root, base := initFixtureRepo(t)
		writeTestFile(t, filepath.Join(root, "stablepkg/stable.go"), `// Package stablepkg is stable.
package stablepkg

type Config struct {
	Name    string
	Port    int
	Timeout int
}

func Start(cfg Config) error { return nil }
func Stop() error            { return nil }
`)
		var out bytes.Buffer
		if err := run(root, []string{"check", "-base", base}, &out); err != nil {
			t.Fatalf("additive change failed: %v\noutput:\n%s", err, out.String())
		}
		if !strings.Contains(out.String(), "added func Stop") || !strings.Contains(out.String(), "added field Config.Timeout") {
			t.Errorf("expected additive changes in output, got:\n%s", out.String())
		}
	})

	t.Run("breaking change to experimental package is exempt from changelog gate", func(t *testing.T) {
		root, base := initFixtureRepo(t)
		writeTestFile(t, filepath.Join(root, "exppkg/exp.go"), `// Package exppkg is experimental.
//
// Experimental: subject to change.
package exppkg

func RunV2(x string) error { return nil }
`)
		var out bytes.Buffer
		if err := run(root, []string{"check", "-base", base}, &out); err != nil {
			t.Fatalf("experimental breaking change should be exempt: %v\noutput:\n%s", err, out.String())
		}
		if !strings.Contains(out.String(), "[experimental/breaking] exppkg: removed func Run") {
			t.Errorf("expected informational experimental change in output, got:\n%s", out.String())
		}
	})

	t.Run("breaking change to stable package requires new Breaking changelog entry", func(t *testing.T) {
		root, base := initFixtureRepo(t)
		// Remove Config.Port without adding a new Breaking: fragment.
		// Even though changelog.d/old-break.md already exists on base, it must NOT satisfy this PR.
		writeTestFile(t, filepath.Join(root, "stablepkg/stable.go"), `// Package stablepkg is stable.
package stablepkg

type Config struct {
	Name string
}

func Start(cfg Config) error { return nil }
`)
		var out bytes.Buffer
		err := run(root, []string{"check", "-base", base}, &out)
		if err == nil {
			t.Fatalf("expected breaking change without new Breaking fragment to fail; output:\n%s", out.String())
		}
		if !strings.Contains(err.Error(), "removed field Config.Port") {
			t.Errorf("error should name removed field Config.Port, got: %v", err)
		}

		// Adding a non-Breaking fragment still fails.
		writeTestFile(t, filepath.Join(root, "changelog.d/remove-port.md"), "### Changed\n\n- Remove Config.Port.\n")
		out.Reset()
		if err := run(root, []string{"check", "-base", base}, &out); err == nil {
			t.Fatal("expected ### Changed fragment without Breaking: prefix not to satisfy breaking change gate")
		}

		// Adding a Breaking: bullet under ### Added still fails.
		writeTestFile(t, filepath.Join(root, "changelog.d/remove-port.md"), "### Added\n\n- Breaking: Remove `stablepkg.Config.Port`.\n")
		out.Reset()
		if err := run(root, []string{"check", "-base", base}, &out); err == nil {
			t.Fatal("expected Breaking: bullet under ### Added not to satisfy breaking change gate")
		}

		// Adding a Breaking: bullet under ### Removed satisfies the gate.
		writeTestFile(t, filepath.Join(root, "changelog.d/remove-port.md"), "### Removed\n\n- Breaking: Remove `stablepkg.Config.Port` in favor of `Name`.\n")
		out.Reset()
		if err := run(root, []string{"check", "-base", base}, &out); err != nil {
			t.Fatalf("expected Breaking: fragment under ### Removed to satisfy gate, got: %v\noutput:\n%s", err, out.String())
		}

		// Adding a Breaking: bullet under ### Changed also satisfies the gate.
		writeTestFile(t, filepath.Join(root, "changelog.d/remove-port.md"), "### Changed\n\n- Breaking: Remove `stablepkg.Config.Port` in favor of `Name`.\n")
		out.Reset()
		if err := run(root, []string{"check", "-base", base}, &out); err != nil {
			t.Fatalf("expected Breaking: fragment under ### Changed to satisfy gate, got: %v\noutput:\n%s", err, out.String())
		}
	})

	t.Run("downgrading stable to experimental requires Breaking entry while promotion passes", func(t *testing.T) {
		root, base := initFixtureRepo(t)
		// Downgrade stablepkg -> experimental (and add its Experimental: marker).
		writeTestFile(t, filepath.Join(root, "api-stability.yaml"), `version: 1
packages:
  stablepkg: experimental
  exppkg: experimental
`)
		writeTestFile(t, filepath.Join(root, "stablepkg/stable.go"), `// Package stablepkg is now experimental.
//
// Experimental: downgraded.
package stablepkg

type Config struct {
	Name string
	Port int
}

func Start(cfg Config) error { return nil }
`)
		var out bytes.Buffer
		err := run(root, []string{"check", "-base", base}, &out)
		if err == nil || !strings.Contains(err.Error(), "downgraded package tier") {
			t.Fatalf("expected downgrade error, got: %v", err)
		}

		// Reset and test promotion: exppkg -> stable (removing Experimental: marker).
		root2, base2 := initFixtureRepo(t)
		writeTestFile(t, filepath.Join(root2, "api-stability.yaml"), `version: 1
packages:
  stablepkg: stable
  exppkg: stable
`)
		writeTestFile(t, filepath.Join(root2, "exppkg/exp.go"), `// Package exppkg is now stable.
package exppkg

func Run(x int) {}
`)
		out.Reset()
		if err := run(root2, []string{"check", "-base", base2}, &out); err != nil {
			t.Fatalf("promotion experimental -> stable failed: %v", err)
		}
	})

	t.Run("validate catches unclassified packages and mismatched Experimental markers", func(t *testing.T) {
		root, _ := initFixtureRepo(t)
		// Add an unclassified public package.
		writeTestFile(t, filepath.Join(root, "unlisted/u.go"), "package unlisted\nfunc F() {}\n")
		var out bytes.Buffer
		err := run(root, []string{"validate"}, &out)
		if err == nil || !strings.Contains(err.Error(), "unclassified public package \"unlisted\"") {
			t.Fatalf("expected unclassified package error, got: %v", err)
		}

		// Remove unlisted and strip Experimental: marker from exppkg.
		if err := os.RemoveAll(filepath.Join(root, "unlisted")); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(root, "exppkg/exp.go"), "// Package exppkg forgot its marker.\npackage exppkg\nfunc Run(x int) {}\n")
		err = run(root, []string{"validate"}, &out)
		if err == nil || !strings.Contains(err.Error(), "lacks an \"Experimental:\" line") {
			t.Fatalf("expected missing Experimental marker error, got: %v", err)
		}

		// Restore exppkg and wrongly mark stablepkg as Experimental:.
		writeTestFile(t, filepath.Join(root, "exppkg/exp.go"), "// Package exppkg.\n//\n// Experimental: ok.\npackage exppkg\nfunc Run(x int) {}\n")
		writeTestFile(t, filepath.Join(root, "stablepkg/stable.go"), "// Package stablepkg.\n//\n// Experimental: wrong.\npackage stablepkg\nfunc Start() {}\n")
		err = run(root, []string{"validate"}, &out)
		if err == nil || !strings.Contains(err.Error(), "stable package \"stablepkg\" carries an \"Experimental:\"") {
			t.Fatalf("expected stable marker mismatch error, got: %v", err)
		}
	})
}

// TestRepositoryAPIStability checks the repository's own api-stability.yaml
// completeness and Experimental: package doc markers.
func TestRepositoryAPIStability(t *testing.T) {
	root := filepath.Join("..", "..")
	if _, err := os.Stat(filepath.Join(root, defaultManifestPath)); err != nil {
		t.Skipf("no source checkout: %v", err)
	}
	if _, err := validateManifest(root, defaultManifestPath); err != nil {
		t.Fatal(err)
	}
}

// TestRepositoryAPIDiff checks public API compatibility against NSGO_APIDIFF_BASE.
// The quality workflow sets NSGO_APIDIFF_BASE to the merge group's base commit.
func TestRepositoryAPIDiff(t *testing.T) {
	base := os.Getenv("NSGO_APIDIFF_BASE")
	if base == "" {
		t.Skip("needs NSGO_APIDIFF_BASE")
	}
	root := filepath.Join("..", "..")
	if _, err := validateManifest(root, defaultManifestPath); err != nil {
		t.Fatal(err)
	}
	rep, err := compareRepo(root, base, "", defaultManifestPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range rep.Diff.Breaking {
		t.Log(c.String())
	}
	for _, c := range rep.Diff.Additive {
		t.Log(c.String())
	}
	for _, c := range rep.Diff.Experimental {
		t.Log(c.String())
	}
	if err := enforcePolicy(rep); err != nil {
		t.Fatal(err)
	}
}
