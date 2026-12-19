package live

import (
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func tr(seq int64, name, outcome string) model.TestResult {
	return model.TestResult{Seq: seq, Pkg: "p", Name: name, Outcome: outcome, DurationS: 1}
}

func knownRun(t *testing.T) (*Poller, model.RunRef) {
	t.Helper()
	p := New(Options{Repos: []string{repo}, Source: newFakeSource()})
	ref := model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}
	r := p.repos[repo]
	r.mu.Lock()
	r.known[ref] = mkRun(1, model.StatusInProgress, 2)
	r.mu.Unlock()
	return p, ref
}

func TestIngestTestsRejectsBeforeAnythingIsKept(t *testing.T) {
	t.Parallel()
	p := New(Options{Repos: []string{repo}, Source: newFakeSource()})
	ref := model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}
	b := model.TestBatch{JobID: 1, Seq: 1}
	if err := p.IngestTests(model.RunRef{Repo: "x/other", ID: 1}, b); !errors.Is(err, ErrNotFollowed) {
		t.Fatalf("unfollowed: %v", err)
	}
	if err := p.IngestTests(ref, b); !errors.Is(err, ErrUnknownRun) {
		t.Fatalf("unknown run: %v", err)
	}
	if err := p.IngestTests(ref, model.TestBatch{Finished: make([]model.TestResult, model.MaxBatchResults+1)}); !errors.Is(err, ErrOversize) {
		t.Fatalf("oversize: %v", err)
	}
	p, ref = knownRun(t)
	if err := p.IngestTests(ref, model.TestBatch{JobID: 9, Seq: 1}); !errors.Is(err, ErrUnknownJob) {
		t.Fatalf("unknown job: %v", err)
	}
	if len(p.tests.runs) != 0 {
		t.Fatal("rejected batch was kept")
	}
}

func TestIngestTestsKeepsStateAndIgnoresStaleOrResentBatches(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	first := model.TestBatch{JobID: 1, Seq: 1, Done: 1, Running: []model.LiveTest{{Pkg: "p", Name: "A"}}, Finished: []model.TestResult{tr(1, "X", "pass")}}
	second := model.TestBatch{JobID: 1, Seq: 2, Done: 2, Finished: []model.TestResult{tr(1, "X", "pass"), tr(2, "Y", "fail")}}
	for _, b := range []model.TestBatch{first, second, first} {
		if err := p.IngestTests(ref, b); err != nil {
			t.Fatal(err)
		}
	}
	jobs := p.RunTests(model.RunRef{Repo: "O/R", ID: 1})
	if len(jobs) != 1 {
		t.Fatalf("%+v", jobs)
	}
	j := jobs[0]
	if j.Seq != 2 || j.Done != 2 || len(j.Running) != 0 || len(j.Finished) != 2 || j.Finished[1].Name != "Y" {
		t.Fatalf("%+v", j)
	}
}

func TestIngestTestsTrimsFinishedKeepingFailures(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	var rs []model.TestResult
	rs = append(rs, tr(1, "Bad", "fail"))
	for i := int64(2); i <= int64(model.MaxLiveFinished)+50; i++ {
		rs = append(rs, tr(i, "T", "pass"))
	}
	for i := 0; i < len(rs); i += model.MaxBatchResults {
		end := min(i+model.MaxBatchResults, len(rs))
		if err := p.IngestTests(ref, model.TestBatch{JobID: 1, Seq: int64(i + 1), Finished: rs[i:end]}); err != nil {
			t.Fatal(err)
		}
	}
	j := p.RunTests(ref)[0]
	if len(j.Finished) != model.MaxLiveFinished || j.Finished[0].Name != "Bad" {
		t.Fatalf("len %d first %+v", len(j.Finished), j.Finished[0])
	}
}

func TestIngestTestsPublishesEveryBatchWithoutCoalescing(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	ch, cancel := p.Subscribe(repo, 1)
	defer cancel()
	for i := int64(1); i <= 3; i++ {
		if err := p.IngestTests(ref, model.TestBatch{JobID: 1, Seq: i, Finished: []model.TestResult{tr(i, "T", "pass")}}); err != nil {
			t.Fatal(err)
		}
	}
	got := 0
	deadline := time.After(3 * time.Second)
	for got < 3 {
		select {
		case ev := <-ch:
			if ev.Type == model.EventRunTests {
				got++
			}
		case <-deadline:
			t.Fatalf("got %d run.tests events, want 3", got)
		}
	}
}

func TestIngestTestsAcceptsASamplerThatRestartedItsNumbering(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	t0 := time.Now()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(p.IngestTests(ref, model.TestBatch{JobID: 1, Seq: 5, T: t0, Finished: []model.TestResult{tr(1, "Old", "pass")}}))
	must(p.IngestTests(ref, model.TestBatch{JobID: 1, Seq: 1, T: t0.Add(time.Minute), Finished: []model.TestResult{tr(1, "New", "pass")}}))
	j := p.RunTests(ref)[0]
	if j.Seq != 1 || len(j.Finished) != 1 || j.Finished[0].Name != "New" {
		t.Fatalf("%+v", j)
	}
	must(p.IngestTests(ref, model.TestBatch{JobID: 1, Seq: 1, T: t0, Finished: []model.TestResult{tr(1, "Stale", "pass")}}))
	if p.RunTests(ref)[0].Finished[0].Name != "New" {
		t.Fatal("an older batch with a reused number must be ignored")
	}
}
