package follow

import (
	"cmp"
	"context"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	looksAtOnce  = 4
	lookPatience = 20 * time.Second
	sharedReload = 15 * time.Second
	aloneReload  = 10 * time.Minute
	saveGap      = time.Minute
	saveGapAlone = time.Hour
	justRead     = time.Minute
)

// Config are the collaborators of a Service. Store and Look are required, without Send nobody is told outside the page, and Shared says that other processes use the store too.
// Look answers with what was read less than fresh ago, or asks GitHub; with model.AnyAge it never asks.
type Config struct {
	Store  model.FollowStore
	Look   func(ctx context.Context, repo string, id int64, held model.Glimpse, fresh time.Duration) (model.Glimpse, error)
	Send   func(ctx context.Context, sink string, m Message) error
	Budget func() Budget
	Shared bool
	Zone   *time.Location
	Log    *slog.Logger
	Now    func() time.Time
}

// Service follows runs for people: one look serves everybody who follows the same run.
type Service struct {
	cfg  Config
	wake chan struct{}

	edit sync.Mutex

	mu    sync.Mutex
	live  bool
	looks int
	runs  map[string]*tracked
	subs  map[*Sub]struct{}
}

// New returns a Service that answers and changes what people follow; the runs are looked at while Run goes on.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	cfg.Zone = cmp.Or(cfg.Zone, time.Local)
	return &Service{cfg: cfg, wake: make(chan struct{}, 1), runs: map[string]*tracked{}, subs: map[*Sub]struct{}{}}
}

func keyOf(repo string, id int64) string {
	return strings.ToLower(repo) + "#" + strconv.FormatInt(id, 10)
}

func (s *Service) budget() Budget {
	if s.cfg.Budget == nil {
		return Budget{}
	}
	return s.cfg.Budget()
}

func (s *Service) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Follows lists what person follows, the newest first, each with the last that was seen of it.
func (s *Service) Follows(ctx context.Context, person string) ([]model.Follow, error) {
	rows, err := s.cfg.Store.Follows(ctx, person)
	if err != nil {
		return nil, err
	}
	now := s.cfg.Now()
	s.mu.Lock()
	for i := range rows {
		if t := s.runs[keyOf(rows[i].Repo, rows[i].ID)]; t != nil && !t.unread {
			rows[i].State = t.state
		}
	}
	s.mu.Unlock()
	rows = slices.DeleteFunc(rows, func(r model.Follow) bool { return outlived(r.State, now) })
	slices.SortStableFunc(rows, func(a, b model.Follow) int { return b.FollowedAt.Compare(a.FollowedAt) })
	return rows, nil
}

// Follow makes person follow a run, or changes the sinks that hear how it ends, and returns the row.
// ErrFull says that no more fit; any other error is that of the look at a run nothing is known of.
func (s *Service) Follow(ctx context.Context, person, repo string, id int64, sinks []string) (model.Follow, error) {
	got, err := s.meet(ctx, repo, id)
	if err != nil {
		return model.Follow{}, err
	}
	s.edit.Lock()
	defer s.edit.Unlock()
	rows, err := s.cfg.Store.Follows(ctx, person)
	if err != nil {
		return model.Follow{}, err
	}
	now := s.cfg.Now()
	row := model.Follow{Person: person, Repo: cmp.Or(got.Run.Repo, repo), ID: id, FollowedAt: now}
	if i := slices.IndexFunc(rows, func(r model.Follow) bool { return r.Is(repo, id) }); i >= 0 {
		row.FollowedAt, row.State, row.Tell = rows[i].FollowedAt, rows[i].State, rows[i].Tell
	} else if err := s.makeRoom(ctx, rows); err != nil {
		return model.Follow{}, err
	}
	s.mu.Lock()
	t, live := s.runs[keyOf(repo, id)], s.live
	if t == nil {
		t = newTracked(row, now)
	}
	was := t.state
	again := t.take(got, now)
	s.planLocked(t, got, nil, s.budget())
	row.State = t.state
	changed := len(t.rows) > 0 && !sameLook(was, t.state)
	s.mu.Unlock()
	if live && changed {
		if err := s.cfg.Store.SetFollowState(ctx, repo, id, row.State, again); err != nil {
			return model.Follow{}, err
		}
	}
	row.Choose(sinks)
	if row, err = s.cfg.Store.PutFollow(ctx, row); err != nil {
		return model.Follow{}, err
	}
	s.mu.Lock()
	row.State = t.state
	if t.rows[person] = row; live {
		s.runs[keyOf(repo, id)] = t
	}
	s.changedLocked(t)
	s.mu.Unlock()
	s.nudge()
	return row, nil
}

type usedUpError struct{ until time.Time }

func (usedUpError) Error() string { return "follow: the requests to GitHub are used up" }

func (e usedUpError) RateLimitReset() time.Time { return e.until }

func (s *Service) meet(ctx context.Context, repo string, id int64) (model.Glimpse, error) {
	var held model.Glimpse
	s.mu.Lock()
	if t := s.runs[keyOf(repo, id)]; t != nil {
		held = t.held
	}
	s.mu.Unlock()
	fresh, until := justRead, s.budget().Until
	if until.After(s.cfg.Now()) {
		fresh = model.AnyAge
	}
	got, err := s.cfg.Look(ctx, repo, id, held, fresh)
	if err != nil && !gone(err) {
		if known, kerr := s.cfg.Look(ctx, repo, id, held, model.AnyAge); kerr == nil && known.Run.ID != 0 {
			return known, nil
		}
	}
	if err == nil && got.Run.ID == 0 {
		err = usedUpError{until}
	}
	return got, err
}

func (s *Service) makeRoom(ctx context.Context, rows []model.Follow) error {
	if len(rows) < Limit {
		return nil
	}
	over := slices.DeleteFunc(slices.Clone(rows), func(r model.Follow) bool { return !r.State.Over() })
	if len(over) == 0 {
		return ErrFull
	}
	first := slices.MinFunc(over, func(a, b model.Follow) int { return a.State.SeenEndAt.Compare(b.State.SeenEndAt) })
	return s.drop(ctx, first.Person, first.Repo, first.ID)
}

// Unfollow makes person follow a run no longer; it is no error when they did not.
func (s *Service) Unfollow(ctx context.Context, person, repo string, id int64) error {
	s.edit.Lock()
	defer s.edit.Unlock()
	return s.drop(ctx, person, repo, id)
}

func (s *Service) drop(ctx context.Context, person, repo string, id int64) error {
	if err := s.cfg.Store.DropFollow(ctx, person, repo, id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.runs[keyOf(repo, id)]; t != nil {
		if delete(t.rows, person); len(t.rows) == 0 {
			delete(s.runs, keyOf(repo, id))
		}
	}
	s.changedForLocked(person)
	return nil
}

// Run looks at the followed runs and tells how they ended until ctx ends, then waits for the messages on their way. Of the processes that read a
// repository from one store, one should run it. A nil Service has nothing to do.
func (s *Service) Run(ctx context.Context) {
	if s == nil {
		return
	}
	defer s.rest()
	var visits sync.WaitGroup
	defer visits.Wait()
	reload := s.cfg.Now()
	for ctx.Err() == nil {
		if now := s.cfg.Now(); !now.Before(reload) {
			reload = now.Add(s.load(ctx))
		}
		t, wait := s.due()
		if t != nil {
			visits.Go(func() { s.visit(ctx, t) })
			continue
		}
		timer := time.NewTimer(min(wait, reload.Sub(s.cfg.Now())))
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

func (s *Service) rest() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live, s.runs = false, map[string]*tracked{}
}

func (s *Service) load(ctx context.Context) time.Duration {
	s.edit.Lock()
	defer s.edit.Unlock()
	rows, err := s.cfg.Store.AllFollows(ctx)
	if err != nil {
		s.cfg.Log.WarnContext(ctx, "followed runs could not be read", "err", err.Error())
		return sharedReload
	}
	now := s.cfg.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.live = true
	for _, t := range s.runs {
		clear(t.rows)
	}
	for _, row := range rows {
		key := keyOf(row.Repo, row.ID)
		t := s.runs[key]
		if t == nil {
			t = newTracked(row, now)
			s.runs[key] = t
		}
		t.rows[row.Person] = row
		if t.unread && row.State.CheckedAt.After(t.state.CheckedAt) {
			t.state = row.State
		}
		if len(row.Tell) > 0 && t.state.Over() && t.next.After(now) && t.sendAt.IsZero() {
			t.next = now
		}
	}
	maps.DeleteFunc(s.runs, func(_ string, t *tracked) bool { return len(t.rows) == 0 })
	if s.cfg.Shared {
		return sharedReload
	}
	return aloneReload
}

func (s *Service) due() (*tracked, time.Duration) {
	now := s.cfg.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	var first *tracked
	for _, t := range s.runs {
		if !t.busy && (first == nil || t.next.Before(first.next)) {
			first = t
		}
	}
	switch {
	case first == nil || s.looks >= looksAtOnce:
		return nil, Keep
	case first.next.After(now):
		return nil, first.next.Sub(now)
	}
	first.busy = true
	s.looks++
	return first, 0
}

func (s *Service) visit(ctx context.Context, t *tracked) {
	defer func() {
		s.mu.Lock()
		t.busy = false
		s.looks--
		s.mu.Unlock()
		s.nudge()
	}()
	b, now := s.budget(), s.cfg.Now()
	s.mu.Lock()
	held, fresh := t.held, gapOf(t.state, b, now)
	if t.blocked(b, now) {
		fresh = model.AnyAge
	}
	s.mu.Unlock()
	look, cancel := context.WithTimeout(ctx, lookPatience)
	got, err := s.cfg.Look(look, t.repo, t.id, held, fresh)
	cancel()
	if ctx.Err() != nil {
		return
	}
	s.learn(ctx, t, got, err, b)
	s.tell(ctx, t)
}

func (s *Service) learn(ctx context.Context, t *tracked, got model.Glimpse, err error, b Budget) {
	s.edit.Lock()
	defer s.edit.Unlock()
	now := s.cfg.Now()
	s.mu.Lock()
	was, again := t.state, false
	if err == nil {
		again = t.take(got, now)
	}
	s.planLocked(t, got, err, b)
	st, changed := t.state, !sameLook(was, t.state)
	gap := saveGapAlone
	if s.cfg.Shared {
		gap = saveGap
	}
	save, over := !t.unread && (changed || now.Sub(t.saved) >= gap), outlived(st, now) || t.lost(now)
	people := slices.Collect(maps.Keys(t.rows))
	s.mu.Unlock()
	if over {
		for _, person := range people {
			if err := s.drop(ctx, person, t.repo, t.id); err != nil {
				s.cfg.Log.WarnContext(ctx, "a run that is over could not be let go", "repo", t.repo, "run", t.id, "err", err.Error())
			}
		}
		return
	}
	if save {
		if err := s.cfg.Store.SetFollowState(ctx, t.repo, t.id, st, again); err != nil {
			s.cfg.Log.WarnContext(ctx, "a followed run could not be kept", "repo", t.repo, "run", t.id, "err", err.Error())
			now = time.Time{}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if save {
		t.saved = now
	}
	if changed {
		s.changedLocked(t)
	}
}
