package tests

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// parseJMeter parses a JMeter .jmx XML test plan into suites (ThreadGroups)
// and test cases (HTTPSamplerProxy elements) using only Go's standard library.
func parseJMeter(content string, report *FileReport) {
	dec := xml.NewDecoder(strings.NewReader(content))

	type propFrame struct {
		name string
		text strings.Builder
	}

	var (
		inThreadGroup   bool
		tgDisabled      bool
		currentTGName   string
		tgProps         map[string]string
		inSampler       bool
		samplerDisabled bool
		samplerName     string
		samplerProps    map[string]string
		propStack       []propFrame
		suiteIndex      = -1
		samplerSeq      = 0
	)

	flushThreadGroup := func() {
		if !inThreadGroup {
			return
		}
		meta := formatThreadGroupMeta(tgProps)
		title := currentTGName
		if title == "" {
			title = "Thread Group"
		}
		if meta != "" {
			title = title + " · " + meta
		}
		report.Suites = append(report.Suites, Suite{
			Name:   title,
			Line:   0,
			Tests:  []TestCase{},
			Suites: []Suite{},
		})
		suiteIndex = len(report.Suites) - 1
		inThreadGroup = false
	}

	flushSampler := func() {
		if !inSampler {
			return
		}
		samplerSeq++
		title := strings.TrimSpace(samplerName)
		if title == "" {
			title = fmt.Sprintf("HTTP Request %d", samplerSeq)
		}
		method := strings.ToUpper(strings.TrimSpace(samplerProps["HTTPSampler.method"]))
		if method == "" {
			method = "GET"
		}
		target := formatSamplerTarget(samplerProps)
		desc := method
		if target != "" {
			desc = method + " " + target
		}
		state := StateNotRun
		skipReason := ""
		if samplerDisabled || tgDisabled {
			state = StateSkipped
			skipReason = "disabled in plan"
		}
		tc := TestCase{
			ID:          fmt.Sprintf("jmx-%d", samplerSeq),
			Title:       title,
			Description: desc,
			Tags:        appendUniqueTags([]string{}, method),
			Steps:       []string{},
			State:       state,
			SkipReason:  skipReason,
		}
		if suiteIndex >= 0 && suiteIndex < len(report.Suites) {
			report.Suites[suiteIndex].Tests = append(report.Suites[suiteIndex].Tests, tc)
		} else {
			report.Tests = append(report.Tests, tc)
		}
		inSampler = false
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Best-effort: keep whatever valid nodes were already parsed.
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "ThreadGroup":
				flushThreadGroup()
				inThreadGroup = true
				tgDisabled = attrValue(t.Attr, "enabled") == "false"
				currentTGName = attrValue(t.Attr, "testname")
				tgProps = map[string]string{}
			case "HTTPSamplerProxy":
				if inThreadGroup {
					flushThreadGroup()
				}
				inSampler = true
				samplerDisabled = attrValue(t.Attr, "enabled") == "false"
				samplerName = attrValue(t.Attr, "testname")
				samplerProps = map[string]string{}
			case "stringProp", "intProp", "longProp", "boolProp":
				if inThreadGroup || inSampler {
					propStack = append(propStack, propFrame{name: attrValue(t.Attr, "name")})
				}
			}

		case xml.CharData:
			if len(propStack) > 0 {
				propStack[len(propStack)-1].text.Write(t)
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "stringProp", "intProp", "longProp", "boolProp":
				if len(propStack) > 0 {
					frame := propStack[len(propStack)-1]
					propStack = propStack[:len(propStack)-1]
					val := strings.TrimSpace(frame.text.String())
					if inSampler && frame.name != "" {
						samplerProps[frame.name] = val
					} else if inThreadGroup && frame.name != "" {
						tgProps[frame.name] = val
					}
				}
			case "ThreadGroup":
				flushThreadGroup()
			case "HTTPSamplerProxy":
				flushSampler()
			}
		}
	}

	flushThreadGroup()
	flushSampler()
}

func attrValue(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func formatThreadGroupMeta(props map[string]string) string {
	var parts []string
	if n := props["ThreadGroup.num_threads"]; n != "" {
		parts = append(parts, n+" users")
	}
	if r := props["ThreadGroup.ramp_time"]; r != "" {
		parts = append(parts, r+"s ramp")
	}
	if l := props["LoopController.loops"]; l != "" {
		if l == "-1" {
			parts = append(parts, "infinite loops")
		} else {
			parts = append(parts, l+" loops")
		}
	}
	if props["ThreadGroup.scheduler"] == "true" {
		if d := props["ThreadGroup.duration"]; d != "" && d != "0" {
			parts = append(parts, d+"s duration")
		}
	}
	return strings.Join(parts, ", ")
}

func formatSamplerTarget(props map[string]string) string {
	proto := strings.TrimSpace(props["HTTPSampler.protocol"])
	domain := strings.TrimSpace(props["HTTPSampler.domain"])
	port := strings.TrimSpace(props["HTTPSampler.port"])
	path := strings.TrimSpace(props["HTTPSampler.path"])

	var b strings.Builder
	if domain != "" {
		if proto == "" {
			proto = "http"
		}
		b.WriteString(proto)
		b.WriteString("://")
		b.WriteString(domain)
		if port != "" {
			b.WriteByte(':')
			b.WriteString(port)
		}
	}
	if path != "" {
		if !strings.HasPrefix(path, "/") && b.Len() > 0 {
			b.WriteByte('/')
		}
		b.WriteString(path)
	}
	return b.String()
}
