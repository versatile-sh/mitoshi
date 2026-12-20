package junit

import (
	"encoding/json"
	"io"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type jestReport struct {
	TestResults []struct {
		Name             string `json:"name"`
		Status           string `json:"status"`
		Message          string `json:"message"`
		AssertionResults []struct {
			FullName        string   `json:"fullName"`
			Title           string   `json:"title"`
			AncestorTitles  []string `json:"ancestorTitles"`
			Status          string   `json:"status"`
			Duration        *float64 `json:"duration"`
			FailureMessages []string `json:"failureMessages"`
		} `json:"assertionResults"`
	} `json:"testResults"`
}

func parseJest(r io.Reader) ([]Result, error) {
	lr := &io.LimitedReader{R: r, N: maxReportBytes + 1}
	var rep jestReport
	if err := json.NewDecoder(lr).Decode(&rep); err != nil {
		if lr.N <= 0 {
			return nil, ErrTooLarge
		}
		return nil, err
	}
	names := make([]string, len(rep.TestResults))
	for i, f := range rep.TestResults {
		names[i] = f.Name
	}
	prefix := commonDir(names)
	col := newCollector()
	for _, f := range rep.TestResults {
		file := clip(strings.TrimPrefix(slashes(f.Name), prefix))
		if len(f.AssertionResults) == 0 && strings.EqualFold(f.Status, "failed") {
			c := model.TestCase{Suite: file, Name: "(suite failed to run)", File: file, Status: model.TestError}
			if err := col.add(Result{Case: c, Output: outputLines(false, f.Message)}); err != nil {
				return nil, err
			}
		}
		for _, a := range f.AssertionResults {
			name := a.FullName
			if name == "" {
				name = strings.TrimSpace(strings.Join(append(append([]string(nil), a.AncestorTitles...), a.Title), " "))
			}
			c := model.TestCase{Suite: file, Name: clip(name), File: file, Status: jestStatus(a.Status)}
			if a.Duration != nil {
				c.DurationS = nonNegative(*a.Duration / 1000)
			}
			res := Result{Case: c}
			if c.Failing() {
				res.Output = outputLines(false, a.FailureMessages...)
			}
			if err := col.add(res); err != nil {
				return nil, err
			}
		}
	}
	return col.results(), nil
}

func jestStatus(s string) model.TestStatus {
	switch strings.ToLower(s) {
	case "passed":
		return model.TestPassed
	case "failed":
		return model.TestFailed
	}
	return model.TestSkipped
}

func slashes(p string) string { return strings.ReplaceAll(p, "\\", "/") }

func commonDir(paths []string) string {
	var prefix []string
	for i, p := range paths {
		parts := strings.Split(slashes(p), "/")
		parts = parts[:len(parts)-1]
		if i == 0 {
			prefix = parts
			continue
		}
		n := 0
		for n < len(prefix) && n < len(parts) && prefix[n] == parts[n] {
			n++
		}
		prefix = prefix[:n]
	}
	if len(prefix) == 0 {
		return ""
	}
	return strings.Join(prefix, "/") + "/"
}
