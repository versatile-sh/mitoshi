// Package junit reads test reports (JUnit XML, TRX, Jest and Vitest JSON, TAP, libtest JSON), alone or inside a zip archive, with hard size limits.
package junit

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// MaxArtifactBytes is the largest artifact archive that is read.
	MaxArtifactBytes = 20 << 20
	// MaxCases is the most test cases kept from one archive.
	MaxCases = 20000

	maxReportBytes  = 32 << 20
	maxUnpackedSize = 96 << 20
	maxEntries      = 500
)

var reportExt = map[string]bool{".xml": true, ".trx": true, ".json": true, ".jsonl": true, ".tap": true}

// ErrTooLarge reports an archive or report that is over a limit.
var ErrTooLarge = errors.New("junit: input too large")

type caseElem struct {
	Name      string     `xml:"name,attr"`
	ClassName string     `xml:"classname,attr"`
	File      string     `xml:"file,attr"`
	Time      string     `xml:"time,attr"`
	Failure   []struct{} `xml:"failure"`
	Error     []struct{} `xml:"error"`
	Skipped   []struct{} `xml:"skipped"`
	FlakyFail []struct{} `xml:"flakyFailure"`
	FlakyErr  []struct{} `xml:"flakyError"`
}

func (e caseElem) status() model.TestStatus {
	switch {
	case len(e.Error) > 0:
		return model.TestError
	case len(e.Failure) > 0:
		return model.TestFailed
	case len(e.Skipped) > 0:
		return model.TestSkipped
	}
	return model.TestPassed
}

// Parse streams one JUnit XML report and returns its test cases; repeated cases of the same suite and name are merged, failed then passed marking the case flaky.
func Parse(r io.Reader) ([]model.TestCase, error) {
	lr := &io.LimitedReader{R: r, N: maxReportBytes + 1}
	dec := xml.NewDecoder(lr)
	var suites []string
	var out []model.TestCase
	index := map[string]int{}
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
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "testsuite":
				name := ""
				for _, a := range t.Attr {
					if a.Name.Local == "name" {
						name = a.Value
					}
				}
				suites = append(suites, name)
			case "testcase":
				var e caseElem
				if err := dec.DecodeElement(&e, &t); err != nil {
					return nil, err
				}
				out = merge(out, index, build(e, suites))
				if len(out) > MaxCases {
					return nil, ErrTooLarge
				}
			}
		case xml.EndElement:
			if t.Name.Local == "testsuite" && len(suites) > 0 {
				suites = suites[:len(suites)-1]
			}
		}
	}
	if lr.N <= 0 {
		return nil, ErrTooLarge
	}
	return out, nil
}

func build(e caseElem, suites []string) model.TestCase {
	suite := e.ClassName
	if suite == "" && len(suites) > 0 {
		suite = suites[len(suites)-1]
	}
	c := model.TestCase{Suite: clip(suite), Name: clip(e.Name), File: clip(e.File), Status: e.status()}
	c.DurationS = seconds(e.Time)
	c.Flaky = len(e.FlakyFail)+len(e.FlakyErr) > 0 && !c.Failing()
	return c
}

func merge(out []model.TestCase, index map[string]int, c model.TestCase) []model.TestCase {
	k := c.Suite + "\x00" + c.Name + "\x00" + c.File
	i, seen := index[k]
	if !seen {
		index[k] = len(out)
		return append(out, c)
	}
	prev := out[i]
	if prev.Failing() != c.Failing() && (prev.Status == model.TestPassed || c.Status == model.TestPassed) {
		prev.Flaky = true
	}
	prev.Flaky = prev.Flaky || c.Flaky
	prev.DurationS += c.DurationS
	if c.Status != model.TestSkipped || prev.Status == model.TestSkipped {
		prev.Status = c.Status
	}
	out[i] = prev
	return out
}

func seconds(v string) float64 {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", ""), 64)
	if err != nil || f < 0 || math.IsInf(f, 0) || math.IsNaN(f) {
		return 0
	}
	return f
}

func clip(s string) string {
	if len(s) > 512 {
		s = strings.ToValidUTF8(s[:512], "")
	}
	return s
}

// ParseZip reads every report entry of a zip archive (.xml, .trx, .json, .jsonl, .tap), told apart by content; unsafe names, over-limit entries, unknown content and malformed reports are skipped.
func ParseZip(raw []byte) ([]model.TestCase, error) {
	if len(raw) > MaxArtifactBytes {
		return nil, ErrTooLarge
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > maxEntries {
		return nil, ErrTooLarge
	}
	var out []model.TestCase
	var unpacked uint64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !safeName(f.Name) || !reportExt[strings.ToLower(path.Ext(f.Name))] {
			continue
		}
		unpacked += f.UncompressedSize64
		if unpacked > maxUnpackedSize {
			return nil, ErrTooLarge
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		cases, err := ParseReport(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		out = append(out, cases...)
		if len(out) > MaxCases {
			return nil, ErrTooLarge
		}
	}
	return out, nil
}

func safeName(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:") && !strings.HasPrefix(name, "/")
}
