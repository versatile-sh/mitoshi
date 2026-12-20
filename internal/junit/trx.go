package junit

import (
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type trxResult struct {
	TestID   string `xml:"testId,attr"`
	TestName string `xml:"testName,attr"`
	Outcome  string `xml:"outcome,attr"`
	Duration string `xml:"duration,attr"`
	Start    string `xml:"startTime,attr"`
	End      string `xml:"endTime,attr"`
	Message  string `xml:"Output>ErrorInfo>Message"`
	Stack    string `xml:"Output>ErrorInfo>StackTrace"`
}

type trxDefinition struct {
	ID     string `xml:"id,attr"`
	Method struct {
		ClassName string `xml:"className,attr"`
	} `xml:"TestMethod"`
}

func parseTRX(r io.Reader) ([]Result, error) {
	lr := &io.LimitedReader{R: r, N: maxReportBytes + 1}
	dec := xml.NewDecoder(lr)
	var results []trxResult
	classes := map[string]string{}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if lr.N <= 0 {
				return nil, ErrTooLarge
			}
			return nil, err
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch el.Name.Local {
		case "UnitTestResult":
			var res trxResult
			if err := dec.DecodeElement(&res, &el); err != nil {
				return nil, err
			}
			if results = append(results, res); len(results) > MaxCases {
				return nil, ErrTooLarge
			}
		case "UnitTest":
			var def trxDefinition
			if err := dec.DecodeElement(&def, &el); err != nil {
				return nil, err
			}
			if def.ID != "" && len(classes) < MaxCases {
				classes[def.ID] = trxClass(def.Method.ClassName)
			}
		}
	}
	if lr.N <= 0 {
		return nil, ErrTooLarge
	}
	col := newCollector()
	for _, res := range results {
		c := model.TestCase{Suite: clip(classes[res.TestID]), Name: clip(res.TestName), Status: trxStatus(res.Outcome)}
		c.DurationS = trxDuration(res)
		out := Result{Case: c}
		if c.Failing() {
			out.Output = outputLines(false, res.Message, res.Stack)
		}
		if err := col.add(out); err != nil {
			return nil, err
		}
	}
	return col.results(), nil
}

func trxClass(name string) string {
	if i := strings.IndexByte(name, ','); i >= 0 {
		name = name[:i]
	}
	return strings.TrimSpace(name)
}

func trxStatus(outcome string) model.TestStatus {
	switch strings.ToLower(strings.TrimSpace(outcome)) {
	case "passed", "passedbutrunagain", "completed", "warning":
		return model.TestPassed
	case "failed":
		return model.TestFailed
	case "error", "timeout", "aborted":
		return model.TestError
	}
	return model.TestSkipped
}

func trxDuration(r trxResult) float64 {
	if d, ok := clockSeconds(r.Duration); ok {
		return d
	}
	start, err1 := time.Parse(time.RFC3339Nano, strings.TrimSpace(r.Start))
	end, err2 := time.Parse(time.RFC3339Nano, strings.TrimSpace(r.End))
	if err1 != nil || err2 != nil {
		return 0
	}
	return nonNegative(end.Sub(start).Seconds())
}

func clockSeconds(v string) (float64, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	days := 0.0
	if i := strings.IndexByte(v, '.'); i >= 0 && i < strings.IndexByte(v, ':') {
		d, err := strconv.ParseFloat(v[:i], 64)
		if err != nil {
			return 0, false
		}
		days, v = d, v[i+1:]
	}
	parts := strings.Split(v, ":")
	if len(parts) != 3 {
		return 0, false
	}
	h, err1 := strconv.ParseFloat(parts[0], 64)
	m, err2 := strconv.ParseFloat(parts[1], 64)
	s, err3 := strconv.ParseFloat(parts[2], 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	return nonNegative(days*86400 + h*3600 + m*60 + s), true
}
