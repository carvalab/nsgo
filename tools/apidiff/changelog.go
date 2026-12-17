package main

import (
	"slices"
	"strings"
)

const changelogDir = "changelog.d"

// breakingBulletsFromBytes extracts single-line bullets prefixed with "Breaking:"
// under "### Changed" or "### Removed" headings in a changelog.d fragment,
// matching the format rules in tools/changelog.
func breakingBulletsFromBytes(data []byte) []string {
	var bullets []string
	inBreakingKind := false
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "### "):
			title := strings.TrimPrefix(line, "### ")
			inBreakingKind = title == "Changed" || title == "Removed"
		case strings.HasPrefix(line, "#"):
			inBreakingKind = false
		case strings.HasPrefix(line, "- "):
			if !inBreakingKind {
				continue
			}
			body := strings.TrimSpace(line[2:])
			if rest, ok := strings.CutPrefix(body, "Breaking:"); ok && strings.TrimSpace(rest) != "" {
				bullets = append(bullets, "- "+body)
			}
		}
	}
	return bullets
}

// newBreakingBullets returns all Breaking: bullets present in headFiles
// that were not already present in baseFiles (multiset difference).
func newBreakingBullets(baseFiles, headFiles map[string][]byte) []string {
	baseCounts := map[string]int{}
	for name, data := range baseFiles {
		if !isFragmentFile(name) {
			continue
		}
		for _, b := range breakingBulletsFromBytes(data) {
			baseCounts[normalizeBullet(b)]++
		}
	}
	var added []string
	for _, name := range sortedKeys(headFiles) {
		if !isFragmentFile(name) {
			continue
		}
		for _, b := range breakingBulletsFromBytes(headFiles[name]) {
			key := normalizeBullet(b)
			if baseCounts[key] > 0 {
				baseCounts[key]--
				continue
			}
			added = append(added, name+": "+b)
		}
	}
	slices.Sort(added)
	return added
}

func isFragmentFile(name string) bool {
	return strings.HasSuffix(name, ".md") && !strings.EqualFold(name, "README.md")
}

func normalizeBullet(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
