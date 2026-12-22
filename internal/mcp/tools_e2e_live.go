package mcp

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/e2estats"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxE2ELiveSuites  = 50
	maxE2ELiveRunning = 20
	e2eSilentS        = 120
)

// E2ELiveReader reads what the jobs of a run attempt sent about their browser suites while the run went.
// Without it, or for a caller who may not read samples, a run has only its reports.
type E2ELiveReader interface {
	E2ELive(ctx context.Context, ref model.RunRef) []model.JobTests
}

type e2eLiveSpecs struct {
	Done    int  `json:"done"`
	Total   *int `json:"total"`
	Failed  int  `json:"failed"`
	NotRun  int  `json:"not_run"`
	Carried int  `json:"carried,omitempty"`
	Running int  `json:"running"`
}

type e2eLiveSuite struct {
	JobID     int64             `json:"job_id"`
	Runner    string            `json:"runner"`
	Shard     int               `json:"shard,omitempty"`
	Shards    int               `json:"shards,omitempty"`
	State     string            `json:"state"`
	SilentS   int               `json:"silent_s"`
	Specs     e2eLiveSpecs      `json:"specs"`
	Tests     model.E2ETotals   `json:"tests"`
	Untrusted map[string]string `json:"untrusted"`
}

type e2eLiveTest struct {
	JobID      int64             `json:"job_id"`
	Outcome    model.E2EOutcome  `json:"outcome"`
	WholeSpec  bool              `json:"whole_spec,omitempty"`
	DurationMS *int64            `json:"duration_ms"`
	Retries    *int              `json:"retries"`
	At         time.Time         `json:"at"`
	Untrusted  map[string]string `json:"untrusted"`
}

type e2eLive struct {
	Suites     []e2eLiveSuite `json:"suites"`
	SuitesMore int            `json:"suites_more,omitempty"`
	Tests      []e2eLiveTest  `json:"tests"`
	Truncated  bool           `json:"truncated"`
}

type e2eReported struct {
	parts, specs, tests int
	trouble             []model.E2ETest
	unsent              []model.E2EUnsent
}

func sameSpec(a, b string) bool {
	return a == b || strings.HasSuffix(a, "/"+b) || strings.HasSuffix(b, "/"+a)
}

func e2eReportedOf(rep model.E2ERunReport, job int64) e2eReported {
	var out e2eReported
	ids := map[string]bool{}
	for _, m := range rep.Machines {
		for _, j := range m.Jobs {
			if j.JobID != job {
				continue
			}
			out.parts, out.specs, out.tests = out.parts+1, out.specs+j.Specs, out.tests+j.Totals.Tests
			if m.Unsent != nil && len(m.Jobs) == 1 {
				out.unsent = append(out.unsent, *m.Unsent)
			}
			for _, t := range m.Trouble {
				ids[t.Test] = true
			}
		}
	}
	for _, r := range rep.Runs {
		for _, t := range r.Tests {
			if ids[t.ID] {
				out.trouble = append(out.trouble, t)
			}
		}
	}
	return out
}

func (r e2eReported) covers(s model.SuiteState) bool {
	return r.parts > 0 && (r.specs >= s.Specs+s.SpecsOnly || s.SpecsOnly == 0 && r.tests >= s.Tests.Tests)
}

func (r e2eReported) has(t model.SuiteTest) bool {
	return slices.ContainsFunc(r.trouble, func(x model.E2ETest) bool {
		return sameSpec(x.Spec, t.Spec) && (t.Project == "" || t.Project == x.Project) && slices.Equal(t.Title, x.TitlePath)
	})
}

func (r e2eReported) completed(j model.JobTests) model.JobTests {
	if len(r.unsent) == 0 {
		return j
	}
	suite, tests := *j.Suite, model.E2ETotals{Flaky: new(int), NotRun: new(int)}
	e2estats.AddTotals(&tests, suite.Tests)
	for _, u := range r.unsent {
		j.Done += u.Specs
		e2estats.AddTotals(&tests, u.Totals)
		for _, s := range u.List {
			switch s.Outcome {
			case model.E2EFailed:
				j.Failed++
			case model.E2ENotRun:
				suite.NotRun++
			}
		}
		j.Running = slices.DeleteFunc(slices.Clone(j.Running), func(t model.LiveTest) bool {
			return slices.ContainsFunc(u.List, func(s model.E2EUnsentSpec) bool { return sameSpec(s.Spec, t.Name) })
		})
	}
	if j.Total > 0 {
		j.Total = max(j.Total, j.Done)
	}
	suite.Tests, j.Suite = tests, &suite
	return j
}

func e2eLiveState(j model.JobTests, covered bool) string {
	busy := len(j.Running) > 0 && !j.Suite.Ended
	switch {
	case covered && !busy:
		return "reported"
	case j.Suite.Ended:
		return "ended"
	case j.SilentS > e2eSilentS:
		return "silent"
	case busy:
		return "running"
	case j.Suite.Together:
		return "no_result_yet"
	}
	return "between_specs"
}

func e2eLiveSuiteOf(j model.JobTests, covered bool, names int) e2eLiveSuite {
	row := e2eLiveSuite{
		JobID: j.JobID, Runner: j.Runner, Shard: j.Suite.Shard, Shards: j.Suite.Shards, State: e2eLiveState(j, covered), SilentS: int(math.Round(j.SilentS)),
		Specs: e2eLiveSpecs{Done: j.Done, Failed: j.Failed, NotRun: j.Suite.NotRun, Carried: j.Suite.Carried, Running: len(j.Running) + j.RunningMore},
		Tests: j.Suite.Tests, Untrusted: map[string]string{},
	}
	if !model.CountsSpecs(j.Runner) {
		row.Runner = model.SuiteSpec
	}
	if j.Total > 0 {
		row.Specs.Total = &j.Total
	}
	var running []string
	for _, r := range j.Running[:min(len(j.Running), names)] {
		running = append(running, clipText(r.Name, clipLine))
	}
	if len(running) > 0 {
		row.Untrusted["running"] = strings.Join(running, ", ")
	}
	return row
}

func e2eLiveOf(rep model.E2ERunReport, jobs []model.JobTests, outcome string, limit int) *e2eLive {
	out := &e2eLive{Suites: []e2eLiveSuite{}, Tests: []e2eLiveTest{}}
	jobs = slices.DeleteFunc(slices.Clone(jobs), func(j model.JobTests) bool { return j.Suite == nil })
	if len(jobs) == 0 {
		return nil
	}
	names := max(1, maxE2ELiveRunning/len(jobs))
	for i, j := range jobs {
		reported := e2eReportedOf(rep, j.JobID)
		covered := reported.covers(*j.Suite)
		if i < maxE2ELiveSuites {
			out.Suites = append(out.Suites, e2eLiveSuiteOf(reported.completed(j), covered, min(names, max(maxE2ELiveRunning-i*names, 0))))
		} else {
			out.SuitesMore++
		}
		if covered {
			continue
		}
		out.Truncated = out.Truncated || j.Suite.TroubleMore > 0
		for _, t := range j.Suite.Trouble {
			if outcome != "" && string(t.Outcome) != outcome || reported.has(t) {
				continue
			}
			row := e2eLiveTest{JobID: j.JobID, Outcome: t.Outcome, WholeSpec: len(t.Title) == 0, DurationMS: t.DurationMS, Retries: t.Retries, At: t.At, Untrusted: e2eName(t.Spec, t.Project, t.Title)}
			out.Tests = append(out.Tests, row)
		}
	}
	slices.SortStableFunc(out.Tests, func(a, b e2eLiveTest) int { return b.At.Compare(a.At) })
	if len(out.Tests) > limit {
		out.Tests, out.Truncated = out.Tests[:limit], true
	}
	if outcome != "" && outcome != string(model.E2EFailed) && outcome != string(model.E2EFlaky) {
		out.Tests, out.Truncated = nil, false
	}
	return out
}

func addE2ELive(ctx context.Context, b E2EReader, rep model.E2ERunReport, a e2eRunArgs, limit int, out map[string]any) {
	out["in_progress"] = rep.Machines != nil
	r, ok := b.(E2ELiveReader)
	if !ok || rep.Machines == nil && len(rep.Runs) > 0 {
		return
	}
	ref := model.RunRef{Repo: rep.Repo, ID: rep.RunID, Attempt: rep.RunAttempt}
	if live := e2eLiveOf(rep, r.E2ELive(ctx, ref), a.Outcome, limit); live != nil {
		out["live"] = live
	}
}
