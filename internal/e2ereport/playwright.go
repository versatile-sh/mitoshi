package e2ereport

import (
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type pwLocation struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

type pwError struct {
	Message  string      `json:"message"`
	Stack    string      `json:"stack"`
	Value    string      `json:"value"`
	Snippet  string      `json:"snippet"`
	Location *pwLocation `json:"location"`
}

func (e pwError) model(root string) model.E2EError {
	msg := e.Message
	if msg == "" {
		msg = e.Value
	}
	file, at := "", 0
	if e.Location != nil {
		file, at = relative(root, e.Location.File), e.Location.Line
	}
	return newError(msg, e.Stack, e.Snippet, file, at)
}

type pwShard struct {
	Current int `json:"current"`
	Total   int `json:"total"`
}

func (r *Report) setShard(s *pwShard) {
	if s != nil && s.Total > 0 && s.Total <= 10000 && s.Current > 0 && s.Current <= s.Total {
		r.Shard, r.Shards = s.Current, s.Total
	}
}

type pwStep struct {
	Title    string   `json:"title"`
	Duration float64  `json:"duration"`
	Error    *pwError `json:"error"`
	Steps    []pwStep `json:"steps"`
}

type pwResult struct {
	Worker      int       `json:"workerIndex"`
	Parallel    int       `json:"parallelIndex"`
	Status      string    `json:"status"`
	Duration    float64   `json:"duration"`
	Error       *pwError  `json:"error"`
	Errors      []pwError `json:"errors"`
	Retry       int       `json:"retry"`
	Start       string    `json:"startTime"`
	Steps       []pwStep  `json:"steps"`
	Attachments []struct {
		Name        string `json:"name"`
		ContentType string `json:"contentType"`
		Path        string `json:"path"`
		Body        string `json:"body"`
	} `json:"attachments"`
}

type pwSuite struct {
	Title  string    `json:"title"`
	File   string    `json:"file"`
	Suites []pwSuite `json:"suites"`
	Specs  []struct {
		Title string   `json:"title"`
		Tags  []string `json:"tags"`
		Line  int      `json:"line"`
		Tests []struct {
			Expected string     `json:"expectedStatus"`
			Project  string     `json:"projectName"`
			Status   string     `json:"status"`
			Results  []pwResult `json:"results"`
		} `json:"tests"`
	} `json:"specs"`
}

type pwReport struct {
	Config struct {
		RootDir  string            `json:"rootDir"`
		Version  string            `json:"version"`
		Shard    *pwShard          `json:"shard"`
		Reporter []json.RawMessage `json:"reporter"`
	} `json:"config"`
	Suites []pwSuite         `json:"suites"`
	Errors []json.RawMessage `json:"errors"`
	Stats  *struct {
		Start    string  `json:"startTime"`
		Duration float64 `json:"duration"`
	} `json:"stats"`
}

// DecodePlaywrightJSON reads the output of the Playwright json reporter.
func DecodePlaywrightJSON(r io.Reader) (*Report, error) {
	var in pwReport
	if err := json.NewDecoder(elide(r, false)).Decode(&in); err != nil {
		return nil, err
	}
	if in.Stats == nil {
		return nil, ErrNotAReport
	}
	out := &Report{
		Framework: model.E2EPlaywright, Source: model.E2ESourcePlaywrightJSON, Version: line(in.Config.Version), GlobalErrors: len(in.Errors),
		StartedAt: parseTime(in.Stats.Start), DurationMS: ptr(millis(in.Stats.Duration)),
		Unavailable: []string{model.E2ELacksStepTimes, model.E2ELacksRunStatus},
	}
	out.setShard(in.Config.Shard)
	if out.Shard == 0 {
		out.Unavailable = append(out.Unavailable, model.E2ELacksShards)
	}
	if onlyFailures(in.Config.Reporter) {
		out.note(model.SkipOnlyFailures, 1)
	}
	d := pwDecoder{out: out, root: in.Config.RootDir, seen: map[string]int{}}
	for _, s := range in.Suites {
		d.suite(slashed(s.File), nil, s, 0)
	}
	return out, nil
}

func onlyFailures(reporters []json.RawMessage) bool {
	for _, raw := range reporters {
		var pair []json.RawMessage
		if json.Unmarshal(raw, &pair) != nil || len(pair) < 2 {
			continue
		}
		var name string
		var opt struct {
			OnlyFailures bool `json:"onlyFailures"`
		}
		if json.Unmarshal(pair[0], &name) == nil && name == "json" && json.Unmarshal(pair[1], &opt) == nil && opt.OnlyFailures {
			return true
		}
	}
	return false
}

func parseTime(s string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() < 2000 {
		return nil
	}
	return ptr(t.UTC())
}

type pwDecoder struct {
	out  *Report
	root string
	seen map[string]int
}

func (d *pwDecoder) suite(spec string, titles []string, s pwSuite, depth int) {
	if depth > maxDepth {
		d.out.note(model.SkipTruncated, len(s.Specs))
		return
	}
	for _, sp := range s.Specs {
		path := titlesOf(append(slices.Clone(titles), sp.Title))
		for _, t := range sp.Tests {
			if len(d.out.Tests) >= maxTests {
				d.out.note(model.SkipTruncated, 1)
				continue
			}
			rec := model.E2ETestRecord{Test: model.E2ETest{
				Spec: spec, Project: line(t.Project), TitlePath: path, Line: max(sp.Line, 0), Tags: tagsOf(sp.Tags), Expected: attemptStatus(t.Expected),
			}}
			key := SpecKey(rec.Test.Project, spec) + "\x00" + TestID("", "", "", path)
			for _, r := range t.Results {
				a := d.attempt(r)
				a.Repeat = d.seen[key]
				rec.Attempts = append(rec.Attempts, a)
			}
			d.seen[key]++
			rec.Test.Outcome = outcomeOf(rec.Attempts, rec.Test.Expected)
			d.out.seal(&rec)
			d.out.Tests = append(d.out.Tests, rec)
		}
	}
	for _, c := range s.Suites {
		d.suite(spec, append(slices.Clone(titles), c.Title), c, depth+1)
	}
}

func (d *pwDecoder) attempt(r pwResult) model.E2EAttempt {
	a := model.E2EAttempt{
		Retry: max(r.Retry, 0), Status: attemptStatus(r.Status), StartedAt: parseTime(r.Start), DurationMS: ptr(millis(r.Duration)),
	}
	if r.Worker >= 0 && a.Status != model.E2EAttemptSkipped {
		a.Worker, a.Parallel = ptr(r.Worker), ptr(max(r.Parallel, 0))
	}
	for i, e := range r.Errors {
		m := e.model(d.root)
		if i == 0 && r.Error != nil {
			if full := r.Error.model(d.root); full.Message != "" {
				m = full
				if m.File == "" && e.Location != nil {
					m.File, m.Line = slashed(relative(d.root, e.Location.File)), max(e.Location.Line, 0)
				}
			}
		}
		a.Errors = append(a.Errors, m)
	}
	if len(r.Errors) == 0 && r.Error != nil {
		a.Errors = append(a.Errors, r.Error.model(d.root))
	}
	var steps []rawStep
	flattenSteps(r.Steps, -1, 0, &steps)
	a.Steps, a.StepsCut = pickSteps(steps)
	for _, m := range r.Attachments {
		if !internalAttachment(m.Name) {
			a.Media = append(a.Media, newMedia(m.Name, m.ContentType, m.Path, m.Path == ""))
		}
	}
	return a
}

func flattenSteps(in []pwStep, parent, depth int, out *[]rawStep) {
	for _, s := range in {
		if depth > maxDepth || len(*out) >= maxRawSteps {
			return
		}
		st := model.E2EStep{Title: line(s.Title), Category: "test.step", Depth: depth, DurationMS: millis(s.Duration), Failed: s.Error != nil}
		if s.Error != nil {
			st.Error = clean(s.Error.Message, maxTitle, true)
		}
		*out = append(*out, rawStep{step: st, parent: parent})
		flattenSteps(s.Steps, len(*out)-1, depth+1, out)
	}
}
