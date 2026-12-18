// Package live polls runs adaptively and fans out RunView changes to subscribers.
package live

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	defaultFast  = 3 * time.Second
	defaultSlow  = 15 * time.Second
	defaultLimit = 30
	unwatchAfter = 2 * time.Minute
	rateBackoff  = time.Minute

	enrichPerCycle = 16
	activeRecount  = 30 * time.Second
	failedRecount  = 5 * time.Minute
)

type viewer interface {
	View(ctx context.Context, run model.Run) (model.RunView, error)
	Summary(run model.Run) model.RunSummary
}

type resetter interface {
	RateLimitReset() time.Time
}

// Options configures a Poller; zero durations mean the defaults.
type Options struct {
	Repos  []string
	Source model.Source
	Engine *engine.Engine
	Fast   time.Duration
	Slow   time.Duration
	Limit  int
}

type watchKey struct {
	id      int64
	attempt int
}

type watch struct {
	key watchKey

	fetch        sync.Mutex
	run          model.Run
	view         model.RunView
	has          bool
	hash         [32]byte
	rev          int64
	done         bool
	finalPending bool
	completed    bool
	dirty        bool
	lastWant     time.Time
}

type jobCounts struct {
	done, total int
	queueS      float64
	final       bool
	until       time.Time
}

type repoState struct {
	name   string
	touch  chan struct{}
	cancel context.CancelFunc

	mu       sync.Mutex
	counts   map[model.RunRef]jobCounts
	runs     []model.RunSummary
	runsHash [32]byte
	runsRev  int64
	hasRuns  bool
	subs     map[*sub]struct{}
	watches  map[watchKey]*watch
	until    time.Time
}

// Poller keeps the runs of each repository and the views of watched runs current.
type Poller struct {
	opt     Options
	v       viewer
	samples *sampleStore
	seq     atomic.Int64
	fast    atomic.Int64
	slow    atomic.Int64

	mu     sync.RWMutex
	repos  map[string]*repoState
	runCtx context.Context
	loops  sync.WaitGroup

	now          func() time.Time
	unwatchAfter time.Duration
}

// New returns a Poller that does nothing until Run is called; pushed samples are merged into the engine's sample source.
func New(opt Options) *Poller {
	if opt.Fast <= 0 {
		opt.Fast = defaultFast
	}
	if opt.Slow <= 0 {
		opt.Slow = defaultSlow
	}
	if opt.Limit <= 0 {
		opt.Limit = defaultLimit
	}
	p := &Poller{
		opt:          opt,
		samples:      newSampleStore(),
		repos:        make(map[string]*repoState, len(opt.Repos)),
		now:          time.Now,
		unwatchAfter: unwatchAfter,
	}
	if opt.Engine != nil {
		p.v = opt.Engine
		opt.Engine.Samples = &mergedSamples{pushed: p.samples, inner: opt.Engine.Samples}
	}
	p.fast.Store(int64(opt.Fast))
	p.slow.Store(int64(opt.Slow))
	for _, r := range opt.Repos {
		p.repos[r] = newRepoState(r)
	}
	return p
}

func newRepoState(name string) *repoState {
	return &repoState{
		name:    name,
		touch:   make(chan struct{}, 1),
		subs:    make(map[*sub]struct{}),
		watches: make(map[watchKey]*watch),
		counts:  make(map[model.RunRef]jobCounts),
	}
}

func (p *Poller) repo(name string) *repoState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.repos[name]
}

func (p *Poller) startLocked(r *repoState) {
	ctx, cancel := context.WithCancel(p.runCtx)
	r.cancel = cancel
	p.loops.Add(1)
	go func() {
		defer p.loops.Done()
		p.loop(ctx, r)
	}()
}

// Follow starts polling repo and reports false when it is already followed; before Run it only registers the repository.
func (p *Poller) Follow(repo string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.repos[repo]; ok {
		return false
	}
	r := newRepoState(repo)
	p.repos[repo] = r
	if p.runCtx != nil {
		p.startLocked(r)
	}
	return true
}

// Unfollow stops polling repo and drops its runs; it reports false when the repository was not followed.
func (p *Poller) Unfollow(repo string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.repos[repo]
	if !ok {
		return false
	}
	delete(p.repos, repo)
	if r.cancel != nil {
		r.cancel()
	}
	return true
}

// Followed returns the polled repositories in name order.
func (p *Poller) Followed() []string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	out := make([]string, 0, len(p.repos))
	for name := range p.repos {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// SetIntervals changes the poll intervals of running runs and idle repositories; zero keeps the current value.
func (p *Poller) SetIntervals(fast, slow time.Duration) {
	if fast > 0 {
		p.fast.Store(int64(fast))
	}
	if slow > 0 {
		p.slow.Store(int64(slow))
	}
}

// Intervals returns the current fast and slow poll intervals.
func (p *Poller) Intervals() (fast, slow time.Duration) {
	return time.Duration(p.fast.Load()), time.Duration(p.slow.Load())
}

// Run polls until ctx ends.
func (p *Poller) Run(ctx context.Context) error {
	if p.opt.Source == nil {
		return errors.New("live: no source")
	}
	p.mu.Lock()
	p.runCtx = ctx
	for _, r := range p.repos {
		p.startLocked(r)
	}
	p.mu.Unlock()
	<-ctx.Done()
	p.loops.Wait()
	return ctx.Err()
}

func (p *Poller) loop(ctx context.Context, r *repoState) {
	for {
		fast := p.cycle(ctx, r)
		wait := time.Duration(p.slow.Load())
		if fast {
			wait = time.Duration(p.fast.Load())
		}
		r.mu.Lock()
		until := r.until
		r.mu.Unlock()
		if d := until.Sub(p.now()); d > wait {
			wait = d
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-r.touch:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (p *Poller) cycle(ctx context.Context, r *repoState) bool {
	r.mu.Lock()
	backoff := r.until.After(p.now())
	r.mu.Unlock()
	if backoff {
		return false
	}
	p.refreshList(ctx, r)
	p.expire(r)
	r.mu.Lock()
	active := false
	for _, s := range r.runs {
		if s.Status != model.StatusCompleted {
			active = true
		}
	}
	ws := make([]*watch, 0, len(r.watches))
	for _, w := range r.watches {
		ws = append(ws, w)
	}
	r.mu.Unlock()
	for _, w := range ws {
		if ctx.Err() != nil {
			return active
		}
		if err := p.refreshWatch(ctx, r, w); err != nil {
			p.noteError(r, err)
		}
		r.mu.Lock()
		if !w.done {
			active = true
		}
		r.mu.Unlock()
	}
	return active
}

func (p *Poller) noteError(r *repoState, err error) {
	var rl resetter
	if !errors.As(err, &rl) {
		return
	}
	reset := rl.RateLimitReset()
	if reset.IsZero() {
		reset = p.now().Add(rateBackoff)
	}
	r.mu.Lock()
	r.until = reset
	r.mu.Unlock()
}

func (p *Poller) expire(r *repoState) {
	cutoff := p.now().Add(-p.unwatchAfter)
	r.mu.Lock()
	defer r.mu.Unlock()
	wanted := make(map[int64]bool)
	for s := range r.subs {
		if s.id != 0 {
			wanted[s.id] = true
		}
	}
	for k, w := range r.watches {
		if w.lastWant.Before(cutoff) && !wanted[k.id] {
			delete(r.watches, k)
		}
	}
}

func (p *Poller) refreshList(ctx context.Context, r *repoState) {
	runs, err := p.opt.Source.ListRuns(ctx, r.name, model.ListOptions{Limit: p.opt.Limit})
	if err != nil {
		p.noteError(r, err)
		return
	}
	p.storeRows(r, p.rowsOf(r, runs))
	if p.v != nil && p.enrich(ctx, r, runs) > 0 {
		p.storeRows(r, p.rowsOf(r, runs))
	}
}

func (p *Poller) rowsOf(r *repoState, runs []model.Run) []model.RunSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows := make([]model.RunSummary, 0, len(runs))
	for _, run := range runs {
		row := model.RunSummary{RunRef: run.RunRef, Workflow: run.Workflow, Status: run.Status, Conclusion: run.Conclusion}
		if p.v != nil {
			row = p.v.Summary(run)
		}
		if c, ok := r.counts[run.RunRef]; ok && row.JobsTotal == 0 {
			row.JobsDone, row.JobsTotal, row.QueueS = c.done, c.total, c.queueS
		}
		rows = append(rows, row)
	}
	return rows
}

func (p *Poller) storeRows(r *repoState, rows []model.RunSummary) {
	h, ok := hashOf(rows)
	if !ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hasRuns && h == r.runsHash {
		return
	}
	r.hasRuns, r.runsHash, r.runs = true, h, rows
	r.runsRev++
	p.publish(r, p.event(model.EventRuns, r.runsRev, nil, rows))
}

func (r *repoState) remember(s model.RunSummary, final bool, until time.Time) {
	r.counts[s.RunRef] = jobCounts{done: s.JobsDone, total: s.JobsTotal, queueS: s.QueueS, final: final, until: until}
}

func (p *Poller) enrich(ctx context.Context, r *repoState, runs []model.Run) int {
	live := make(map[model.RunRef]struct{}, len(runs))
	for _, run := range runs {
		live[run.RunRef] = struct{}{}
	}
	r.mu.Lock()
	for ref := range r.counts {
		if _, ok := live[ref]; !ok {
			delete(r.counts, ref)
		}
	}
	r.mu.Unlock()
	fetched := 0
	for _, run := range runs {
		if fetched >= enrichPerCycle || ctx.Err() != nil {
			break
		}
		now := p.now()
		r.mu.Lock()
		c, known := r.counts[run.RunRef]
		r.mu.Unlock()
		if len(run.Jobs) > 0 || known && (c.final || now.Before(c.until)) {
			continue
		}
		got, err := p.opt.Source.GetRun(ctx, r.name, run.ID, run.Attempt)
		fetched++
		r.mu.Lock()
		if err != nil {
			r.counts[run.RunRef] = jobCounts{until: now.Add(failedRecount)}
		} else {
			done := got.Status == model.StatusCompleted
			r.remember(p.v.Summary(got), done, now.Add(activeRecount))
		}
		r.mu.Unlock()
		if err != nil {
			p.noteError(r, err)
			if isRateLimit(err) {
				break
			}
		}
	}
	return fetched
}

func isRateLimit(err error) bool {
	var rl resetter
	return errors.As(err, &rl)
}

func (p *Poller) refreshWatch(ctx context.Context, r *repoState, w *watch) error {
	if p.v == nil {
		return errors.New("live: no engine")
	}
	w.fetch.Lock()
	defer w.fetch.Unlock()
	r.mu.Lock()
	skip := w.done && !w.dirty
	run := w.run
	fetched := !w.done || !w.has
	w.dirty = false
	r.mu.Unlock()
	if skip {
		return nil
	}
	if fetched {
		got, err := p.opt.Source.GetRun(ctx, r.name, w.key.id, w.key.attempt)
		if err != nil {
			return err
		}
		run = got
	}
	view, err := p.v.View(ctx, run)
	if err != nil {
		return err
	}
	h, ok := hashView(view)
	r.mu.Lock()
	defer r.mu.Unlock()
	wasCompleted := w.has && w.run.Status == model.StatusCompleted
	w.run = run
	if p.v != nil {
		r.remember(p.v.Summary(run), run.Status == model.StatusCompleted, p.now().Add(activeRecount))
	}
	if run.Status != model.StatusCompleted {
		w.done, w.finalPending, w.completed = false, false, false
	} else if fetched {
		if !w.has || wasCompleted || w.finalPending {
			w.done, w.finalPending = true, false
		} else {
			w.finalPending = true
		}
	}
	if ok && (!w.has || h != w.hash) {
		w.rev++
		w.hash = h
		view.Rev = w.rev
		w.view, w.has = view, true
		ref := view.Run.RunRef
		p.publish(r, p.event(model.EventRunView, w.rev, &ref, view))
	}
	if w.done && !w.completed && w.has {
		w.completed = true
		ref := w.view.Run.RunRef
		p.publish(r, p.event(model.EventRunCompleted, w.rev, &ref, w.view))
	}
	return nil
}

func (p *Poller) event(typ string, rev int64, ref *model.RunRef, data any) model.Event {
	return model.Event{Seq: p.seq.Add(1), Rev: rev, T: p.now(), Type: typ, Run: ref, Data: data}
}

func (p *Poller) publish(r *repoState, e model.Event) {
	for s := range r.subs {
		if wants(s, e) {
			s.push(e)
		}
	}
}

func wants(s *sub, e model.Event) bool {
	if s.id == 0 {
		return e.Type == model.EventRuns
	}
	return e.Run != nil && e.Run.ID == s.id && (e.Type == model.EventRunView || e.Type == model.EventRunCompleted)
}

func hashOf(v any) ([32]byte, bool) {
	raw, err := json.Marshal(v)
	if err != nil {
		return [32]byte{}, false
	}
	return sha256.Sum256(raw), true
}

func hashView(v model.RunView) ([32]byte, bool) {
	v.At = time.Time{}
	v.Rev = 0
	v.Run.ObservedAt = time.Time{}
	v.Analysis.At = time.Time{}
	return hashOf(v)
}

// Runs returns the latest runs list of repo.
func (p *Poller) Runs(repo string) []model.RunSummary {
	r := p.repo(repo)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]model.RunSummary(nil), r.runs...)
}

func (p *Poller) watchFor(r *repoState, id int64, attempt int) *watch {
	k := watchKey{id, attempt}
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.watches[k]
	if w == nil {
		w = &watch{key: k}
		r.watches[k] = w
	}
	w.lastWant = p.now()
	return w
}

// View returns the current view of a run and marks it watched.
func (p *Poller) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	r := p.repo(repo)
	if r == nil {
		return model.RunView{}, errors.New("live: repository not polled")
	}
	if p.opt.Source == nil {
		return model.RunView{}, errors.New("live: no source")
	}
	w := p.watchFor(r, id, attempt)
	r.mu.Lock()
	has, view := w.has, w.view
	r.mu.Unlock()
	if has {
		return view, nil
	}
	if err := p.refreshWatch(ctx, r, w); err != nil {
		p.noteError(r, err)
		return model.RunView{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return w.view, nil
}

// Subscribe streams events for repo, or for one run when id is not zero; call the func to stop.
func (p *Poller) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	r := p.repo(repo)
	s := newSub(repo, id)
	if r == nil {
		s.close()
		return s.out, func() {}
	}
	r.mu.Lock()
	r.subs[s] = struct{}{}
	if id == 0 && r.hasRuns {
		s.push(p.event(model.EventRuns, r.runsRev, nil, append([]model.RunSummary(nil), r.runs...)))
	}
	r.mu.Unlock()
	if id != 0 {
		w := p.watchFor(r, id, 0)
		r.mu.Lock()
		if w.has {
			ref := w.view.Run.RunRef
			s.push(p.event(model.EventRunView, w.rev, &ref, w.view))
		}
		r.mu.Unlock()
		p.signal(r)
	}
	cancel := func() {
		r.mu.Lock()
		delete(r.subs, s)
		r.mu.Unlock()
		s.close()
	}
	return s.out, cancel
}

func (p *Poller) signal(r *repoState) {
	select {
	case r.touch <- struct{}{}:
	default:
	}
}

// Ingest adds pushed runner samples to a run and refreshes its view.
func (p *Poller) Ingest(ref model.RunRef, samples []model.Sample) {
	if len(samples) == 0 {
		return
	}
	p.samples.add(ref, samples)
	r := p.repo(ref.Repo)
	if r == nil {
		return
	}
	r.mu.Lock()
	for k, w := range r.watches {
		if k.id == ref.ID {
			w.dirty = true
		}
	}
	r.mu.Unlock()
	p.signal(r)
}

// Touch asks for an immediate refresh of a run, for example after a webhook.
func (p *Poller) Touch(repo string, id int64) {
	r := p.repo(repo)
	if r == nil {
		return
	}
	r.mu.Lock()
	for k, w := range r.watches {
		if id == 0 || k.id == id {
			w.done, w.finalPending = false, false
		}
	}
	r.mu.Unlock()
	p.signal(r)
}
