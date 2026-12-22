package live

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/engine"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func suiteBatchOf(job, seq int64, specs int) model.TestBatch {
	return model.TestBatch{JobID: job, Seq: seq, Runner: model.E2ECypress, Done: specs, Total: 9, Suite: &model.SuiteState{Shard: 1, Shards: 2, Specs: specs}}
}

func TestLiveTestsOfTwoAttemptsStayApart(t *testing.T) {
	t.Parallel()
	p, first := knownRun(t)
	second := first
	second.Attempt = 2
	for _, step := range []struct {
		ref model.RunRef
		b   model.TestBatch
	}{{first, suiteBatchOf(1, 7, 5)}, {second, suiteBatchOf(1, 1, 1)}, {first, suiteBatchOf(1, 8, 6)}} {
		if err := p.IngestTests(step.ref, step.b); err != nil {
			t.Fatal(err)
		}
	}
	for attempt, want := range map[int]int{1: 6, 2: 1, 0: 1} {
		ref := first
		ref.Attempt = attempt
		jobs := p.RunTests(ref)
		if len(jobs) != 1 || jobs[0].Done != want || jobs[0].Suite.Specs != want {
			t.Fatalf("attempt %d: %+v", attempt, jobs)
		}
	}
	first.Attempt = 3
	if jobs := p.RunTests(first); len(jobs) != 0 {
		t.Fatalf("an attempt that sent nothing shows %+v", jobs)
	}
}

func TestRunTestsTellsHowLongAJobIsSilent(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }
	b := suiteBatchOf(1, 3, 2)
	b.T = now.Add(-time.Hour)
	if err := p.IngestTests(ref, b); err != nil {
		t.Fatal(err)
	}
	if s := p.RunTests(ref)[0].SilentS; s != 0 {
		t.Fatalf("the clock of the runner counts: %v", s)
	}
	now = now.Add(90 * time.Second)
	if err := p.IngestTests(ref, b); err != nil {
		t.Fatal(err)
	}
	if s := p.RunTests(ref)[0].SilentS; s != 90 {
		t.Fatalf("silent for %v s, want 90", s)
	}
}

func TestABatchThatChangesNothingIsNotPublished(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	ch, cancel := p.Subscribe(repo, 1)
	defer cancel()
	for _, seq := range []int64{2, 2, 1, 3} {
		if err := p.IngestTests(ref, suiteBatchOf(1, seq, int(seq))); err != nil {
			t.Fatal(err)
		}
	}
	var got []int64
	for len(got) < 2 {
		if ev := <-ch; ev.Type == model.EventRunTests {
			got = append(got, ev.Data.(model.TestBatch).Seq)
		}
	}
	if fmt.Sprint(got) != "[2 3]" {
		t.Fatalf("published %v", got)
	}
}

type fixedSamples struct {
	mu  sync.Mutex
	out map[int64][]model.Sample
}

func (f *fixedSamples) Samples(context.Context, model.Run) (map[int64][]model.Sample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.out, nil
}

func (f *fixedSamples) set(job int64, s ...model.Sample) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = map[int64][]model.Sample{job: s}
}

func specSample(seq int64, at time.Time, suite *model.SuiteState) model.Sample {
	return model.Sample{Seq: seq, T: at, Progress: &model.TestProgress{Runner: model.E2ECypress, Done: int(seq), Total: 9, Suite: suite}}
}

func ended(seq int64, spec string) model.TestResult {
	return model.TestResult{Seq: seq, Pkg: spec, Outcome: model.OutcomePass, DurationS: 4}
}

func TestSuitesOfCheckRunsReachTheTestsOfARun(t *testing.T) {
	t.Parallel()
	src := &fixedSamples{}
	p := New(Options{Repos: []string{repo}, Source: newFakeSource(), Engine: &engine.Engine{Samples: src}})
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }
	run := mkRun(1, model.StatusInProgress, 2)
	read := func() {
		t.Helper()
		if _, err := p.opt.Engine.Samples.Samples(t.Context(), run); err != nil {
			t.Fatal(err)
		}
	}
	ch, cancel := p.Subscribe(repo, 1)
	defer cancel()

	suite := &model.SuiteState{
		Shard: 1, Shards: 2, Specs: 2, Running: []model.LiveTest{{Name: "c.cy.ts", ElapsedS: 3}},
		Trouble:  []model.SuiteTest{{Spec: "a\x00.cy.ts", Title: []string{strings.Repeat("x", 5000)}, Outcome: model.E2EFailed}, {Spec: "b.cy.ts", Outcome: "weird"}},
		Finished: []model.TestResult{ended(1, "a.cy.ts"), {Seq: 2, Pkg: "x", Outcome: "weird"}, ended(3, "./b.cy.ts")},
	}
	src.set(1, specSample(1, now.Add(-20*time.Second), nil), specSample(2, now.Add(-5*time.Second), suite))
	read()
	read()
	jobs := p.RunTests(run.RunRef)
	if len(jobs) != 1 || jobs[0].Done != 2 || jobs[0].Runner != model.E2ECypress || jobs[0].SilentS != 5 {
		t.Fatalf("%+v", jobs)
	}
	j := jobs[0]
	if len(j.Running) != 1 || j.Running[0].Name != "c.cy.ts" || len(j.Suite.Running)+len(j.Suite.Finished) != 0 {
		t.Fatalf("running %+v, in the suite %+v", j.Running, j.Suite.Running)
	}
	if len(j.Suite.Trouble) != 1 || j.Suite.Trouble[0].Spec != "a.cy.ts" || len(j.Suite.Trouble[0].Title[0]) > 512 {
		t.Fatalf("trouble %+v", j.Suite.Trouble)
	}
	if len(j.Finished) != 2 || j.Finished[0].Pkg != "a.cy.ts" || j.Finished[1].Pkg != "b.cy.ts" {
		t.Fatalf("finished %+v", j.Finished)
	}

	now = now.Add(30 * time.Second)
	src.set(1, specSample(17, now, &model.SuiteState{Specs: 3, Finished: []model.TestResult{ended(3, "b.cy.ts"), ended(4, "c.cy.ts")}}))
	read()
	if j = p.RunTests(run.RunRef)[0]; len(j.Finished) != 3 || j.Finished[2].Pkg != "c.cy.ts" || len(j.Running) != 0 || j.Running == nil {
		t.Fatalf("%+v", j)
	}
	for _, want := range []int64{3, 18} {
		if ev := <-ch; ev.Type != model.EventRunTests || ev.Data.(model.TestBatch).Seq != want {
			t.Fatalf("%s %+v, want number %d", ev.Type, ev.Data, want)
		}
	}
	select {
	case ev := <-ch:
		t.Fatalf("one more event: %+v", ev)
	default:
	}

	src.set(99, specSample(1, now, suite))
	read()
	run.Status = model.StatusCompleted
	src.set(2, specSample(1, now, suite))
	read()
	if jobs := p.RunTests(run.RunRef); len(jobs) != 1 {
		t.Fatalf("a job of another run, or a run that is over: %+v", jobs)
	}
}

func TestPushedSuiteWinsOverItsCheckRun(t *testing.T) {
	t.Parallel()
	src := &fixedSamples{}
	src.set(1, specSample(1, time.Now(), &model.SuiteState{Specs: 1}))
	p := New(Options{Repos: []string{repo}, Source: newFakeSource(), Engine: &engine.Engine{Samples: src}})
	run := mkRun(1, model.StatusInProgress, 1)
	if err := p.samples.add(run.RunRef, []model.Sample{{JobID: 1, Seq: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.opt.Engine.Samples.Samples(t.Context(), run); err != nil {
		t.Fatal(err)
	}
	if jobs := p.RunTests(run.RunRef); len(jobs) != 0 {
		t.Fatalf("%+v", jobs)
	}
}

func TestLiveSuitesUnderConcurrentUse(t *testing.T) {
	t.Parallel()
	p, ref := knownRun(t)
	ch, cancel := p.Subscribe(repo, 1)
	defer cancel()
	var wg sync.WaitGroup
	for job := int64(1); job <= 2; job++ {
		for attempt := 1; attempt <= 2; attempt++ {
			wg.Go(func() {
				to := ref
				to.Attempt = attempt
				for seq := int64(1); seq <= 200; seq++ {
					b := suiteBatchOf(job, seq, int(seq))
					b.Finished = []model.TestResult{{Seq: seq, Pkg: fmt.Sprintf("s%d.cy.ts", seq), Outcome: model.OutcomePass}}
					if err := p.IngestTests(to, b); err != nil {
						t.Error(err)
						return
					}
				}
			})
			wg.Go(func() {
				to := ref
				to.Attempt = attempt
				for range 200 {
					for _, j := range p.RunTests(to) {
						if j.Suite == nil || j.Suite.Specs != j.Done || len(j.Finished) != j.Done {
							t.Errorf("half a batch: %+v", j)
							return
						}
					}
				}
			})
		}
	}
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-ch:
			case <-stop:
				return
			}
		}
	}()
	wg.Wait()
	close(stop)
	if jobs := p.RunTests(ref); len(jobs) != 2 || jobs[1].Done != 200 {
		t.Fatalf("%+v", jobs)
	}
}
