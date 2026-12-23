package api

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

const (
	historyLife   = 5 * time.Minute
	historyWhole  = time.Hour
	historyMost   = 1000
	historyListed = 100
	historyRepos  = 100
	samplePerFlow = 20
	sampleTotal   = 150
	runsWhat      = "runs"
	runsNeeds     = "read access to the Actions of the repository"
)

type history struct {
	model.RunHistory
	since   time.Time
	wholeAt time.Time
}

func openFrom(h history) time.Time {
	var newest, open time.Time
	for _, r := range h.Runs {
		if r.CreatedAt.After(newest) {
			newest = r.CreatedAt
		}
		if r.Status != model.StatusCompleted && (open.IsZero() || r.CreatedAt.Before(open)) {
			open = r.CreatedAt
		}
	}
	switch {
	case !open.IsZero():
		return open
	case !newest.IsZero():
		return newest
	}
	return h.since
}

func (h history) with(news []model.Run) history {
	seen := make(map[int64]bool, len(news))
	for _, r := range news {
		seen[r.ID] = true
	}
	runs := slices.Clone(news)
	for _, r := range h.Runs {
		if !seen[r.ID] {
			runs = append(runs, r)
		}
	}
	h.Total += len(runs) - len(h.Runs)
	h.Runs = runs
	return h
}

func (s *Handlers) fetchHistory(ctx context.Context, repo string, since time.Time, last *readOf[history]) (history, time.Time, error) {
	src, ok := sourceFor[model.RunHistorySource](s, repo)
	if !ok {
		h, err := s.listedHistory(ctx, repo, since)
		return h, since, err
	}
	if last != nil && last.err == nil && !since.Before(last.since) && s.now().Sub(last.val.wholeAt) < historyWhole {
		news, err := src.RunsSince(ctx, repo, openFrom(last.val), historyMost)
		if err != nil {
			return history{}, since, err
		}
		if news.From.IsZero() {
			return last.val.with(news.Runs), last.since, nil
		}
	}
	h, err := src.RunsSince(ctx, repo, since, historyMost)
	return history{RunHistory: h, since: since, wholeAt: s.now()}, since, err
}

func (s *Handlers) listedHistory(ctx context.Context, repo string, since time.Time) (history, error) {
	out := history{since: since}
	if s.deps.Source == nil {
		return out, nil
	}
	limit := historyListed
	if sources.IsLocalRepo(repo) {
		limit = historyMost
	}
	runs, err := s.deps.Source.ListRuns(ctx, repo, model.ListOptions{Limit: limit})
	if err != nil {
		return history{}, err
	}
	for _, r := range runs {
		r.Jobs = nil
		out.Runs = append(out.Runs, r)
	}
	slices.SortStableFunc(out.Runs, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	if out.Total = len(out.Runs); out.Total >= limit {
		out.From = out.Runs[out.Total-1].CreatedAt
	}
	return out, nil
}

func listedRun(rs model.RunSummary) model.Run {
	r := model.Run{
		RunRef: rs.RunRef, Number: rs.Number, Workflow: rs.Workflow, Event: rs.Event, Branch: rs.Branch, SHA: rs.SHA, Title: rs.Title,
		Actor: rs.Actor, URL: rs.URL, Status: rs.Status, Conclusion: rs.Conclusion, CreatedAt: rs.CreatedAt,
	}
	if rs.Status == model.StatusCompleted {
		start, done := rs.CreatedAt, rs.CreatedAt.Add(time.Duration(rs.DurationS*float64(time.Second)))
		r.StartedAt, r.CompletedAt = &start, &done
	}
	return r
}

type finishedRun struct {
	model.Run
	seconds float64
	class   string
}

func (r finishedRun) summary() model.RunSummary {
	return model.RunSummary{RunRef: r.RunRef, Number: r.Number, Workflow: r.Workflow, Branch: r.Branch, SHA: r.SHA, Event: r.Event, Status: r.Status, Conclusion: r.Conclusion, CreatedAt: r.CreatedAt, DurationS: r.seconds}
}

type runHistory struct {
	of    map[string]history
	repos []string
	state model.ReadState
}

func dayFloor(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

func (s *Handlers) past(ctx context.Context, repos []string, since time.Time) runHistory {
	newest := map[string]time.Time{}
	hub := map[string][]model.RunSummary{}
	for _, repo := range repos {
		hub[repo] = s.deps.Hub.Runs(repo)
		for _, rs := range hub[repo] {
			if rs.CreatedAt.After(newest[repo]) {
				newest[repo] = rs.CreatedAt
			}
		}
	}
	busy := slices.Clone(repos)
	slices.SortStableFunc(busy, func(a, b string) int { return cmp.Or(newest[b].Compare(newest[a]), strings.Compare(a, b)) })
	read := busy[:min(len(busy), historyRepos)]
	got := s.tuning.runs.gather(ctx, read, dayFloor(since))
	out := runHistory{of: map[string]history{}, state: stateOf(s.now(), read, got, runsWhat, runsNeeds)}
	out.state.Repositories, out.state.Skipped = len(repos), len(repos)-len(read)
	for _, repo := range read {
		if e, ok := got[repo]; ok && e.err == nil {
			out.repos = append(out.repos, repo)
			out.of[repo] = e.val.live(hub[repo])
		}
	}
	return out
}

func (h history) live(now []model.RunSummary) history {
	at := make(map[int64]int, len(h.Runs))
	for i, r := range h.Runs {
		at[r.ID] = i
	}
	var fresh []model.Run
	copied := false
	for _, rs := range now {
		i, listed := at[rs.ID]
		switch {
		case !listed && rs.CreatedAt.Before(h.since), rs.Attempt > 1:
		case !listed:
			fresh = append(fresh, listedRun(rs))
		case h.Runs[i].Status != model.StatusCompleted && rs.Status == model.StatusCompleted:
			if !copied {
				h.Runs, copied = slices.Clone(h.Runs), true
			}
			done := listedRun(rs)
			done.WorkflowPath = h.Runs[i].WorkflowPath
			h.Runs[i] = done
		}
	}
	if len(fresh) == 0 {
		return h
	}
	h.Total += len(fresh)
	h.Runs = append(fresh, h.Runs...)
	slices.SortStableFunc(h.Runs, func(a, b model.Run) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return h
}

func (h history) cut() bool { return !h.From.IsZero() }

func (p runHistory) reach() map[string]time.Time {
	out := map[string]time.Time{}
	for repo, h := range p.of {
		if h.cut() {
			out[repo] = h.From
		}
	}
	return out
}

type runFilter struct{ ref, workflow string }

func (f runFilter) keeps(r model.Run, class string, since, until time.Time) bool {
	return within(r.CreatedAt, since, until) && model.OfWorkflow(r.Workflow, f.workflow) && (f.ref == "" || f.ref == class)
}

func (s *Handlers) finished(p runHistory, f runFilter, since, until time.Time) []finishedRun {
	var out []finishedRun
	now := s.now()
	for _, repo := range p.repos {
		def := s.deps.Branches.Get(repo)
		for _, r := range p.of[repo].Runs {
			class := model.RefClassOf(r, def)
			if r.Status != model.StatusCompleted || !f.keeps(r, class, since, until) {
				continue
			}
			r.Workflow = model.WorkflowOf(r.Workflow)
			out = append(out, finishedRun{Run: r, class: class, seconds: math.Max(0, detect.RunEnd(r, now).Sub(detect.RunStart(r)).Seconds())})
		}
	}
	return out
}

func (s *Handlers) begun(p runHistory, f runFilter, since, until time.Time) []scanRef {
	var out []scanRef
	for _, repo := range p.repos {
		def := s.deps.Branches.Get(repo)
		for _, r := range p.of[repo].Runs {
			if f.keeps(r, model.RefClassOf(r, def), since, until) {
				out = append(out, scanRef{repo: r.Repo, rs: finishedRun{Run: r}.summary()})
			}
		}
	}
	return out
}

type flowKey struct{ repo, workflow string }

func sampleRuns(runs []finishedRun, perFlow, total int) []scanRef {
	at := map[flowKey]int{}
	var flows [][]finishedRun
	for _, r := range runs {
		k := flowKey{r.Repo, r.Workflow}
		i, ok := at[k]
		if !ok {
			i = len(flows)
			at[k] = i
			flows = append(flows, nil)
		}
		if len(flows[i]) < perFlow {
			flows[i] = append(flows[i], r)
		}
	}
	slices.SortStableFunc(flows, func(a, b []finishedRun) int { return b[0].CreatedAt.Compare(a[0].CreatedAt) })
	var out []scanRef
	for round := 0; round < perFlow && len(out) < total; round++ {
		for _, f := range flows {
			if round < len(f) && len(out) < total {
				out = append(out, scanRef{repo: f[round].Repo, rs: f[round].summary()})
			}
		}
	}
	return out
}

type sampled struct {
	views    []model.RunView
	coverage model.StatsCoverage
}

func (s *Handlers) sample(ctx context.Context, runs []finishedRun) sampled {
	scan := s.scan.or(Scan{PerRepo: samplePerFlow, Total: sampleTotal})
	refs := sampleRuns(runs, scan.PerRepo, scan.Total)
	views, failed, pending := s.lightRuns(ctx, refs)
	return sampled{views: views, coverage: model.StatsCoverage{RunsConsidered: len(runs), RunsAnalysed: len(views), RunsFailed: failed, Truncated: len(refs) < len(runs), Pending: pending}}
}

func (s sampled) runs() []model.Run {
	out := make([]model.Run, 0, len(s.views))
	for _, v := range s.views {
		out = append(out, withJobs(v))
	}
	return out
}

func withJobs(v model.RunView) model.Run {
	r := v.Run
	r.Workflow = model.WorkflowOf(r.Workflow)
	r.Jobs = make([]model.Job, 0, len(v.Jobs))
	for _, j := range v.Jobs {
		r.Jobs = append(r.Jobs, j.Job)
	}
	return r
}

type dayCounts map[time.Time]int

const (
	dayCountLife = time.Hour
	dayCountMost = 62
	dayCountCap  = 1000
)

func (s *Handlers) fetchDays(ctx context.Context, repo string, since time.Time, last *readOf[dayCounts]) (dayCounts, time.Time, error) {
	src, ok := sourceFor[model.RunHistorySource](s, repo)
	if !ok {
		return nil, since, errors.ErrUnsupported
	}
	until := dayFloor(s.now())
	if h, ok := s.tuning.runs.last(repo); ok && h.cut() {
		until = dayFloor(h.From).Add(24 * time.Hour)
	}
	out := dayCounts{}
	for day := since; day.Before(until) && len(out) < dayCountMost; day = day.Add(24 * time.Hour) {
		if last != nil && last.err == nil {
			if n, ok := last.val[day]; ok {
				out[day] = n
				continue
			}
		}
		n, err := src.RunsOn(ctx, repo, day)
		if err != nil {
			return nil, since, err
		}
		out[day] = n
	}
	return out, since, nil
}

type gaps struct {
	unread  []cost.Unread
	reach   time.Time
	pending int
}

func (s *Handlers) gapsIn(ctx context.Context, p runHistory, listed []finishedRun, read []model.Run, whole bool, since, until time.Time) gaps {
	have := make(map[model.RunRef]bool, len(read))
	for _, r := range read {
		have[r.RunRef] = true
	}
	var out gaps
	for _, r := range listed {
		if !have[r.RunRef] {
			out.unread = append(out.unread, cost.Unread{Repo: r.Repo, Workflow: r.Workflow, At: r.CreatedAt})
		}
	}
	var short []string
	for _, repo := range p.repos {
		if h := p.of[repo]; h.cut() && h.From.After(since) {
			short = append(short, repo)
		}
	}
	missing := func(repo string) {
		if at := p.of[repo].From; at.After(out.reach) {
			out.reach = at
		}
	}
	if !whole {
		for _, repo := range short {
			missing(repo)
		}
		return out
	}
	got := s.tuning.days.gather(ctx, short, dayFloor(since))
	for _, repo := range short {
		h := p.of[repo]
		days, ok := got[repo]
		if !ok {
			out.pending++
		}
		if !ok || days.err != nil || !days.val.cover(dayFloor(since), h.From) {
			missing(repo)
			continue
		}
		listedOn := map[time.Time]int{}
		for _, r := range h.Runs {
			listedOn[dayFloor(r.CreatedAt)]++
		}
		for day, n := range days.val {
			lost := max(0, n-listedOn[day])
			for i := range lost {
				if at := day.Add(time.Duration(i+1) * 24 * time.Hour / time.Duration(lost+1)); within(at, since, until) {
					out.unread = append(out.unread, cost.Unread{Repo: repo, At: at})
				}
			}
		}
	}
	return out
}

func (d dayCounts) cover(since, until time.Time) bool {
	for day := since; day.Before(until); day = day.Add(24 * time.Hour) {
		if n, ok := d[day]; !ok || n >= dayCountCap {
			return false
		}
	}
	return true
}
