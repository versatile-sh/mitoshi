package store

import (
	"context"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestMemoryEvictsOldestRuns(t *testing.T) {
	t.Parallel()
	m := newMemory()
	ctx := context.Background()
	for i := int64(1); i <= maxMemoryRuns+3; i++ {
		must(t, m.PutRun(ctx, mkRun("acme/app", i, 1, base.Add(time.Duration(i)*time.Second))))
	}
	if len(m.runs) != maxMemoryRuns {
		t.Fatalf("runs=%d want %d", len(m.runs), maxMemoryRuns)
	}
	for i := int64(1); i <= 3; i++ {
		if _, ok, _ := m.GetRun(ctx, model.RunRef{Provider: "github", Repo: "acme/app", ID: i, Attempt: 1}); ok {
			t.Fatalf("run %d should be evicted", i)
		}
	}
	if _, ok, _ := m.GetRun(ctx, model.RunRef{Provider: "github", Repo: "acme/app", ID: 4, Attempt: 1}); !ok {
		t.Fatal("run 4 must survive")
	}
}

func TestMemoryEvictionDropsSamples(t *testing.T) {
	t.Parallel()
	m := newMemory()
	ctx := context.Background()
	first := mkRun("acme/app", 1, 1, base)
	must(t, m.PutRun(ctx, first))
	must(t, m.PutSamples(ctx, first.RunRef, []model.Sample{mkSample(1, 1, base)}))
	for i := int64(2); i <= maxMemoryRuns+1; i++ {
		must(t, m.PutRun(ctx, mkRun("acme/app", i, 1, base.Add(time.Duration(i)*time.Second))))
	}
	if got, _ := m.Samples(ctx, first.RunRef); len(got) != 0 {
		t.Fatal("samples of an evicted run must go with it")
	}
}

func TestMemoryCountRunsIsNotBoundedByTheListLimit(t *testing.T) {
	t.Parallel()
	m := newMemory()
	ctx := context.Background()
	since := base
	for i := int64(1); i <= 200; i++ {
		r := mkRun("acme/app", i, 1, base.Add(time.Duration(i)*time.Minute))
		if i%4 == 0 {
			r.Conclusion = model.ConclusionFailure
		}
		must(t, m.PutRun(ctx, r))
	}
	must(t, m.PutRun(ctx, mkRun("acme/app", 999, 1, base.Add(-time.Hour))))
	must(t, m.PutRun(ctx, mkRun("acme/other", 1, 1, base.Add(time.Minute))))
	got, err := m.CountRuns(ctx, "acme/app", since)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 200 || got.Failed != 50 {
		t.Fatalf("count = %+v, want total 200 failed 50", got)
	}
}
