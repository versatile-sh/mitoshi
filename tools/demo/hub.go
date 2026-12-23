package main

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

var errUnknown = errors.New("demo: unknown run")

type world struct {
	repos  []*simRepo
	engine *engine.Engine
	rows   map[string][]model.RunSummary
	views  map[int64]model.RunView
	runs   map[int64]*simRun
	logs   map[int64]string

	authored map[int]model.PRDetail
	uploads  map[int64][]upload
}

func newWorld(repos []*simRepo, newest model.RunView, authored map[int]model.PRDetail) (*world, error) {
	w := &world{repos: repos, authored: authored, rows: map[string][]model.RunSummary{}, views: map[int64]model.RunView{}, runs: map[int64]*simRun{}, logs: map[int64]string{}}
	for _, r := range repos {
		for _, s := range r.runs {
			w.runs[s.run.ID] = s
			for id, text := range s.logs {
				w.logs[id] = text
			}
		}
	}
	w.engine = engine.New(w, w)
	w.engine.Now = func() time.Time { return now }
	w.engine.DefaultBranch = func(string) string { return "main" }
	for _, r := range repos {
		for _, s := range r.runs {
			if s.run.ID == newestID {
				w.views[newestID] = newest
				w.rows[r.full] = append(w.rows[r.full], rowOf(w.engine.Summary(s.run), newest))
				continue
			}
			v, err := w.engine.View(context.Background(), s.run)
			if err != nil {
				return nil, err
			}
			w.views[s.run.ID] = v
			row := w.engine.Summary(s.run)
			row.Trend = v.Trend
			w.rows[r.full] = append(w.rows[r.full], row)
		}
	}
	return w, nil
}

func rowOf(row model.RunSummary, v model.RunView) model.RunSummary {
	row.DurationS, row.JobsDone, row.Trend = v.ElapsedS, 20, v.Trend
	row.Findings, row.TopSeverity = len(v.Analysis.Findings), model.SeverityHigh
	return row
}

func (w *world) Runs(repo string) []model.RunSummary { return w.rows[repo] }

func (w *world) View(_ context.Context, repo string, id int64, _ int) (model.RunView, error) {
	v, ok := w.views[id]
	if !ok || v.Run.Repo != repo {
		return model.RunView{}, errUnknown
	}
	return v, nil
}

func (w *world) Held(repo string, id int64, attempt int) (model.RunView, bool) {
	v, err := w.View(context.Background(), repo, id, attempt)
	return v, err == nil && v.Run.Status == model.StatusCompleted
}

func (w *world) RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return w.GetRun(ctx, repo, id, attempt)
}

func (w *world) Subscribe(string, int64) (<-chan model.Event, func()) {
	return make(chan model.Event), func() {}
}

func (w *world) Ingest(model.RunRef, []model.Sample) error { return nil }

func (w *world) Touch(string, int64) {}

func (w *world) Sync(repo string) (model.RepoSync, bool) {
	at := now.Add(-time.Duration(20+3*len(repo)) * time.Second)
	return model.RepoSync{Repo: repo, SyncedAt: &at, Stored: len(w.rows[repo])}, len(w.rows[repo]) > 0
}

func (w *world) Provider() string { return "github" }

func (w *world) repo(full string) *simRepo {
	i := slices.IndexFunc(w.repos, func(r *simRepo) bool { return r.full == full })
	if i < 0 {
		return nil
	}
	return w.repos[i]
}

func (w *world) ListRuns(_ context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	var out []model.Run
	r := w.repo(repo)
	if r == nil {
		return nil, nil
	}
	for _, s := range r.runs {
		if opt.Workflow != "" && s.run.Workflow != opt.Workflow {
			continue
		}
		if out = append(out, s.run); opt.Limit > 0 && len(out) == opt.Limit {
			break
		}
	}
	return out, nil
}

func (w *world) GetRun(_ context.Context, repo string, id int64, _ int) (model.Run, error) {
	s, ok := w.runs[id]
	if !ok || s.run.Repo != repo {
		return model.Run{}, errUnknown
	}
	return s.run, nil
}

func (w *world) History(_ context.Context, run model.Run, n int) ([]model.Run, error) {
	var out []model.Run
	for _, s := range w.repo(run.Repo).runs {
		same := s.run.Workflow == run.Workflow && (s.run.Branch == run.Branch || s.run.SHA == run.SHA)
		if len(out) < n && same && s.run.Conclusion == model.ConclusionSuccess && s.run.CreatedAt.Before(run.CreatedAt) {
			out = append(out, s.run)
		}
	}
	return out, nil
}

func (w *world) Samples(_ context.Context, run model.Run) (map[int64][]model.Sample, error) {
	s, ok := w.runs[run.ID]
	if !ok {
		return nil, nil
	}
	out := map[int64][]model.Sample{}
	for i, j := range s.run.Jobs {
		if i < len(s.plan.flow.jobs) {
			if list := samplesOf(j, s.plan.flow.jobs[i]); len(list) > 0 {
				out[j.ID] = list
			}
		}
	}
	return out, nil
}

func (w *world) Runners(_ context.Context, repo string) ([]model.RunnerInfo, error) {
	r := w.repo(repo)
	if r == nil || !slices.ContainsFunc(r.spec.workflows[0].jobs, func(j jobSpec) bool { return j.labels[0] == "self-hosted" }) {
		return nil, nil
	}
	return []model.RunnerInfo{{ID: 1, Name: "bench-01", Online: true, Labels: []string{"self-hosted", "linux", "bench-01"}}}, nil
}

func (w *world) JobLog(_ context.Context, _ string, jobID int64, _ bool) (model.JobLog, error) {
	text, ok := w.logs[jobID]
	if !ok || text == "" {
		return model.JobLog{}, model.ErrLogGone
	}
	return model.JobLog{Text: text}, nil
}

func (w *world) Annotations(_ context.Context, _ string, jobID int64) ([]model.Annotation, error) {
	if s, ok := w.runs[jobID/100]; ok {
		for _, j := range s.run.Jobs {
			if j.ID == jobID && j.Conclusion == model.ConclusionFailure {
				return []model.Annotation{{JobID: jobID, Level: "failure", Message: "Process completed with exit code 1.", Path: ".github", StartLine: 12, EndLine: 12}}, nil
			}
		}
	}
	return []model.Annotation{}, nil
}

func (w *world) CheckSuites(context.Context, string, string) ([]model.CheckSuite, error) {
	return nil, nil
}

func (w *world) Deliveries(context.Context, time.Time, time.Time) ([]model.DeliveryIssue, error) {
	return nil, nil
}

func (w *world) RunArtifacts(_ context.Context, _ string, id int64) ([]model.Artifact, bool, error) {
	var out []model.Artifact
	for _, u := range w.uploads[id] {
		out = append(out, u.Artifact)
	}
	return out, false, nil
}

func (w *world) WorkflowJobs(_ context.Context, run model.Run) ([]model.WorkflowJob, error) {
	s, ok := w.runs[run.ID]
	if !ok {
		return nil, errUnknown
	}
	seen, ids := map[string]bool{}, map[string]string{}
	var out []model.WorkflowJob
	for _, j := range s.plan.flow.jobs {
		name := j.name
		if j.group != "" {
			name = j.group
		}
		if seen[name] {
			continue
		}
		seen[name], ids[name] = true, cmp.Or(j.id, name)
		needs := slices.Clone(j.needs)
		for i, need := range needs {
			needs[i] = cmp.Or(ids[need], need)
		}
		out = append(out, model.WorkflowJob{ID: ids[name], Name: name, Needs: needs, TimeoutMinutes: j.timeout})
	}
	return out, nil
}

func (w *world) RepoWorkflows(_ context.Context, repo string) ([]model.RepoWorkflow, error) {
	r := w.repo(repo)
	if r == nil {
		return nil, errUnknown
	}
	var out []model.RepoWorkflow
	for i, f := range r.spec.workflows {
		out = append(out, model.RepoWorkflow{ID: int64(101 + i), Name: f.name, Path: ".github/workflows/" + f.name + ".yml", State: "active"})
	}
	if r.spec.name == "vtc" {
		out = append(out, model.RepoWorkflow{ID: 190, Name: "nightly", Path: ".github/workflows/nightly.yml", State: "disabled_manually", Disabled: true})
	}
	return out, nil
}

func (w *world) WorkflowText(_ context.Context, run model.Run) (string, error) {
	s, ok := w.runs[run.ID]
	if !ok {
		return "", errUnknown
	}
	if s.plan.flow.text != "" {
		return s.plan.flow.text, nil
	}
	var b strings.Builder
	b.WriteString("name: " + run.Workflow + "\n\non:\n  push:\n    branches: [main]\n  pull_request:\n\njobs:\n")
	seen := map[string]bool{}
	for _, j := range s.plan.flow.jobs {
		name := j.name
		if j.group != "" {
			name = j.group
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		b.WriteString("  " + name + ":\n    runs-on: " + strings.Join(j.labels, ", ") + "\n")
		if len(j.needs) > 0 {
			b.WriteString("    needs: [" + strings.Join(j.needs, ", ") + "]\n")
		}
		if j.timeout > 0 {
			b.WriteString("    timeout-minutes: " + strconv.Itoa(j.timeout) + "\n")
		}
		b.WriteString("    steps:\n")
		for _, step := range j.steps {
			if cmd, found := strings.CutPrefix(step.name, "Run "); found {
				key := "run"
				if strings.HasPrefix(cmd, "actions/") {
					key = "uses"
				}
				b.WriteString("      - " + key + ": " + cmd + "\n")
			}
		}
	}
	return b.String(), nil
}
