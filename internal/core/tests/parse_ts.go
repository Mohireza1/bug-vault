package tests

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reTSDescribe = regexp.MustCompile(`^\s*test\.describe(?:\.(skip|only|serial|parallel))?\(\s*['"` + "`" + `]([^'"` + "`" + `]+)['"` + "`" + `]`)
	reTSTest     = regexp.MustCompile(`^\s*(?:test|it)(?:\.(skip|only|fixme))?\(\s*['"` + "`" + `]([^'"` + "`" + `]+)['"` + "`" + `]`)
	reTSStep     = regexp.MustCompile(`test\.step\(\s*['"` + "`" + `]([^'"` + "`" + `]+)['"` + "`" + `]`)
	reTSTagArray = regexp.MustCompile(`tag\s*:\s*\[([^\]]+)\]`)
	reTSTagStr   = regexp.MustCompile(`tag\s*:\s*['"` + "`" + `](@?[^'"` + "`" + `]+)['"` + "`" + `]`)
	reQuoted     = regexp.MustCompile(`['"` + "`" + `]([^'"` + "`" + `]+)['"` + "`" + `]`)
)

type tsFrame struct {
	suite *Suite
	depth int
}

func parseTypeScript(content string, report *FileReport) {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	braceDepth := 0
	var stack []tsFrame
	var pendingComments []string
	var activeTest *TestCase
	activeTestDepth := -1

	flushComments := func() string {
		desc := strings.TrimSpace(strings.Join(pendingComments, " "))
		pendingComments = nil
		return desc
	}

	currentSuitePtr := func() *Suite {
		if len(stack) == 0 {
			return nil
		}
		return stack[len(stack)-1].suite
	}

	addTest := func(tc TestCase) *TestCase {
		if s := currentSuitePtr(); s != nil {
			s.Tests = append(s.Tests, tc)
			return &s.Tests[len(s.Tests)-1]
		}
		report.Tests = append(report.Tests, tc)
		return &report.Tests[len(report.Tests)-1]
	}

	for i, raw := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(raw)

		if strings.HasPrefix(trimmed, "//") {
			pendingComments = append(pendingComments, strings.TrimSpace(strings.TrimPrefix(trimmed, "//")))
			continue
		}
		if strings.HasPrefix(trimmed, "/*") {
			c := strings.TrimPrefix(trimmed, "/*")
			c = strings.TrimSuffix(c, "*/")
			c = strings.TrimSpace(strings.TrimPrefix(c, "*"))
			if c != "" {
				pendingComments = append(pendingComments, c)
			}
			continue
		}
		if strings.HasPrefix(trimmed, "*") && !strings.HasPrefix(trimmed, "*/") {
			c := strings.TrimSpace(strings.TrimPrefix(trimmed, "*"))
			if c != "" {
				pendingComments = append(pendingComments, c)
			}
			continue
		}

		if m := reTSDescribe.FindStringSubmatch(raw); m != nil {
			suite := Suite{
				Name:   m[2],
				Line:   lineNum,
				Tests:  []TestCase{},
				Suites: []Suite{},
			}
			flushComments()
			if parent := currentSuitePtr(); parent != nil {
				parent.Suites = append(parent.Suites, suite)
				stack = append(stack, tsFrame{
					suite: &parent.Suites[len(parent.Suites)-1],
					depth: braceDepth,
				})
			} else {
				report.Suites = append(report.Suites, suite)
				stack = append(stack, tsFrame{
					suite: &report.Suites[len(report.Suites)-1],
					depth: braceDepth,
				})
			}
		} else if m := reTSTest.FindStringSubmatch(raw); m != nil {
			modifier := m[1]
			cleanTitle, inlineTags := extractInlineTags(m[2])
			if cleanTitle == "" {
				cleanTitle = m[2]
			}
			state := StateNotRun
			skipReason := ""
			only := false
			switch modifier {
			case "skip":
				state = StateSkipped
				skipReason = "marked skip"
			case "fixme":
				state = StateSkipped
				skipReason = "fixme"
			case "only":
				only = true
			}

			// Look for Playwright options tag: [...] or tag: '@foo' on same or next line.
			metaWindow := raw
			if i+1 < len(lines) {
				metaWindow += " " + lines[i+1]
			}
			inlineTags = extractTSTags(metaWindow, inlineTags)

			tc := TestCase{
				ID:          fmt.Sprintf("%s:%d", report.RelPath, lineNum),
				Title:       cleanTitle,
				Description: flushComments(),
				Tags:        inlineTags,
				Steps:       []string{},
				State:       state,
				SkipReason:  skipReason,
				Only:        only,
				Line:        lineNum,
			}
			activeTest = addTest(tc)
			activeTestDepth = braceDepth
		} else {
			if activeTest != nil {
				if sm := reTSStep.FindStringSubmatch(raw); sm != nil {
					activeTest.Steps = append(activeTest.Steps, sm[1])
				}
			}
			if trimmed != "" && !strings.HasPrefix(trimmed, "*/") {
				pendingComments = nil
			}
		}

		braceDepth += countBraces(raw)
		if activeTest != nil && braceDepth <= activeTestDepth {
			activeTest = nil
			activeTestDepth = -1
		}
		for len(stack) > 0 && braceDepth <= stack[len(stack)-1].depth {
			stack = stack[:len(stack)-1]
		}
	}
}

func extractTSTags(window string, existing []string) []string {
	if arr := reTSTagArray.FindStringSubmatch(window); arr != nil {
		for _, q := range reQuoted.FindAllStringSubmatch(arr[1], -1) {
			existing = appendUniqueTags(existing, q[1])
		}
	} else if single := reTSTagStr.FindStringSubmatch(window); single != nil {
		existing = appendUniqueTags(existing, single[1])
	}
	return existing
}

func countBraces(line string) int {
	delta := 0
	var quote rune
	escaped := false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			switch r {
			case '\\':
				escaped = true
			case quote:
				quote = 0
			}
			continue
		}
		if r == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		switch r {
		case '\'', '"', '`':
			quote = r
		case '{':
			delta++
		case '}':
			delta--
		}
	}
	return delta
}
