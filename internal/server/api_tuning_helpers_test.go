package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var orgNow = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

type orgSource struct {
	mu        sync.Mutex
	runs      map[string][]model.Run
	facts     map[string]model.DeliveryFacts
	caches    map[string]model.CacheStore
	artifacts map[string]model.ArtifactStore
	samples   map[int64]map[int64][]model.Sample
	perDay    int
	most      int
	err       error
	asked     []time.Time
	later     time.Duration
}

func (o *orgSource) clock() time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()
	return orgNow.Add(o.later)
}

func (o *orgSource) Provider() string { return "github" }

func (o *orgSource) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, errors.New("the page must not list runs one page at a time")
}

func (o *orgSource) GetRun(context.Context, string, int64, int) (model.Run, error) {
	return model.Run{}, errors.New("not used")
}

func (o *orgSource) History(context.Context, model.Run, int) ([]model.Run, error) { return nil, nil }

func (o *orgSource) JobLog(context.Context, string, int64, bool) (model.JobLog, error) {
	return model.JobLog{}, model.ErrLogGone
}

func (o *orgSource) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return nil, nil
}

func (o *orgSource) CheckSuites(context.Context, string, string) ([]model.CheckSuite, error) {
	return nil, nil
}

func (o *orgSource) Deliveries(context.Context, time.Time, time.Time) ([]model.DeliveryIssue, error) {
	return nil, nil
}

func (o *orgSource) RunsSince(_ context.Context, repo string, since time.Time, limit int) (model.RunHistory, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.asked = append(o.asked, since)
	if o.err != nil {
		return model.RunHistory{}, o.err
	}
	var h model.RunHistory
	if o.most > 0 {
		limit = o.most
	}
	for _, r := range o.runs[repo] {
		if r.CreatedAt.Before(since) {
			continue
		}
		h.Total++
		if len(h.Runs) < limit {
			r.Jobs = nil
			h.Runs = append(h.Runs, r)
		} else if h.From.IsZero() {
			h.From = h.Runs[len(h.Runs)-1].CreatedAt
		}
	}
	return h, nil
}

func (o *orgSource) RunsOn(_ context.Context, repo string, day time.Time) (int, error) {
	n := 0
	for _, r := range o.runs[repo] {
		if !r.CreatedAt.Before(day) && r.CreatedAt.Before(day.Add(24*time.Hour)) {
			n++
		}
	}
	return n + o.perDay, nil
}

func (o *orgSource) DeliveryFacts(_ context.Context, repo string, _ time.Time) (model.DeliveryFacts, error) {
	f, ok := o.facts[repo]
	if !ok {
		return f, &github.APIError{Status: http.StatusForbidden}
	}
	return f, nil
}

func (o *orgSource) CacheUsage(_ context.Context, repo string) (model.CacheUsage, error) {
	c, err := o.Caches(context.Background(), repo)
	return model.CacheUsage{Count: c.Count, SizeBytes: c.SizeBytes}, err
}

func (o *orgSource) Caches(_ context.Context, repo string) (model.CacheStore, error) {
	c, ok := o.caches[repo]
	if !ok {
		return c, &github.APIError{Status: http.StatusForbidden}
	}
	return c, nil
}

func (o *orgSource) Artifacts(_ context.Context, repo string) (model.ArtifactStore, error) {
	a, ok := o.artifacts[repo]
	if !ok {
		return a, &github.RateLimitError{Reset: orgNow.Add(30 * time.Minute)}
	}
	return a, nil
}

func (o *orgSource) Samples(_ context.Context, run model.Run) (map[int64][]model.Sample, error) {
	return o.samples[run.ID], nil
}

func (o *orgSource) WorkflowJobs(_ context.Context, run model.Run) ([]model.WorkflowJob, error) {
	if run.WorkflowPath == "" {
		return nil, errors.New("no file")
	}
	return []model.WorkflowJob{{ID: "build", Name: "build"}, {ID: "test", Name: "test", Needs: []string{"build"}}}, nil
}

type orgStep struct {
	name string
	s    int
}

func orgJob(id int64, name, label string, at time.Time, waitS int, steps ...orgStep) model.Job {
	begin := at.Add(time.Duration(waitS) * time.Second)
	j := model.Job{ID: id, Name: name, Labels: []string{label}, OS: "linux", Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &begin}
	t := begin
	for i, s := range steps {
		from, to := t, t.Add(time.Duration(s.s)*time.Second)
		j.Steps = append(j.Steps, model.Step{Number: i + 1, Name: s.name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: &from, CompletedAt: &to})
		t = to
	}
	j.CompletedAt = &t
	return j
}

func orgRun(repo string, id int64, at time.Time, testS int) model.Run {
	build := orgJob(id*10, "build", "ubuntu-latest", at, 5, orgStep{"Set up job", 2}, orgStep{"Run actions/setup-node@v6", 20}, orgStep{"Run npm ci", 60}, orgStep{"Run npm run build", 100})
	r := model.Run{
		RunRef: model.RunRef{Repo: repo, ID: id, Attempt: 1}, Number: int(id), Workflow: "ci", WorkflowPath: ".github/workflows/ci.yml", Event: "push", Branch: "main",
		SHA: "abc" + strconv.FormatInt(id, 10), Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, CreatedAt: at, StartedAt: &at,
	}
	done := *build.CompletedAt
	r.Jobs = []model.Job{build}
	for i := range 2 {
		j := orgJob(id*10+int64(i)+1, "test ("+strconv.Itoa(i+1)+"/2)", "ubuntu-latest", done.Add(2*time.Second), 5, orgStep{"Set up job", 2}, orgStep{"Run actions/setup-node@v6", 20}, orgStep{"Run npm ci", 60}, orgStep{"Run npm test", testS})
		r.Jobs = append(r.Jobs, j)
	}
	end := *r.Jobs[2].CompletedAt
	r.CompletedAt = &end
	return r
}

func newOrg(n int, every time.Duration, testS func(i int) int) *orgSource {
	o := &orgSource{runs: map[string][]model.Run{}, facts: map[string]model.DeliveryFacts{}, caches: map[string]model.CacheStore{}, artifacts: map[string]model.ArtifactStore{}, samples: map[int64]map[int64][]model.Sample{}}
	for i := range n {
		o.runs["o/r"] = append(o.runs["o/r"], orgRun("o/r", int64(1000-i), orgNow.Add(-time.Hour-time.Duration(i)*every), testS(i)))
	}
	return o
}

func evenly(s int) func(int) int { return func(int) int { return s } }

func (o *orgSource) server(t *testing.T, opt Options) *Server {
	t.Helper()
	hub := newFakeHub()
	hub.views = map[int64]model.RunView{}
	for _, runs := range o.runs {
		for _, r := range runs {
			v := model.RunView{Run: r}
			for _, j := range r.Jobs {
				v.Jobs = append(v.Jobs, model.JobView{Job: j})
			}
			hub.views[r.ID] = v
		}
	}
	if opt.Repos == nil {
		opt.Repos = []string{"o/r"}
	}
	branches := &model.BranchBook{}
	branches.Set("o/r", "main")
	return New(Deps{Hub: hub, UI: testUI, Store: &fakeStore{}, Source: o, Samples: o, Workflows: o, Branches: branches, Now: o.clock}, opt)
}

func ask[T any](t *testing.T, s *Server, target string) T {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d: %s", target, rec.Code, rec.Body)
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v", target, err)
	}
	return out
}

func (o *orgSource) change(i int, f func(*model.Run)) {
	r := o.runs["o/r"][i]
	r.Jobs = slices.Clone(r.Jobs)
	f(&r)
	o.runs["o/r"][i] = r
}

func (o *orgSource) sampled(i, cores int, cpu float64, usedGB uint64) {
	r := o.runs["o/r"][i]
	total := uint64(4*cores) << 30
	jobs := map[int64][]model.Sample{}
	for _, j := range r.Jobs {
		for k := range 30 {
			jobs[j.ID] = append(jobs[j.ID], model.Sample{JobID: j.ID, Seq: int64(k + 1), T: j.StartedAt.Add(time.Duration(k*10) * time.Second), Cores: cores, CPUPct: cpu, MemTotal: total, MemUsed: usedGB << 30, MemAvailable: total - usedGB<<30})
		}
	}
	o.samples[r.ID] = jobs
}
