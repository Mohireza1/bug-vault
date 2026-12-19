package tests

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const maxJMeterSamplers = 5000

// parseJMeter parses a JMeter .jmx XML test plan into suites (ThreadGroups)
// and test cases (HTTPSamplerProxy elements) using only Go's standard library.
func parseJMeter(content string, report *FileReport) {
	dec := xml.NewDecoder(strings.NewReader(content))

	type propFrame struct {
		name string
		text strings.Builder
	}
	type tgScope struct {
		suiteIndex int
		disabled   bool
		depth      int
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
		hashTreeDepth   = 0
		pendingTG       *tgScope
		tgStack         []tgScope
		samplerSeq      = 0
	)

	currentTG := func() (suiteIdx int, disabled bool) {
		if len(tgStack) > 0 {
			top := tgStack[len(tgStack)-1]
			return top.suiteIndex, top.disabled
		}
		return -1, false
	}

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
		pendingTG = &tgScope{
			suiteIndex: len(report.Suites) - 1,
			disabled:   tgDisabled,
			depth:      hashTreeDepth + 1,
		}
		inThreadGroup = false
		tgDisabled = false
	}

	flushSampler := func() {
		if !inSampler {
			return
		}
		inSampler = false
		if samplerSeq >= maxJMeterSamplers {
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
		suiteIdx, groupDisabled := currentTG()
		state := StateNotRun
		skipReason := ""
		if samplerDisabled || groupDisabled {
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
		if suiteIdx >= 0 && suiteIdx < len(report.Suites) {
			report.Suites[suiteIdx].Tests = append(report.Suites[suiteIdx].Tests, tc)
		} else {
			report.Tests = append(report.Tests, tc)
		}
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
			case "hashTree":
				hashTreeDepth++
				if pendingTG != nil && pendingTG.depth == hashTreeDepth {
					tgStack = append(tgStack, *pendingTG)
					pendingTG = nil
				}
			case "ThreadGroup", "SetupThreadGroup", "PostThreadGroup":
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
			if len(propStack) > 0 && propStack[len(propStack)-1].text.Len() < 4096 {
				propStack[len(propStack)-1].text.Write(t)
			}

		case xml.EndElement:
			switch t.Name.Local {
			case "hashTree":
				if len(tgStack) > 0 && tgStack[len(tgStack)-1].depth == hashTreeDepth {
					tgStack = tgStack[:len(tgStack)-1]
				}
				hashTreeDepth--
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
			case "ThreadGroup", "SetupThreadGroup", "PostThreadGroup":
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
