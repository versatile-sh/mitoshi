package api

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

// FindingsRunsPerRepo caps the runs scanned for findings per repository.
const FindingsRunsPerRepo = 25

const findingsRunsTotal = 150

const findingsWorkers = 4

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

// FindingTargets picks the runs to scan for findings and reports whether the cap truncated them.
func (s *Handlers) FindingTargets(repos []string, since, until time.Time) (refs []scanRef, truncated bool, starts map[string]time.Time) {
	cut := map[string]bool{}
	for _, repo := range repos {
		var picked []model.RunSummary
		for _, rs := range InRange(s.deps.Hub.Runs(repo), since, until) {
			if rs.Status == model.StatusCompleted && rs.Findings > 0 {
				picked = append(picked, rs)
			}
		}
		if len(picked) > FindingsRunsPerRepo {
			picked, truncated, cut[repo] = picked[:FindingsRunsPerRepo], true, true
		}
		for _, rs := range picked {
			refs = append(refs, scanRef{repo: repo, rs: rs})
		}
	}
	if len(refs) > findingsRunsTotal {
		for _, r := range refs[findingsRunsTotal:] {
			cut[r.repo] = true
		}
		refs, truncated = refs[:findingsRunsTotal], true
	}
	oldest := map[string]time.Time{}
	for _, r := range refs {
		if t, ok := oldest[r.repo]; !ok || r.rs.CreatedAt.Before(t) {
			oldest[r.repo] = r.rs.CreatedAt
		}
	}
	starts = make(map[string]time.Time, len(repos))
	for _, repo := range repos {
		starts[repo] = since
		if t, ok := oldest[repo]; ok && cut[repo] {
			starts[repo] = t
		}
	}
	return refs, truncated, starts
}

func (s *Handlers) analysedRuns(ctx context.Context, refs []scanRef) (views []model.RunView, failed int) {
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

// AggregateFindings groups the findings of several runs by detector and target.
func AggregateFindings(views []model.RunView) []model.FindingGroup {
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
					group:  model.FindingGroup{Detector: f.Detector, Target: f.Target, Repo: run.Repo, Workflow: run.Workflow, Confidence: f.Confidence, FirstSeen: run.CreatedAt, LastSeen: run.CreatedAt},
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
				g.Occurrence = f
			}
			g.Confidence = LowerConfidence(g.Confidence, f.Confidence)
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
		g.Trend = TrendOf(early, late)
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

var confidenceOrder = map[string]int{"low": 0, "medium": 1, "high": 2}

// LowerConfidence returns the weaker of two confidence labels.
func LowerConfidence(a, b string) string {
	oa, okA := confidenceOrder[a]
	ob, okB := confidenceOrder[b]
	if !okA || (okB && ob < oa) {
		return b
	}
	return a
}

const weekSeconds = 7 * 24 * 3600

func roundTo(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

// RateGroups fills the occurrence rate of each group over its observation window.
func RateGroups(groups []model.FindingGroup, starts map[string]time.Time, until, now time.Time) {
	end := until
	if end.IsZero() || end.After(now) {
		end = now
	}
	for i := range groups {
		g := &groups[i]
		start := starts[g.Repo]
		if start.IsZero() || !end.After(start) {
			continue
		}
		span := end.Sub(start).Seconds()
		g.BasisDays = roundTo(span/86400, 1)
		if span < 86400 {
			continue
		}
		s := roundTo(g.SavingS*weekSeconds/span, 1)
		u := roundTo(g.SavingUSD*weekSeconds/span, 2)
		g.PerWeekS, g.PerWeekUSD = &s, &u
	}
}

// TrendOf labels how a count moved from the early half to the late half.
func TrendOf(early, late int) string {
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

// Findings serves the findings aggregated over recent runs.
func (s *Handlers) Findings(w http.ResponseWriter, r *http.Request) {
	if !s.requireLinked(w, r) {
		return
	}
	since, until, ok := TimeRange(w, r, s.now())
	if !ok {
		return
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	var repos []string
	if one := r.URL.Query().Get("repo"); one != "" {
		if !s.CanDo(r, one, rbac.ActionReadRuns, rbac.ActionReadAnalysis) {
			httpx.WriteProblem(w, r, http.StatusNotFound, "not found")
			return
		}
		repos = []string{one}
	} else {
		for _, repo := range s.ConfigReposIn(org) {
			if s.CanDo(r, repo, rbac.ActionReadRuns, rbac.ActionReadAnalysis) {
				repos = append(repos, repo)
			}
		}
	}
	refs, truncated, starts := s.FindingTargets(repos, since, until)
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, failed := s.analysedRuns(actx, refs)
	groups := AggregateFindings(views)
	RateGroups(groups, starts, until, s.now())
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
	httpx.WriteJSON(w, http.StatusOK, rep)
}
