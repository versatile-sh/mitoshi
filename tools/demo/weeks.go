package main

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	twoWeeks      = 14 * 24 * time.Hour
	windowsBefore = 2
	idsBefore     = 100_000_000
	numbersBefore = 60
	pullsBefore   = 40
	leftOut       = 9
)

var mergeTitle = regexp.MustCompile(`^(.*) \(#(\d+)\)$`)

type longWorld struct {
	*world
	past map[string][]model.Run
	made map[int64]*simRun
}

func newLongWorld(w *world) *longWorld {
	l := &longWorld{world: w, past: map[string][]model.Run{}, made: map[int64]*simRun{}}
	for _, r := range w.repos {
		for _, s := range r.runs {
			l.add(s)
			for k := range windowsBefore {
				if again := r.before(s, k+1); again != nil {
					l.add(again)
				}
			}
		}
		slices.SortStableFunc(l.past[r.full], func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	}
	return l
}

func (l *longWorld) add(s *simRun) {
	l.past[s.run.Repo] = append(l.past[s.run.Repo], s.run)
	l.made[s.run.ID] = s
}

func (r *simRepo) before(s *simRun, k int) *simRun {
	if s.run.Status != model.StatusCompleted || (s.run.ID+int64(k))%leftOut == 0 {
		return nil
	}
	p := s.plan
	p.at, p.sha, p.exact = p.at.Add(-time.Duration(k)*twoWeeks), shaOf(r.full, p.sha, strconv.Itoa(k)), false
	p.number -= numbersBefore * k
	if m := mergeTitle.FindStringSubmatch(p.title); m != nil {
		n, _ := strconv.Atoi(m[2])
		p.title = m[1] + " (#" + strconv.Itoa(n-pullsBefore*k) + ")"
	}
	return r.build(p, s.run.ID-idsBefore*int64(k), rngOf(r.full, p.sha))
}

func (l *longWorld) GetRun(_ context.Context, repo string, id int64, _ int) (model.Run, error) {
	s, ok := l.made[id]
	if !ok || s.run.Repo != repo {
		return model.Run{}, errUnknown
	}
	return s.run, nil
}

func (l *longWorld) RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	return l.GetRun(ctx, repo, id, attempt)
}

func (l *longWorld) Samples(_ context.Context, run model.Run) (map[int64][]model.Sample, error) {
	s, ok := l.made[run.ID]
	if !ok {
		return nil, errUnknown
	}
	return s.samples(), nil
}

func (l *longWorld) RunsSince(_ context.Context, repo string, since time.Time, limit int) (model.RunHistory, error) {
	var h model.RunHistory
	for _, r := range l.past[repo] {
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

func (l *longWorld) RunsOn(_ context.Context, repo string, day time.Time) (n int, err error) {
	for _, r := range l.past[repo] {
		if !r.CreatedAt.Before(day) && r.CreatedAt.Before(day.Add(24*time.Hour)) {
			n++
		}
	}
	return n, nil
}

func (l *longWorld) DeliveryFacts(_ context.Context, repo string, _ time.Time) (model.DeliveryFacts, error) {
	out := model.DeliveryFacts{DefaultBranch: "main"}
	merged := map[string]bool{}
	for _, r := range l.past[repo] {
		m := mergeTitle.FindStringSubmatch(r.Title)
		if m == nil || r.Event != "push" || r.Workflow == "release" || r.Workflow == "lint" || merged[m[2]] {
			continue
		}
		merged[m[2]] = true
		number, _ := strconv.Atoi(m[2])
		rng := rngOf(repo, r.SHA)
		began := r.CreatedAt.Add(-time.Duration((3 + 40*rng.Float64()) * float64(time.Hour)))
		pull := model.MergedPull{
			Number: number, Title: m[1], Author: r.Actor, URL: "https://github.com/" + repo + "/pull/" + m[2], Base: "main", MergeSHA: r.SHA,
			MergedAt: r.CreatedAt.Add(-5 * time.Second), Files: []string{"src/index.ts"}, FileCount: 4,
		}
		for _, o := range l.past[repo] {
			if o.Event != "pull_request" || o.Title != m[1] || !o.CreatedAt.Before(r.CreatedAt) || r.CreatedAt.Sub(o.CreatedAt) >= twoWeeks {
				continue
			}
			pull.Head = o.Branch
			if t := o.CreatedAt.Add(-35 * time.Minute); t.Before(began) {
				began = t
			}
		}
		if strings.HasPrefix(pull.Head, "docs/") {
			pull.Files, pull.FileCount = []string{"docs/guide.md"}, 1
		}
		pull.CreatedAt, pull.FirstCommitAt = began.Add(20*time.Minute), &began
		out.Pulls = append(out.Pulls, pull)
		if environment := deploysTo[repo]; environment != "" && r.Conclusion == model.ConclusionSuccess {
			out.Deployments = append(out.Deployments, deployOf(repo, environment, r, rng.IntN(5) == 0, 70+120*rng.Float64()))
		}
	}
	return out, nil
}

const production = "production"

var deploysTo = map[string]string{shopRepo: production, owner + "docs-site": "github-pages"}

func deployOf(repo, environment string, r model.Run, broke bool, lasts float64) model.Deployment {
	begins := r.CompletedAt.Add(40 * time.Second)
	state := "success"
	if broke && environment == production {
		state = "failure"
	}
	return model.Deployment{
		ID: r.ID / 7, Environment: environment, SHA: r.SHA, Ref: "main", URL: "https://github.com/" + repo + "/deployments", CreatedAt: begins,
		States: []model.DeployState{{State: "in_progress", At: begins.Add(6 * time.Second)}, {State: state, At: at(begins, lasts)}},
	}
}
