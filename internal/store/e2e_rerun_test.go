package store

import (
	"context"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestE2EStoreCountsAFailureOnceOverTheAttemptsOfARun(t *testing.T) {
	eachStore(t, func(t *testing.T, st model.Store) {
		ctx, es, repo := context.Background(), st.(model.E2EStore), freshOwner()+"/app"
		took := int64(1000)
		failed := func(from int, cause string) model.E2EAttempt {
			return model.E2EAttempt{Status: model.E2EAttemptFailed, Fingerprint: cause, DurationMS: &took, FromAttempt: from}
		}
		test := func(id string, from int, attempts ...model.E2EAttempt) model.E2ETestRecord {
			return model.E2ETestRecord{Test: model.E2ETest{ID: id, Spec: id + ".spec.ts", Outcome: model.E2EFailed, FromAttempt: from}, Attempts: attempts}
		}
		attempt := func(n int, ran *model.E2ETotals, groups []model.E2EFailureGroup, tests ...model.E2ETestRecord) model.E2ERecord {
			rec := e2eRecord(repo, 1, "aaa", model.E2EFailed)
			rec.Ref.Attempt = n
			run := &rec.Runs[0]
			run.Tests, run.SpecMedia, run.Run.Specs, run.Run.FailureGroups = tests, nil, nil, groups
			run.Run.Totals = model.E2ETotals{Tests: len(tests), Failed: len(tests)}
			if run.Run.Tests = nil; ran != nil {
				run.Run.Ran, run.Run.Carried = ran, []model.E2ECarried{{FromAttempt: 1, Shards: []int{}, Tests: len(tests) - ran.Tests}}
			}
			for _, x := range tests {
				run.Run.Tests = append(run.Run.Tests, x.Test)
			}
			return rec
		}
		three := int64(3000)
		first := []model.E2EFailureGroup{{ID: "x", Rule: 2, Message: "x", Count: 3, DurationMS: &three, Tests: []string{"a", "b"}}, {ID: "y", Rule: 2, Message: "y", Count: 1, DurationMS: &took, Tests: []string{"a"}}}
		must(t, es.PutE2E(ctx, attempt(1, nil, first, test("a", 0, failed(0, "x"), failed(0, "y")), test("b", 0, failed(0, "x"), failed(0, "x")))))
		must(t, es.PutE2E(ctx, attempt(2, &model.E2ETotals{Tests: 1, Failed: 1}, first, test("a", 1, failed(1, "x"), failed(1, "y")), test("b", 0, failed(1, "x"), failed(0, "x")))))
		must(t, es.PutE2E(ctx, attempt(3, &model.E2ETotals{}, first, test("a", 1, failed(1, "x"), failed(1, "y")), test("b", 2, failed(1, "x"), failed(2, "x")))))
		list, _, err := es.E2EFailures(ctx, repo, model.E2EWindow{})
		must(t, err)
		if len(list) != 2 {
			t.Fatalf("an attempt that only kept results has none of its own: %+v", list)
		}
		if g := list[0].Groups; len(g) != 1 || g[0].ID != "x" || g[0].Message != "x" || g[0].Count != 1 || *g[0].DurationMS != took || len(g[0].Tests) != 1 || g[0].Tests[0] != "b" {
			t.Errorf("the second attempt = %+v", g)
		}
		if g := list[1].Groups; len(g) != 2 || g[0].Count+g[1].Count != 4 {
			t.Errorf("the first attempt = %+v", g)
		}
		runs, _, err := es.E2ERuns(ctx, repo, model.E2EWindow{})
		if must(t, err); len(runs) != 2 || runs[0].RunAttempt != 2 || runs[0].Carried != 1 || runs[0].Totals.Tests != 1 {
			t.Errorf("runs = %+v", runs)
		}
	})
}
