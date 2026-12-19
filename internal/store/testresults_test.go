package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func resultStore(t *testing.T, s model.Store) model.TestResultStore {
	t.Helper()
	r, ok := s.(model.TestResultStore)
	if !ok {
		t.Fatalf("%T keeps no test results", s)
	}
	return r
}

func tres(seq int64, name, outcome string, dur float64, at time.Time) model.TestResult {
	return model.TestResult{Seq: seq, Pkg: "p", Name: name, Outcome: outcome, DurationS: dur, At: at}
}

func TestTestResultsRoundTripAndIdempotentResend(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			rs := resultStore(t, b.open(t))
			repo := freshOwner() + "/App"
			ref := model.RunRef{Provider: "github", Repo: repo, ID: 5, Attempt: 1}
			first := []model.TestResult{tres(1, "TestA", "pass", 0.25, base), tres(2, "TestB", "fail", 1.5, base)}
			first[1].Output = []string{"boom", "stack"}
			must(t, rs.PutTestResults(ctx, ref, 50, first))
			must(t, rs.PutTestResults(ctx, ref, 50, first))
			must(t, rs.PutTestResults(ctx, ref, 51, []model.TestResult{tres(1, "TestC", "skip", 0, base)}))
			got, err := rs.RunTestResults(ctx, ref)
			must(t, err)
			if len(got) != 2 || len(got[50]) != 2 || len(got[51]) != 1 {
				t.Fatalf("%+v", got)
			}
			a, bad := got[50][0], got[50][1]
			if a.Name != "TestA" || a.DurationS != 0.25 || bad.Outcome != "fail" || len(bad.Output) != 2 || bad.Output[0] != "boom" {
				t.Fatalf("%+v %+v", a, bad)
			}
			other, err := rs.RunTestResults(ctx, model.RunRef{Provider: "github", Repo: repo, ID: 6, Attempt: 1})
			if err != nil || len(other) != 0 {
				t.Fatalf("%+v %v", other, err)
			}
		})
	}
}

func TestTestHistoryReturnsLatestRunsOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			rs := resultStore(t, b.open(t))
			repo := freshOwner() + "/App"
			for id := int64(1); id <= 4; id++ {
				ref := model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}
				must(t, rs.PutTestResults(ctx, ref, id*10, []model.TestResult{tres(1, "TestA", "pass", float64(id), base.Add(time.Duration(id)*time.Hour))}))
			}
			rows, err := rs.TestHistory(ctx, repo, 2)
			must(t, err)
			if len(rows) != 2 || rows[0].RunID != 4 || rows[1].RunID != 3 || rows[0].DurationS != 4 || rows[0].JobID != 40 {
				t.Fatalf("%+v", rows)
			}
		})
	}
}

func TestTestResultsRefuseOtherTenantAndBadRefs(t *testing.T) {
	t.Parallel()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			rs := resultStore(t, b.open(t))
			owner := freshOwner()
			ctx := WithTenant(context.Background(), owner)
			other := model.RunRef{Provider: "github", Repo: freshOwner() + "/App", ID: 1, Attempt: 1}
			if err := rs.PutTestResults(ctx, other, 1, []model.TestResult{tres(1, "T", "pass", 1, base)}); !errors.Is(err, ErrTenantMismatch) {
				t.Fatalf("put: %v", err)
			}
			if _, err := rs.TestHistory(ctx, other.Repo, 5); !errors.Is(err, ErrTenantMismatch) {
				t.Fatalf("history: %v", err)
			}
			if err := rs.PutTestResults(context.Background(), model.RunRef{Provider: "github", Repo: "bad", ID: 1}, 1, nil); !errors.Is(err, ErrInvalidRef) {
				t.Fatalf("bad ref: %v", err)
			}
		})
	}
}

func TestTestResultsPrunedWithRuns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, b := range backends() {
		t.Run(b.name, func(t *testing.T) {
			s := b.open(t)
			rs := resultStore(t, s)
			repo := freshOwner() + "/App"
			ref := model.RunRef{Provider: "github", Repo: repo, ID: 1, Attempt: 1}
			must(t, s.PutRun(ctx, mkRun(repo, 1, 1, base)))
			must(t, rs.PutTestResults(ctx, ref, 10, []model.TestResult{tres(1, "Old", "pass", 1, base), tres(2, "New", "pass", 1, base.Add(48*time.Hour))}))
			if _, err := s.(Pruner).PruneAnalyses(ctx, base.Add(24*time.Hour)); err != nil {
				t.Fatal(err)
			}
			got, err := rs.RunTestResults(ctx, ref)
			must(t, err)
			if len(got[10]) != 1 || got[10][0].Name != "New" {
				t.Fatalf("%+v", got)
			}
		})
	}
}
