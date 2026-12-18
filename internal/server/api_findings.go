package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	findingsRunsPerRepo = 25
	findingsRunsTotal   = 150
	findingsWorkers     = 4
)

var severityOrder = map[string]int{
	model.SeverityCritical: 4,
	model.SeverityHigh:     3,
	model.SeverityMedium:   2,
	model.SeverityLow:      1,
	model.SeverityInfo:     0,
}

type findingKey struct {
	repo, workflow, detector, target string
}

type findingAcc struct {
	group  model.FindingGroup
	runSet map[model.RunRef]time.Time
}

func savedS(f model.Finding) float64 {
	if f.Savings.Seconds == nil {
		return 0
	}
	return *f.Savings.Seconds
}

func (s *Server) findingTargets(repos []string, since, until time.Time) ([]scanRef, bool) {
	var refs []scanRef
	truncated := false
	for _, repo := range repos {
		var picked []model.RunSummary
		for _, rs := range inRange(s.deps.Hub.Runs(repo), since, until) {
			if rs.Status == model.StatusCompleted && rs.Findings > 0 {
				picked = append(picked, rs)
			}
		}
		if len(picked) > findingsRunsPerRepo {
			picked, truncated = picked[:findingsRunsPerRepo], true
		}
		for _, rs := range picked {
			refs = append(refs, scanRef{repo: repo, rs: rs})
		}
	}
	if len(refs) > findingsRunsTotal {
		refs, truncated = refs[:findingsRunsTotal], true
	}
	return refs, truncated
}

func (s *Server) analysedRuns(ctx context.Context, refs []scanRef) (views []model.RunView, failed int) {
	results := make([]*model.RunView, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, findingsWorkers)
	for i := range refs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			v, err := s.deps.Hub.View(ctx, refs[i].repo, refs[i].rs.ID, refs[i].rs.Attempt)
			if err != nil {
				return
			}
			results[i] = &v
		}()
	}
	wg.Wait()
	for _, v := range results {
		if v == nil {
			failed++
			continue
		}
		views = append(views, *v)
	}
	return views, failed
}

func aggregateFindings(views []model.RunView) []model.FindingGroup {
	accs := map[findingKey]*findingAcc{}
	var order []findingKey
	var lo, hi time.Time
	for _, v := range views {
		run := v.Run
		if lo.IsZero() || run.CreatedAt.Before(lo) {
			lo = run.CreatedAt
		}
		if run.CreatedAt.After(hi) {
			hi = run.CreatedAt
		}
		for _, f := range v.Analysis.Findings {
			k := findingKey{run.Repo, run.Workflow, f.Detector, f.Target}
			a := accs[k]
			if a == nil {
				a = &findingAcc{
					group:  model.FindingGroup{Detector: f.Detector, Target: f.Target, Repo: run.Repo, Workflow: run.Workflow, FirstSeen: run.CreatedAt, LastSeen: run.CreatedAt},
					runSet: map[model.RunRef]time.Time{},
				}
				accs[k] = a
				order = append(order, k)
			}
			g := &a.group
			g.Count++
			g.SavingS += savedS(f)
			if f.Savings.USD != nil {
				g.SavingUSD += *f.Savings.USD
			}
			if run.CreatedAt.Before(g.FirstSeen) {
				g.FirstSeen = run.CreatedAt
			}
			if run.CreatedAt.After(g.LastSeen) {
				g.LastSeen = run.CreatedAt
			}
			if g.Worst.RunID == 0 || savedS(f) > g.Worst.SavingS || (savedS(f) == g.Worst.SavingS && severityOrder[f.Severity] > severityOrder[g.Severity]) {
				g.Worst = model.FindingRun{Repo: run.Repo, RunID: run.ID, Attempt: run.Attempt, URL: run.URL, SavingS: savedS(f)}
				g.Title = f.Title
			}
			if severityOrder[f.Severity] >= severityOrder[g.Severity] {
				g.Severity = f.Severity
			}
			a.runSet[run.RunRef] = run.CreatedAt
		}
	}
	mid := lo.Add(hi.Sub(lo) / 2)
	out := make([]model.FindingGroup, 0, len(order))
	for _, k := range order {
		a := accs[k]
		var early, late int
		for _, at := range a.runSet {
			if !hi.Equal(lo) && at.Before(mid) {
				early++
			} else {
				late++
			}
		}
		g := a.group
		g.Runs = len(a.runSet)
		g.Trend = trendOf(early, late)
		out = append(out, g)
	}
	slices.SortFunc(out, func(a, b model.FindingGroup) int {
		switch {
		case a.SavingS != b.SavingS:
			if a.SavingS > b.SavingS {
				return -1
			}
			return 1
		case a.Count != b.Count:
			return b.Count - a.Count
		}
		return strings.Compare(a.Detector+"\x00"+a.Repo+"\x00"+a.Target, b.Detector+"\x00"+b.Repo+"\x00"+b.Target)
	})
	return out
}

func trendOf(early, late int) string {
	switch {
	case early == 0:
		return model.TrendNew
	case late == 0 || late < early:
		return model.TrendFalling
	case late > early:
		return model.TrendRising
	}
	return model.TrendSteady
}

func (s *Server) handleFindings(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	since, until, ok := timeRange(w, r, s.now())
	if !ok {
		return
	}
	var repos []string
	if one := r.URL.Query().Get("repo"); one != "" {
		if !s.canDo(r, one, ActionReadRuns, ActionReadAnalysis) {
			writeProblem(w, r, http.StatusNotFound, "not found")
			return
		}
		repos = []string{one}
	} else {
		for _, repo := range s.configRepos() {
			if s.canDo(r, repo, ActionReadRuns, ActionReadAnalysis) {
				repos = append(repos, repo)
			}
		}
	}
	refs, truncated := s.findingTargets(repos, since, until)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, failed := s.analysedRuns(actx, refs)
	groups := aggregateFindings(views)
	rep := model.FindingsReport{
		Groups: groups,
		Coverage: model.FindingsCoverage{
			RunsConsidered: len(refs), RunsAnalysed: len(views), RunsFailed: failed, Truncated: truncated,
		},
	}
	rep.Totals.Groups = len(groups)
	for _, g := range groups {
		rep.Totals.Findings += g.Count
		rep.Totals.SavingS += g.SavingS
		rep.Totals.SavingUSD += g.SavingUSD
	}
	writeJSON(w, http.StatusOK, rep)
}
