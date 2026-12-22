package e2ereport

import (
	"io"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const vtcResultsVersion = 1

var vtcHead = regexp.MustCompile(`^\s*\{\s*"schema"\s*:\s*\d+\s*,\s*"runner"\s*:\s*"`)

func decodeVTC(r io.Reader, m *room, dir string) (*Report, error) {
	d := newCypress(r, m, dir)
	schema, runner, shard, of, ran := 0, "", 0, 0, 0
	d.Object(func(name []byte) {
		switch string(name) {
		case "schema":
			schema = d.Integer()
		case "runner":
			runner = d.Text(maxTitle)
		case "runner_version":
			d.version = d.Text(maxTitle)
		case "browser":
			d.Object(func(name []byte) {
				if string(name) == "name" {
					d.project = d.Text(maxTitle)
				}
			})
		case "shard":
			if !d.Null() {
				shard = d.Integer() + 1
			}
		case "of":
			of = d.Integer()
		case "problems":
			d.List(func() { d.out.GlobalErrors++ })
		case "not_run":
			d.notRun()
		case "specs":
			d.List(func() {
				if d.spec() == 0 {
					ran++
				}
			})
		}
	})
	if err := d.Failure(); err != nil {
		return nil, err
	}
	if runner != model.E2ECypress && runner != model.SuiteSpec {
		return nil, ErrNotAReport
	}
	if schema != vtcResultsVersion {
		return unknownVersion(d.out), nil
	}
	if runner == model.SuiteSpec {
		d.asUnits()
	}
	if d.out.setShard(shard, of); d.out.Shard == 0 {
		d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksShards)
	}
	d.finish()
	d.out.span(ran)
	d.out.Whole = true
	return d.out, nil
}

func (d *cypressDecoder) spec() (fromAttempt int) {
	first := len(d.out.Tests)
	var s cypressSpec
	d.Object(func(name []byte) {
		if string(name) == "from_attempt" {
			s.fromAttempt = max(d.Integer(), 0)
			return
		}
		d.field(name, &s)
	})
	if s.path == "" {
		clear(d.out.Tests[first:])
		d.out.Tests, d.stems = d.out.Tests[:first], nil
		d.out.note(model.SkipFailed, 1)
		return 0
	}
	d.add(first, s)
	return s.fromAttempt
}

func (d *cypressDecoder) notRun() {
	left := &d.out.NotStarted
	d.Object(func(name []byte) {
		switch string(name) {
		case "reason":
			left.Reason = line(d.Text(maxTitle))
		case "specs":
			d.List(func() {
				p := slashed(d.Text(maxPath))
				switch {
				case p == "":
				case d.room.take(sizeSpec+textSize(p), forTests):
					left.Specs = append(left.Specs, p)
				default:
					d.out.note(model.SkipTruncated, 1)
				}
			})
		}
	})
}

func (r *Report) span(ran int) bool {
	var from, to time.Time
	for _, t := range r.SpecTimes {
		if t.FromAttempt > 0 {
			continue
		}
		ran--
		end := t.StartedAt.Add(time.Duration(t.DurationMS) * time.Millisecond)
		if from.IsZero() || t.StartedAt.Before(from) {
			from = *t.StartedAt
		}
		if end.After(to) {
			to = end
		}
	}
	if from.IsZero() || ran != 0 {
		return false
	}
	r.StartedAt, r.DurationMS = &from, ptr(to.Sub(from).Milliseconds())
	return true
}

func inFolder(dir, p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	if p == "" || dir == "" || path.IsAbs(p) {
		return p
	}
	return path.Join(dir, p)
}
