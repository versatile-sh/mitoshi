// Package live polls runs adaptively and fans out RunView changes to subscribers.
package live

import (
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/versatile-sh/mitoshi/internal/ahead"
	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/trail"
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

	defaultMinGap    = 5 * time.Second
	defaultReconcile = 10 * time.Minute
	defaultHookTTL   = 15 * time.Minute
	defaultRateFloor = 100
	liveIdleMax      = time.Minute
	maxKnownRuns     = 64
	maxErrBackoff    = 5 * time.Minute
	watchSafety      = time.Minute
	kickEvery        = 5 * time.Second
	jitterFraction   = 10
)

const (
	modeFull = iota
	modeLight
	modeWatch
	modeKnown
	modeList
	modeFirst
	modeLook
	modeSoon
	modeAsk
	modeRest
)

const (
	demandNone = iota
	demandLook
	demandSync
)

type viewer interface {
	View(ctx context.Context, run model.Run) (model.RunView, error)
	Summary(run model.Run) model.RunSummary
}

type resetter interface {
	RateLimitReset() time.Time
}

// Options configures a Poller; zero durations mean the defaults. Every run that is over reaches OnSettled and then OnCompleted once, watched or not.
// OnSettled must not read GitHub; OnCompleted may, so it is left out for a run nobody opened while the budget is low. OnChecked hears what was found behind an answer, and Heard what a look saw of a run, as GitHub would have told it.
type Options struct {
	Repos  []string
	Source model.Source
	Engine *engine.Engine
	Fast   time.Duration
	Slow   time.Duration
	Limit  int

	Reconcile time.Duration
	HookTTL   time.Duration
	IdleMax   time.Duration
	RateFloor int
	Remaining func() int

	OnSettled     func(model.RunView)
	OnCompleted   func(model.RunView)
	Settler       *Settler
	OnError       func(source string, err error)
	Cache         model.Cache
	ClientCounted bool

	Shared *Shared
	Budget Pacer

	OnDemand func(repo string) bool
	MinGap   time.Duration

	OnChecked func(ctx context.Context, repo, piece string, found trail.Outcome)
	Heard     func(h github.Hook)
	Looks     *Looks
}

type watchKey struct {
	id      int64
	attempt int
}

type watch struct {
	key watchKey

	fetch        turn
	run          model.Run
	view         model.RunView
	has          bool
	rev          int64
	lastFetch    time.Time
	done         bool
	finalPending bool
	completed    bool
	dirty        bool
	pushed       bool
	stale        bool
	stored       bool
	drawing      bool
	lastWant     time.Time
	looking      bool
	awaited      chan struct{}
	readers      int
	read         *viewRead
	resting      bool
	lookedAt     time.Time
	askedAt      time.Time
	personAt     time.Time
	glancedAt    time.Time
	wholeAt      time.Time
	keptAt       time.Time
	readAt       time.Time
	finishing    bool
	news         int64
	newsAt       time.Time
	turns        int64
	turnsTold    int64
	turnedAt     time.Time
}

func newWatch(key watchKey) *watch { return &watch{key: key, fetch: newTurn()} }

type jobCounts struct {
	done, total int
	queueS      float64
	maxQueueS   *float64
	final       bool
	waits       bool
	until       time.Time
}

func countsOf(s model.RunSummary, final bool, until time.Time) jobCounts {
	return jobCounts{done: s.JobsDone, total: s.JobsTotal, queueS: s.QueueS, maxQueueS: s.MaxQueueS, final: final, waits: waits(s.Conclusion), until: until}
}

func waits(c model.Conclusion) bool { return c == model.ConclusionActionRequired }

func (w *watch) goesOnLocked() bool { return !w.done && !waits(w.run.Conclusion) }

type repoState struct {
	name   string
	touch  chan struct{}
	cancel context.CancelFunc

	syncing   bool
	force     bool
	looking   bool
	glance    bool
	lookedAt  time.Time
	listings  int
	attemptAt time.Time
	cycleCh   chan struct{}
	telling   map[string]bool
	pulls     map[int]*pullLook

	hooks    sync.Mutex
	mu       sync.Mutex
	counts   map[model.RunRef]jobCounts
	runs     []model.RunSummary
	runsRev  int64
	hasRuns  bool
	syncedAt time.Time
	subs     map[*sub]struct{}
	watches  map[watchKey]*watch
	until    time.Time

	lastHook    time.Time
	known       map[model.RunRef]model.Run
	knownOrder  []model.RunRef
	idle        int
	wait        time.Duration
	kickList    bool
	kickSamples bool
	lastKick    time.Time
	fails       int
	lastErr     string
	lastErrAt   time.Time
	refused     refused
	reconciled  time.Time
	actions     int
	actionsAt   time.Time
	actionsPush time.Time
	pushedAt    time.Time
	feedAt      time.Time
	lastActive  time.Time
	noProbe     bool
	wake        bool
	calls       *hourCounter
	cond        *hourCounter
	hits        *hourCounter
}

// Poller keeps the runs of each repository and the views of watched runs current.
type Poller struct {
	opt     Options
	v       viewer
	shared  *Shared
	claims  memClaims
	settler *Settler
	samples *sampleStore
	tests   *testStore
	seq     atomic.Int64
	fast    atomic.Int64
	slow    atomic.Int64
	tuning  atomic.Pointer[Tuning]

	mu     sync.RWMutex
	repos  map[string]*repoState
	runCtx context.Context
	loops  sync.WaitGroup
	cold   chan struct{}

	counting chan struct{}

	looks  *Looks
	lookMu sync.Mutex
	behind lookLine
	soon   lookLine
	reads  atomic.Int32

	running bool
	stopped bool

	now          func() time.Time
	unwatchAfter time.Duration
	patience     time.Duration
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
	if opt.Reconcile <= 0 {
		opt.Reconcile = defaultReconcile
	}
	if opt.MinGap <= 0 {
		opt.MinGap = defaultMinGap
	}
	if opt.HookTTL <= 0 {
		opt.HookTTL = defaultHookTTL
	}
	if opt.RateFloor <= 0 {
		opt.RateFloor = defaultRateFloor
	}
	p := &Poller{
		opt:          opt,
		samples:      newSampleStore(),
		tests:        newTestStore(),
		repos:        make(map[string]*repoState, len(opt.Repos)),
		now:          time.Now,
		unwatchAfter: unwatchAfter,
		patience:     firstPatience,
		shared:       opt.Shared,
		settler:      opt.Settler,
		looks:        cmp.Or(opt.Looks, NewLooks()),
		cold:         make(chan struct{}, coldStarts),
		counting:     make(chan struct{}, countReads),
	}
	p.behind.places, p.soon.places = p.looks.places, p.looks.soon
	if p.settler == nil {
		p.settler = NewSettler(SettlerOptions{})
	}
	if opt.Source != nil {
		p.opt.Source = countedSource{inner: opt.Source, p: p}
	}
	if opt.Engine != nil {
		if opt.Engine.Source != nil {
			opt.Engine.Source = cacheHistory(opt.Engine.Source, p)
		}
		p.v = opt.Engine
		prev := opt.Engine.OnSourceError
		opt.Engine.OnSourceError = func(source string, err error) {
			p.engineError(source, err)
			if prev != nil {
				prev(source, err)
			}
		}
		opt.Engine.OnReconfigure = p.Recompute
		opt.Engine.Samples = &mergedSamples{pushed: p.samples, inner: opt.Engine.Samples, read: p.readSuites}
	}
	p.fast.Store(int64(opt.Fast))
	p.slow.Store(int64(opt.Slow))
	p.tuning.Store(&Tuning{Reconcile: opt.Reconcile, HookTTL: opt.HookTTL, IdleMax: opt.IdleMax})
	for _, r := range opt.Repos {
		key := canonical(r)
		if _, dup := p.repos[key]; dup {
			continue
		}
		p.repos[key] = newRepoState(r)
		p.warm(p.repos[key])
	}
	if p.shared != nil {
		p.shared.attach(p)
	}
	return p
}

func newRepoState(name string) *repoState {
	return &repoState{
		name:    name,
		touch:   make(chan struct{}, 1),
		cycleCh: make(chan struct{}),
		subs:    make(map[*sub]struct{}),
		watches: make(map[watchKey]*watch),
		counts:  make(map[model.RunRef]jobCounts),
		known:   make(map[model.RunRef]model.Run),
		telling: make(map[string]bool),
		wake:    true,
		calls:   &hourCounter{},
		cond:    &hourCounter{},
		hits:    &hourCounter{},
	}
}

func canonical(repo string) string { return strings.ToLower(repo) }

func (p *Poller) repo(name string) *repoState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.repos[canonical(name)]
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
	key := canonical(repo)
	if _, ok := p.repos[key]; ok {
		return false
	}
	r := newRepoState(repo)
	p.warm(r)
	p.repos[key] = r
	if p.running && !p.stopped {
		p.startLocked(r)
	}
	return true
}

// Unfollow stops polling repo and drops its runs; it reports false when the repository was not followed.
func (p *Poller) Unfollow(repo string) bool {
	p.mu.Lock()
	key := canonical(repo)
	r, ok := p.repos[key]
	if !ok {
		p.mu.Unlock()
		return false
	}
	delete(p.repos, key)
	if r.cancel != nil {
		r.cancel()
	}
	p.mu.Unlock()
	r.mu.Lock()
	for s := range r.subs {
		s.close()
	}
	r.subs = make(map[*sub]struct{})
	r.mu.Unlock()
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

// Tuning holds the slow limits of a Poller, with the meaning they have in Options; a zero Reconcile or HookTTL means the default.
type Tuning struct{ Reconcile, HookTTL, IdleMax time.Duration }

// SetTuning replaces the limits that the next wait of every repository is computed with.
func (p *Poller) SetTuning(t Tuning) {
	if t.Reconcile <= 0 {
		t.Reconcile = defaultReconcile
	}
	if t.HookTTL <= 0 {
		t.HookTTL = defaultHookTTL
	}
	p.tuning.Store(&t)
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
	if p.running {
		p.mu.Unlock()
		return errors.New("live: already running")
	}
	p.running, p.stopped, p.runCtx = true, false, ctx
	for _, r := range p.repos {
		p.startLocked(r)
	}
	if p.opt.Settler == nil {
		p.loops.Add(1)
		go func() {
			defer p.loops.Done()
			p.settler.Run(ctx)
		}()
	}
	p.mu.Unlock()
	<-ctx.Done()
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
	p.loops.Wait()
	p.mu.Lock()
	p.running, p.runCtx = false, nil
	p.mu.Unlock()
	return ctx.Err()
}

func (p *Poller) loop(ctx context.Context, r *repoState) {
	if p.onDemand(r) {
		p.demandLoop(ctx, r)
		return
	}
	mode := modeFull
	for {
		active := p.syncCycle(ctx, r, mode, false)
		timer := time.NewTimer(p.nextWait(r, active))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-r.touch:
			timer.Stop()
			mode = p.touchMode(r)
		case <-timer.C:
			mode = p.timerMode(r)
		}
	}
}

func (p *Poller) onDemand(r *repoState) bool {
	return p.opt.OnDemand != nil && p.opt.OnDemand(r.name)
}

func (p *Poller) demandLoop(ctx context.Context, r *repoState) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.touch:
		}
		mode := p.touchMode(r)
		switch p.demanded(r) {
		case demandLook:
			p.lookAtList(ctx, r)
		case demandSync:
			seen := p.beginLook(r, false)
			p.syncCycle(ctx, r, mode, true)
			p.endLook(r, seen)
		}
		p.drawPushed(r)
		p.remakeSeen(ctx, r)
	}
}

func (p *Poller) demanded(r *repoState) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.syncing {
		return demandNone
	}
	want := r.force
	if !want && p.now().Sub(r.attemptAt) >= p.opt.MinGap {
		want = !r.hasRuns
		for _, w := range r.watches {
			want = want || !w.has && w.readers == 0
		}
	}
	switch {
	case want:
		r.syncing, r.attemptAt = true, p.now()
		return demandSync
	case r.looking:
		return demandLook
	}
	return demandNone
}

func (p *Poller) syncCycle(ctx context.Context, r *repoState, mode int, begun bool) bool {
	r.mu.Lock()
	if !begun {
		r.syncing, r.attemptAt = true, p.now()
	}
	asked := r.force
	r.force = false
	r.mu.Unlock()
	if asked {
		ctx = github.WithAsk(ctx)
	}
	active := p.cycle(ctx, r, mode)
	r.mu.Lock()
	r.syncing = false
	close(r.cycleCh)
	r.cycleCh = make(chan struct{})
	r.mu.Unlock()
	return active
}

// Refresh syncs repo from GitHub once and returns its freshness; within MinGap of the last sync it reads nothing, and concurrent calls share one sync.
func (p *Poller) Refresh(ctx context.Context, repo string) (model.RepoSync, bool) {
	r := p.repo(repo)
	if r == nil {
		return model.RepoSync{}, false
	}
	r.mu.Lock()
	wait := r.cycleCh
	switch {
	case r.syncing:
	case !r.attemptAt.IsZero() && p.now().Sub(r.attemptAt) < p.opt.MinGap:
		wait = nil
	default:
		r.kickList, r.force = true, true
	}
	kick := wait != nil && !r.syncing
	r.mu.Unlock()
	if kick {
		p.signal(r)
	}
	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
		}
	}
	return p.Sync(repo)
}

func (p *Poller) touchMode(r *repoState) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	light := !r.kickList && (r.kickSamples || p.hookedLocked(r))
	r.kickList, r.kickSamples = false, false
	r.idle, r.wake = 0, true
	if light {
		return modeLight
	}
	return modeFull
}

func (p *Poller) timerMode(r *repoState) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.hookedLocked(r) && p.now().Sub(r.reconciled) < p.tuning.Load().Reconcile {
		return modeWatch
	}
	return modeFull
}

func (r *repoState) viewedRunLiveLocked() bool {
	wanted := make(map[int64]bool, len(r.subs))
	for s := range r.subs {
		if s.id != 0 {
			wanted[s.id] = true
		}
	}
	for k, w := range r.watches {
		if wanted[k.id] && w.goesOnLocked() {
			return true
		}
	}
	return false
}

func (p *Poller) hookedLocked(r *repoState) bool {
	return !r.lastHook.IsZero() && p.now().Sub(r.lastHook) < p.tuning.Load().HookTTL
}

func (p *Poller) rateLow() bool {
	if p.opt.Remaining == nil {
		return false
	}
	n := p.opt.Remaining()
	return n >= 0 && n < p.opt.RateFloor
}

func (p *Poller) nextWait(r *repoState, active bool) time.Duration {
	slow := time.Duration(p.slow.Load())
	r.mu.Lock()
	defer r.mu.Unlock()
	var wait time.Duration
	if active {
		r.lastActive = p.now()
	}
	switch {
	case !active && p.dormantLocked(r):
		wait = p.dormantWaitLocked(r)
	case p.hookedLocked(r):
		r.idle = 0
		wait = max(p.tuning.Load().Reconcile-p.now().Sub(r.reconciled), time.Duration(p.fast.Load()))
		if r.viewedRunLiveLocked() {
			wait = time.Duration(p.fast.Load())
		}
	case active:
		wait, r.idle = time.Duration(p.fast.Load()), 0
	default:
		wait = slow
		if ceil := p.tuning.Load().IdleMax; ceil > 0 {
			if len(r.subs) > 0 {
				ceil = min(ceil, liveIdleMax)
			}
			ceil = max(ceil, slow)
			for i := 0; i < r.idle && wait < ceil; i++ {
				wait *= 2
			}
			wait = min(wait, ceil)
			r.idle = min(r.idle+1, 30)
		}
	}
	if d := r.until.Sub(p.now()); d > wait {
		wait = d
	}
	if p.rateLow() && wait < rateBackoff {
		wait = rateBackoff
	}
	if pc := p.pace(); pc.Paused {
		wait = max(wait, pc.Until.Sub(p.now()))
	} else if pc.Stretch > 1 {
		wait = time.Duration(float64(wait) * pc.Stretch)
	}
	r.wait = wait
	return wait
}

func (p *Poller) cycle(ctx context.Context, r *repoState, mode int) bool {
	listed := sync.OnceFunc(p.coldSlot(ctx, r))
	defer listed()
	r.mu.Lock()
	backoff := r.until.After(p.now())
	wake := r.wake
	if !backoff {
		r.wake = false
	}
	r.mu.Unlock()
	if backoff || p.rateLow() || p.pace().Paused {
		return false
	}
	if !p.gate(ctx, r, wake) {
		return false
	}
	if mode == modeFull || mode == modeList {
		p.refreshList(ctx, r, listed)
		r.mu.Lock()
		r.reconciled = p.now()
		r.mu.Unlock()
	}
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
		if mode == modeFull || mode == modeLight && (w.dirty || w.stale || !w.has) || mode == modeWatch && w.goesOnLocked() {
			ws = append(ws, w)
		}
	}
	r.mu.Unlock()
	var failed error
	defer func() { p.noteError(r, failed) }()
	for _, w := range ws {
		if ctx.Err() != nil {
			return active
		}
		if err := p.refreshWatch(ctx, r, w, mode); err != nil {
			if isRateLimit(err) {
				p.noteError(r, err)
			} else if failed == nil {
				failed = err
			}
		}
		r.mu.Lock()
		if w.goesOnLocked() {
			active = true
		}
		r.mu.Unlock()
	}
	return active
}

func (p *Poller) noteError(r *repoState, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	var rl resetter
	if errors.As(err, &rl) {
		reset := rl.RateLimitReset()
		if reset.IsZero() {
			reset = p.now().Add(rateBackoff)
		}
		r.mu.Lock()
		r.until = reset
		r.mu.Unlock()
		return
	}
	now := p.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastErr, r.lastErrAt = err.Error(), now
	if !transient(err) {
		return
	}
	r.fails++
	if until := now.Add(p.errBackoff(r.fails)); until.After(r.until) {
		r.until = until
	}
}

func transient(err error) bool {
	var api *github.APIError
	if errors.As(err, &api) {
		return api.Status >= http.StatusInternalServerError
	}
	return true
}

func (p *Poller) errBackoff(fails int) time.Duration {
	d := time.Duration(p.fast.Load())
	for i := 1; i < fails && d < maxErrBackoff; i++ {
		d *= 2
	}
	d = min(d, maxErrBackoff)
	return d + time.Duration(rand.Int64N(int64(d)/jitterFraction+1))
}

func (p *Poller) listFailed(r *repoState, err error) {
	p.noteError(r, err)
	if errors.Is(err, context.Canceled) || isRateLimit(err) {
		return
	}
	r.mu.Lock()
	r.refused = refusedBy(err)
	r.mu.Unlock()
}

func (p *Poller) listOK(r *repoState) {
	r.mu.Lock()
	r.fails, r.lastErr, r.lastErrAt, r.refused = 0, "", time.Time{}, refused{}
	now := p.now()
	r.syncedAt = now
	r.listings++
	r.mu.Unlock()
	if p.onDemand(r) {
		p.persist(kindSynced, r.name, now)
	}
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

func (p *Poller) refreshList(ctx context.Context, r *repoState, listed func()) {
	runs, err := p.opt.Source.ListRuns(ctx, r.name, model.ListOptions{Limit: p.opt.Limit})
	if err != nil {
		p.listFailed(r, err)
		return
	}
	p.listOK(r)
	p.publishRows(ctx, r, runs)
	listed()
	if p.v != nil && p.wantsJobs(r) && p.enrich(ctx, r, runs) > 0 {
		p.publishRows(ctx, r, runs)
	}
}

func (p *Poller) publishRows(ctx context.Context, r *repoState, runs []model.Run) {
	if p.shared != nil {
		p.reload(ctx, r)
		return
	}
	p.listed(r, runs)
}

func (p *Poller) listed(r *repoState, runs []model.Run) {
	if p.storeRows(r, p.rowsOf(r, runs)) && !p.onDemand(r) {
		p.tellList(r)
	}
}

func (p *Poller) rowsOf(r *repoState, runs []model.Run) []model.RunSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	rows := make([]model.RunSummary, 0, len(runs))
	for _, run := range runs {
		row := model.RunSummary{RunRef: run.RunRef, Number: run.Number, Workflow: run.Workflow, SHA: run.SHA, Status: run.Status, Conclusion: run.Conclusion, CreatedAt: run.CreatedAt}
		if p.v != nil {
			row = p.v.Summary(run)
		}
		if c, ok := r.counts[run.RunRef]; ok && row.JobsTotal == 0 {
			row.JobsDone, row.JobsTotal, row.QueueS, row.MaxQueueS = c.done, c.total, c.queueS, c.maxQueueS
		}
		rows = append(rows, row)
	}
	return rows
}

func (p *Poller) storeRows(r *repoState, rows []model.RunSummary) bool {
	r.mu.Lock()
	same := r.hasRuns && slices.EqualFunc(rows, r.runs, sameRow)
	r.hasRuns, r.runs = true, rows
	if same {
		r.mu.Unlock()
		return false
	}
	r.runsRev = p.nextRunsRev(r, rows)
	r.idle = 0
	p.publish(r, p.event(model.EventRuns, r.runsRev, nil, rows))
	r.mu.Unlock()
	p.persist(kindRuns, r.name, rows)
	return true
}

func (r *repoState) remember(s model.RunSummary, final bool, until time.Time) {
	r.counts[s.RunRef] = countsOf(s, final, until)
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
	wanted := p.uncounted(r, runs)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	failures := make([]error, len(wanted))
	var fetched atomic.Int32
	var wg sync.WaitGroup
	for i, run := range wanted {
		select {
		case p.counting <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		wg.Go(func() {
			defer func() { <-p.counting }()
			if ctx.Err() != nil || !p.roomForJobs(r) {
				return
			}
			fetched.Add(1)
			if failures[i] = p.countJobs(ctx, r, run); isRateLimit(failures[i]) {
				stop()
			}
		})
	}
	wg.Wait()
	for _, err := range failures {
		if isRateLimit(err) {
			p.noteError(r, err)
			return int(fetched.Load())
		}
	}
	p.noteError(r, cmp.Or(failures...))
	return int(fetched.Load())
}

func (p *Poller) uncounted(r *repoState, runs []model.Run) []model.Run {
	now := p.now()
	out := make([]model.Run, 0, enrichPerCycle)
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range runs {
		c, known := r.counts[run.RunRef]
		if len(run.Jobs) > 0 || known && (c.final && c.waits == waits(run.Conclusion) || now.Before(c.until)) {
			continue
		}
		if out = append(out, run); len(out) == enrichPerCycle {
			break
		}
	}
	return out
}

func (p *Poller) countJobs(ctx context.Context, r *repoState, run model.Run) error {
	got, err := p.opt.Source.GetRun(github.WithListed(github.WithoutDefs(ctx), run), r.name, run.ID, run.Attempt)
	if err != nil && ctx.Err() != nil {
		return nil
	}
	if err != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.counts[run.RunRef] = jobCounts{until: p.now().Add(failedRecount)}
		return err
	}
	whole := got
	whole.Earlier = model.AttemptsBefore(github.WithoutDefs(ctx), p.opt.Source, got.RunRef)
	p.counted(r, whole, got.Status == model.StatusCompleted)
	p.notice(r, unsettled{run: got, read: true})
	return nil
}

func isRateLimit(err error) bool {
	var rl resetter
	return errors.As(err, &rl)
}

func (p *Poller) refreshWatch(ctx context.Context, r *repoState, w *watch, mode int) error {
	if err := w.fetch.take(ctx); err != nil {
		return err
	}
	defer w.fetch.give()
	return p.fetchWatch(ctx, r, w, mode)
}

func (p *Poller) lately(at time.Time) bool { return !at.IsZero() && p.now().Sub(at) < p.opt.MinGap }

func (p *Poller) fetchWatch(ctx context.Context, r *repoState, w *watch, mode int) error {
	if p.v == nil {
		return errors.New("live: no engine")
	}
	r.mu.Lock()
	asked, look := mode == modeAsk, (mode == modeLook || mode == modeSoon) && w.key.attempt == 0
	person := github.Asked(ctx)
	light := mode == modeLight || mode == modeWatch && p.now().Sub(w.lastFetch) < watchSafety
	skip := w.done && !w.dirty && !look || w.has && (mode == modeFirst || mode == modeKnown || mode == modeRest)
	if asked {
		skip = w.has && (p.lately(w.personAt) || !person && p.lately(w.askedAt))
	}
	if skip && !(w.has && (mode == modeRest || p.outdated(w.view))) {
		r.mu.Unlock()
		return nil
	}
	run, ended, was := w.run, w.done, w.run
	fetched := !skip && (asked || look || !w.done || !w.has)
	if fetched && !asked && w.has && !w.stale && (light || w.pushed) || asked && (p.lately(w.glancedAt) || p.lately(w.askedAt)) {
		fetched = false
	}
	pushed, known, whole := w.pushed, w.has && run.Status != model.StatusCompleted, w.wholeAt
	again, shown := known && !w.stored && p.now().Sub(w.readAt) < readAgainAfter, w.has && (asked || mode <= modeWatch)
	w.dirty, w.pushed = false, false
	r.mu.Unlock()
	if fetched {
		var got model.Run
		var err error
		if asked && known {
			got, whole, err = p.askAgain(ctx, r, w.key, run, whole)
		} else {
			got, err = p.opt.Source.GetRun(ctx, r.name, w.key.id, w.key.attempt)
			whole = p.now()
		}
		if err != nil {
			return err
		}
		if look && ended && sameRun(got, run) {
			r.mu.Lock()
			w.lastFetch, w.stored = p.now(), false
			outdated := p.outdated(w.view)
			r.mu.Unlock()
			if !outdated {
				return nil
			}
		}
		run = p.withTold(r, got)
		p.hear(r, was, run)
		if mode == modeSoon {
			p.showSoon(r, w, run)
		} else if known && run.Over() {
			defer time.AfterFunc(soonEnough, func() { p.showSoon(r, w, run) }).Stop()
		}
	}
	if again && !person && !run.Over() && !github.HeldOnly(ctx) {
		ctx = github.WithLook(ctx)
	}
	view, err := p.v.View(ctx, run)
	if err != nil {
		return err
	}
	restale, changed, news, turned := false, false, false, false
	var settled, keep *model.RunView
	var rows []model.RunSummary
	r.mu.Lock()
	defer func() {
		if restale {
			r.kickSamples = true
		}
		if changed || settled != nil {
			keep = p.toKeepLocked(w)
		}
		if news {
			turned = w.turnedLocked()
		}
		unread := w.unreadLocked(p.now())
		w.finishing = w.finishing || unread
		r.mu.Unlock()
		if keep != nil {
			p.keepView(r.name, w.key, *keep)
		}
		if rows != nil {
			p.persist(kindRuns, r.name, rows)
			p.tellList(r)
		}
		if turned {
			p.tellCommit(r, run.SHA)
		}
		if news && shown {
			p.tellView(r, w, turned)
		}
		if unread {
			p.finishLater(r, w)
		}
		if restale {
			p.signal(r)
		}
		if settled != nil {
			p.completed(*settled)
		}
	}()
	wasCompleted := w.has && w.run.Status == model.StatusCompleted
	if w.has && w.run.Attempt != run.Attempt {
		w.completed = false
	}
	if fetched {
		w.stale, w.stored = false, false
		w.lastFetch, w.wholeAt = p.now(), whole
	}
	if !github.HeldOnly(ctx) {
		w.readAt = p.now()
	}
	if asked {
		w.askedAt = p.now()
	}
	if asked && person {
		w.personAt = w.askedAt
	}
	if !w.pushed {
		w.run = run
	}
	if p.v != nil {
		row := p.v.Summary(run)
		r.remember(row, run.Status == model.StatusCompleted, p.now().Add(activeRecount))
		rows = p.retallyLocked(r, row, fetched)
	}
	if !run.Over() {
		w.done, w.finalPending, w.completed = false, false, false
	} else if fetched {
		if !w.has || wasCompleted || w.finalPending || longEnded(run, p.now()) {
			w.done, w.finalPending = true, false
		} else {
			w.finalPending, w.stale, restale = true, true, true
		}
	} else if pushed {
		if jobsSettled(run) {
			w.done, w.finalPending = true, false
		} else {
			w.done, w.stale, restale = false, true, true
		}
	}
	if !w.has || !sameView(w.view, view) {
		changed = true
		news = w.newsLocked(view, p.now())
		w.rev = p.nextViewRev(w, view.Run.RunRef)
		view.Rev = w.rev
		w.view, w.has = view, true
		ref := view.Run.RunRef
		p.publish(r, p.event(model.EventRunView, w.rev, &ref, view))
	}
	if view.Late && run.Over() && !w.resting {
		w.resting = p.later(func(life context.Context) { p.readRest(life, r, w, run) })
	}
	if w.done && !w.completed && w.has {
		w.completed = true
		v := w.view
		settled = &v
		ref := w.view.Run.RunRef
		p.publish(r, p.event(model.EventRunCompleted, w.rev, &ref, w.view))
		done := w.view
		settled = &done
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
	return e.Run != nil && e.Run.ID == s.id && (e.Type == model.EventRunView || e.Type == model.EventRunCompleted || e.Type == model.EventRunTests)
}

func sameView(a, b model.RunView) bool {
	return reflect.DeepEqual(stable(a), stable(b))
}

func stable(v model.RunView) model.RunView {
	v.At = time.Time{}
	v.Rev = 0
	v.Run.ObservedAt = time.Time{}
	v.Analysis.At = time.Time{}
	return v
}

// Runs returns the latest runs list of repo.
func (p *Poller) Runs(repo string) []model.RunSummary {
	r := p.repo(repo)
	if r == nil {
		return nil
	}
	return slices.Clone(p.held(r))
}

func (p *Poller) held(r *repoState) []model.RunSummary {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.onDemand(r) && r.unlistedLocked(p.now()) {
		r.kickList = true
		p.signal(r)
	}
	return r.runs
}

func (r *repoState) watchOfLocked(id int64, attempt int) *watch {
	if w := r.watches[watchKey{id, attempt}]; w != nil {
		return w
	}
	var best *watch
	for k, w := range r.watches {
		if k.id != id {
			continue
		}
		if attempt == 0 && (best == nil || k.attempt > best.key.attempt) {
			best = w
		}
		if attempt > 0 && k.attempt == 0 && w.has && w.run.Attempt == attempt {
			best = w
		}
	}
	return best
}

// View returns the view of a run and marks it watched. What was read before, also by an earlier process, is returned at once and looked at behind the answer.
// A run that was never read, or a context made with github.WithAsk, waits for GitHub; one that went on when it was read, or that is known to have ended since, waits a moment.
func (p *Poller) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return p.viewOf(ctx, repo, id, attempt, github.Asked(ctx))
}

func (p *Poller) viewOf(ctx context.Context, repo string, id int64, attempt int, now bool) (model.RunView, error) {
	r := p.repo(repo)
	if r == nil {
		return model.RunView{}, errors.New("live: repository not polled")
	}
	if p.opt.Source == nil {
		return model.RunView{}, errors.New("live: no source")
	}
	if ahead.Is(ctx) {
		return p.viewAhead(ctx, r, id, attempt)
	}
	w := p.viewWatch(r, id, attempt)
	v, held := p.heldView(r, w, attempt, now || github.HeldFirst(ctx))
	if held && !now {
		v = p.remake(ctx, r, w, p.lookFirst(ctx, r, w))
		if attempt > 0 && v.Run.Attempt != attempt {
			return p.viewOf(ctx, repo, id, attempt, now)
		}
		p.lookBehind(ctx, r, w, attempt)
		return p.asKnown(r, v), nil
	}
	if err := p.readView(ctx, r, w, now); err != nil && !held {
		return model.RunView{}, err
	}
	r.mu.Lock()
	overtaken := attempt > 0 && w.key.attempt == 0 && w.run.Attempt != attempt
	view, at := w.view, w.lastFetch
	r.mu.Unlock()
	if overtaken {
		return p.viewOf(ctx, repo, id, attempt, now)
	}
	trail.Used(ctx, pieceFor(ctx, r.name, w.key), at)
	return view, nil
}

// Subscribe streams events for repo, or for one run when id is not zero; call the func to stop.
func (p *Poller) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	r := p.repo(repo)
	s := quietSub(repo, id)
	defer func() { go s.pump() }()
	if r == nil {
		s.close()
		return s.out, func() {}
	}
	r.mu.Lock()
	wasDormant := p.dormantLocked(r)
	r.subs[s] = struct{}{}
	if id == 0 && wasDormant {
		r.kickList, r.wake = true, true
	}
	if id == 0 && r.hasRuns {
		s.push(p.event(model.EventRuns, r.runsRev, nil, append([]model.RunSummary(nil), r.runs...)))
	}
	r.mu.Unlock()
	if id != 0 {
		w := p.viewWatch(r, id, 0)
		p.heldView(r, w, 0, true)
		r.mu.Lock()
		if w.has {
			ref := w.view.Run.RunRef
			if e := p.event(model.EventRunView, w.rev, &ref, r.asKnownLocked(w.view, p.now())); !s.waits(e) {
				s.push(e)
			}
		}
		r.mu.Unlock()
		p.signal(r)
	} else if wasDormant {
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

func (r *repoState) admitLocked(id int64, samples []model.Sample) error {
	known := false
	jobs := make(map[int64]struct{})
	for _, row := range r.runs {
		known = known || row.ID == id
	}
	for k, run := range r.known {
		if k.ID == id {
			known = true
			for _, j := range run.Jobs {
				jobs[j.ID] = struct{}{}
			}
		}
	}
	for k, w := range r.watches {
		if k.id == id {
			known = true
			for _, j := range w.run.Jobs {
				jobs[j.ID] = struct{}{}
			}
		}
	}
	if !known {
		return ErrUnknownRun
	}
	if len(jobs) == 0 {
		return nil
	}
	for _, sm := range samples {
		if _, ok := jobs[sm.JobID]; !ok {
			return ErrUnknownJob
		}
	}
	return nil
}

// Ingest adds pushed runner samples to a followed run and refreshes its view.
// It rejects samples of an unfollowed repository, an unknown run or job and oversize batches, before anything is stored.
func (p *Poller) Ingest(ref model.RunRef, samples []model.Sample) error {
	if len(samples) == 0 {
		return nil
	}
	if len(samples) > maxIngestBatch {
		return ErrOversize
	}
	r := p.repo(ref.Repo)
	if r == nil {
		return ErrNotFollowed
	}
	ref.Repo = r.name
	r.mu.Lock()
	if err := r.admitLocked(ref.ID, samples); err != nil {
		kick := errors.Is(err, ErrUnknownRun) && p.now().Sub(r.lastKick) >= kickEvery
		if kick {
			r.kickList, r.lastKick = true, p.now()
		}
		r.mu.Unlock()
		if kick {
			p.signal(r)
		}
		return err
	}
	r.mu.Unlock()
	if err := p.samples.add(ref, samples); err != nil {
		return err
	}
	r.mu.Lock()
	for k, w := range r.watches {
		if k.id == ref.ID {
			w.dirty = true
		}
	}
	r.kickSamples = true
	r.mu.Unlock()
	p.signal(r)
	if p.follower() {
		go p.refreshDirty(r)
	}
	return nil
}

// Recompute rebuilds the view of every watched run from its cached run and publishes the ones that changed, for example after a detector setting edit.
func (p *Poller) Recompute() {
	p.mu.RLock()
	repos := make([]*repoState, 0, len(p.repos))
	for _, r := range p.repos {
		repos = append(repos, r)
	}
	p.mu.RUnlock()
	for _, r := range repos {
		r.mu.Lock()
		touched := false
		for _, w := range r.watches {
			if w.has {
				w.dirty, touched = true, true
			}
		}
		if touched {
			r.kickSamples = true
		}
		r.mu.Unlock()
		if touched {
			p.signal(r)
			if p.follower() {
				go p.refreshDirty(r)
			}
		}
	}
}

// Touch asks for an immediate refresh of a run, for example after a webhook.
func (p *Poller) Touch(repo string, id int64) {
	r := p.repo(repo)
	if r == nil {
		return
	}
	p.touchLocal(r, id)
	if p.follower() {
		p.shared.publish(context.Background(), bus.Event{Kind: kindTouch, Repo: r.name, RunID: strconv.FormatInt(id, 10)})
	}
}

func (p *Poller) touchLocal(r *repoState, id int64) {
	r.mu.Lock()
	for k, w := range r.watches {
		if id == 0 || k.id == id {
			w.done, w.finalPending, w.stale = false, false, true
		}
	}
	r.kickList = true
	r.mu.Unlock()
	p.signal(r)
}
