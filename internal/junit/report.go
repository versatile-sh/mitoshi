package junit

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Formats Detect recognises and ParseResults reads.
const (
	FormatJUnit   = "junit"
	FormatTRX     = "trx"
	FormatJest    = "jest"
	FormatTAP     = "tap"
	FormatLibtest = "libtest"
)

// ErrUnknownFormat reports content that is no known test report.
var ErrUnknownFormat = errors.New("junit: unknown report format")

const (
	sniffBytes = 16 << 10
	maxLine    = 4 << 20
	maxFailure = 40 << 10
)

var (
	tapHead   = regexp.MustCompile(`^(TAP version \d+|1\.\.\d+|(not )?ok \d+)`)
	ansiCodes = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)
)

// Result is one test case with the last lines of its failure message, when the format carries one.
// A LineParser also gives the whole failure text, bounded, and Above, the subtests that a TAP test is in.
type Result struct {
	Case   model.TestCase
	Output []string
	Text   string
	Above  []string
}

// Detect names the report format of the first bytes of a file from its content alone, or returns "" when it is none of them.
func Detect(head []byte) string {
	head = bytes.TrimPrefix(head, []byte("\xef\xbb\xbf"))
	head = bytes.TrimSpace(head)
	if len(head) == 0 {
		return ""
	}
	if len(head) > sniffBytes {
		head = head[:sniffBytes]
	}
	switch head[0] {
	case '<':
		if bytes.Contains(head, []byte("<TestRun")) || bytes.Contains(head, []byte("VisualStudio/TeamTest/2010")) {
			return FormatTRX
		}
		return FormatJUnit
	case '{':
		first := head
		if i := bytes.IndexByte(head, '\n'); i >= 0 {
			first = head[:i]
		}
		if bytes.Contains(first, []byte(`"Action"`)) {
			return ""
		}
		if bytes.Contains(first, []byte(`"type"`)) && bytes.Contains(first, []byte(`"event"`)) &&
			(bytes.Contains(first, []byte(`"suite"`)) || bytes.Contains(first, []byte(`"test"`)) || bytes.Contains(first, []byte(`"bench"`))) {
			return FormatLibtest
		}
		if bytes.Contains(head, []byte(`"testResults"`)) {
			return FormatJest
		}
		return ""
	}
	line := head
	if i := bytes.IndexByte(head, '\n'); i >= 0 {
		line = head[:i]
	}
	if tapHead.Match(bytes.TrimSpace(line)) {
		return FormatTAP
	}
	return ""
}

// ParseReport sniffs the format of one report from its content and returns its test cases; unknown content is ErrUnknownFormat.
func ParseReport(r io.Reader) ([]model.TestCase, error) {
	br := bufio.NewReaderSize(r, sniffBytes)
	head, _ := br.Peek(sniffBytes)
	format := Detect(head)
	if format == "" {
		return nil, ErrUnknownFormat
	}
	res, err := ParseResults(format, br)
	if err != nil {
		return nil, err
	}
	return Cases(res), nil
}

// ParseResults reads one report of a known format, merging repeated cases like Parse does.
func ParseResults(format string, r io.Reader) ([]Result, error) {
	switch format {
	case FormatJUnit:
		cases, err := Parse(r)
		if err != nil {
			return nil, err
		}
		out := make([]Result, len(cases))
		for i, c := range cases {
			out[i] = Result{Case: c}
		}
		return out, nil
	case FormatTRX:
		return parseTRX(r)
	case FormatJest:
		return parseJest(r)
	case FormatTAP, FormatLibtest:
		return parseLines(r, NewLineParser(format))
	}
	return nil, ErrUnknownFormat
}

// Cases drops the failure output of results.
func Cases(res []Result) []model.TestCase {
	out := make([]model.TestCase, len(res))
	for i, r := range res {
		out[i] = r.Case
	}
	return out
}

type collector struct {
	cases []model.TestCase
	outs  [][]string
	index map[string]int
}

func newCollector() *collector { return &collector{index: map[string]int{}} }

func (c *collector) add(r Result) error {
	n := len(c.cases)
	c.cases = merge(c.cases, c.index, r.Case)
	if len(c.cases) > n {
		c.outs = append(c.outs, r.Output)
	} else if len(r.Output) > 0 && r.Case.Failing() {
		c.outs[c.index[caseKey(r.Case)]] = r.Output
	}
	if len(c.cases) > MaxCases {
		return ErrTooLarge
	}
	return nil
}

func (c *collector) results() []Result {
	out := make([]Result, len(c.cases))
	for i := range c.cases {
		out[i] = Result{Case: c.cases[i], Output: c.outs[i]}
	}
	return out
}

func outputLines(last bool, texts ...string) []string {
	var lines []string
	n := 0
	for _, t := range texts {
		for l := range strings.SplitSeq(ansiCodes.ReplaceAllString(t, ""), "\n") {
			if l = strings.TrimRight(l, " \t\r"); l == "" {
				continue
			}
			switch {
			case n < model.MaxResultOutput:
				lines = append(lines, clipLine(l))
			case last:
				lines[n%model.MaxResultOutput] = clipLine(l)
			default:
				return lines
			}
			n++
		}
	}
	if n > model.MaxResultOutput {
		at := n % model.MaxResultOutput
		return slices.Concat(lines[at:], lines[:at])
	}
	return lines
}

func clipLine(s string) string {
	if len(s) > model.MaxOutputLine {
		s = strings.ToValidUTF8(s[:model.MaxOutputLine], "")
	}
	return strings.Clone(s)
}

func nonNegative(f float64) float64 {
	if f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0
	}
	return f
}
