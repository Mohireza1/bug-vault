package tests

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	rePyClass   = regexp.MustCompile(`^(\s*)class\s+(Test[A-Za-z0-9_]*)\b`)
	rePyDef     = regexp.MustCompile(`^(\s*)(?:async\s+)?def\s+(test_[A-Za-z0-9_]*)\s*\(`)
	rePyMark    = regexp.MustCompile(`^\s*@pytest\.mark\.([A-Za-z0-9_]+)(?:\((.*)\))?`)
	rePyReason  = regexp.MustCompile(`reason\s*=\s*['"]([^'"]+)['"]`)
	rePyDocLine = regexp.MustCompile(`^\s*(?:"""|''')(.+?)(?:"""|''')?\s*$`)
)

func parsePython(content string, report *FileReport) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var currentSuite *Suite
	suiteIndent := -1
	var pendingTags []string
	var pendingComments []string
	skipState := StateNotRun
	skipReason := ""

	resetPending := func() {
		pendingTags = nil
		pendingComments = nil
		skipState = StateNotRun
		skipReason = ""
	}

	for i, raw := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}

		indent := leadingSpaces(raw)

		if strings.HasPrefix(trimmed, "#") {
			pendingComments = append(pendingComments, strings.TrimSpace(strings.TrimPrefix(trimmed, "#")))
			continue
		}

		if m := rePyMark.FindStringSubmatch(trimmed); m != nil {
			mark := m[1]
			args := m[2]
			if mark == "skip" || mark == "skipif" {
				skipState = StateSkipped
				if rm := rePyReason.FindStringSubmatch(args); rm != nil {
					skipReason = rm[1]
				} else {
					skipReason = "marked " + mark
				}
			} else if mark != "parametrize" && mark != "usefixtures" && mark != "asyncio" {
				pendingTags = appendUniqueTags(pendingTags, mark)
			}
			continue
		}

		// Close current class suite when indentation returns to class level or lower.
		if currentSuite != nil && indent <= suiteIndent && !strings.HasPrefix(trimmed, "@") {
			currentSuite = nil
			suiteIndent = -1
		}

		if m := rePyClass.FindStringSubmatch(raw); m != nil {
			suite := Suite{
				Name:   humanizePyName(strings.TrimPrefix(m[2], "Test")),
				Line:   lineNum,
				Tests:  []TestCase{},
				Suites: []Suite{},
			}
			report.Suites = append(report.Suites, suite)
			currentSuite = &report.Suites[len(report.Suites)-1]
			suiteIndent = leadingSpaces(m[1])
			resetPending()
			continue
		}

		if m := rePyDef.FindStringSubmatch(raw); m != nil {
			fnIndent := leadingSpaces(m[1])
			desc := strings.TrimSpace(strings.Join(pendingComments, " "))
			if doc := readPyDocstring(lines, i+1, fnIndent); doc != "" {
				desc = doc
			}

			tags := pendingTags
			if tags == nil {
				tags = []string{}
			}
			tc := TestCase{
				ID:          fmt.Sprintf("%s:%d", report.RelPath, lineNum),
				Title:       humanizePyName(strings.TrimPrefix(m[2], "test_")),
				Description: desc,
				Tags:        tags,
				Steps:       []string{},
				State:       skipState,
				SkipReason:  skipReason,
				Line:        lineNum,
			}
			if currentSuite != nil && fnIndent > suiteIndent {
				currentSuite.Tests = append(currentSuite.Tests, tc)
			} else {
				report.Tests = append(report.Tests, tc)
			}
			resetPending()
			continue
		}

		if !strings.HasPrefix(trimmed, "@") {
			resetPending()
		}
	}
}

func readPyDocstring(lines []string, startIdx, fnIndent int) string {
	for i := startIdx; i < len(lines); i++ {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if leadingSpaces(raw) <= fnIndent {
			return ""
		}
		if !strings.HasPrefix(trimmed, `"""`) && !strings.HasPrefix(trimmed, `'''`) {
			return ""
		}
		delim := trimmed[:3]
		if strings.HasSuffix(trimmed, delim) && len(trimmed) >= 6 {
			if len(trimmed) == 6 {
				return ""
			}
			if m := rePyDocLine.FindStringSubmatch(trimmed); m != nil {
				return strings.TrimSpace(m[1])
			}
		}
		// Multi-line docstring: gather first meaningful line(s).
		var parts []string
		first := strings.TrimSpace(strings.TrimPrefix(trimmed, delim))
		if first != "" {
			parts = append(parts, first)
		}
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if strings.HasSuffix(t, delim) {
				end := strings.TrimSpace(strings.TrimSuffix(t, delim))
				if end != "" {
					parts = append(parts, end)
				}
				break
			}
			if t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

func leadingSpaces(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func humanizePyName(name string) string {
	if name == "" {
		return "Unnamed"
	}
	s := strings.ReplaceAll(name, "_", " ")
	return strings.ToUpper(s[:1]) + s[1:]
}
