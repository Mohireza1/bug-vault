package git

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
)

type changeCategory int

const (
	catBugs changeCategory = iota
	catCases
	catRuns
	catStandards
	catQaseSync
	catScreenshots
	catPlaywright
	catJMeter
	catNotes
	catConfig
	catOther
)

type categorySummary struct {
	cat      changeCategory
	added    int
	modified int
	deleted  int
	total    int
	lastFile string
}

func classifyPath(relPath string) changeCategory {
	slash := strings.ToLower(filepath.ToSlash(strings.TrimSpace(relPath)))
	base := path.Base(slash)

	if strings.Contains(slash, "/.bugvault/") || strings.HasPrefix(slash, ".bugvault/") {
		switch base {
		case "test-runs.json", "qase-runs.json":
			return catRuns
		case "standards.json":
			return catStandards
		case "qase-baseline.json":
			return catQaseSync
		default:
			return catConfig
		}
	}
	if base == ".gitignore" {
		return catConfig
	}
	if strings.HasSuffix(base, ".bugs.md") {
		return catBugs
	}
	if strings.HasSuffix(base, ".cases.json") {
		return catCases
	}
	switch path.Ext(base) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp", ".svg":
		return catScreenshots
	case ".jmx", ".jtl":
		return catJMeter
	case ".md":
		return catNotes
	}
	if strings.HasSuffix(base, ".spec.ts") || strings.HasSuffix(base, ".test.ts") ||
		strings.HasSuffix(base, ".spec.js") || strings.HasSuffix(base, ".test.js") ||
		(strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) ||
		strings.HasSuffix(base, "_test.py") {
		return catPlaywright
	}
	return catOther
}

func actionVerb(added, modified, deleted int) string {
	switch {
	case added > 0 && modified == 0 && deleted == 0:
		return "Add"
	case deleted > 0 && added == 0 && modified == 0:
		return "Remove"
	default:
		return "Update"
	}
}

func categoryLabel(s *categorySummary, singleFile bool) string {
	if singleFile {
		switch s.cat {
		case catRuns:
			return "test runs"
		case catStandards:
			return "release standards"
		case catQaseSync:
			return "Qase sync"
		case catScreenshots:
			return "screenshot"
		case catConfig:
			if s.lastFile == ".gitignore" {
				return ".gitignore"
			}
			return "vault config"
		default:
			if s.lastFile != "" {
				return s.lastFile
			}
		}
	}

	switch s.cat {
	case catBugs:
		if s.total > 1 {
			return fmt.Sprintf("%d bug lists", s.total)
		}
		return "bugs"
	case catCases:
		if s.total > 1 {
			return fmt.Sprintf("%d test suites", s.total)
		}
		return "test cases"
	case catRuns:
		return "test runs"
	case catStandards:
		return "release standards"
	case catQaseSync:
		return "Qase sync"
	case catScreenshots:
		if s.total == 1 {
			return "screenshot"
		}
		return fmt.Sprintf("%d screenshots", s.total)
	case catPlaywright:
		return "Playwright tests"
	case catJMeter:
		return "JMeter plans"
	case catNotes:
		if s.total == 1 && s.lastFile != "" {
			return s.lastFile
		}
		return "notes"
	case catConfig:
		return "vault config"
	default:
		if s.total == 1 && s.lastFile != "" {
			return s.lastFile
		}
		return fmt.Sprintf("%d files", s.total)
	}
}

func vaultBaseName(p string) string {
	slash := strings.TrimRight(filepath.ToSlash(strings.TrimSpace(p)), "/")
	if slash == "" {
		return ""
	}
	return path.Base(slash)
}

// SuggestCommitMessage builds a concise, QA-aware commit message from detected
// changes for either "vault" or "repo" scope.
func SuggestCommitMessage(st Status, scope string) string {
	vaultOnly := st.IsSharedRepo && scope == ScopeVault
	scoped := make([]Change, 0, len(st.Changes))
	for _, ch := range st.Changes {
		if vaultOnly && !ch.InVault {
			continue
		}
		scoped = append(scoped, ch)
	}
	if len(scoped) == 0 {
		if vaultOnly {
			return "Sync " + vaultBaseName(st.VaultPath)
		}
		if st.RepoName != "" {
			return "Sync " + st.RepoName
		}
		return "Sync vault"
	}

	// Optional concise vault prefix when working inside a shared parent repo.
	prefix := ""
	if st.IsSharedRepo {
		if vaultOnly {
			prefix = vaultBaseName(st.VaultPath) + ": "
		} else {
			seenDirs := map[string]bool{}
			dirs := make([]string, 0, 3)
			for _, ch := range scoped {
				slash := filepath.ToSlash(strings.TrimPrefix(ch.Path, "/"))
				if top, _, hasSlash := strings.Cut(slash, "/"); hasSlash && top != "" && !strings.HasPrefix(top, ".") {
					if !seenDirs[top] {
						seenDirs[top] = true
						dirs = append(dirs, top)
					}
				}
			}
			switch len(dirs) {
			case 1:
				prefix = dirs[0] + ": "
			case 2:
				prefix = dirs[0] + ", " + dirs[1] + ": "
			default:
				if len(dirs) > 2 {
					prefix = fmt.Sprintf("%d vaults: ", len(dirs))
				}
			}
		}
	}

	// Detect initial backup (unborn branch or all untracked with multiple files).
	allUntracked := true
	for _, ch := range scoped {
		if ch.Status != "??" && !strings.Contains(ch.Status, "A") {
			allUntracked = false
			break
		}
	}
	if !st.HasUpstream && allUntracked && len(scoped) >= 3 {
		name := st.RepoName
		if vaultOnly || name == "" {
			name = vaultBaseName(st.VaultPath)
		}
		if name != "" {
			return "Initial backup of " + name
		}
		return "Initial backup"
	}

	byCat := map[changeCategory]*categorySummary{}
	order := []changeCategory{
		catBugs, catCases, catRuns, catStandards, catQaseSync,
		catScreenshots, catPlaywright, catJMeter, catNotes, catConfig, catOther,
	}
	totalAdded, totalModified, totalDeleted := 0, 0, 0

	for _, ch := range scoped {
		rel := ch.Path
		if vaultOnly && ch.VaultPath != "" {
			rel = ch.VaultPath
		}
		cat := classifyPath(rel)
		sum, ok := byCat[cat]
		if !ok {
			sum = &categorySummary{cat: cat}
			byCat[cat] = sum
		}
		sum.total++
		sum.lastFile = path.Base(filepath.ToSlash(rel))
		switch {
		case ch.Status == "??" || strings.Contains(ch.Status, "A"):
			sum.added++
			totalAdded++
		case strings.Contains(ch.Status, "D"):
			sum.deleted++
			totalDeleted++
		default:
			sum.modified++
			totalModified++
		}
	}

	present := make([]*categorySummary, 0, len(byCat))
	for _, c := range order {
		if sum, ok := byCat[c]; ok {
			present = append(present, sum)
		}
	}

	if len(present) == 1 {
		s := present[0]
		verb := actionVerb(s.added, s.modified, s.deleted)
		return prefix + verb + " " + categoryLabel(s, s.total == 1)
	}

	if len(present) == 2 {
		a, b := present[0], present[1]
		verbA := actionVerb(a.added, a.modified, a.deleted)
		verbB := actionVerb(b.added, b.modified, b.deleted)
		if verbA == verbB {
			return prefix + verbA + " " + categoryLabel(a, false) + " & " + categoryLabel(b, false)
		}
		return prefix + verbA + " " + categoryLabel(a, false) + " & " + strings.ToLower(verbB) + " " + categoryLabel(b, false)
	}

	// 3+ categories: keep concise with top 2 categories + count of remaining.
	verb := actionVerb(totalAdded, totalModified, totalDeleted)
	extra := len(present) - 2
	return fmt.Sprintf("%s%s %s, %s (+%d more)", prefix, verb, categoryLabel(present[0], false), categoryLabel(present[1], false), extra)
}
