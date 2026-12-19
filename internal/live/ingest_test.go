package live

import (
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestIngestRejectsBeforeAnythingIsStored(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Source: newFakeSource()})
	ref := model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}
	one := []model.Sample{{JobID: 1}}
	if err := p.Ingest(model.RunRef{Repo: "x/other", ID: 1}, one); !errors.Is(err, ErrNotFollowed) {
		t.Fatalf("unfollowed repo: %v", err)
	}
	if err := p.Ingest(ref, one); !errors.Is(err, ErrUnknownRun) {
		t.Fatalf("unknown run: %v", err)
	}
	if err := p.Ingest(ref, make([]model.Sample, maxIngestBatch+1)); !errors.Is(err, ErrOversize) {
		t.Fatalf("oversize: %v", err)
	}
	r := p.repos[repo]
	r.mu.Lock()
	r.known[ref] = mkRun(1, model.StatusInProgress, 2)
	r.mu.Unlock()
	if err := p.Ingest(ref, []model.Sample{{JobID: 9}}); !errors.Is(err, ErrUnknownJob) {
		t.Fatalf("unknown job: %v", err)
	}
	if len(p.samples.runs) != 0 {
		t.Fatalf("rejected samples were stored: %d runs", len(p.samples.runs))
	}
	if err := p.Ingest(model.RunRef{Provider: "github", Repo: "O/R", ID: 1, Attempt: 1}, one); err != nil {
		t.Fatalf("known run, mixed case repo: %v", err)
	}
	if len(p.samples.get(model.RunRef{Repo: repo, ID: 1})[1]) != 1 {
		t.Fatal("accepted sample missing")
	}
}

func TestSampleStoreCapsJobsPerRunAndEvictsByLastTouch(t *testing.T) {
	t.Parallel()
	st := newSampleStore()
	ref := model.RunRef{Repo: repo, ID: 1}
	batch := make([]model.Sample, maxJobsPerRun+1)
	for i := range batch {
		batch[i].JobID = int64(i + 1)
	}
	if err := st.add(ref, batch); !errors.Is(err, ErrTooManyJobs) {
		t.Fatalf("add = %v", err)
	}
	if len(st.runs) != 0 {
		t.Fatal("a rejected batch left a run behind")
	}
	for i := 0; i < maxSampledRuns; i++ {
		_ = st.add(model.RunRef{Repo: repo, ID: int64(100 + i)}, []model.Sample{{JobID: 1}})
	}
	_ = st.add(model.RunRef{Repo: repo, ID: 100}, []model.Sample{{JobID: 1}})
	_ = st.add(model.RunRef{Repo: repo, ID: 999}, []model.Sample{{JobID: 1}})
	if len(st.get(model.RunRef{Repo: repo, ID: 100})) == 0 {
		t.Fatal("the run touched last was evicted")
	}
	if len(st.get(model.RunRef{Repo: repo, ID: 101})) != 0 {
		t.Fatal("the least recently touched run survived")
	}
}

func TestUnfollowClosesSubscribersAndFollowIsCaseInsensitive(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Source: newFakeSource()})
	if p.Follow("O/R") {
		t.Fatal("Follow accepted the same repository in another case")
	}
	ch, cancel := p.Subscribe(repo, 0)
	defer cancel()
	if !p.Unfollow("O/r") {
		t.Fatal("Unfollow missed the repository")
	}
	done := make(chan struct{})
	go func() {
		for range ch {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber still open after Unfollow")
	}
}
