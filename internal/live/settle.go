package live

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/view"
)

const (
	settleBacklog  = 256
	settleTries    = 3
	settleRetry    = 30 * time.Second
	settleGrace    = 10 * time.Second
	settleOpened   = 15 * time.Second
	settlePatience = 3 * time.Minute

	lateAfter   = 20 * time.Minute
	lateWindow  = actionsRecheck
	lateBacklog = 64
	latePerHour = 20

	spareStretch  = 2
	warnEvery     = 10 * time.Minute
	localProvider = "local"
)

// SettlerOptions configures a Settler. Needs says which runs deserve the full view, with its history, samples and logs; nil means none.
type SettlerOptions struct {
	Needs func(run model.Run) bool
	Log   *slog.Logger
}

// Settler reports the completed runs nobody has open, one at a time for every Poller that shares it.
// It spends nothing while the budget is low, and takes only a few of the runs that ended long before they were seen.
type Settler struct {
	opt     SettlerOptions
	started time.Time

	retry, grace, opened, patience time.Duration

	mu     sync.Mutex
	queue  []*unsettled
	late   []time.Time
	warned map[string]time.Time
	wake   chan struct{}
}

type unsettled struct {
	p       *Poller
	r       *repoState
	run     model.Run
	read    bool
	claimed bool
	late    bool
	tries   int
	at      time.Time
	due     time.Time
}

// NewSettler returns a Settler that reports nothing until Run is called.
func NewSettler(o SettlerOptions) *Settler {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	return &Settler{
		opt: o, started: time.Now(), retry: settleRetry, grace: settleGrace, opened: settleOpened, patience: settlePatience,
		warned: map[string]time.Time{}, wake: make(chan struct{}, 1),
	}
}

// Run reports completed runs until ctx ends.
func (s *Settler) Run(ctx context.Context) {
	for ctx.Err() == nil {
		u, wait := s.next()
		if u != nil {
			s.settle(ctx, u)
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (s *Settler) next() (*unsettled, time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	first, wait := -1, time.Hour
	for i, u := range s.queue {
		if d := u.due.Sub(u.p.now()); d > 0 {
			wait = min(wait, d)
		} else if first < 0 || u.before(s.queue[first]) {
			first = i
		}
	}
	if first < 0 {
		return nil, wait
	}
	u := s.queue[first]
	s.queue = slices.Delete(s.queue, first, first+1)
	return u, 0
}

func (u *unsettled) before(o *unsettled) bool {
	mine, other := endedAt(u.run), endedAt(o.run)
	switch {
	case u.late != o.late:
		return o.late
	case u.late:
		return mine.After(other)
	}
	return mine.Before(other)
}

func (s *Settler) add(u *unsettled) {
	now := u.p.now()
	ended := endedAt(u.run)
	if ended.IsZero() || now.Sub(ended) > lateWindow {
		return
	}
	u.read, u.at, u.due = u.read && allDone(u.run.Jobs), now, now
	if !u.known() && len(u.run.Jobs) > 0 {
		u.due = now.Add(s.grace)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	u.late = now.Sub(ended) > lateAfter || ended.Before(s.started)
	if i := slices.IndexFunc(s.queue, func(q *unsettled) bool { return q.run.RunRef == u.run.RunRef }); i >= 0 {
		q := s.queue[i]
		q.claimed = q.claimed || u.claimed
		if !q.known() && u.known() {
			q.run, q.read, q.due = u.run, u.read, now
			s.nudge()
		}
		return
	}
	if s.roomLocked(u, now) {
		s.queue = append(s.queue, u)
		s.nudge()
	}
}

func (s *Settler) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Settler) roomLocked(u *unsettled, now time.Time) bool {
	limit := settleBacklog
	if u.late {
		limit = lateBacklog
	}
	held, last := 0, -1
	for i, q := range s.queue {
		if q.late != u.late {
			continue
		}
		held++
		if last < 0 || s.queue[last].before(q) {
			last = i
		}
	}
	if held < limit {
		return true
	}
	s.warnLocked("too many at once", u.r.name, now)
	if !u.late || !u.before(s.queue[last]) {
		return false
	}
	s.queue = slices.Delete(s.queue, last, last+1)
	return true
}

func (s *Settler) allowLate(u *unsettled) bool {
	if !u.late {
		return true
	}
	now := u.p.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.late = slices.DeleteFunc(s.late, func(at time.Time) bool { return now.Sub(at) >= time.Hour })
	if len(s.late) >= latePerHour {
		s.warnLocked("ended while Mitoshi was not looking", u.r.name, now)
		return false
	}
	s.late = append(s.late, now)
	u.late = false
	return true
}

func (s *Settler) warnLocked(reason, repo string, now time.Time) {
	if at, ok := s.warned[reason]; ok && now.Sub(at) < warnEvery {
		return
	}
	s.warned[reason] = now
	s.opt.Log.Warn("completed runs are left unread until somebody opens them", "reason", reason, "repo", repo)
}

func (s *Settler) later(u *unsettled, d time.Duration) {
	u.due = u.p.now().Add(d)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queue = append(s.queue, u)
}

func (s *Settler) settle(ctx context.Context, u *unsettled) {
	p, r := u.p, u.r
	if !p.serves(r) || !u.claimed && !s.claim(u) || !s.allowLate(u) {
		return
	}
	spare := p.spare(r)
	if !spare {
		s.mu.Lock()
		s.warnLocked("the GitHub budget is low", r.name, p.now())
		s.mu.Unlock()
	}
	if spare && !u.known() && !s.read(ctx, u) {
		return
	}
	v := lightView(u.run, p.now())
	if spare && s.opt.Needs != nil && s.opt.Needs(u.run) {
		v = p.fullView(ctx, r, v)
	}
	if ctx.Err() == nil {
		p.tell(v, spare)
	}
}

func (s *Settler) claim(u *unsettled) bool {
	p := u.p
	open, reported := p.watched(u.r, u.run.RunRef)
	if reported || p.follower() {
		return false
	}
	if open && p.now().Sub(u.at) < s.patience {
		s.later(u, s.opened)
		return false
	}
	u.claimed = p.claim(u.run.RunRef)
	return u.claimed
}

func (s *Settler) read(ctx context.Context, u *unsettled) bool {
	u.tries++
	got, err := u.p.opt.Source.GetRun(github.WithoutDefs(ctx), u.r.name, u.run.ID, u.run.Attempt)
	switch {
	case err != nil:
		u.p.noteError(u.r, err)
	case got.Status == model.StatusCompleted:
		u.run, u.read = got, allDone(got.Jobs)
		u.p.counted(u.r, got, u.read)
	}
	if u.read || u.tries >= settleTries {
		return true
	}
	s.later(u, s.retry)
	return false
}

func (u *unsettled) known() bool { return u.read || jobsSettled(u.run) }

func allDone(jobs []model.Job) bool {
	return !slices.ContainsFunc(jobs, func(j model.Job) bool { return j.Status != model.StatusCompleted })
}

func endedAt(run model.Run) time.Time {
	if run.CompletedAt != nil {
		return *run.CompletedAt
	}
	return run.UpdatedAt
}

func lightView(run model.Run, now time.Time) model.RunView {
	v := view.Build(model.Input{Run: run, Now: now}, nil)
	v.Analysis.Engine = model.LightEngine
	return v
}

func (p *Poller) fullView(ctx context.Context, r *repoState, light model.RunView) model.RunView {
	run := light.Run
	if got, err := p.opt.Source.GetRun(ctx, r.name, run.ID, run.Attempt); err == nil && got.Status == model.StatusCompleted {
		run = got
	}
	v, err := p.v.View(ctx, run)
	if err != nil {
		return light
	}
	p.persist(kindView, viewKey(r.name, watchKey{run.ID, run.Attempt}), v)
	return v
}

func (p *Poller) notice(r *repoState, u unsettled) {
	if u.run.Status != model.StatusCompleted || u.run.Provider == localProvider || p.v == nil || !p.reports() || p.onDemand(r) || !u.claimed && p.follower() {
		return
	}
	u.p, u.r = p, r
	p.settler.add(&u)
}

func (p *Poller) counted(r *repoState, run model.Run, final bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remember(p.v.Summary(run), final, p.now().Add(activeRecount))
}

func (p *Poller) reports() bool { return p.opt.OnSettled != nil || p.opt.OnCompleted != nil }

func (p *Poller) completed(v model.RunView) {
	if p.reports() && p.claim(v.Run.RunRef) {
		p.tell(v, true)
	}
}

func (p *Poller) tell(v model.RunView, spare bool) {
	if p.opt.OnSettled != nil {
		p.opt.OnSettled(v)
	}
	if spare && p.opt.OnCompleted != nil {
		p.opt.OnCompleted(v)
	}
}

func (p *Poller) serves(r *repoState) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.repos[canonical(r.name)] == r
}

func (p *Poller) watched(r *repoState, ref model.RunRef) (open, reported bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.watchOfLocked(ref.ID, ref.Attempt)
	return w != nil, w != nil && w.completed
}

func (p *Poller) spare(r *repoState) bool {
	r.mu.Lock()
	held := r.until.After(p.now())
	r.mu.Unlock()
	pc := p.pace()
	return !held && !p.rateLow() && !pc.Paused && pc.Stretch <= spareStretch
}
