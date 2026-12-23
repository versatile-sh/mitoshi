package api

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/server/memo"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
	"github.com/versatile-sh/mitoshi/internal/trail"
)

const overviewWorkers = 4

const sparklineRuns = 20

const trendWindow = 10

const trendMinRuns = 3

const warnSuccessRate = 80.0

const failedWindow = 24 * time.Hour

const successRateWindow = 7 * 24 * time.Hour

const runCountBucket = 5 * time.Minute

func (s *Handlers) visibleRepos(r *http.Request, audit bool, org string) []string {
	visible, _ := s.visibleReposOf(r, audit, org)
	return visible
}

func (s *Handlers) visibleReposOf(r *http.Request, audit bool, org string) (visible []string, candidates int) {
	all := s.ConfigReposIn(org)
	if s.opt.Auth == nil {
		return all, len(all)
	}
	all = s.discovery.WithDiscovered(r, all, org)
	allowed := make([]bool, len(all))
	valid := 0
	var wg sync.WaitGroup
	sem := make(chan struct{}, overviewWorkers)
	for i, repo := range all {
		if !httpx.ValidRepo(repo) {
			continue
		}
		valid++
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			code, _ := s.G.CheckWith(r, repo, audit, rbac.ActionReadRuns)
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
	return out, valid
}

func (s *Handlers) unreadOf(repo string) string {
	st, ok := s.syncOf(repo)
	switch {
	case !ok || st.SyncedAt != nil || st.Stored > 0:
		return ""
	case st.Problem != "":
		return model.UnreadRefused
	case st.Stale != "":
		return model.UnreadPaused
	case st.Syncing:
		return model.UnreadPending
	}
	return ""
}

// RepoMeta returns the cached default branch and open pull request count of a repository.
func (s *Handlers) RepoMeta(ctx context.Context, repo string) memo.RepoMeta {
	src := s.prSource(repo)
	if src == nil {
		return memo.RepoMeta{}
	}
	m, _ := s.cache.Meta.Of(ctx, repo, func(ctx context.Context) (m memo.RepoMeta, err error) {
		var (
			b                 string
			n                 int
			errBranch, errPRs error
			wg                sync.WaitGroup
		)
		wg.Go(func() { b, errBranch = src.DefaultBranch(ctx, repo) })
		wg.Go(func() { n, errPRs = src.OpenPRCount(ctx, repo) })
		wg.Wait()
		if errBranch == nil {
			m.DefaultBranch = b
			s.deps.Branches.Set(repo, b)
		}
		if errPRs == nil {
			m.OpenPRs = n
		}
		return m, errors.Join(errBranch, errPRs)
	})
	return m
}

// Overview serves the repository cards and the summary; a repository nobody has read yet asks GitHub for nothing but its first listing.
func (s *Handlers) Overview(w http.ResponseWriter, r *http.Request) {
	if s.opt.Auth != nil {
		sess, ok := s.live(r)
		switch {
		case !ok:
			httpx.WriteProblem(w, r, http.StatusUnauthorized, "login required")
			return
		case !sess.Admitted():
			httpx.WriteProblemCode(w, r, http.StatusForbidden, model.CodeNotLinked, guard.MsgLinkRequired)
			return
		}
	}
	org, ok := orgParam(w, r)
	if !ok {
		return
	}
	repos := s.visibleRepos(r, true, org)
	now := s.now()
	since, until, ok := timeRange(w, r, now)
	if !ok {
		return
	}
	cards := make([]model.RepoCard, len(repos))
	runsOf := make([][]model.RunSummary, len(repos))
	jobs := make([]*overviewJob, len(repos))
	for i, repo := range repos {
		runsOf[i] = inRange(s.runs(r.Context(), repo), since, until)
		if unread := s.unreadOf(repo); unread != "" {
			cards[i] = s.localCard(repo, runsOf[i], now)
			cards[i].Unread = unread
			continue
		}
		jobs[i] = s.startCard(r.Context(), repo, since, until, runsOf[i], now)
	}
	timer := time.NewTimer(s.lightWait)
	defer timer.Stop()
	pending := 0
	expired := false
	for i, j := range jobs {
		if j == nil {
			continue
		}
		if !expired {
			select {
			case <-j.done:
			case <-timer.C:
				expired = true
			case <-r.Context().Done():
				expired = true
			}
		}
		select {
		case <-j.done:
			cards[i] = j.card
			j.made.Note(r.Context())
		default:
			cards[i] = s.localCard(repos[i], runsOf[i], now)
			pending++
		}
	}
	if cards == nil {
		cards = []model.RepoCard{}
	}
	sum := summarize(runsOf)
	window := historyWindow(runsOf, since, until, now)
	for i := range cards {
		sum.Runs += cards[i].Runs
		cards[i].History = historyOf(runsOf[i], cards[i].Runs, window)
	}
	httpx.WriteJSON(w, http.StatusOK, model.Overview{Repos: cards, Summary: sum, At: now.UTC(), Pending: pending, Window: window})
}

func (s *Handlers) runCounter() model.RunCounter {
	if c, ok := s.deps.Source.(model.RunCounter); ok {
		return c
	}
	if c, ok := s.deps.Store.(model.RunCounter); ok {
		return c
	}
	return nil
}

func (s *Handlers) rangeCounts(ctx context.Context, repo string, since, until time.Time, rows []model.RunSummary) (runs, failed int) {
	runs = len(rows)
	for _, rs := range rows {
		if rs.Status == model.StatusCompleted && isFailure(rs.Conclusion) {
			failed++
		}
	}
	counter := s.runCounter()
	if counter == nil || since.IsZero() || !until.IsZero() {
		return runs, failed
	}
	since = since.UTC().Truncate(runCountBucket)
	key := repo + "|" + since.Format(time.RFC3339)
	c, err := s.cache.Count.Of(ctx, key, func(ctx context.Context) (model.RunCount, error) { return counter.CountRuns(ctx, repo, since) })
	if err != nil {
		return runs, failed
	}
	return max(runs, c.Total), max(failed, c.Failed)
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

// BuildCard builds the overview card of a repository from its runs.
func BuildCard(repo, provider string, meta memo.RepoMeta, runs []model.RunSummary, now time.Time) model.RepoCard {
	card := model.RepoCard{
		Repo: repo, Provider: provider, DefaultBranch: meta.DefaultBranch, OpenPRs: meta.OpenPRs,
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
	scoped, branch := runs, ""
	if meta.DefaultBranch != "" {
		var onDefault []model.RunSummary
		for _, rs := range runs {
			if model.RefClass(rs.Event, rs.Branch, meta.DefaultBranch) == model.RefDefault {
				onDefault = append(onDefault, rs)
			}
		}
		if len(onDefault) > 0 {
			scoped, branch = onDefault, meta.DefaultBranch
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
	card.Health, card.Reason = healthOf(completed, card, branch, now)
	return card
}

// timeRange parses the since and until query values, writing a problem and returning false when they are invalid.
func timeRange(w http.ResponseWriter, r *http.Request, now time.Time) (since, until time.Time, ok bool) {
	q := r.URL.Query()
	parse := func(name string) (time.Time, bool) {
		v := q.Get(name)
		if v == "" {
			return time.Time{}, true
		}
		if d, rel := RelativeSpan(v); rel {
			return now.Add(-d), true
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, name+" must be an RFC3339 time or a span such as 24h or 7d")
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

const maxSpanDays = 366

// RelativeSpan parses a relative span such as 7d or 12h.
func RelativeSpan(v string) (time.Duration, bool) {
	if len(v) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(v[:len(v)-1])
	if err != nil || n <= 0 {
		return 0, false
	}
	unit := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour}[v[len(v)-1]]
	if unit == 0 || time.Duration(n) > maxSpanDays*24*time.Hour/unit {
		return 0, false
	}
	return time.Duration(n) * unit, true
}

func within(t, since, until time.Time) bool {
	return (since.IsZero() || !t.Before(since)) && (until.IsZero() || !t.After(until))
}

// inRange keeps the runs created inside the range.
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

// summarize totals queue, duration and cost across the runs of several repositories.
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
		mid := median(queues)
		sum.QueueP50S = &mid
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

type overviewJob struct {
	done chan struct{}
	card model.RepoCard
	made trail.Made
}

func (s *Handlers) localCard(repo string, rows []model.RunSummary, now time.Time) model.RepoCard {
	card := BuildCard(repo, sources.ProviderOf(repo, s.opt.LocalRuns), memo.RepoMeta{}, rows, now)
	card.Runs = len(rows)
	for _, rs := range rows {
		if rs.Status == model.StatusCompleted && isFailure(rs.Conclusion) {
			card.FailedRuns++
		}
	}
	return card
}

func (s *Handlers) fullCard(ctx context.Context, repo string, since, until time.Time, rows []model.RunSummary, now time.Time) model.RepoCard {
	var (
		meta         memo.RepoMeta
		runs, failed int
		wg           sync.WaitGroup
	)
	wg.Go(func() { meta = s.RepoMeta(ctx, repo) })
	wg.Go(func() { runs, failed = s.rangeCounts(ctx, repo, since, until, rows) })
	wg.Wait()
	card := BuildCard(repo, sources.ProviderOf(repo, s.opt.LocalRuns), meta, rows, now)
	card.Runs, card.FailedRuns = runs, failed
	return card
}

func (s *Handlers) startCard(ctx context.Context, repo string, since, until time.Time, rows []model.RunSummary, now time.Time) *overviewJob {
	if ahead.Is(ctx) {
		j := &overviewJob{done: make(chan struct{})}
		defer close(j.done)
		if ctx.Err() == nil {
			j.card = s.fullCard(ctx, repo, since, until, rows, now)
		}
		return j
	}
	key := repo + "|" + since.UTC().Format(time.RFC3339) + "|" + until.UTC().Format(time.RFC3339)
	s.cardMu.Lock()
	defer s.cardMu.Unlock()
	if j, ok := s.cardJobs[key]; ok {
		return j
	}
	j := &overviewJob{done: make(chan struct{})}
	s.cardJobs[key] = j
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), loaderFetchWait)
	bg, made := trail.Making(bg)
	go func() {
		defer cancel()
		s.cardSem <- struct{}{}
		card := s.fullCard(bg, repo, since, until, rows, now)
		<-s.cardSem
		j.card, j.made = card, made()
		s.cardMu.Lock()
		delete(s.cardJobs, key)
		s.cardMu.Unlock()
		close(j.done)
	}()
	return j
}
