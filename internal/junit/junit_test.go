package junit_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/junit"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const report = `<?xml version="1.0"?>
<testsuites>
  <testsuite name="suite-a">
    <testcase classname="pkg.A" name="ok" time="0.5"/>
    <testcase classname="pkg.A" name="bad" time="1.25"><failure message="x">trace</failure><system-out>noise</system-out></testcase>
    <testcase name="skip" time="0"><skipped/></testcase>
    <testcase classname="pkg.A" name="retry" time="2"><flakyFailure message="x"/></testcase>
    <testcase classname="pkg.A" name="twice" time="1"><failure/></testcase>
    <testcase classname="pkg.A" name="twice" time="1"/>
    <testcase classname="pkg.A" name="boom"><error/></testcase>
  </testsuite>
</testsuites>`

func byName(cases []model.TestCase, name string) model.TestCase {
	for _, c := range cases {
		if c.Name == name {
			return c
		}
	}
	return model.TestCase{}
}

func TestParseMapsStatusesSuitesAndFlaky(t *testing.T) {
	t.Parallel()
	cases, err := junit.Parse(strings.NewReader(report))
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 6 {
		t.Fatalf("cases = %+v", cases)
	}
	if c := byName(cases, "bad"); c.Status != model.TestFailed || c.DurationS != 1.25 || c.Suite != "pkg.A" {
		t.Errorf("bad = %+v", c)
	}
	if c := byName(cases, "skip"); c.Status != model.TestSkipped || c.Suite != "suite-a" {
		t.Errorf("skip = %+v", c)
	}
	if c := byName(cases, "boom"); c.Status != model.TestError {
		t.Errorf("boom = %+v", c)
	}
	if c := byName(cases, "retry"); c.Status != model.TestPassed || !c.Flaky {
		t.Errorf("retry = %+v", c)
	}
	if c := byName(cases, "twice"); c.Status != model.TestPassed || !c.Flaky || c.DurationS != 2 {
		t.Errorf("twice = %+v", c)
	}
}

func TestParseRejectsMalformedXML(t *testing.T) {
	t.Parallel()
	if _, err := junit.Parse(strings.NewReader("<testsuite><testcase name=")); err == nil {
		t.Fatal("want an error")
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseZipSkipsUnsafeAndNonXMLEntries(t *testing.T) {
	t.Parallel()
	raw := zipOf(t, map[string]string{
		"results/a.xml":   report,
		"../evil.xml":     report,
		"/abs.xml":        report,
		"win\\b.xml":      report,
		"notes.txt":       report,
		"results/bad.xml": "<testsuite",
	})
	cases, notes, err := junit.ParseZip(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 6 {
		t.Fatalf("only the safe xml entry counts, got %d", len(cases))
	}
	if len(notes) != 1 || notes[0].Reason != model.SkipFailed || notes[0].Count != 1 {
		t.Errorf("the malformed report must be counted, got %+v", notes)
	}
}

func TestParseZipRefusesOversizedArchive(t *testing.T) {
	t.Parallel()
	if _, _, err := junit.ParseZip(make([]byte, junit.MaxArtifactBytes+1)); !errors.Is(err, junit.ErrTooLarge) {
		t.Fatalf("err = %v", err)
	}
}
