// Package tests parses Playwright TypeScript/JavaScript and Python test files
// into structured suites, tests, descriptions, tags, steps, and static states.
//
// It uses lightweight parsing with zero external dependencies so opening test
// files in Bug Vault is instant even when Node or Python aren't installed.
package tests

import (
	"path/filepath"
	"strings"
)

// TestState reflects the known state of a test case.
type TestState string

// Supported test states.
const (
	StateNotRun  TestState = "not_run"
	StatePassed  TestState = "passed"
	StateFailed  TestState = "failed"
	StateSkipped TestState = "skipped"
	StateFlaky   TestState = "flaky"
)

// TestCase describes a single Playwright or pytest test case.
type TestCase struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Steps       []string  `json:"steps"`
	State       TestState `json:"state"`
	SkipReason  string    `json:"skipReason"`
	Only        bool      `json:"only"`
	Line        int       `json:"line"`
}

// Suite groups tests and nested child suites.
type Suite struct {
	Name   string     `json:"name"`
	Line   int        `json:"line"`
	Tests  []TestCase `json:"tests"`
	Suites []Suite    `json:"suites"`
}

// FileReport is the parsed dashboard summary of a test file.
type FileReport struct {
	RelPath  string     `json:"relPath"`
	Name     string     `json:"name"`
	Language string     `json:"language"` // "ts" | "py" | "jmx"
	Suites   []Suite    `json:"suites"`
	Tests    []TestCase `json:"tests"` // top-level tests outside any suite
	Total    int        `json:"total"`
	Skipped  int        `json:"skipped"`
	Tags     []string   `json:"tags"`
}

// Parse detects whether relPath is TypeScript/JavaScript or Python and parses
// its suites, tests, descriptions, tags, steps, and static skip/only markers.
func Parse(relPath, content string) FileReport {
	name := filepath.Base(filepath.FromSlash(relPath))
	lang := "ts"
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".py"):
		lang = "py"
	case strings.HasSuffix(lower, ".jmx"):
		lang = "jmx"
	}

	report := FileReport{
		RelPath:  relPath,
		Name:     name,
		Language: lang,
		Suites:   []Suite{},
		Tests:    []TestCase{},
		Tags:     []string{},
	}

	switch lang {
	case "py":
		parsePython(content, &report)
	case "jmx":
		parseJMeter(content, &report)
	default:
		parseTypeScript(content, &report)
	}

	finalizeStats(&report)
	return report
}

func finalizeStats(r *FileReport) {
	seenTags := map[string]bool{}
	var collectTests func(list []TestCase)
	var collectSuite func(s *Suite)

	collectTests = func(list []TestCase) {
		for _, tc := range list {
			r.Total++
			if tc.State == StateSkipped {
				r.Skipped++
			}
			for _, t := range tc.Tags {
				if !seenTags[t] {
					seenTags[t] = true
					r.Tags = append(r.Tags, t)
				}
			}
		}
	}

	collectSuite = func(s *Suite) {
		if s.Tests == nil {
			s.Tests = []TestCase{}
		}
		if s.Suites == nil {
			s.Suites = []Suite{}
		}
		collectTests(s.Tests)
		for i := range s.Suites {
			collectSuite(&s.Suites[i])
		}
	}

	collectTests(r.Tests)
	for i := range r.Suites {
		collectSuite(&r.Suites[i])
	}
}

func extractInlineTags(title string) (clean string, tags []string) {
	tags = []string{}
	seen := map[string]bool{}
	parts := strings.Fields(title)
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if strings.HasPrefix(p, "@") && len(p) > 1 {
			tag := strings.Trim(p, ",;)")
			if len(tag) > 1 && !seen[tag] {
				seen[tag] = true
				tags = append(tags, tag)
			}
			continue
		}
		kept = append(kept, p)
	}
	return strings.TrimSpace(strings.Join(kept, " ")), tags
}

func appendUniqueTags(dst []string, extra ...string) []string {
	seen := make(map[string]bool, len(dst)+len(extra))
	for _, t := range dst {
		seen[t] = true
	}
	for _, t := range extra {
		if t == "" {
			continue
		}
		if !strings.HasPrefix(t, "@") {
			t = "@" + t
		}
		if !seen[t] {
			seen[t] = true
			dst = append(dst, t)
		}
	}
	return dst
}
