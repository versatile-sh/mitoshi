package e2e

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func keptIn(rec model.E2ERecord, ids ...string) model.E2ERecord {
	run := &rec.Runs[0]
	for i := range run.Run.Tests {
		for _, id := range ids {
			if run.Run.Tests[i].ID == id {
				run.Run.Tests[i].FromAttempt, run.Tests[i].Test.FromAttempt = 1, 1
			}
		}
	}
	run.Run.Ran = &model.E2ETotals{Tests: len(run.Run.Tests) - len(ids), Flaky: new(int)}
	run.Run.Carried = []model.E2ECarried{{FromAttempt: 1, Shards: []int{}, Tests: len(ids)}}
	return rec
}

func TestAResultThatARerunKeptJudgesAFailure(t *testing.T) {
	t.Parallel()
	const f, p = model.E2EFailed, model.E2EPassed
	for name, c := range map[string]struct {
		kept   model.E2EOutcome
		stored bool
		want   string
	}{
		"it passed before the re-run":              {p, false, "a new, "},
		"it failed before the re-run":              {f, false, "a known, "},
		"the first attempt was read too":           {f, true, "a known, "},
		"it passed and the first attempt was read": {p, true, "a new, "},
	} {
		base := runOn(1, "e2e", "push", "main", 1)
		base.Attempt = 2
		src := &hub{runs: []model.Run{base}}
		of := outcomes(map[int64]map[string]model.E2EOutcome{1: {"a": c.kept, "b": p}, 9: {"a": f, "b": p}})
		src.rec = func(run model.Run) (model.E2ERecord, error) {
			rec, err := of(run)
			if run.ID == 1 && run.Attempt == 2 {
				rec = keptIn(rec, "a")
			}
			return rec, err
		}
		s, _ := setup(t, &src.source, nil)
		s.cfg.Source = src
		if c.stored {
			first := base
			first.Attempt = 1
			if _, err := s.Report(t.Context(), first); err != nil {
				t.Fatal(err)
			}
		}
		run := runOn(9, "e2e", "push", "topic", 5)
		got, err := s.Compare(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := s.Report(t.Context(), run)
		if err != nil {
			t.Fatal(err)
		}
		if listed(got) != c.want || marks(rep) != c.want {
			t.Errorf("%s: the comparison says %q, the tests %q, want %q", name, listed(got), marks(rep), c.want)
		}
		for _, test := range rep.Runs[0].Tests {
			if test.Broken {
				t.Errorf("%s: one run with two attempts is not two failed runs", name)
			}
		}
	}
}
