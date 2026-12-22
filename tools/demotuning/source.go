package main

import (
	"context"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func (w *world) Provider() string { return "github" }

func (w *world) Runs(repo string) []model.RunSummary {
	var out []model.RunSummary
	for _, r := range w.runs[repo] {
		if now.Sub(r.CreatedAt) < past && r.CompletedAt != nil {
			out = append(out, model.RunSummary{RunRef: r.RunRef, Number: r.Number, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA, Event: r.Event, Title: r.Title, Actor: r.Actor, URL: r.URL, Status: r.Status, Conclusion: r.Conclusion, CreatedAt: r.CreatedAt, DurationS: r.CompletedAt.Sub(r.CreatedAt).Seconds()})
		}
	}
	return out
}

func (w *world) View(_ context.Context, repo string, id int64, _ int) (model.RunView, error) {
	if w.shown && w.full.Run.Repo == repo && w.full.Run.ID == id {
		return w.full, nil
	}
	r, ok := w.byID[id]
	if !ok || r.Repo != repo {
		return model.RunView{}, errUnknown
	}
	v := model.RunView{Run: r}
	for _, j := range r.Jobs {
		v.Jobs = append(v.Jobs, model.JobView{Job: j})
	}
	return v, nil
}

func (w *world) RunsSince(_ context.Context, repo string, since time.Time, limit int) (model.RunHistory, error) {
	var h model.RunHistory
	for _, r := range w.runs[repo] {
		if r.CreatedAt.Before(since) {
			break
		}
		h.Total++
		if len(h.Runs) < limit {
			r.Jobs = nil
			h.Runs = append(h.Runs, r)
		}
	}
	return h, nil
}

func (w *world) RunsOn(_ context.Context, repo string, day time.Time) (n int, err error) {
	for _, r := range w.runs[repo] {
		if !r.CreatedAt.Before(day) && r.CreatedAt.Before(day.Add(24*time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (w *world) DeliveryFacts(_ context.Context, repo string, _ time.Time) (model.DeliveryFacts, error) {
	return w.facts(repo), nil
}

func (w *world) CacheUsage(_ context.Context, repo string) (model.CacheUsage, error) {
	s := stores()[strings.TrimPrefix(repo, owner)].cacheStore(repo, now)
	return model.CacheUsage{Count: s.Count, SizeBytes: s.SizeBytes}, nil
}

func (w *world) Caches(_ context.Context, repo string) (model.CacheStore, error) {
	return stores()[strings.TrimPrefix(repo, owner)].cacheStore(repo, now), nil
}

func (w *world) Artifacts(_ context.Context, repo string) (model.ArtifactStore, error) {
	return stores()[strings.TrimPrefix(repo, owner)].artifactStore(now), nil
}

func (w *world) Runners(_ context.Context, repo string) ([]model.RunnerInfo, error) {
	if repo != owner+"shinsoku" {
		return nil, nil
	}
	return []model.RunnerInfo{{ID: 1, Name: bench, Online: true, Labels: []string{"self-hosted", "linux", bench}}}, nil
}

func (w *world) GetRun(_ context.Context, repo string, id int64, _ int) (model.Run, error) {
	v, err := w.View(context.Background(), repo, id, 0)
	return v.Run, err
}

func (w *world) Subscribe(string, int64) (<-chan model.Event, func()) {
	return make(chan model.Event), func() {}
}

func (w *world) Ingest(model.RunRef, []model.Sample) error { return nil }

func (w *world) Touch(string, int64) {}

func (w *world) ListRuns(context.Context, string, model.ListOptions) ([]model.Run, error) {
	return nil, nil
}

func (w *world) History(context.Context, model.Run, int) ([]model.Run, error) { return nil, nil }

func (w *world) JobLog(_ context.Context, _ string, id int64, _ bool) (model.JobLog, error) {
	for _, j := range w.full.Run.Jobs {
		if j.ID == id {
			return sampleJobLog(j), nil
		}
	}
	return model.JobLog{}, model.ErrLogGone
}

func (w *world) Annotations(context.Context, string, int64) ([]model.Annotation, error) {
	return nil, nil
}

func (w *world) CheckSuites(context.Context, string, string) ([]model.CheckSuite, error) {
	return nil, nil
}

func (w *world) Deliveries(context.Context, time.Time, time.Time) ([]model.DeliveryIssue, error) {
	return nil, nil
}
