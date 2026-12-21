package e2ereport

import (
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// CypressSchema names the per-spec file the documented after:spec snippet writes.
const CypressSchema = "mitoshi.cypress/1"

type shotKey struct {
	stem    digest
	attempt int
}

type cypressSpec struct {
	path, video, fault string
	start, end         *time.Time
	tests              int
	shots              []string
}

type ranSpec struct {
	path       string
	start, end *time.Time
	failed     bool
	media      []model.E2EMedia
}

const maxShots = 2000

type cypressDecoder struct {
	decoder
	dir     string
	project string
	specs   []ranSpec
	stems   []digest
	seen    map[digest]int
}

func newCypress(r io.Reader, m *room, dir string) *cypressDecoder {
	out := &Report{
		Framework: model.E2ECypress, Source: model.E2ESourceCypress,
		Unavailable: []string{
			model.E2ELacksAttemptErrors, model.E2ELacksAttemptDurations, model.E2ELacksSteps, model.E2ELacksStepTimes,
			model.E2ELacksWorkers, model.E2ELacksRunStatus,
		},
	}
	return &cypressDecoder{decoder: newDecoder(r, false, out, m), dir: dir, seen: map[digest]int{}}
}

func unknownVersion(out *Report) *Report {
	r := &Report{Framework: out.Framework, Source: out.Source}
	r.note(model.SkipUnknownVersion, 1)
	return r
}

func decodeCypress(r io.Reader, m *room) (*Report, error) {
	d := newCypress(r, m, "")
	schema := ""
	var s cypressSpec
	d.Object(func(name []byte) {
		switch string(name) {
		case "schema":
			schema = d.Text(maxTitle)
		case "cypress":
			d.version = d.Text(maxTitle)
		case "browser":
			d.project = d.Text(maxTitle)
		default:
			d.field(name, &s)
		}
	})
	if err := d.Failure(); err != nil {
		return nil, err
	}
	if schema != CypressSchema && strings.HasPrefix(schema, "mitoshi.cypress/") {
		return unknownVersion(d.out), nil
	}
	if schema != CypressSchema || s.path == "" {
		return nil, ErrNotAReport
	}
	d.add(0, s)
	d.finish()
	if !d.out.span(1) {
		d.out.StartedAt = s.start
	}
	d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksShards)
	return d.out, nil
}

func (d *cypressDecoder) field(name []byte, s *cypressSpec) {
	switch string(name) {
	case "path", "spec":
		s.path = d.Text(maxPath)
	case "started_at":
		s.start = parseTime(d.Text(maxTime))
	case "ended_at":
		s.end = parseTime(d.Text(maxTime))
	case "error":
		s.fault = d.Text(maxFault)
	case "video":
		s.video = inFolder(d.dir, d.Text(maxPath))
	case "screenshots":
		d.List(func() { d.shot(s) })
	case "tests":
		d.List(func() {
			s.tests++
			d.test()
		})
	}
}

func (d *cypressDecoder) shot(s *cypressSpec) {
	file := ""
	d.Object(func(name []byte) {
		if string(name) == "path" {
			file = inFolder(d.dir, d.Text(maxPath))
		}
	})
	if file == "" {
		return
	}
	if len(s.shots) == maxShots || !d.room.take(textSize(file), forErrors) {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	s.shots = append(s.shots, file)
}

var vtcStates = map[string]string{"pass": "passed", "fail": "failed", "skip": "pending"}

type cypressTest struct {
	titles, states []string
	name           string
	fault          rawError
	state, result  string
	took           *int64
	runs           int
}

func (d *cypressDecoder) test() {
	if d.out.full() {
		return
	}
	var t cypressTest
	d.Object(func(name []byte) {
		switch string(name) {
		case "title":
			t.titles = d.texts(maxTitles)
		case "name":
			t.name = d.Text(maxTitle)
		case "state":
			t.state = d.Text(maxTitle)
		case "result":
			t.result = d.Text(maxTitle)
		case "duration_ms", "ms":
			if !d.Null() {
				t.took = ptr(millis(d.Number()))
			}
		case "error", "message":
			t.fault = splitFault(d.Text(maxFault))
		case "attempts":
			d.List(func() {
				s := d.attempt()
				if t.runs++; len(t.states) < maxAttempts {
					t.states = append(t.states, s)
				} else {
					t.states[maxAttempts-1] = s
				}
			})
		}
	})
	if len(t.titles) == 0 && t.name != "" {
		t.titles = []string{t.name}
	}
	if t.state == "" {
		t.state = vtcStates[t.result]
	}
	if len(t.states) == 0 {
		t.states, t.runs = []string{t.state}, 1
	}
	d.keep(t)
}

func (d *cypressDecoder) attempt() (state string) {
	if !d.IsObject() {
		return d.Text(maxTitle)
	}
	d.Object(func(name []byte) {
		if string(name) == "state" {
			state = d.Text(maxTitle)
		}
	})
	return state
}

func (d *cypressDecoder) keep(t cypressTest) {
	if !d.out.admit(d.room, len(t.states)*sizeAttempt+textSize(t.titles...)) {
		return
	}
	d.out.note(model.SkipTruncated, t.runs-len(t.states))
	rec := model.E2ETestRecord{Test: model.E2ETest{TitlePath: titlesOf(t.titles), Expected: model.E2EAttemptPassed, DurationMS: t.took}}
	for i, s := range t.states {
		var got details
		a := model.E2EAttempt{Retry: i, Status: attemptStatus(s)}
		if s == "pending" {
			a.Status = model.E2EAttemptSkipped
		}
		if i == len(t.states)-1 {
			a.Retry = t.runs - 1
			if t.fault.message != "" && a.Status == model.E2EAttemptFailed {
				got.errors = []rawError{t.fault}
			}
		}
		if len(t.states) == 1 {
			a.DurationMS = t.took
		}
		d.out.settle(d.room, &a, got)
		rec.Attempts = append(rec.Attempts, a)
	}
	switch t.state {
	case "pending":
		rec.Test.Outcome, rec.Test.Expected = model.E2ESkipped, model.E2EAttemptSkipped
	case "skipped":
		rec.Test.Outcome = model.E2ENotRun
	default:
		rec.Test.Outcome = outcomeOf(rec.Attempts, model.E2EAttemptPassed)
	}
	d.out.Tests = append(d.out.Tests, rec)
	d.stems = append(d.stems, stemOf(strings.Join(t.titles, "")))
}

func (d *cypressDecoder) add(first int, s cypressSpec) {
	if !d.room.take(sizeSpec+textSize(s.path, s.video), forTests) {
		d.out.note(model.SkipTruncated, 1)
		d.out.cut(first)
		d.stems = nil
		return
	}
	s.path = slashed(s.path)
	if s.fault != "" && s.tests == 0 {
		d.keep(cypressTest{titles: []string{s.path}, state: "failed", states: []string{"failed"}, runs: 1, fault: buildFault(s.fault, s.path)})
	}
	ran := ranSpec{path: s.path, start: s.start, end: s.end, failed: s.fault != "" && s.tests > 0}
	tests, stems := d.out.Tests[first:], d.stems
	d.stems = nil
	for i := range tests {
		t := &tests[i].Test
		t.Spec = s.path
		for _, a := range tests[i].Attempts {
			locate(a.Errors, s.path)
		}
		id := digestOf(append([]string{s.path}, t.TitlePath...)...)
		if d.seen[id]++; d.seen[id] > 1 && len(t.TitlePath) > 0 {
			t.TitlePath[len(t.TitlePath)-1] += " #" + strconv.Itoa(d.seen[id])
		}
	}
	if s.video != "" {
		ran.media = append(ran.media, newMedia("video", "video/mp4", s.video, false))
	}
	d.share(tests, stems, s.shots, &ran)
	d.specs = append(d.specs, ran)
}

func (d *cypressDecoder) share(tests []model.E2ETestRecord, stems []digest, shots []string, spec *ranSpec) {
	if len(shots) == 0 {
		return
	}
	owner := map[shotKey]*model.E2EAttempt{}
	for i := range tests {
		for j := range tests[i].Attempts {
			if key := (shotKey{stems[i], j + 1}); stems[i] != (digest{}) && owner[key] == nil {
				owner[key] = &tests[i].Attempts[j]
			}
		}
	}
	for _, p := range shots {
		base := p[strings.LastIndexByte(p, '/')+1:]
		list, name := &spec.media, ""
		if a := owner[keyOf(base)]; a != nil {
			list, name = &a.Media, base
		}
		if len(*list) >= maxMedia || !d.room.take(sizeMedia+textSize(name, p), forErrors) {
			d.out.note(model.SkipTruncated, 1)
			continue
		}
		*list = append(*list, newMedia(name, "", p, false))
	}
}

var attemptSuffix = regexp.MustCompile(` \(attempt (\d{1,3})\)$`)

func lettersOnly(r rune) rune {
	if unicode.IsLetter(r) || unicode.IsNumber(r) {
		return r
	}
	return -1
}

func stemOf(s string) digest {
	if s = strings.Map(lettersOnly, s); s == "" {
		return digest{}
	}
	return digestOf(s)
}

func keyOf(base string) shotKey {
	name, n := strings.TrimSuffix(base, ".png"), 1
	if m := attemptSuffix.FindStringSubmatch(name); m != nil {
		n, _ = strconv.Atoi(m[1])
		name = strings.TrimSuffix(name, m[0])
	}
	return shotKey{stemOf(strings.TrimSuffix(name, " (failed)")), n}
}

func (d *cypressDecoder) finish() {
	if d.out.Version = line(d.version); d.project != "" {
		d.browser(d.project, d.project)
		d.project = line(d.project)
	}
	for i := range d.out.Tests {
		d.out.Tests[i].Test.Project = d.project
	}
	for _, s := range d.specs {
		key := SpecKey(d.project, s.path)
		if s.failed {
			d.out.GlobalErrors++
		}
		if s.start != nil && s.end != nil && !s.end.Before(*s.start) {
			if d.out.SpecTimes == nil {
				d.out.SpecTimes = map[string]SpecTime{}
			}
			d.out.SpecTimes[key] = SpecTime{StartedAt: s.start, DurationMS: s.end.Sub(*s.start).Milliseconds()}
		}
		if len(s.media) > 0 {
			if d.out.SpecMedia == nil {
				d.out.SpecMedia = map[string][]model.E2EMedia{}
			}
			d.out.SpecMedia[key] = append(d.out.SpecMedia[key], s.media...)
		}
	}
	d.out.place(d.room, 0)
}
