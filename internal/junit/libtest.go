package junit

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type libtest struct{}

type libtestLine struct {
	Type      string  `json:"type"`
	Event     string  `json:"event"`
	Name      string  `json:"name"`
	ExecTime  float64 `json:"exec_time"`
	Stdout    string  `json:"stdout"`
	TestCount int     `json:"test_count"`
}

func (*libtest) Flush() []Event { return nil }

func (*libtest) Feed(line []byte) []Event {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] != '{' {
		return nil
	}
	var l libtestLine
	if json.Unmarshal(line, &l) != nil {
		return nil
	}
	if l.Type == "suite" && l.Event == "started" && l.TestCount > 0 {
		return []Event{{Planned: l.TestCount}}
	}
	if l.Type != "test" || l.Name == "" {
		return nil
	}
	c := model.TestCase{Suite: clip(libtestSuite(l.Name)), Name: clip(libtestName(l.Name))}
	if l.Event == "started" {
		return []Event{{Result: Result{Case: c}, Started: true, Top: true}}
	}
	switch l.Event {
	case "ok", "allowed_fail":
		c.Status = model.TestPassed
	case "failed", "timeout":
		c.Status = model.TestFailed
	case "ignored":
		c.Status = model.TestSkipped
	default:
		return nil
	}
	c.DurationS = nonNegative(l.ExecTime)
	r := Result{Case: c}
	if c.Failing() {
		r.Output, r.Text = outputLines(true, l.Stdout), clipText(l.Stdout)
	}
	return []Event{{Result: r, Top: true}}
}

func libtestSuite(name string) string {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return name[:i]
	}
	return ""
}

func libtestName(name string) string {
	if i := strings.LastIndex(name, "::"); i >= 0 {
		return name[i+2:]
	}
	return name
}
