package diag

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

const maxJUnitBytes = 5 << 20

type xmlProblem struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

type xmlCase struct {
	Name      string      `xml:"name,attr"`
	Classname string      `xml:"classname,attr"`
	File      string      `xml:"file,attr"`
	Line      string      `xml:"line,attr"`
	Failure   *xmlProblem `xml:"failure"`
	Error     *xmlProblem `xml:"error"`
}

type xmlSuite struct {
	Cases  []xmlCase  `xml:"testcase"`
	Suites []xmlSuite `xml:"testsuite"`
}

func (s xmlSuite) walk(fn func(xmlCase)) {
	for _, c := range s.Cases {
		fn(c)
	}
	for _, c := range s.Suites {
		c.walk(fn)
	}
}

// ParseJUnit returns one test failure per failing or erroring test case of a JUnit XML document; malformed or oversized input yields none.
func ParseJUnit(data []byte) []model.Failure {
	if len(data) > maxJUnitBytes {
		return nil
	}
	var root xmlSuite
	if err := xml.NewDecoder(io.LimitReader(bytes.NewReader(data), maxJUnitBytes)).Decode(&root); err != nil {
		return nil
	}
	var out []model.Failure
	root.walk(func(c xmlCase) {
		p := c.Failure
		if p == nil {
			p = c.Error
		}
		if p == nil || len(out) >= maxPerTool*2 {
			return
		}
		test := c.Name
		if c.Classname != "" {
			test = c.Classname + "." + c.Name
		}
		msg := strings.TrimSpace(p.Message)
		body := strings.Split(strings.TrimSpace(p.Body), "\n")
		if msg == "" {
			msg = firstNonEmpty(body)
		}
		line, _ := strconv.Atoi(c.Line)
		out = append(out, model.Failure{
			Kind: model.FailTest, Tool: "junit", Test: test, Title: test + " failed", File: c.File, Line: line, Message: msg,
			Excerpt: body,
			Hint:    "Reproduce with the test runner that wrote this report, filtered to this test; the message and stack above come from the report.",
		})
	})
	return out
}
