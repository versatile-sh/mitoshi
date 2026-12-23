package api

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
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
	refs, cut := s.unheldTargets(repos, since, until, nil)
	return refs, len(cut) > 0, observedFrom(repos, since, []observed{{refs, cut}})
}

func (s *Handlers) unheldTargets(repos []string, since, until time.Time, held map[string]bool) (refs []scanRef, cut map[string]bool) {
	scan := s.scan.or(Scan{PerRepo: FindingsRunsPerRepo, Total: findingsRunsTotal})
	return s.finishedRuns(repos, since, until, scan, func(ref scanRef) bool { return ref.rs.Findings > 0 && !held[refKey(ref)] })
}

type observed struct {
	refs []scanRef
	cut  map[string]bool
}

func observedFrom(repos []string, since time.Time, scans []observed) map[string]time.Time {
	starts := make(map[string]time.Time, len(repos))
	for _, repo := range repos {
		starts[repo] = since
	}
	for _, sc := range scans {
		oldest := map[string]time.Time{}
		for _, r := range sc.refs {
			if t, ok := oldest[r.repo]; !ok || r.rs.CreatedAt.Before(t) {
				oldest[r.repo] = r.rs.CreatedAt
			}
		}
		for repo, t := range oldest {
			if sc.cut[repo] && t.After(starts[repo]) {
				starts[repo] = t
			}
		}
	}
	return starts
}

func recurringTarget(f model.Finding) string {
	job, _, failure := strings.Cut(f.Target, "/f:")
	switch {
	case !failure:
		return f.Target
	case f.Untrusted["file"] != "":
		return f.Untrusted["file"] + ": " + f.Title
	case f.Untrusted["test"] != "":
		return f.Title
	}
	return job + ": " + f.Title
}

// AggregateFindings groups the findings of several runs by detector and target; a failure that repeats is one group, though its target is new in every run.
func AggregateFindings(views []model.RunView) []model.FindingGroup {
	accs := map[findingKey]*findingAcc{}
	var order []findingKey
	var lo, hi time.Time
	for _, v := range views {
		run := v.Run
		run.Workflow = model.WorkflowOf(run.Workflow)
		if lo.IsZero() || run.CreatedAt.Before(lo) {
			lo = run.CreatedAt
		}
		if run.CreatedAt.After(hi) {
			hi = run.CreatedAt
		}
		for _, f := range v.Analysis.Findings {
			target := recurringTarget(f)
			k := findingKey{run.Repo, run.Workflow, f.Detector, target}
			a := accs[k]
			if a == nil {
				a = &findingAcc{
					group:  model.FindingGroup{Detector: f.Detector, Target: target, Repo: run.Repo, Workflow: run.Workflow, Confidence: f.Confidence, FirstSeen: run.CreatedAt, LastSeen: run.CreatedAt},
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

func windowEnd(until, now time.Time) time.Time {
	if until.IsZero() || until.After(now) {
		return now
	}
	return until
}

// RateGroups fills the occurrence rate of each group over its observation window.
func RateGroups(groups []model.FindingGroup, starts map[string]time.Time, until, now time.Time) {
	end := windowEnd(until, now)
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

// Findings serves the findings aggregated over the finished runs of the window that were analysed.
func (s *Handlers) Findings(w http.ResponseWriter, r *http.Request) {
	repos, since, until, ok := s.fleetWindow(w, r)
	if !ok {
		return
	}
	actx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	views, coverage, starts := s.analysedRuns(actx, repos, since, until)
	groups := AggregateFindings(views)
	now := s.now()
	RateGroups(groups, starts, until, now)
	end := windowEnd(until, now)
	before := s.weekBefore(actx, repos, end)
	before.mark(groups, end)
	before.cover(&coverage, repos)
	rep := model.FindingsReport{Groups: groups, Coverage: coverage}
	rep.Totals.Groups = len(groups)
	for _, g := range groups {
		rep.Totals.Findings += g.Count
		rep.Totals.SavingS += g.SavingS
		rep.Totals.SavingUSD += g.SavingUSD
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

func (s *Handlers) analysedRuns(ctx context.Context, repos []string, since, until time.Time) ([]model.RunView, model.FindingsCoverage, map[string]time.Time) {
	scan := s.scan.or(Scan{PerRepo: failedRunsPerRepo, Total: readableRunsTotal})
	finished, cut := s.finishedRuns(repos, since, until, scan, func(scanRef) bool { return true })
	cov := newCoverage(repos)
	held, reading := map[string]bool{}, s.viewLoader.reading()
	facts := s.heldFacts(ctx, finished)
	for i, o := range facts {
		if o.val.current() {
			held[refKey(finished[i])] = true
		}
	}
	refs, more := s.unheldTargets(repos, since, until, held)
	starts := observedFrom(repos, since, []observed{{finished, cut}, {refs, more}})
	asked := map[string]bool{}
	var views []model.RunView
	for i, o := range s.viewLoader.each(ctx, refs, s.lightWait) {
		asked[refKey(refs[i])] = true
		c := cov.of(refs[i].repo)
		switch {
		case o.pending:
			c.Pending++
		case o.err != nil:
			c.Failed++
		default:
			c.Analysed++
			views = append(views, o.val)
		}
	}
	for i, o := range facts {
		ref := finished[i]
		c := cov.of(ref.repo)
		switch {
		case asked[refKey(ref)]:
		case o.val.current() && ref.rs.CreatedAt.Before(starts[ref.repo]):
		case o.val.current():
			c.Analysed++
			views = append(views, model.RunView{Run: o.val.run, Analysis: model.Analysis{Findings: o.val.findings}})
		case o.pending, reading[refKey(ref)]:
			c.Pending++
		default:
			c.Unread++
		}
	}
	return views, cov.total(len(cut) > 0 || len(more) > 0), starts
}

type coverageBook struct {
	order []string
	repos map[string]*model.RepoCoverage
}

func newCoverage(repos []string) *coverageBook {
	b := &coverageBook{order: repos, repos: make(map[string]*model.RepoCoverage, len(repos))}
	for _, repo := range repos {
		b.repos[repo] = &model.RepoCoverage{Repo: repo}
	}
	return b
}

func (b *coverageBook) of(repo string) *model.RepoCoverage { return b.repos[repo] }

func (b *coverageBook) total(truncated bool) model.FindingsCoverage {
	out := model.FindingsCoverage{Truncated: truncated, Repos: []model.RepoCoverage{}}
	for _, repo := range b.order {
		c := *b.repos[repo]
		if c == (model.RepoCoverage{Repo: repo}) {
			continue
		}
		out.Repos = append(out.Repos, c)
		out.RunsConsidered += c.Analysed + c.Failed + c.Pending
		out.RunsAnalysed += c.Analysed
		out.RunsFailed += c.Failed
		out.Pending += c.Pending
		out.RunsUnread += c.Unread
	}
	return out
}
