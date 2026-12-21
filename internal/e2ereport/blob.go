package e2ereport

import (
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// BlobEntry is the event log inside a Playwright blob report.
	BlobEntry = "report.jsonl"

	blobVersion = 2
)

type blobEntry struct {
	TestID   string      `json:"testId"`
	Title    string      `json:"title"`
	Location *pwLocation `json:"location"`
	Tags     []string    `json:"tags"`
	Repeat   int         `json:"repeatEachIndex"`
	Entries  []blobEntry `json:"entries"`
}

type blobAttachment struct {
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Path        string `json:"path"`
}

type blobParams struct {
	Version int      `json:"version"`
	Shard   *pwShard `json:"shard"`

	Config struct {
		Version string `json:"version"`
		RootDir string `json:"rootDir"`
	} `json:"config"`

	Project struct {
		Name   string      `json:"name"`
		Suites []blobEntry `json:"suites"`
		Use    struct {
			Browser string `json:"browserName"`
		} `json:"use"`
	} `json:"project"`

	TestID   string `json:"testId"`
	ResultID string `json:"resultId"`
	Test     struct {
		TestID   string `json:"testId"`
		Expected string `json:"expectedStatus"`
	} `json:"test"`
	Result struct {
		ID          string           `json:"id"`
		Retry       int              `json:"retry"`
		Worker      int              `json:"workerIndex"`
		Parallel    int              `json:"parallelIndex"`
		Start       float64          `json:"startTime"`
		Duration    float64          `json:"duration"`
		Status      string           `json:"status"`
		Errors      []pwError        `json:"errors"`
		Attachments []blobAttachment `json:"attachments"`
	} `json:"result"`
	Step struct {
		ID       string   `json:"id"`
		Parent   string   `json:"parentStepId"`
		Title    string   `json:"title"`
		Category string   `json:"category"`
		Start    float64  `json:"startTime"`
		Duration float64  `json:"duration"`
		Error    *pwError `json:"error"`
	} `json:"step"`
	Attachments []blobAttachment `json:"attachments"`
}

type blobEvent struct {
	Method string     `json:"method"`
	Params blobParams `json:"params"`
}

type blobResult struct {
	attempt model.E2EAttempt
	start   float64
	steps   []rawStep
	index   map[string]int
	cut     int
}

type blobTest struct {
	rec     model.E2ETestRecord
	repeat  int
	order   []string
	results map[string]*blobResult
}

type blobDecoder struct {
	out   *Report
	root  string
	order []string
	tests map[string]*blobTest
}

// DecodeBlob reads the event log of a Playwright blob report. A log cut in the middle keeps what was read and is noted as truncated.
func DecodeBlob(r io.Reader) (*Report, error) {
	d := blobDecoder{tests: map[string]*blobTest{}, out: &Report{Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightBlob}}
	dec := json.NewDecoder(elide(r, true))
	first := true
	for {
		var e blobEvent
		err := dec.Decode(&e)
		if errors.Is(err, io.EOF) {
			break
		}
		var mismatch *json.UnmarshalTypeError
		if err != nil && !errors.As(err, &mismatch) {
			if first || (!errors.Is(err, io.ErrUnexpectedEOF) && !isSyntax(err)) {
				return nil, err
			}
			d.out.note(model.SkipTruncated, 1)
			break
		}
		if first {
			if e.Method != "onBlobReportMetadata" {
				return nil, ErrNotAReport
			}
			if e.Params.Version < 1 || e.Params.Version > blobVersion {
				d.out.note(model.SkipUnknownVersion, 1)
				return d.out, nil
			}
			first = false
		}
		if mismatch != nil {
			d.out.note(model.SkipFailed, 1)
			continue
		}
		d.event(e)
	}
	if first {
		return nil, ErrNotAReport
	}
	d.finish()
	return d.out, nil
}

func isSyntax(err error) bool {
	var s *json.SyntaxError
	return errors.As(err, &s)
}

func (d *blobDecoder) event(e blobEvent) {
	p := &e.Params
	switch e.Method {
	case "onBlobReportMetadata":
		d.out.setShard(p.Shard)
	case "onConfigure":
		d.out.Version, d.root = line(p.Config.Version), p.Config.RootDir
	case "onProject":
		d.project(p)
	case "onTestBegin":
		d.begin(p)
	case "onStepBegin":
		d.stepBegin(p)
	case "onStepEnd":
		d.stepEnd(p)
	case "onAttach":
		if r := d.result(p.TestID, p.ResultID); r != nil {
			r.attach(p.Attachments)
		}
	case "onTestEnd":
		d.end(p)
	case "onError":
		d.out.GlobalErrors++
	case "onEnd":
		d.out.Status = runStatus(p.Result.Status)
		if at := epoch(p.Result.Start); at != nil {
			d.out.StartedAt, d.out.DurationMS = at, ptr(millis(p.Result.Duration))
		}
	}
}

func epoch(ms float64) *time.Time {
	if ms < 1e12 || ms > 1e13 {
		return nil
	}
	return ptr(time.UnixMilli(int64(ms)).UTC())
}

func (d *blobDecoder) project(p *blobParams) {
	name := line(p.Project.Name)
	if b := line(p.Project.Use.Browser); b != "" {
		if d.out.Browsers == nil {
			d.out.Browsers = map[string]string{}
		}
		d.out.Browsers[name] = b
	}
	for _, s := range p.Project.Suites {
		spec := s.Title
		if s.Location != nil && s.Location.File != "" {
			spec = s.Location.File
		}
		d.plan(name, slashed(relative(d.root, spec)), nil, s.Entries, 0)
	}
}

func (d *blobDecoder) plan(project, spec string, titles []string, in []blobEntry, depth int) {
	if depth > maxDepth {
		d.out.note(model.SkipTruncated, len(in))
		return
	}
	for _, e := range in {
		path := append(titles[:len(titles):len(titles)], e.Title)
		if e.TestID == "" {
			d.plan(project, spec, path, e.Entries, depth+1)
			continue
		}
		if len(d.order) >= maxTests {
			d.out.note(model.SkipTruncated, 1)
			continue
		}
		if d.tests[e.TestID] != nil {
			continue
		}
		t := &blobTest{repeat: max(e.Repeat, 0), results: map[string]*blobResult{}}
		t.rec.Test = model.E2ETest{Spec: spec, Project: project, TitlePath: titlesOf(path), Tags: tagsOf(e.Tags), Expected: model.E2EAttemptPassed}
		if e.Location != nil {
			t.rec.Test.Line = max(e.Location.Line, 0)
		}
		d.tests[e.TestID] = t
		d.order = append(d.order, e.TestID)
	}
}

func (d *blobDecoder) result(test, id string) *blobResult {
	if t := d.tests[test]; t != nil {
		return t.results[id]
	}
	return nil
}

func (d *blobDecoder) begin(p *blobParams) {
	t := d.tests[p.TestID]
	if t == nil || t.results[p.Result.ID] != nil {
		return
	}
	if len(t.order) >= maxAttempts {
		d.out.note(model.SkipTruncated, 1)
		return
	}
	r := &blobResult{start: p.Result.Start, index: map[string]int{}}
	r.attempt = model.E2EAttempt{
		Retry: max(p.Result.Retry, 0), Repeat: t.repeat, Status: model.E2EAttemptInterrupted, StartedAt: epoch(p.Result.Start),
	}
	if p.Result.Worker >= 0 {
		r.attempt.Worker, r.attempt.Parallel = ptr(p.Result.Worker), ptr(max(p.Result.Parallel, 0))
	}
	t.results[p.Result.ID] = r
	t.order = append(t.order, p.Result.ID)
}

func (d *blobDecoder) stepBegin(p *blobParams) {
	r := d.result(p.TestID, p.ResultID)
	if r == nil {
		return
	}
	if len(r.steps) >= maxRawSteps {
		r.cut++
		return
	}
	parent, depth := -1, 0
	if i, ok := r.index[p.Step.Parent]; ok && p.Step.Parent != "" {
		parent, depth = i, min(r.steps[i].step.Depth+1, maxDepth)
	}
	st := model.E2EStep{Title: line(p.Step.Title), Category: line(p.Step.Category), Depth: depth}
	if r.start > 0 && p.Step.Start >= r.start {
		st.OffsetMS = ptr(millis(p.Step.Start - r.start))
	}
	r.index[p.Step.ID] = len(r.steps)
	r.steps = append(r.steps, rawStep{step: st, parent: parent})
}

func (d *blobDecoder) stepEnd(p *blobParams) {
	r := d.result(p.TestID, p.ResultID)
	if r == nil {
		return
	}
	i, ok := r.index[p.Step.ID]
	if !ok {
		return
	}
	st := &r.steps[i].step
	st.DurationMS, st.Failed = millis(p.Step.Duration), p.Step.Error != nil
	if p.Step.Error != nil {
		st.Error = clean(p.Step.Error.Message, maxTitle, true)
	}
}

func (r *blobResult) attach(in []blobAttachment) {
	for _, a := range in {
		if len(r.attempt.Media) <= maxMedia && !internalAttachment(a.Name) {
			r.attempt.Media = append(r.attempt.Media, newMedia(a.Name, a.ContentType, a.Path, a.Path == ""))
		}
	}
}

func (d *blobDecoder) end(p *blobParams) {
	t := d.tests[p.Test.TestID]
	if t == nil {
		return
	}
	if p.Test.Expected != "" {
		t.rec.Test.Expected = attemptStatus(p.Test.Expected)
	}
	r := t.results[p.Result.ID]
	if r == nil {
		return
	}
	r.attempt.Status, r.attempt.DurationMS = attemptStatus(p.Result.Status), ptr(millis(p.Result.Duration))
	if r.attempt.Status == model.E2EAttemptSkipped {
		r.attempt.Worker, r.attempt.Parallel = nil, nil
	}
	for i, e := range p.Result.Errors {
		if i == maxErrors {
			break
		}
		r.attempt.Errors = append(r.attempt.Errors, e.model(d.root))
	}
	if p.Result.Attachments != nil {
		r.attempt.Media = nil
		r.attach(p.Result.Attachments)
	}
}

func (d *blobDecoder) finish() {
	for _, id := range d.order {
		t := d.tests[id]
		for _, rid := range t.order {
			r := t.results[rid]
			r.attempt.Steps, r.attempt.StepsCut = pickSteps(r.steps)
			r.attempt.StepsCut += r.cut
			t.rec.Attempts = append(t.rec.Attempts, r.attempt)
		}
		t.rec.Test.Outcome = outcomeOf(t.rec.Attempts, t.rec.Test.Expected)
		d.out.seal(&t.rec)
		d.out.Tests = append(d.out.Tests, t.rec)
	}
	if d.out.Shard == 0 {
		d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksShards)
	}
	if d.out.Status == "" {
		d.out.Unavailable = append(d.out.Unavailable, model.E2ELacksRunStatus)
	}
	d.tests, d.order = nil, nil
}
