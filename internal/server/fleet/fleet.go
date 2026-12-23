package fleet

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/live"
	"github.com/versatile-sh/mitoshi/internal/local"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/intake"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

// MaxFollowed caps how many repositories one process follows.
const MaxFollowed = 200

// PollerHub is a Hub that also polls its own repository.
type PollerHub interface {
	core.Hub
	Run(ctx context.Context) error
}

// Fleet routes each repository to the poller that follows it and starts pollers as repositories are added.
type Fleet struct {
	base core.Hub
	mk   func(repo string) PollerHub

	mu      sync.Mutex
	known   map[string]struct{}
	extra   map[string]PollerHub
	started map[string]context.CancelFunc
	ctx     context.Context
	wg      sync.WaitGroup

	perHour    int
	fast, slow time.Duration
}

// New builds a Fleet over base, with baseRepos already followed and mk creating a poller per added repository.
func New(base core.Hub, baseRepos []string, mk func(repo string) PollerHub) *Fleet {
	f := &Fleet{
		base: base, mk: mk,
		known:   map[string]struct{}{},
		extra:   map[string]PollerHub{},
		started: map[string]context.CancelFunc{},
	}
	for _, r := range baseRepos {
		f.known[r] = struct{}{}
	}
	return f
}

// Add starts following repo; it reports false when it is already followed or the cap is reached.
func (f *Fleet) Add(repo string) bool {
	repo = local.NormalizeRepo(repo)
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.known[repo]; ok || len(f.extra) >= MaxFollowed {
		return false
	}
	f.known[repo] = struct{}{}
	f.extra[repo] = f.mk(repo)
	f.startLocked(repo)
	f.applyLocked()
	return true
}

// Remove stops and forgets a followed local repo, freeing its slot; it reports whether the repo was followed here.
func (f *Fleet) Remove(repo string) bool {
	repo = local.NormalizeRepo(repo)
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.extra[repo]; !ok {
		return false
	}
	if cancel, ok := f.started[repo]; ok {
		cancel()
		delete(f.started, repo)
	}
	delete(f.extra, repo)
	delete(f.known, repo)
	f.applyLocked()
	return true
}

func (f *Fleet) startLocked(repo string) {
	if f.ctx == nil {
		return
	}
	if _, ok := f.started[repo]; ok {
		return
	}
	h := f.extra[repo]
	ctx, cancel := context.WithCancel(f.ctx)
	f.started[repo] = cancel
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		_ = h.Run(ctx)
	}()
}

func (f *Fleet) Run(ctx context.Context) {
	f.mu.Lock()
	f.ctx = ctx
	for repo := range f.extra {
		f.startLocked(repo)
	}
	f.mu.Unlock()
	<-ctx.Done()
	f.wg.Wait()
	f.mu.Lock()
	f.ctx = nil
	clear(f.started)
	f.mu.Unlock()
}

// SetIntervals changes the base poll intervals of every followed repository; zero keeps the current value.
func (f *Fleet) SetIntervals(fast, slow time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if fast > 0 {
		f.fast = fast
	}
	if slow > 0 {
		f.slow = slow
	}
	f.applyLocked()
}

// SetTuning replaces the slow limits of every followed repository; one that is added later has the ones it is made with.
func (f *Fleet) SetTuning(t live.Tuning) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, h := range f.extra {
		if p, ok := h.(interface{ SetTuning(live.Tuning) }); ok {
			p.SetTuning(t)
		}
	}
}

// SetBudget sets the REST requests per hour the remote repositories may spend.
func (f *Fleet) SetBudget(perHour int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.perHour = perHour
	f.applyLocked()
}

func (f *Fleet) applyLocked() {
	if f.fast <= 0 && f.slow <= 0 {
		return
	}
	remote := 0
	for repo := range f.extra {
		if !sources.IsLocalRepo(repo) {
			remote++
		}
	}
	rfast, rslow := BudgetIntervals(remote, f.perHour, f.fast, f.slow)
	for repo, h := range f.extra {
		si, ok := h.(interface {
			SetIntervals(fast, slow time.Duration)
		})
		if !ok {
			continue
		}
		if sources.IsLocalRepo(repo) {
			si.SetIntervals(f.fast, f.slow)
		} else {
			si.SetIntervals(rfast, rslow)
		}
	}
}

func (f *Fleet) Repos() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.extra))
	for r := range f.extra {
		out = append(out, r)
	}
	sort.Strings(out)
	return out
}

func (f *Fleet) hubFor(repo string) core.Hub {
	f.mu.Lock()
	defer f.mu.Unlock()
	if h, ok := f.extra[local.NormalizeRepo(repo)]; ok {
		return h
	}
	return f.base
}

func (f *Fleet) Runs(repo string) []model.RunSummary { return f.hubFor(repo).Runs(repo) }

func (f *Fleet) View(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	return f.hubFor(repo).View(ctx, repo, id, attempt)
}

// List forwards the runs of repo for the answer under ctx, which the poller that follows it may look at again behind the answer.
func (f *Fleet) List(ctx context.Context, repo string) []model.RunSummary {
	h := f.hubFor(repo)
	if l, ok := h.(core.Lister); ok {
		return l.List(ctx, repo)
	}
	return h.Runs(repo)
}

// AwaitRuns lets every poller that follows some of repos wait for the first listing of these, all beside each other.
func (f *Fleet) AwaitRuns(ctx context.Context, repos []string) {
	by := map[core.FirstReader][]string{}
	for _, repo := range repos {
		if h, ok := f.hubFor(repo).(core.FirstReader); ok {
			by[h] = append(by[h], repo)
		}
	}
	var all sync.WaitGroup
	for h, some := range by {
		all.Go(func() { h.AwaitRuns(ctx, some) })
	}
	all.Wait()
}

// Unread forwards why the runs of repo are not known yet, and when to ask again; it is empty when the poller that follows it does not say.
func (f *Fleet) Unread(repo string) (why string, again time.Time) {
	if h, ok := f.hubFor(repo).(core.FirstReader); ok {
		return h.Unread(repo)
	}
	return "", time.Time{}
}

// Lend forwards the runs that the poller of repo holds for the answer under ctx, without a copy where that hub lends them.
func (f *Fleet) Lend(ctx context.Context, repo string) (rows []model.RunSummary, full bool) {
	if l, ok := f.hubFor(repo).(core.Lender); ok {
		return l.Lend(ctx, repo)
	}
	return f.List(ctx, repo), false
}

// Covers forwards whether the list of repo holds every run created since that time, false when the poller that follows it does not say.
func (f *Fleet) Covers(repo string, since time.Time) bool {
	h, ok := f.hubFor(repo).(core.Coverer)
	return ok && h.Covers(repo, since)
}

// RefreshRun asks the poller that follows repo to read one run again for a person, and reports ErrUnsupported when that hub cannot.
func (f *Fleet) RefreshRun(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	if h, ok := f.hubFor(repo).(core.RunRefresher); ok {
		return h.RefreshRun(ctx, repo, id, attempt)
	}
	return model.RunView{}, errors.ErrUnsupported
}

// NextLook forwards in how long a page that shows one run should ask for it again, zero when the poller that follows repo does not say.
func (f *Fleet) NextLook(repo string, id int64, attempt int) time.Duration {
	if h, ok := f.hubFor(repo).(core.Pacer); ok {
		return h.NextLook(repo, id, attempt)
	}
	return 0
}

// LookAtPull forwards the look of a page at one pull request to the poller that follows repo, and asks at once when that hub has no pace.
func (f *Fleet) LookAtPull(ctx context.Context, repo string, number int, ask func(ctx context.Context) (model.PRLook, error)) (time.Duration, error) {
	if h, ok := f.hubFor(repo).(core.PullWatcher); ok {
		return h.LookAtPull(ctx, repo, number, ask)
	}
	_, err := ask(ctx)
	return 0, err
}

// GoesOn reports whether a listed run of repo goes on.
func (f *Fleet) GoesOn(repo string) bool {
	h, ok := f.hubFor(repo).(core.ListWatcher)
	return ok && h.GoesOn(repo)
}

// LookAtList forwards the look of a page at the runs of repo, one of shown lists, to the poller that follows it.
func (f *Fleet) LookAtList(repo string, shown int) time.Duration {
	if h, ok := f.hubFor(repo).(core.ListWatcher); ok {
		return h.LookAtList(repo, shown)
	}
	return 0
}

// Sync forwards the freshness of the stored runs of repo from the poller that follows it.
func (f *Fleet) Sync(repo string) (model.RepoSync, bool) {
	if h, ok := f.hubFor(repo).(interface {
		Sync(repo string) (model.RepoSync, bool)
	}); ok {
		return h.Sync(repo)
	}
	return model.RepoSync{}, false
}

// SyncFor forwards the freshness of the stored runs of repo for the answer under ctx, whose reader is told when they were looked at again.
func (f *Fleet) SyncFor(ctx context.Context, repo string) (model.RepoSync, bool) {
	if h, ok := f.hubFor(repo).(interface {
		SyncFor(ctx context.Context, repo string) (model.RepoSync, bool)
	}); ok {
		return h.SyncFor(ctx, repo)
	}
	return f.Sync(repo)
}

// Refresh syncs repo once from the poller that follows it and returns its freshness.
func (f *Fleet) Refresh(ctx context.Context, repo string) (model.RepoSync, bool) {
	if h, ok := f.hubFor(repo).(interface {
		Refresh(ctx context.Context, repo string) (model.RepoSync, bool)
	}); ok {
		return h.Refresh(ctx, repo)
	}
	return model.RepoSync{}, false
}

// RunJobs forwards the light run read to the poller that follows repo, and reports ErrUnsupported when that hub has none.
func (f *Fleet) RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	if h, ok := f.hubFor(repo).(interface {
		RunJobs(ctx context.Context, repo string, id int64, attempt int) (model.Run, error)
	}); ok {
		return h.RunJobs(ctx, repo, id, attempt)
	}
	return model.Run{}, errors.ErrUnsupported
}

// Held forwards the already built view of one finished run from the poller that follows repo; it never reads GitHub.
func (f *Fleet) Held(repo string, id int64, attempt int) (model.RunView, bool) {
	if h, ok := f.hubFor(repo).(interface {
		Held(repo string, id int64, attempt int) (model.RunView, bool)
	}); ok {
		return h.Held(repo, id, attempt)
	}
	return model.RunView{}, false
}

// Known forwards the last view of one run, finished or not, from the poller that follows repo; it never reads GitHub.
func (f *Fleet) Known(repo string, id int64, attempt int) (model.RunView, bool) {
	if h, ok := f.hubFor(repo).(interface {
		Known(repo string, id int64, attempt int) (model.RunView, bool)
	}); ok {
		return h.Known(repo, id, attempt)
	}
	return model.RunView{}, false
}

func (f *Fleet) Subscribe(repo string, id int64) (<-chan model.Event, func()) {
	return f.hubFor(repo).Subscribe(repo, id)
}

func (f *Fleet) Ingest(ref model.RunRef, samples []model.Sample) error {
	return f.hubFor(ref.Repo).Ingest(ref, samples)
}

func (f *Fleet) IngestTests(ref model.RunRef, b model.TestBatch) error {
	if h, ok := f.hubFor(ref.Repo).(core.TestHub); ok {
		return h.IngestTests(ref, b)
	}
	return live.ErrNotFollowed
}

func (f *Fleet) RunTests(ref model.RunRef) []model.JobTests {
	if h, ok := f.hubFor(ref.Repo).(core.TestHub); ok {
		return h.RunTests(ref)
	}
	return nil
}

func (f *Fleet) Touch(repo string, id int64) { f.hubFor(repo).Touch(repo, id) }

func (f *Fleet) ApplyHook(h github.Hook) {
	if a, ok := f.hubFor(h.Repo).(intake.HookApplier); ok {
		a.ApplyHook(h)
	}
}

type hinter interface{ Hint(repo string) }

// Hint forwards that runs of repo may have started, as an event about a pull request tells.
func (f *Fleet) Hint(repo string) {
	if h, ok := f.hubFor(repo).(hinter); ok {
		h.Hint(repo)
	}
}

type commitKnower interface {
	CommitRuns(ctx context.Context, repo, sha string) []model.Run
}

// CommitRuns returns what the poller that follows repo knows of the runs of one commit, without asking GitHub.
func (f *Fleet) CommitRuns(ctx context.Context, repo, sha string) []model.Run {
	if h, ok := f.hubFor(repo).(commitKnower); ok {
		return h.CommitRuns(ctx, repo, sha)
	}
	return nil
}

type pushNoter interface {
	NotePush(repo string, at time.Time)
}

// NotePush forwards the last push time GitHub reported for repo to the poller that follows it.
func (f *Fleet) NotePush(repo string, at time.Time) {
	if n, ok := f.hubFor(repo).(pushNoter); ok {
		n.NotePush(repo, at)
	}
}

type sourcer interface {
	Sources() []live.SourceInfo
}

func (f *Fleet) Sources() []live.SourceInfo {
	var out []live.SourceInfo
	if s, ok := f.base.(sourcer); ok {
		out = append(out, s.Sources()...)
	}
	f.mu.Lock()
	extra := make([]PollerHub, 0, len(f.extra))
	for _, h := range f.extra {
		extra = append(extra, h)
	}
	f.mu.Unlock()
	for _, h := range extra {
		if s, ok := h.(sourcer); ok {
			out = append(out, s.Sources()...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Repo < out[j].Repo })
	return out
}

// Follow adds every repository list returns now and then every interval until ctx ends.
func Follow(ctx context.Context, every time.Duration, list func(context.Context) ([]string, error), add func(string) bool, log *slog.Logger) {
	pass := func() {
		repos, err := list(ctx)
		if err != nil {
			log.Warn("repository discovery failed", "err", err.Error())
		}
		for _, r := range repos {
			add(r)
		}
	}
	pass()
	go func() {
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pass()
			}
		}
	}()
}
