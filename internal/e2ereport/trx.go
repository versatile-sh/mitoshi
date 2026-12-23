package e2ereport

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/bounded"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxCategories = 20

type trxCase struct {
	id   digest
	name string
	c    unitCase
	at   time.Time
}

type trxClass struct {
	name string
	tags []string
}

type trxDecoder struct {
	junitDecoder
	cases   []trxCase
	classes map[digest]trxClass
}

func isTRX(head []byte) bool {
	return bytes.Contains(head, []byte("<TestRun")) || bytes.Contains(head, []byte("VisualStudio/TeamTest/2010"))
}

func decodeTRX(r io.Reader, m *room) (*Report, error) {
	out := &Report{Framework: model.StackDotnet, Source: model.E2ESourceTRX}
	d := trxDecoder{junitDecoder: junitDecoder{dec: xml.NewDecoder(bounded.NewXML(r)), out: out, room: m}, classes: map[digest]trxClass{}}
	kept := m.kept
	d.each(d.element, nil)
	if m.kept = kept; d.err != nil && !errors.Is(d.err, io.EOF) {
		return nil, d.err
	}
	if len(d.cases) == 0 && out.Status == "" {
		return nil, ErrNotAReport
	}
	u := newUnit(out, m)
	for _, x := range d.cases {
		class := d.classes[x.id]
		x.c.spec, x.c.tags = class.name, class.tags
		x.c.titles = []string{withoutClass(class.name, x.name)}
		u.add(x.c)
		if x.c.took != nil {
			u.ran("", class.name, x.at, duration(x.c.took))
		}
	}
	u.finish()
	return out, nil
}

func (d *trxDecoder) element(t xml.StartElement) {
	switch t.Name.Local {
	case "Times":
		start, end := timeOf(attr(t, "start")), timeOf(attr(t, "finish"))
		if !start.IsZero() && !end.Before(start) {
			d.out.StartedAt, d.out.DurationMS = &start, ptr(end.Sub(start).Milliseconds())
		}
	case "ResultSummary":
		switch strings.ToLower(attr(t, "outcome")) {
		case "completed", "passed", "warning", "passedbutrunaborted":
			d.out.Status = model.E2EAttemptPassed
		case "aborted", "timeout":
			d.out.Status = model.E2EAttemptInterrupted
		default:
			d.out.Status = model.E2EAttemptFailed
		}
	case "RunInfo":
		if strings.EqualFold(attr(t, "outcome"), "Error") {
			d.out.GlobalErrors++
		}
	case "UnitTestResult":
		d.result(t)
		return
	case "UnitTest":
		d.definition(t)
		return
	}
	d.each(d.element, nil)
}

func (d *trxDecoder) result(t xml.StartElement) {
	status := trxStatus(attr(t, "outcome"))
	if !d.out.admits(d.room, status, len(d.cases)) {
		d.skip(t)
		return
	}
	x := trxCase{id: digestOf(attr(t, "testId")), name: attr(t, "testName"), at: timeOf(attr(t, "startTime"))}
	x.c.status, x.c.took = status, clockMS(attr(t, "duration"))
	if end := timeOf(attr(t, "endTime")); x.c.took == nil && !x.at.IsZero() && !end.Before(x.at) {
		x.c.took = ptr(end.Sub(x.at).Milliseconds())
	}
	fault := d.fault()
	if x.c.status == model.E2EAttemptFailed {
		x.c.faults = faults(fault)
	}
	if d.err != nil {
		return
	}
	if !d.room.take(sizeLight+textSize(x.name, fault.message, fault.stack), forErrors) {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	d.cases = append(d.cases, x)
}

func (d *trxDecoder) fault() (out rawError) {
	d.each(func(t xml.StartElement) {
		switch t.Name.Local {
		case "Message":
			if text := d.text(2 * maxMessage); out.message == "" {
				out.message = strings.TrimSpace(text)
			}
		case "StackTrace":
			if text := d.text(2 * maxStack); out.stack == "" {
				out.stack = strings.TrimRight(text, " \r\n\t")
			}
		case "Output", "ErrorInfo", "InnerResults", "UnitTestResult":
			if inner := d.fault(); out.message == "" && out.stack == "" {
				out = inner
			}
		default:
			d.skip(t)
		}
	}, nil)
	return out
}

func (d *trxDecoder) definition(t xml.StartElement) {
	id, class := digestOf(attr(t, "id")), trxClass{}
	var inside func(xml.StartElement)
	inside = func(t xml.StartElement) {
		switch t.Name.Local {
		case "TestMethod":
			class.name, _, _ = strings.Cut(attr(t, "className"), ",")
			class.name = line(class.name)
		case "TestCategoryItem":
			if tag := attr(t, "TestCategory"); tag != "" && len(class.tags) < maxCategories {
				class.tags = append(class.tags, line(tag))
			}
		}
		d.each(inside, nil)
	}
	d.each(inside, nil)
	if _, seen := d.classes[id]; d.err != nil || seen {
		return
	}
	if !d.room.take(sizeSpec+textSize(class.name)+textSize(class.tags...), forErrors) {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	d.classes[id] = class
}

func trxStatus(outcome string) string {
	switch strings.ToLower(strings.TrimSpace(outcome)) {
	case "passed", "passedbutrunaborted", "completed", "warning":
		return model.E2EAttemptPassed
	case "failed", "error", "aborted":
		return model.E2EAttemptFailed
	case "timeout":
		return model.E2EAttemptTimedOut
	}
	return model.E2EAttemptSkipped
}

func clockMS(v string) *int64 {
	parts := strings.Split(strings.TrimSpace(v), ":")
	if len(parts) != 3 {
		return nil
	}
	days, hours, found := strings.Cut(parts[0], ".")
	if !found {
		days, hours = "0", parts[0]
	}
	total := 0.0
	for _, p := range []struct {
		text string
		unit float64
	}{{days, 86400}, {hours, 3600}, {parts[1], 60}, {parts[2], 1}} {
		n, err := strconv.ParseFloat(p.text, 64)
		if err != nil {
			return nil
		}
		total += n * p.unit
	}
	return ptr(millis(total * 1000))
}
