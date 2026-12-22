package live

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/bus"
	"github.com/versatile-sh/mitoshi/internal/store"
)

const (
	kindRun    = "run"
	kindHook   = "hook"
	kindTouch  = "touch"
	kindLeader = "leader"

	storedRunsLimit = 500
	maxRevs         = 8192
	sharedTimeout   = 10 * time.Second
	sweepEvery      = time.Minute

	completionWindow = 15 * time.Minute
	maxClaims        = 8192
)

type runSig struct {
	updated    time.Time
	status     model.Status
	conclusion model.Conclusion
}

// Shared is what a pod running several replicas adds to a Poller: persisted runs, the bus and the leader check.
type Shared struct {
	runs    model.RevisionedRuns
	bus     bus.Bus
	leading func() bool
	claims  model.CompletionClaims
	pod     string

	mu      sync.Mutex
	revs    map[model.RunRef]int64
	sigs    map[model.RunRef]runSig
	pollers []*Poller
}

// NewShared returns the shared state over runs and b; leading reports whether this pod holds the poller role.
func NewShared(runs model.RevisionedRuns, b bus.Bus, leading func() bool) *Shared {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	claims, _ := runs.(model.CompletionClaims)
	return &Shared{
		claims: claims, runs: runs, bus: b, leading: leading, pod: hex.EncodeToString(raw[:]),
		revs: map[model.RunRef]int64{}, sigs: map[model.RunRef]runSig{},
	}
}

// Leading reports whether this pod polls GitHub now.
func (s *Shared) Leading() bool { return s.leading != nil && s.leading() }

// Rev is the highest persisted revision this pod has seen for ref, zero when none.
func (s *Shared) Rev(ref model.RunRef) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revs[ref]
}

func (s *Shared) remember(ref model.RunRef, rev int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.revs) >= maxRevs {
		s.revs = map[model.RunRef]int64{}
	}
	if rev > s.revs[ref] {
		s.revs[ref] = rev
	}
}

func (s *Shared) attach(p *Poller) {
	s.mu.Lock()
	s.pollers = append(s.pollers, p)
	s.mu.Unlock()
}

func (s *Shared) attached() []*Poller {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*Poller(nil), s.pollers...)
}

func (s *Shared) publish(ctx context.Context, ev bus.Event) {
	if s.bus != nil {
		_ = s.bus.Publish(ctx, nil, ev)
	}
}

func tenantOf(repo string) string {
	owner, _, _ := strings.Cut(repo, "/")
	return strings.ToLower(owner)
}

func sigOf(r model.Run) runSig {
	return runSig{updated: r.UpdatedAt, status: r.Status, conclusion: r.Conclusion}
}

// Put stores run through the guarded upsert and tells the other pods; it writes nothing when a jobless run matches the last write.
func (s *Shared) Put(ctx context.Context, run model.Run) (model.RunWrite, error) {
	s.mu.Lock()
	same := len(run.Jobs) == 0 && s.revs[run.RunRef] > 0 && s.sigs[run.RunRef] == sigOf(run)
	s.mu.Unlock()
	if same {
		return model.RunWrite{Rev: s.Rev(run.RunRef), Applied: true}, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sharedTimeout)
	defer cancel()
	w, err := s.runs.UpsertRun(ctx, run)
	if err != nil {
		return w, err
	}
	if !w.Applied {
		return w, nil
	}
	s.mu.Lock()
	if len(s.sigs) >= maxRevs {
		s.sigs = map[model.RunRef]runSig{}
	}
	s.sigs[run.RunRef] = sigOf(run)
	s.mu.Unlock()
	s.remember(run.RunRef, w.Rev)
	s.publish(ctx, bus.Event{
		Kind: kindRun, Tenant: tenantOf(run.Repo), Repo: run.Repo,
		RunID: strconv.FormatInt(run.ID, 10), ID: strconv.Itoa(run.Attempt), Rev: w.Rev,
	})
	return w, nil
}

// Load reads the stored run and its revision; attempt zero selects the latest attempt.
func (s *Shared) Load(ctx context.Context, ref model.RunRef) (model.Run, int64, bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sharedTimeout)
	defer cancel()
	run, rev, ok, err := s.runs.GetRunRev(ctx, ref)
	if err == nil && ok {
		s.remember(run.RunRef, rev)
	}
	return run, rev, ok, err
}

type sharedSource struct {
	gh     model.Source
	stored model.Source
	s      *Shared
}

// Source returns the run source of a pod: GitHub with write-through to the store on the leader, the stored runs elsewhere.
// A follower asks GitHub only for a run the store has never seen.
func (s *Shared) Source(gh, stored model.Source) model.Source {
	return sharedSource{gh: gh, stored: stored, s: s}
}

func (c sharedSource) Provider() string { return c.gh.Provider() }

func (c sharedSource) ListRuns(ctx context.Context, repo string, opt model.ListOptions) ([]model.Run, error) {
	if !c.s.Leading() {
		return c.stored.ListRuns(ctx, repo, opt)
	}
	runs, err := c.gh.ListRuns(ctx, repo, opt)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		_, _ = c.s.Put(ctx, r)
	}
	return runs, nil
}

func (c sharedSource) GetRun(ctx context.Context, repo string, id int64, attempt int) (model.Run, error) {
	if !c.s.Leading() {
		run, err := c.stored.GetRun(ctx, repo, id, attempt)
		if !errors.Is(err, store.ErrRunNotStored) {
			return run, err
		}
	}
	run, err := c.gh.GetRun(ctx, repo, id, attempt)
	if err != nil {
		return run, err
	}
	_, _ = c.s.Put(ctx, run)
	return run, nil
}

func (c sharedSource) History(ctx context.Context, run model.Run, n int) ([]model.Run, error) {
	if c.s.Leading() {
		return c.gh.History(ctx, run, n)
	}
	return c.stored.History(ctx, run, n)
}

// Elected announces that this pod became the poller: every pod re-reads its watched runs.
func (s *Shared) Elected(ctx context.Context) {
	s.publish(ctx, bus.Event{Kind: kindLeader, ID: s.pod})
	s.resync(ctx)
	go s.sweepCompleted(ctx)
}

func (s *Shared) sweepCompleted(ctx context.Context) {
	for _, p := range s.attached() {
		p.sweepCompleted(ctx, completionWindow)
	}
}

func (s *Shared) resync(ctx context.Context) {
	for _, p := range s.attached() {
		p.resync(ctx)
	}
}

// Run delivers bus events to the attached pollers and drops idle watches until ctx ends; it is the follower side of every pod.
func (s *Shared) Run(ctx context.Context) error {
	if s.bus == nil {
		<-ctx.Done()
		return nil
	}
	ch := s.bus.Subscribe(ctx, kindRun, kindHook, kindTouch, kindLeader)
	s.resync(ctx)
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			for _, p := range s.attached() {
				p.sweep()
			}
		case ev, ok := <-ch:
			if !ok {
				return nil
			}
			s.handle(ctx, drain(ev, ch))
		}
	}
}

func drain(first bus.Event, ch <-chan bus.Event) []bus.Event {
	batch := []bus.Event{first}
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return batch
			}
			batch = append(batch, ev)
		default:
			return batch
		}
	}
}

func (s *Shared) handle(ctx context.Context, batch []bus.Event) {
	resync := false
	runs := map[[3]string]bus.Event{}
	var order [][3]string
	for _, ev := range batch {
		switch {
		case ev.Resync, ev.Kind == kindLeader && ev.ID != s.pod:
			resync = true
		case ev.Kind == kindRun:
			k := [3]string{strings.ToLower(ev.Repo), ev.RunID, ev.ID}
			if _, seen := runs[k]; !seen {
				order = append(order, k)
			}
			if ev.Rev >= runs[k].Rev {
				runs[k] = ev
			}
		case ev.Kind == kindHook, ev.Kind == kindTouch:
			for _, p := range s.attached() {
				p.onLeaderHint(ev)
			}
		}
	}
	if resync {
		s.resync(ctx)
		return
	}
	for _, k := range order {
		for _, p := range s.attached() {
			p.onRun(ctx, runs[k])
		}
	}
}
