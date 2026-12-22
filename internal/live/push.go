package live

import (
	"container/list"
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/flight"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
)

// Values of SourceInfo.Source.
const (
	SourceWebhook = "webhook"
	SourcePolling = "polling"
)

const (
	counterBuckets = 60
	historyTTL     = 5 * time.Minute
	maxHistoryKeys = 256
)

// SourceInfo says where a repository's run state comes from, when GitHub last pushed, and what it costs in API calls.
type SourceInfo struct {
	Repo               string
	Source             string
	State              string
	LastDelivery       time.Time
	PollInterval       time.Duration
	CallsPerHour       int
	CacheHitsPerHour   int
	BilledPerHour      int
	ConditionalPerHour int
	RateLimitLow       bool
	LastError          string
	LastErrorAt        time.Time
}

type hourCounter struct {
	mu     sync.Mutex
	start  time.Time
	counts [counterBuckets]int
	stamps [counterBuckets]int64
}

func newHourCounter(start time.Time) *hourCounter { return &hourCounter{start: start} }

func (c *hourCounter) add(now time.Time) {
	m := now.Unix() / 60
	i := int(m % counterBuckets)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stamps[i] != m {
		c.stamps[i], c.counts[i] = m, 0
	}
	c.counts[i]++
}

func (c *hourCounter) perHour(now time.Time) int {
	m := now.Unix() / 60
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for i := range c.counts {
		if m-c.stamps[i] < counterBuckets && c.stamps[i] <= m {
			total += c.counts[i]
		}
	}
	elapsed := min(max(now.Sub(c.start), time.Minute), time.Hour)
	return int(float64(total) * float64(time.Hour) / float64(elapsed))
}

type histItem struct {
	key  string
	runs []model.Run
	err  error
	exp  time.Time
}

type histResult struct {
	runs []model.Run
	err  error
}

type historyCache struct {
	model.Source
	p      *Poller
	mu     sync.Mutex
	order  *list.List
	items  map[string]*list.Element
	flight flight.Group[histResult]
}

func (h *historyCache) lookup(key string, now time.Time) (histResult, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	el, ok := h.items[key]
	if !ok {
		return histResult{}, false
	}
	it := el.Value.(*histItem)
	if !now.Before(it.exp) {
		h.order.Remove(el)
		delete(h.items, key)
		return histResult{}, false
	}
	h.order.MoveToFront(el)
	return histResult{runs: it.runs, err: it.err}, true
}

func (h *historyCache) store(key string, res histResult, exp time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if el, ok := h.items[key]; ok {
		h.order.Remove(el)
	}
	h.items[key] = h.order.PushFront(&histItem{key: key, runs: res.runs, err: res.err, exp: exp})
	for h.order.Len() > maxHistoryKeys {
		last := h.order.Back()
		h.order.Remove(last)
		delete(h.items, last.Value.(*histItem).key)
	}
}

func (h *historyCache) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	key := run.Repo + "/" + strconv.FormatInt(run.ID, 10) + "/" + run.WorkflowPath + "/" + run.Branch + "/" + strconv.Itoa(n)
	now := h.p.now()
	res, ok := h.lookup(key, now)
	if !ok {
		var err error
		res, err = h.flight.Do(ctx, key, func() (histResult, error) {
			h.p.count(run.Repo)
			runs, err := h.Source.History(ctx, run, n)
			res := histResult{runs: runs, err: err}
			var partial *model.PartialError
			if err == nil || errors.As(err, &partial) {
				h.store(key, res, now.Add(historyTTL))
			}
			return res, nil
		})
		if err != nil {
			return nil, err
		}
	}
	return append([]model.Run(nil), res.runs...), res.err
}

type diagSource interface {
	JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error)
	Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error)
}

type diagHistoryCache struct {
	*historyCache
	d diagSource
}

func (c diagHistoryCache) JobLog(ctx context.Context, repo string, jobID int64, completed bool) (model.JobLog, error) {
	return c.d.JobLog(ctx, repo, jobID, completed)
}

func (c diagHistoryCache) Annotations(ctx context.Context, repo string, jobID int64) ([]model.Annotation, error) {
	return c.d.Annotations(ctx, repo, jobID)
}

func (c diagHistoryCache) RunArtifacts(ctx context.Context, repo string, runID int64) ([]model.Artifact, bool, error) {
	as, ok := c.d.(model.ArtifactSource)
	if !ok {
		return nil, false, errors.ErrUnsupported
	}
	return as.RunArtifacts(ctx, repo, runID)
}

func cacheHistory(src model.Source, p *Poller) model.Source {
	h := &historyCache{Source: src, p: p, order: list.New(), items: make(map[string]*list.Element)}
	if d, ok := src.(diagSource); ok {
		return diagHistoryCache{historyCache: h, d: d}
	}
	return h
}

type countedSource struct {
	inner model.Source
	p     *Poller
}

func (c countedSource) Provider() string { return c.inner.Provider() }

func (c countedSource) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	c.p.count(repo)
	return c.inner.ListRuns(ctx, repo, opt)
}

func (c countedSource) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	c.p.count(repo)
	return c.inner.GetRun(ctx, repo, id, attempt)
}

func (c countedSource) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	c.p.count(run.Repo)
	return c.inner.History(ctx, run, n)
}

func (p *Poller) count(repo string) {
	if p.opt.ClientCounted || p.follower() {
		return
	}
	if r := p.repo(repo); r != nil {
		r.calls.add(p.now())
	}
}

func jobsSettled(run model.Run) bool {
	if len(run.Jobs) == 0 {
		return false
	}
	for _, j := range run.Jobs {
		if j.Status != model.StatusCompleted {
			return false
		}
	}
	return true
}

// ApplyHook updates the repository from a verified webhook delivery and fans the change out to subscribers; any delivery marks the repository as webhook-fed.
func (p *Poller) ApplyHook(h github.Hook) {
	r := p.repo(h.Repo)
	if r == nil {
		return
	}
	r.mu.Lock()
	r.lastHook = p.now()
	if h.Run != nil || h.Job != nil {
		r.actions, r.actionsAt, r.actionsPush = actionsYes, p.now(), r.pushedAt
	}
	r.mu.Unlock()
	if p.follower() {
		p.shared.publish(context.Background(), bus.Event{Kind: kindHook, Repo: r.name})
	}
	switch {
	case h.Run != nil:
		run := *h.Run
		run.Repo = r.name
		p.hookRun(r, run)
	case h.Job != nil:
		ref := h.Ref
		ref.Repo = r.name
		p.hookJob(r, ref, *h.Job)
	}
}

func (p *Poller) hookRun(r *repoState, run model.Run) {
	r.mu.Lock()
	if old, ok := r.knownRunLocked(run.RunRef); ok && len(run.Jobs) == 0 {
		run.Jobs = old.Jobs
	}
	r.mu.Unlock()
	run = p.settle(r, run)
	r.mu.Lock()
	rows := p.applyLocked(r, run)
	r.mu.Unlock()
	p.finishHook(r, rows)
}

func (p *Poller) hookJob(r *repoState, ref model.RunRef, job model.Job) {
	r.mu.Lock()
	run, ok := r.knownRunLocked(ref)
	r.mu.Unlock()
	if !ok {
		run, ok = p.stored(r, ref)
	}
	if !ok {
		r.mu.Lock()
		r.kickList = true
		r.mu.Unlock()
		p.signal(r)
		return
	}
	run.Jobs = mergeJob(run.Jobs, job)
	run = p.settle(r, run)
	r.mu.Lock()
	rows := p.applyLocked(r, run)
	r.mu.Unlock()
	p.finishHook(r, rows)
}

func (p *Poller) finishHook(r *repoState, rows []model.RunSummary) {
	if rows != nil {
		p.storeRows(r, rows)
	}
	p.signal(r)
}

func mergeJob(jobs []model.Job, in model.Job) []model.Job {
	out := append([]model.Job(nil), jobs...)
	for i, old := range out {
		if old.ID != in.ID {
			continue
		}
		if len(in.Steps) == 0 {
			in.Steps = old.Steps
		}
		if len(in.Labels) == 0 {
			in.Labels, in.OS = old.Labels, old.OS
		}
		if in.RunnerName == "" {
			in.RunnerName, in.RunnerGroup = old.RunnerName, old.RunnerGroup
		}
		if in.CreatedAt.IsZero() {
			in.CreatedAt = old.CreatedAt
		}
		out[i] = in
		return out
	}
	return append(out, in)
}

func (r *repoState) knownRunLocked(ref model.RunRef) (model.Run, bool) {
	if ref.Attempt > 0 {
		if run, ok := r.known[ref]; ok {
			return run, true
		}
		for k, w := range r.watches {
			if k.id == ref.ID && w.has && w.run.Attempt == ref.Attempt {
				return w.run, true
			}
		}
		return model.Run{}, false
	}
	var best model.Run
	found := false
	for k, run := range r.known {
		if k.ID == ref.ID && (!found || run.Attempt > best.Attempt) {
			best, found = run, true
		}
	}
	if found {
		return best, true
	}
	for k, w := range r.watches {
		if k.id == ref.ID && w.has && (!found || w.run.Attempt > best.Attempt) {
			best, found = w.run, true
		}
	}
	return best, found
}

func (p *Poller) applyLocked(r *repoState, run model.Run) []model.RunSummary {
	if _, ok := r.known[run.RunRef]; !ok {
		r.knownOrder = append(r.knownOrder, run.RunRef)
		if over := len(r.knownOrder) - maxKnownRuns; over > 0 {
			for _, old := range r.knownOrder[:over] {
				delete(r.known, old)
			}
			r.knownOrder = append([]model.RunRef(nil), r.knownOrder[over:]...)
		}
	}
	r.known[run.RunRef] = run
	for k, w := range r.watches {
		if k.id != run.ID || !w.has || (k.attempt != 0 && k.attempt != run.Attempt) || run.Attempt < w.run.Attempt {
			continue
		}
		w.run, w.pushed, w.dirty = run, true, true
		if run.Status != model.StatusCompleted {
			w.done, w.finalPending, w.completed = false, false, false
		}
	}
	row := model.RunSummary{RunRef: run.RunRef, Number: run.Number, Workflow: run.Workflow, Status: run.Status, Conclusion: run.Conclusion}
	if p.v != nil {
		row = p.v.Summary(run)
	}
	if row.CreatedAt.IsZero() {
		row.CreatedAt = run.CreatedAt
	}
	if row.JobsTotal == 0 {
		if c, ok := r.counts[run.RunRef]; ok {
			row.JobsDone, row.JobsTotal, row.QueueS = c.done, c.total, c.queueS
		}
	}
	r.remember(row, false, p.now().Add(p.tuning.Load().Reconcile))
	p.notice(r, unsettled{run: run})
	if !r.hasRuns {
		return nil
	}
	rows := make([]model.RunSummary, 0, len(r.runs)+1)
	replaced := false
	for _, old := range r.runs {
		if old.RunRef == run.RunRef {
			rows, replaced = append(rows, row), true
			continue
		}
		rows = append(rows, old)
	}
	if !replaced {
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].CreatedAt.After(rows[j].CreatedAt) })
	if limit := p.listLimit(); len(rows) > limit {
		rows = rows[:limit]
	}
	return rows
}

// Sources reports where each followed repository's state comes from, in name order.
func (p *Poller) Sources() []SourceInfo {
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	now := p.now()
	low := p.rateLow()
	out := make([]SourceInfo, 0, len(repos))
	for _, r := range repos {
		r.mu.Lock()
		info := SourceInfo{
			Repo: r.name, Source: SourcePolling, LastDelivery: r.lastHook, PollInterval: r.wait,
			RateLimitLow: low, LastError: r.lastErr, LastErrorAt: r.lastErrAt,
		}
		if p.hookedLocked(r) {
			info.Source = SourceWebhook
		}
		info.State = p.stateLocked(r)
		if info.State == StateIdle || info.State == StateNoActions {
			info.PollInterval = 0
		}
		r.mu.Unlock()
		info.BilledPerHour = r.calls.perHour(now)
		info.ConditionalPerHour = r.cond.perHour(now)
		info.CallsPerHour = info.BilledPerHour + info.ConditionalPerHour
		info.CacheHitsPerHour = r.hits.perHour(now)
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out
}
