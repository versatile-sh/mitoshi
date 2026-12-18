package server

import (
	"context"
	"math"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	overviewWorkers   = 4
	sparklineRuns     = 20
	trendWindow       = 10
	trendMinRuns      = 3
	warnSuccessRate   = 80.0
	failedWindow      = 24 * time.Hour
	successRateWindow = 7 * 24 * time.Hour
)

type repoMeta struct {
	defaultBranch string
	openPRs       int
}

func (s *Server) visibleRepos(r *http.Request, audit bool) []string {
	all := s.configRepos()
	if s.opt.Auth == nil {
		return all
	}
	allowed := make([]bool, len(all))
	var wg sync.WaitGroup
	sem := make(chan struct{}, overviewWorkers)
	for i, repo := range all {
		if !validRepo(repo) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			code, _ := s.checkWith(r, repo, audit, ActionReadRuns)
			allowed[i] = code == 0
		}()
	}
	wg.Wait()
	out := make([]string, 0, len(all))
	for i, repo := range all {
		if allowed[i] {
			out = append(out, repo)
		}
	}
	return out
}

func (s *Server) repoMeta(ctx context.Context, repo string) repoMeta {
	src := s.prSource(repo)
	if src == nil {
		return repoMeta{}
	}
	if m, ok := s.metaCache.get(repo); ok {
		return m
	}
	var m repoMeta
	b, errBranch := src.DefaultBranch(ctx, repo)
	n, errPRs := src.OpenPRCount(ctx, repo)
	if errBranch == nil {
		m.defaultBranch = b
	}
	if errPRs == nil {
		m.openPRs = n
	}
	if errBranch == nil && errPRs == nil {
		s.metaCache.put(repo, m)
	}
	return m
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		sess, ok := s.liveSession(r)
		switch {
		case !ok:
			writeProblem(w, r, http.StatusUnauthorized, "login required")
			return
		case !sess.linked:
			writeProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, msgLinkRequired)
			return
		}
	}
	repos := s.visibleRepos(r, true)
	since, until, ok := timeRange(w, r)
	if !ok {
		return
	}
	cards := make([]model.RepoCard, len(repos))
	runsOf := make([][]model.RunSummary, len(repos))
	var wg sync.WaitGroup
	sem := make(chan struct{}, overviewWorkers)
	now := s.now()
	for i, repo := range repos {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			meta := s.repoMeta(r.Context(), repo)
			runsOf[i] = inRange(s.deps.Hub.Runs(repo), since, until)
			cards[i] = buildCard(repo, providerOf(repo, s.opt.LocalRuns), meta, runsOf[i], now)
		}()
	}
	wg.Wait()
	if cards == nil {
		cards = []model.RepoCard{}
	}
	writeJSON(w, http.StatusOK, model.Overview{Repos: cards, Summary: summarize(runsOf), At: now.UTC()})
}

func isFailure(c model.Conclusion) bool {
	return c == model.ConclusionFailure || c == model.ConclusionTimedOut
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func buildCard(repo, provider string, meta repoMeta, runs []model.RunSummary, now time.Time) model.RepoCard {
	card := model.RepoCard{
		Repo: repo, Provider: provider, DefaultBranch: meta.defaultBranch, OpenPRs: meta.openPRs,
		Health: model.HealthUnknown, Sparkline: []model.SparkPoint{},
	}
	for _, rs := range runs {
		switch rs.Status {
		case model.StatusInProgress:
			card.Running++
		case model.StatusQueued, model.StatusWaiting, model.StatusPending:
			card.Queued++
		}
	}
	if len(runs) > 0 {
		last := runs[0]
		card.LastRun = &last
	}
	scoped := runs
	if meta.defaultBranch != "" {
		var onDefault []model.RunSummary
		for _, rs := range runs {
			if rs.Branch == meta.defaultBranch {
				onDefault = append(onDefault, rs)
			}
		}
		if len(onDefault) > 0 {
			scoped = onDefault
		}
	}
	var completed []model.RunSummary
	for _, rs := range scoped {
		if rs.Status == model.StatusCompleted {
			completed = append(completed, rs)
		}
	}
	var settled, succeeded int
	for _, rs := range completed {
		if isFailure(rs.Conclusion) && now.Sub(rs.CreatedAt) <= failedWindow {
			card.Failed24h++
		}
		if now.Sub(rs.CreatedAt) > successRateWindow {
			continue
		}
		if rs.Conclusion == model.ConclusionSuccess {
			settled++
			succeeded++
		} else if isFailure(rs.Conclusion) {
			settled++
		}
	}
	if settled > 0 {
		rate := float64(succeeded) / float64(settled) * 100
		card.SuccessRate7d = &rate
	}
	var durations []float64
	for _, rs := range completed {
		if rs.Conclusion == model.ConclusionSuccess && rs.DurationS > 0 {
			durations = append(durations, rs.DurationS)
		}
	}
	if len(durations) > 0 {
		recent := durations[:min(len(durations), trendWindow)]
		p50 := median(recent)
		card.P50DurationS = &p50
		if older := durations[len(recent):min(len(durations), 2*trendWindow)]; len(recent) >= trendMinRuns && len(older) >= trendMinRuns {
			if base := median(older); base > 0 {
				trend := (p50 - base) / base * 100
				card.P50TrendPct = &trend
			}
		}
	}
	for i := min(len(completed), sparklineRuns) - 1; i >= 0; i-- {
		rs := completed[i]
		card.Sparkline = append(card.Sparkline, model.SparkPoint{RunID: rs.ID, DurationS: rs.DurationS, Conclusion: rs.Conclusion})
	}
	card.Health = healthOf(completed, card)
	return card
}

func healthOf(completed []model.RunSummary, card model.RepoCard) string {
	if len(completed) == 0 {
		return model.HealthUnknown
	}
	switch {
	case isFailure(completed[0].Conclusion):
		return model.HealthFailing
	case card.Failed24h > 0, card.SuccessRate7d != nil && *card.SuccessRate7d < warnSuccessRate:
		return model.HealthWarn
	}
	return model.HealthOK
}

func timeRange(w http.ResponseWriter, r *http.Request) (since, until time.Time, ok bool) {
	q := r.URL.Query()
	parse := func(name string) (time.Time, bool) {
		v := q.Get(name)
		if v == "" {
			return time.Time{}, true
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, name+" must be an RFC3339 time")
			return time.Time{}, false
		}
		return t, true
	}
	if since, ok = parse("since"); !ok {
		return
	}
	until, ok = parse("until")
	return
}

func within(t, since, until time.Time) bool {
	return (since.IsZero() || !t.Before(since)) && (until.IsZero() || !t.After(until))
}

func inRange(runs []model.RunSummary, since, until time.Time) []model.RunSummary {
	if since.IsZero() && until.IsZero() {
		return runs
	}
	out := make([]model.RunSummary, 0, len(runs))
	for _, rs := range runs {
		if within(rs.CreatedAt, since, until) {
			out = append(out, rs)
		}
	}
	return out
}

func summarize(runsOf [][]model.RunSummary) model.OverviewSummary {
	var queues []float64
	for _, runs := range runsOf {
		for _, rs := range runs {
			if rs.Status == model.StatusCompleted && rs.QueueS > 0 {
				queues = append(queues, rs.QueueS)
			}
		}
	}
	var sum model.OverviewSummary
	if len(queues) > 0 {
		sum.QueueP50S = median(queues)
	}
	var usd float64
	for _, runs := range runsOf {
		for _, rs := range runs {
			if rs.Status == model.StatusCompleted && rs.CostUSD != nil {
				usd += *rs.CostUSD
				sum.CostRuns++
			}
		}
	}
	if sum.CostRuns > 0 {
		usd = math.Round(usd*1000) / 1000
		sum.CostUSD = &usd
	}
	return sum
}
