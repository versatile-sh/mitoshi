package e2ereport

import (
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxXML = 64 << 20

var (
	scriptFile  = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	cypressSpec = regexp.MustCompile(`\.cy\.[cm]?[jt]sx?$`)
	attachment  = regexp.MustCompile(`\[\[ATTACHMENT\|([^\]\r\n]{1,1000})\]\]`)
)

type junitProblem struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
	Stack   string `xml:"stackTrace"`
}

func (p junitProblem) model() model.E2EError {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		text = strings.TrimSpace(p.Stack)
	}
	msg := p.Message
	if msg == "" {
		msg, _, _ = strings.Cut(text, "\n    at ")
	}
	return newError(msg, text, "", "", 0)
}

type junitCase struct {
	Name    string         `xml:"name,attr"`
	Class   string         `xml:"classname,attr"`
	Time    string         `xml:"time,attr"`
	Failure []junitProblem `xml:"failure"`
	Error   []junitProblem `xml:"error"`
	Skipped []struct{}     `xml:"skipped"`
	Flaky   []junitProblem `xml:"flakyFailure"`
	FlakyE  []junitProblem `xml:"flakyError"`
	Rerun   []junitProblem `xml:"rerunFailure"`
	RerunE  []junitProblem `xml:"rerunError"`
	Out     []string       `xml:"system-out"`
}

type junitSuite struct{ name, host, file, at string }

func xmlAttr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func hasAttr(t xml.StartElement, name string) bool {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return true
		}
	}
	return false
}

type junitDecoder struct {
	out        *Report
	playwright bool
	reruns     bool
	file       string
	suites     []junitSuite
	seen       map[string]int
}

// DecodeJUnit reads a JUnit report only when its shape says a browser test tool wrote it; anything else is ErrNotAReport.
func DecodeJUnit(r io.Reader) (*Report, error) {
	lr := &io.LimitedReader{R: r, N: maxXML + 1}
	dec := xml.NewDecoder(lr)
	d := junitDecoder{out: &Report{Source: model.E2ESourceJUnit}, seen: map[string]int{}}
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if lr.N <= 0 {
			return nil, ErrTooLarge
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "testsuites":
				d.playwright = hasAttr(t, "id")
			case "testsuite":
				s := junitSuite{name: xmlAttr(t, "name"), host: xmlAttr(t, "hostname"), file: xmlAttr(t, "file"), at: xmlAttr(t, "timestamp")}
				if cypressSpec.MatchString(s.file) {
					d.file = s.file
				}
				d.suites = append(d.suites, s)
			case "testcase":
				var c junitCase
				if err := dec.DecodeElement(&c, &t); err != nil {
					return nil, err
				}
				if err := d.add(c); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == "testsuite" && len(d.suites) > 0 {
				d.suites = d.suites[:len(d.suites)-1]
			}
		}
	}
	if len(d.out.Tests) == 0 {
		return nil, ErrNotAReport
	}
	d.finish()
	return d.out, nil
}

func (d *junitDecoder) add(c junitCase) error {
	rec := model.E2ETestRecord{Test: model.E2ETest{Expected: model.E2EAttemptPassed}}
	switch {
	case d.playwright && len(d.suites) == 1 && c.Class == d.suites[0].name && scriptFile.MatchString(c.Class):
		name, project := c.Name, line(d.suites[0].host)
		if project != "" {
			name = strings.TrimPrefix(name, "["+project+"] ")
		}
		d.out.Framework = model.E2EPlaywright
		rec.Test.Spec, rec.Test.Project, rec.Test.TitlePath = slashed(c.Class), project, titlesOf(strings.Split(name, " › "))
	case d.file != "":
		d.out.Framework = model.E2ECypress
		rec.Test.Spec, rec.Test.TitlePath = slashed(d.file), titlesOf([]string{c.Name})
	default:
		return ErrNotAReport
	}
	if len(d.out.Tests) >= maxTests {
		d.out.note(model.SkipTruncated, 1)
		return nil
	}
	rec.Attempts = d.attempts(c)
	switch last := rec.Attempts[len(rec.Attempts)-1].Status; {
	case last == model.E2EAttemptSkipped:
		rec.Test.Outcome, rec.Test.Expected = model.E2ESkipped, model.E2EAttemptSkipped
	default:
		rec.Test.Outcome = outcomeOf(rec.Attempts, model.E2EAttemptPassed)
	}
	d.out.Tests = append(d.out.Tests, rec)
	return nil
}

func (d *junitDecoder) attempts(c junitCase) []model.E2EAttempt {
	final := model.E2EAttempt{Status: model.E2EAttemptPassed}
	problems := append(c.Error, c.Failure...)
	if len(problems) > 0 {
		final.Status = model.E2EAttemptFailed
	} else if len(c.Skipped) > 0 {
		final.Status = model.E2EAttemptSkipped
	}
	for i, p := range problems {
		if i < maxErrors {
			final.Errors = append(final.Errors, p.model())
		}
	}
	if s, err := strconv.ParseFloat(strings.TrimSpace(c.Time), 64); err == nil {
		final.DurationMS = ptr(millis(s * 1000))
	}
	for _, o := range c.Out {
		for _, m := range attachment.FindAllStringSubmatch(o, maxMedia) {
			final.Media = append(final.Media, newMedia("", "", m[1], false))
		}
	}
	earlier := append(append(append(c.Flaky, c.FlakyE...), c.Rerun...), c.RerunE...)
	if len(earlier) == 0 {
		return []model.E2EAttempt{final}
	}
	d.reruns = true
	out := make([]model.E2EAttempt, 0, len(earlier)+1)
	for i, p := range earlier {
		out = append(out, model.E2EAttempt{Retry: i, Status: model.E2EAttemptFailed, Errors: []model.E2EError{p.model()}})
	}
	final.Retry = len(earlier)
	return append(out, final)
}

func (d *junitDecoder) finish() {
	lacks := []string{
		model.E2ELacksSteps, model.E2ELacksStepTimes, model.E2ELacksWorkers, model.E2ELacksStartTimes,
		model.E2ELacksShards, model.E2ELacksRunStatus, model.E2ELacksNotRun,
	}
	if !d.reruns {
		lacks = append(lacks, model.E2ELacksAttempts)
	}
	project, media := false, false
	for _, t := range d.out.Tests {
		project = project || t.Test.Project != ""
		media = media || len(t.Attempts[len(t.Attempts)-1].Media) > 0
	}
	if !project {
		lacks = append(lacks, model.E2ELacksProjects)
	}
	if !media {
		lacks = append(lacks, model.E2ELacksMedia)
	}
	d.out.Unavailable = lacks
	for i := range d.out.Tests {
		d.out.seal(&d.out.Tests[i])
	}
}
