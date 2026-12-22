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
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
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
	maxText         = 512
)

var reportExt = map[string]bool{".xml": true, ".trx": true, ".json": true, ".jsonl": true, ".tap": true}

// ErrTooLarge reports an archive or report that is over a limit.
var ErrTooLarge = errors.New("junit: input too large")

// ErrTooManyEntries reports an archive with more files than are read.
var ErrTooManyEntries = errors.New("junit: too many entries")

func limited(err error) error {
	if errors.Is(err, bounded.ErrTooLarge) {
		return ErrTooLarge
	}
	return err
}

type suiteFrame struct{ name, host string }

var specFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

func attrs(t xml.StartElement) (name, host string, hasID bool) {
	for _, a := range t.Attr {
		switch a.Name.Local {
		case "name":
			name = a.Value
		case "hostname":
			host = a.Value
		case "id":
			hasID = true
		}
	}
	return name, host, hasID
}

func projectOf(root bool, class string, suites []suiteFrame) string {
	if !root || len(suites) != 1 || class != suites[0].name || !specFile.MatchString(class) {
		return ""
	}
	return clip(suites[0].host)
}

type caseElem struct {
	Name      string     `xml:"name,attr"`
	ClassName string     `xml:"classname,attr"`
	File      string     `xml:"file,attr"`
	Time      string     `xml:"time,attr"`
	Failure   []struct{} `xml:"failure"`
	Error     []struct{} `xml:"error"`
	Skipped   []skipElem `xml:"skipped"`
	FlakyFail []struct{} `xml:"flakyFailure"`
	FlakyErr  []struct{} `xml:"flakyError"`
}

type skipElem struct {
	Type string `xml:"type,attr"`
}

func (e caseElem) status() model.TestStatus {
	switch {
	case slices.ContainsFunc(e.Skipped, func(s skipElem) bool { return s.Type == "todo" }):
		return model.TestSkipped
	case len(e.Error) > 0:
		return model.TestError
	case len(e.Failure) > 0:
		return model.TestFailed
	case len(e.Skipped) > 0:
		return model.TestSkipped
	}
	return model.TestPassed
}

// Parse streams one JUnit XML report and returns its test cases; repeated cases of the same suite, project and name are merged, failed then passed marking the case flaky.
// The hostname of a suite is the browser project in a Playwright report only; in any other it names a machine and is ignored.
func Parse(r io.Reader) ([]model.TestCase, error) {
	dec := xml.NewDecoder(bounded.NewXML(r))
	var suites []suiteFrame
	root := false
	var out []model.TestCase
	index := map[string]int{}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, limited(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "testsuites":
				_, _, root = attrs(t)
			case "testsuite":
				name, host, _ := attrs(t)
				suites = append(suites, suiteFrame{name, host})
			case "testcase":
				var e caseElem
				if err := dec.DecodeElement(&e, &t); err != nil {
					return nil, limited(err)
				}
				c := build(e, suites)
				c.Project = projectOf(root, e.ClassName, suites)
				out = merge(out, index, c)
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
	return out, nil
}

func build(e caseElem, suites []suiteFrame) model.TestCase {
	suite := e.ClassName
	if suite == "" && len(suites) > 0 {
		suite = suites[len(suites)-1].name
	}
	c := model.TestCase{Suite: clip(suite), Name: clip(e.Name), File: clip(e.File), Status: e.status()}
	c.DurationS = seconds(e.Time)
	c.Flaky = len(e.FlakyFail)+len(e.FlakyErr) > 0 && !c.Failing()
	return c
}

func caseKey(c model.TestCase) string {
	return c.Suite + "\x00" + c.Project + "\x00" + c.Name + "\x00" + c.File
}

func merge(out []model.TestCase, index map[string]int, c model.TestCase) []model.TestCase {
	k := caseKey(c)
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

func clipText(s string) string {
	if len(s) > maxFailure {
		s = strings.ToValidUTF8(s[len(s)-maxFailure:], "")
	}
	return strings.Clone(s)
}

func clip(s string) string {
	if len(s) > maxText {
		return strings.Clone(strings.ToValidUTF8(s[:maxText], ""))
	}
	return s
}

// ParseZip reads every report entry of a zip archive (.xml, .trx, .json, .jsonl, .tap), told apart by content; unsafe names, over-limit entries, unknown content and malformed reports are skipped and counted in the notes.
func ParseZip(raw []byte) ([]model.TestCase, []model.CoverageNote, error) {
	if len(raw) > MaxArtifactBytes {
		return nil, nil, ErrTooLarge
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, err
	}
	if len(zr.File) > maxEntries {
		return nil, nil, ErrTooManyEntries
	}
	unknown, bad := 0, 0
	var out []model.TestCase
	var unpacked uint64
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || !safeName(f.Name) || !reportExt[strings.ToLower(path.Ext(f.Name))] {
			continue
		}
		unpacked += f.UncompressedSize64
		if unpacked > maxUnpackedSize {
			return nil, nil, ErrTooLarge
		}
		rc, err := f.Open()
		if err != nil {
			bad++
			continue
		}
		cases, err := ParseReport(rc)
		_ = rc.Close()
		if errors.Is(err, ErrUnknownFormat) {
			unknown++
			continue
		}
		if err != nil {
			bad++
			continue
		}
		out = append(out, cases...)
		if len(out) > MaxCases {
			return nil, nil, ErrTooLarge
		}
	}
	var notes []model.CoverageNote
	if bad > 0 {
		notes = append(notes, model.CoverageNote{Reason: model.SkipFailed, Count: bad})
	}
	if unknown > 0 && len(out) == 0 {
		notes = append(notes, model.CoverageNote{Reason: model.SkipUnknownFormat, Count: unknown})
	}
	return out, notes, nil
}

func safeName(name string) bool {
	return fs.ValidPath(name) && !strings.ContainsAny(name, "\\:") && !strings.HasPrefix(name, "/")
}
