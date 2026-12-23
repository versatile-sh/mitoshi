package live

import (
	"context"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/store"
)

func TestHeldAnswersFromMemoryAndFromTheStoreAndNeverReads(t *testing.T) {
	fake := newEtagFake()
	defer fake.Close()
	dir := t.TempDir()
	open := func(use func(p *Poller)) {
		st, err := store.Open("file:" + dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = st.Close() }()
		p := New(Options{Repos: []string{repo}, Source: github.NewSource(github.NewClient("tok", fake.URL)), Cache: st.(model.Cache)})
		p.v = fakeViewer{}
		use(p)
	}
	open(func(p *Poller) {
		if _, ok := p.Held(repo, 7, 1); ok {
			t.Error("a run that nobody opened is held")
		}
		if got := fake.billed.Load(); got != 0 {
			t.Errorf("asking for a held run sent %d requests", got)
		}
		if _, err := p.View(context.Background(), repo, 7, 1); err != nil {
			t.Fatal(err)
		}
		if v, ok := p.Held(repo, 7, 1); !ok || v.Run.ID != 7 {
			t.Errorf("held after the view = %+v, %v", v.Run.RunRef, ok)
		}
	})
	billed := fake.billed.Load()
	open(func(p *Poller) {
		v, ok := p.Held(repo, 7, 1)
		if !ok || v.Run.ID != 7 || v.Run.Status != model.StatusCompleted {
			t.Errorf("held after a restart = %+v, %v", v.Run.RunRef, ok)
		}
		if _, ok := p.Held(repo, 7, 0); ok {
			t.Error("an attempt that is not named must not be held: the latest one may be another")
		}
		if _, ok := p.Held("o/unknown", 7, 1); ok {
			t.Error("a repository that is not followed holds nothing")
		}
		if w := p.repo(repo).watches; len(w) != 0 {
			t.Errorf("asking for a held run watches it: %d watches", len(w))
		}
	})
	if got := fake.billed.Load(); got != billed {
		t.Errorf("a held run sent %d requests after a restart", got-billed)
	}
}

func TestKnownAlsoAnswersForARunThatIsNotOverAndForItsNewestAttempt(t *testing.T) {
	fake := newEtagFake()
	defer fake.Close()
	st, err := store.Open("file:" + t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	p := New(Options{Repos: []string{repo}, Source: github.NewSource(github.NewClient("tok", fake.URL)), Cache: st.(model.Cache)})
	p.v = fakeViewer{}
	keep := func(attempt int, status model.Status, end model.Conclusion) {
		v := model.RunView{Run: model.Run{RunRef: model.RunRef{Repo: repo, ID: 9, Attempt: attempt}, Status: status, Conclusion: end}}
		p.persist(kindView, viewKey(repo, watchKey{9, attempt}), storedView{RunView: v})
		p.persist(kindLatest, latestKey(repo, 9), attempt)
	}
	if _, ok := p.Known(repo, 9, 0); ok {
		t.Error("a run that nobody opened is known")
	}
	keep(1, model.StatusCompleted, model.ConclusionFailure)
	keep(2, model.StatusInProgress, "")
	for attempt, want := range map[int]int{0: 2, 1: 1, 2: 2} {
		if v, ok := p.Known(repo, 9, attempt); !ok || v.Run.Attempt != want {
			t.Errorf("attempt %d is %+v, %v", attempt, v.Run.RunRef, ok)
		}
	}
	for _, c := range []struct {
		repo    string
		id      int64
		attempt int
	}{{repo, 9, 3}, {repo, 9, -1}, {repo, 8, 0}, {"o/unknown", 9, 1}} {
		if v, ok := p.Known(c.repo, c.id, c.attempt); ok {
			t.Errorf("%+v is %+v", c, v.Run.RunRef)
		}
	}
	if w := p.repo(repo).watches; len(w) != 0 || fake.billed.Load() != 0 {
		t.Errorf("asking for a known run left %d watches and sent %d requests", len(w), fake.billed.Load())
	}
}
