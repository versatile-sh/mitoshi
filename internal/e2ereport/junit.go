package e2ereport

import (
	"cmp"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

var (
	scriptFile  = regexp.MustCompile(`\.[cm]?[jt]sx?$`)
	cypressFile = regexp.MustCompile(`\.cy\.[cm]?[jt]sx?$`)
	attachment  = regexp.MustCompile(`\[\[ATTACHMENT\|([^\]\r\n]{1,1000})\]\]`)
)

type junitSuite struct{ name, host, file string }

type junitCase struct {
	name, class, time string
	skipped           bool
	problems          map[string][]rawError
	counts            map[string]int
	media             []rawMedia
}

type junitDecoder struct {
	dec        *xml.Decoder
	err        error
	out        *Report
	room       *room
	playwright bool
	reruns     bool
	file       string
	suites     []junitSuite
}

func decodeJUnit(r io.Reader, m *room) (*Report, error) {
	d := junitDecoder{dec: xml.NewDecoder(bounded.NewXML(r)), out: &Report{Source: model.E2ESourceJUnit}, room: m}
	d.each(d.element, nil)
	whole, large := d.err == nil || errors.Is(d.err, io.EOF), errors.Is(d.err, bounded.ErrTooLarge)
	if len(d.out.Tests) == 0 && !large {
		return nil, ErrNotAReport
	}
	if !whole {
		return nil, d.err
	}
	d.finish()
	return d.out, nil
}

func (d *junitDecoder) each(visit func(xml.StartElement), text func(xml.CharData)) {
	for d.err == nil {
		var tok xml.Token
		if tok, d.err = d.dec.Token(); d.err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			visit(t)
		case xml.CharData:
			if text != nil {
				text(t)
			}
		case xml.EndElement:
			return
		}
	}
}

func (d *junitDecoder) skip(xml.StartElement) { d.each(d.skip, nil) }

func (d *junitDecoder) text(limit int) string {
	var b []byte
	d.each(d.skip, func(t xml.CharData) { b = append(b, t[:min(len(t), limit-len(b))]...) })
	return string(b)
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Local == name {
			return strings.Clone(textx.Clip(a.Value, 2*maxMessage))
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

func (d *junitDecoder) element(t xml.StartElement) {
	switch t.Name.Local {
	case "testsuites":
		d.playwright = hasAttr(t, "id")
	case "testsuite":
		s := junitSuite{name: attr(t, "name"), host: attr(t, "hostname"), file: attr(t, "file")}
		if cypressFile.MatchString(s.file) {
			d.file = s.file
		}
		d.suites = append(d.suites, s)
		defer func() { d.suites = d.suites[:len(d.suites)-1] }()
	case "testcase":
		d.testcase(t)
		return
	}
	d.each(d.element, nil)
}

func (d *junitDecoder) testcase(t xml.StartElement) {
	if d.out.full() {
		d.skip(t)
		return
	}
	c := junitCase{
		name: attr(t, "name"), class: attr(t, "classname"), time: attr(t, "time"), problems: map[string][]rawError{}, counts: map[string]int{},
	}
	d.each(func(t xml.StartElement) {
		switch kind := t.Name.Local; kind {
		case "failure", "error", "flakyFailure", "flakyError", "rerunFailure", "rerunError":
			if c.counts[kind]++; c.counts[kind] > maxAttempts {
				d.skip(t)
				return
			}
			c.problems[kind] = append(c.problems[kind], d.problem(t))
		case "skipped":
			c.skipped = true
			d.skip(t)
		case "system-out":
			d.each(d.skip, func(text xml.CharData) {
				for _, m := range attachment.FindAllSubmatch(text, maxMedia) {
					if len(c.media) == maxMedia {
						d.out.note(model.SkipTruncated, 1)
						continue
					}
					c.media = append(c.media, rawMedia{file: string(m[1])})
				}
			})
		default:
			d.skip(t)
		}
	}, nil)
	if d.err == nil {
		d.add(c)
	}
}

func (d *junitDecoder) problem(t xml.StartElement) rawError {
	var text []byte
	stack := ""
	d.each(func(t xml.StartElement) {
		if t.Name.Local == "stackTrace" {
			stack = d.text(2 * maxStack)
			return
		}
		d.skip(t)
	}, func(t xml.CharData) { text = append(text, t[:min(len(t), 2*maxStack-len(text))]...) })
	body := cmp.Or(strings.TrimSpace(string(text)), strings.TrimSpace(stack))
	msg := attr(t, "message")
	if msg == "" {
		msg, _, _ = strings.Cut(body, "\n    at ")
	}
	return rawError{message: textx.Clip(msg, 2*maxMessage), stack: body}
}

func (d *junitDecoder) add(c junitCase) {
	playwright := d.playwright && len(d.suites) == 1 && c.class == d.suites[0].name && scriptFile.MatchString(c.class)
	if !playwright && d.file == "" {
		d.err = ErrNotAReport
		return
	}
	attempts, found := d.attempts(c)
	if !d.out.admit(d.room, len(attempts)*sizeAttempt+textSize(c.name, c.class, d.file)) {
		return
	}
	rec := model.E2ETestRecord{Test: model.E2ETest{Expected: model.E2EAttemptPassed}, Attempts: attempts}
	if playwright {
		name, project := c.name, line(d.suites[0].host)
		if project != "" {
			name = strings.TrimPrefix(name, "["+project+"] ")
		}
		d.out.Framework = model.E2EPlaywright
		rec.Test.Spec, rec.Test.Project, rec.Test.TitlePath = slashed(c.class), project, titlesOf(strings.Split(name, titleSep))
	} else {
		d.out.Framework = model.E2ECypress
		rec.Test.Spec, rec.Test.TitlePath = slashed(d.file), titlesOf(strings.Split(c.name, titleSep))
	}
	for i := range rec.Attempts {
		d.out.settle(d.room, &rec.Attempts[i], found[i])
	}
	if rec.Attempts[len(rec.Attempts)-1].Status == model.E2EAttemptSkipped {
		rec.Test.Outcome, rec.Test.Expected = model.E2ESkipped, model.E2EAttemptSkipped
	} else {
		rec.Test.Outcome = outcomeOf(rec.Attempts, model.E2EAttemptPassed)
	}
	d.out.Tests = append(d.out.Tests, rec)
}

func (d *junitDecoder) attempts(c junitCase) (out []model.E2EAttempt, found []details) {
	final := model.E2EAttempt{Status: model.E2EAttemptPassed}
	problems := append(c.problems["error"], c.problems["failure"]...)
	if len(problems) > 0 {
		final.Status = model.E2EAttemptFailed
	} else if c.skipped {
		final.Status = model.E2EAttemptSkipped
	}
	if s, err := strconv.ParseFloat(strings.TrimSpace(c.time), 64); err == nil {
		final.DurationMS = ptr(millis(s * 1000))
	}
	for _, kind := range []string{"flakyFailure", "flakyError", "rerunFailure", "rerunError"} {
		for i, e := range c.problems[kind] {
			if len(out) < maxAttempts-1 {
				out = append(out, model.E2EAttempt{Retry: final.Retry + i, Status: model.E2EAttemptFailed})
				found = append(found, details{errors: []rawError{e}})
			}
		}
		final.Retry += c.counts[kind]
	}
	d.reruns = d.reruns || final.Retry > 0
	d.out.note(model.SkipTruncated, final.Retry-len(out))
	return append(out, final), append(found, details{errors: problems[:min(len(problems), maxErrors)], media: c.media})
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
	for i := range d.out.Tests {
		t := &d.out.Tests[i]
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
	d.out.place(d.room, 0)
}
