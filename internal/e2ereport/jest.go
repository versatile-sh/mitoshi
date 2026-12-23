package e2ereport

import (
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var jestHead = regexp.MustCompile(`^\s*\{[\s\S]*"(?:testResults|numTotalTests|numTotalTestSuites)"\s*:`)

type jestDecoder struct {
	decoder
	unit *unit
	held []unitCase
	own  bool
}

func decodeJest(r io.Reader, m *room) (*Report, error) {
	out := &Report{Framework: model.StackVitest, Source: model.E2ESourceJest}
	d := jestDecoder{decoder: newDecoder(r, false, out, m), unit: newUnit(out, m)}
	found := false
	d.Object(func(name []byte) {
		switch string(name) {
		case "testResults":
			found = true
			d.List(d.file)
		case "numRuntimeErrorTestSuites", "openHandles", "wasInterrupted":
			d.own = true
		case "startTime":
			if at := sinceEpoch(d.Number()); !at.IsZero() {
				out.StartedAt = &at
			}
		case "success":
			if !d.Null() {
				out.Status = model.E2EAttemptFailed
				if d.Bool() {
					out.Status = model.E2EAttemptPassed
				}
			}
		}
	})
	if err := d.Failure(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotAReport
	}
	if d.own {
		out.Framework = model.StackJest
	}
	if from := out.StartedAt; from != nil && d.unit.whole.to.After(*from) {
		out.DurationMS = ptr(d.unit.whole.to.Sub(*from).Milliseconds())
	} else {
		out.StartedAt = nil
	}
	d.unit.finish()
	return out, nil
}

func sinceEpoch(ms float64) time.Time {
	if ms < 1e12 || ms > 7e12 {
		return time.Time{}
	}
	return time.UnixMilli(int64(ms)).UTC()
}

func (d *jestDecoder) file() {
	file, status, message := "", "", ""
	var from, to time.Time
	kept := d.room.kept
	d.Object(func(name []byte) {
		switch string(name) {
		case "name":
			file = slashes(d.Text(maxPath))
		case "status":
			status = d.Text(maxTitle)
		case "message":
			message = d.Text(maxFault)
		case "startTime":
			from = sinceEpoch(d.Number())
		case "endTime":
			to = sinceEpoch(d.Number())
		case "assertionResults":
			d.List(d.assertion)
		}
	})
	if d.room.kept = kept; d.Err != nil {
		return
	}
	if len(d.held) == 0 && strings.EqualFold(status, "failed") {
		d.held = append(d.held, unitCase{titles: []string{noSuiteRan}, status: model.E2EAttemptFailed, faults: faults(splitFault(message))})
	}
	for _, c := range d.held {
		c.spec = file
		d.unit.add(c)
	}
	clear(d.held)
	d.held = d.held[:0]
	if !from.IsZero() && !to.Before(from) {
		d.unit.ran("", file, from, to.Sub(from))
	}
}

func (d *jestDecoder) assertion() {
	c := unitCase{status: model.E2EAttemptSkipped}
	full, title, invocations := "", "", 0
	d.Object(func(name []byte) {
		switch string(name) {
		case "fullName":
			full = d.Text(maxTitle)
		case "ancestorTitles":
			c.titles = d.texts(maxTitles)
		case "title":
			title = d.Text(maxTitle)
		case "status":
			switch strings.ToLower(d.Text(maxTitle)) {
			case "passed", "focused":
				c.status = model.E2EAttemptPassed
			case "failed":
				c.status = model.E2EAttemptFailed
			}
		case "duration":
			if !d.Null() {
				c.took = ptr(millis(d.Number()))
			}
		case "location":
			_, c.line = d.location()
		case "invocations":
			d.unit.raw = true
			invocations = min(d.Integer(), maxUnits)
		case "retryReasons":
			d.List(func() {
				if text := d.Text(maxFault); len(c.before) < maxAttempts-1 {
					c.before = append(c.before, unitTry{fault: splitFault(text)})
				}
			})
		case "failureMessages":
			d.List(func() {
				if text := d.Text(maxFault); len(c.faults) < maxErrors && text != "" {
					c.faults = append(c.faults, splitFault(text))
				}
			})
		}
	})
	if title == "" && len(c.titles) == 0 {
		title = strings.TrimSpace(full)
	}
	c.titles = append(c.titles, title)
	if c.status != model.E2EAttemptFailed {
		c.faults = nil
	}
	c.untold = max(0, invocations-1-len(c.before))
	size := sizeLight + textSize(c.titles...)
	for _, e := range c.faults {
		size += textSize(e.message, e.stack)
	}
	for _, b := range c.before {
		size += textSize(b.fault.message, b.fault.stack)
	}
	if !d.out.admits(d.room, c.status, len(d.held)) {
		return
	}
	if !d.room.take(size, forErrors) {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	d.held = append(d.held, c)
}
