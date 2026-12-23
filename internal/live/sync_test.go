package live

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestSyncSaysSyncingUntilTheFirstListingAndKeepsStoredRows(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setList(mkRun(1, model.StatusCompleted, 1))
	p := New(Options{Repos: []string{repo}, Source: src, Fast: time.Millisecond, Slow: time.Millisecond})
	p.v = fakeViewer{}
	got, ok := p.Sync(repo)
	if !ok || !got.Syncing || got.SyncedAt != nil || got.Stored != 0 {
		t.Fatalf("before the first listing = %+v ok=%v", got, ok)
	}
	if _, ok := p.Sync("o/unknown"); ok {
		t.Fatal("an unfollowed repository reported a sync state")
	}
	startPoller(t, p)
	waitCond(t, func() bool { s, _ := p.Sync(repo); return !s.Syncing })
	got, _ = p.Sync(repo)
	if got.SyncedAt == nil || got.Stored != 1 {
		t.Fatalf("after the first listing = %+v", got)
	}
}

func TestARepositoryIsBeingReadUntilItsRunsAreThere(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Source: newFakeSource()})
	r := p.repo(repo)
	p.listOK(r)
	if got, _ := p.Sync(repo); !got.Syncing || got.SyncedAt == nil {
		t.Fatalf("between the answer of GitHub and its rows = %+v, want one that is still read", got)
	}
	p.storeRows(r, nil)
	if got, _ := p.Sync(repo); got.Syncing {
		t.Fatalf("a repository without runs = %+v, want one that was read", got)
	}
}

func TestColdStartsNeverFanOutMoreThanTheGate(t *testing.T) {
	t.Parallel()
	p := New(Options{Source: newFakeSource()})
	var held []func()
	for i := 0; i < coldStarts; i++ {
		r := newRepoState("o/r"+string(rune('a'+i)), time.Now())
		held = append(held, p.coldSlot(context.Background(), r))
	}
	extra := newRepoState("o/extra", time.Now())
	got := make(chan struct{})
	go func() {
		p.coldSlot(context.Background(), extra)()
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("a fifth cold repository started before a slot was free")
	case <-time.After(3 * coldPatience / 2):
	}
	held[0]()
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("a freed slot did not admit the waiting repository")
	}
	for _, release := range held[1:] {
		release()
	}
}

func TestColdGateLetsAWatchedRepositoryThrough(t *testing.T) {
	t.Parallel()
	p := New(Options{Source: newFakeSource()})
	for i := 0; i < coldStarts; i++ {
		_ = p.coldSlot(context.Background(), newRepoState("o/r"+string(rune('a'+i)), time.Now()))
	}
	watched := newRepoState("o/watched", time.Now())
	watched.subs[newSub("o/watched", 0)] = struct{}{}
	done := make(chan struct{})
	go func() {
		p.coldSlot(context.Background(), watched)()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a repository somebody watches waited behind the cold gate")
	}
}

func TestStoredRepositoriesSkipTheColdGate(t *testing.T) {
	t.Parallel()
	p := New(Options{Source: newFakeSource()})
	for i := 0; i < coldStarts; i++ {
		_ = p.coldSlot(context.Background(), newRepoState("o/r"+string(rune('a'+i)), time.Now()))
	}
	warm := newRepoState("o/warm", time.Now())
	warm.hasRuns = true
	done := make(chan struct{})
	go func() {
		p.coldSlot(context.Background(), warm)()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("a repository with stored runs waited behind the cold gate")
	}
}

func TestRunJobsReadsOneRunWithoutWatchingIt(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.setRun(mkRun(5, model.StatusCompleted, 2))
	p := New(Options{Repos: []string{repo}, Source: src})
	p.v = fakeViewer{}
	run, err := p.RunJobs(context.Background(), repo, 5, 1)
	if err != nil || len(run.Jobs) != 2 {
		t.Fatalf("run = %+v err = %v", run, err)
	}
	r := p.repo(repo)
	r.mu.Lock()
	watches := len(r.watches)
	r.mu.Unlock()
	if watches != 0 {
		t.Fatalf("RunJobs left %d watches behind", watches)
	}
	if _, err := p.RunJobs(context.Background(), "o/other", 5, 1); err == nil {
		t.Fatal("an unfollowed repository was read")
	}
}

func TestRunJobsServesAStoredSettledViewWithoutTheSource(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	cache := &memCache{m: map[string]model.CacheEntry{}}
	p := New(Options{Repos: []string{repo}, Source: src, Cache: cache})
	p.v = fakeViewer{}
	done := mkRun(9, model.StatusCompleted, 3)
	p.persist(kindView, viewKey(repo, watchKey{id: 9, attempt: 1}), model.RunView{Run: done})
	run, err := p.RunJobs(context.Background(), repo, 9, 1)
	if err != nil || len(run.Jobs) != 3 {
		t.Fatalf("run = %+v err = %v", run, err)
	}
	if src.getN.Load() != 0 {
		t.Fatalf("source read %d times for a stored settled run", src.getN.Load())
	}
}
