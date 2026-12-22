package e2estats

import (
	"cmp"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type branch struct {
	runs  []model.E2ERunSummary
	facts []model.E2ETestFact
}

func recordAt(id int64, attempt int, outcomes map[string]model.E2EOutcome) model.E2ERecord {
	flaky := 0
	run := model.E2ERun{Framework: model.E2EPlaywright}
	for _, name := range slices.Sorted(maps.Keys(outcomes)) {
		o := outcomes[name]
		if o == model.E2EFlaky {
			flaky++
		}
		run.Tests = append(run.Tests, model.E2ETest{ID: name, Spec: "a.spec.ts", Project: "chromium", TitlePath: []string{name}, Outcome: o, Retries: new(int)})
	}
	run.Totals = model.E2ETotals{Tests: len(outcomes), Flaky: &flaky}
	return model.E2ERecord{
		Ref: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: attempt}, Workflow: "e2e", SHA: "abc", RefClass: model.RefDefault,
		At: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(id)*time.Hour + time.Duration(attempt)*time.Minute), Runs: []model.E2ERunRecord{{Run: run}},
	}
}

func (b *branch) add(rec model.E2ERecord, ignored func(model.E2ETest) bool) model.E2EChange {
	c := Change(rec, b.runs, b.facts, ignored)
	b.runs = slices.DeleteFunc(b.runs, func(r model.E2ERunSummary) bool { return r.RunID == rec.Ref.ID && r.RunAttempt == rec.Ref.Attempt })
	b.facts = slices.DeleteFunc(b.facts, func(f model.E2ETestFact) bool {
		return f.Result.RunID == rec.Ref.ID && f.Result.RunAttempt == rec.Ref.Attempt
	})
	for _, r := range rec.Runs {
		b.runs = append(b.runs, rec.Summary(r.Run))
		for _, t := range r.Run.Tests {
			own, here := t.Own()
			if !here {
				continue
			}
			t.Outcome = own.Outcome
			name := &model.E2ETestName{ID: t.ID, Spec: t.Spec, Project: t.Project, TitlePath: t.TitlePath}
			b.facts = append(b.facts, model.E2ETestFact{Framework: r.Run.Framework, RefClass: rec.RefClass, Test: name, Result: rec.Result(t)})
		}
	}
	slices.SortFunc(b.runs, func(x, y model.E2ERunSummary) int { return y.At.Compare(x.At) })
	slices.SortFunc(b.facts, func(x, y model.E2ETestFact) int {
		return cmp.Or(y.Result.At.Compare(x.Result.At), cmp.Compare(x.Test.ID, y.Test.ID))
	})
	return c
}

func TestATestBreaksOnceForEachStreak(t *testing.T) {
	t.Parallel()
	outcomes := map[byte]model.E2EOutcome{'P': model.E2EPassed, 'F': model.E2EFailed, 'K': model.E2EFlaky, 'S': model.E2ESkipped, 'N': model.E2ENotRun}
	for name, c := range map[string]struct {
		results string
		order   []int64
		broke   map[int64]int64
	}{
		"the sequence of the issue":              {"PFFFPFF", nil, map[int64]int64{3: 2, 7: 6}},
		"one failure is not broken":              {"PFPFPF", nil, nil},
		"one failure that is stored twice":       {"PF", []int64{1, 2, 2}, nil},
		"never passed":                           {"FFFF", nil, nil},
		"a skipped result does not count":        {"PFSNF", nil, map[int64]int64{5: 2}},
		"a flaky result is a pass":               {"PFKFF", nil, map[int64]int64{5: 4}},
		"a failure that is read late":            {"PFF", []int64{1, 3, 2}, map[int64]int64{2: 2}},
		"a pass that is read late says nothing":  {"PFF", []int64{3, 2, 1}, nil},
		"the first history of a new server":      {"PPFFF", []int64{5, 4, 3, 2, 1}, nil},
		"the same results stored a second time":  {"PFF", []int64{1, 2, 3, 3, 2}, map[int64]int64{3: 2}},
		"a pass between two failures, read last": {"PFPF", []int64{1, 2, 4, 3}, map[int64]int64{4: 2}},
	} {
		order := c.order
		if order == nil {
			for i := range c.results {
				order = append(order, int64(i+1))
			}
		}
		b, got := &branch{}, map[int64]int64{}
		for _, id := range order {
			change := b.add(recordAt(id, 1, map[string]model.E2EOutcome{"pays": outcomes[c.results[id-1]], "other": model.E2EPassed}), nil)
			for _, broke := range change.Broke {
				if broke.Test.ID != "pays" || got[id] != 0 {
					t.Errorf("%s: run %d broke %+v", name, id, change.Broke)
				}
				got[id] = broke.Since.RunID
			}
			if passed := c.results[id-1] == 'P' || c.results[id-1] == 'K'; !change.Working["other"] || change.Working["pays"] != passed {
				t.Errorf("%s: run %d working = %v", name, id, change.Working)
			}
		}
		if !maps.Equal(got, c.broke) {
			t.Errorf("%s: run and the first failure = %v, want %v", name, got, c.broke)
		}
	}
}

func TestAnotherAttemptOfARunIsAnotherResult(t *testing.T) {
	t.Parallel()
	b := &branch{}
	b.add(recordAt(1, 1, map[string]model.E2EOutcome{"a": model.E2EPassed}), nil)
	b.add(recordAt(2, 1, map[string]model.E2EOutcome{"a": model.E2EFailed}), nil)
	if c := b.add(recordAt(2, 2, map[string]model.E2EOutcome{"a": model.E2EFailed}), nil); len(c.Broke) != 1 || c.Broke[0].Since.RunAttempt != 1 {
		t.Errorf("broke = %+v", c.Broke)
	}
}

func TestAResultKeptFromAnEarlierAttemptIsNoNews(t *testing.T) {
	t.Parallel()
	keep := func(rec model.E2ERecord, tests ...string) model.E2ERecord {
		run := &rec.Runs[0].Run
		ran := run.Totals
		for i := range run.Tests {
			if slices.Contains(tests, run.Tests[i].ID) {
				run.Tests[i].FromAttempt = rec.Ref.Attempt - 1
				ran.Tests--
			}
		}
		run.Ran = &ran
		return rec
	}
	b := &branch{}
	b.add(recordAt(1, 1, map[string]model.E2EOutcome{"a": model.E2EPassed, "b": model.E2EPassed}), nil)
	b.add(recordAt(2, 1, map[string]model.E2EOutcome{"a": model.E2EFailed, "b": model.E2EPassed, "c": model.E2EFailed}), nil)
	again := keep(recordAt(2, 2, map[string]model.E2EOutcome{"a": model.E2EFailed, "b": model.E2EPassed, "c": model.E2EPassed}), "a", "b")
	c := b.add(again, nil)
	if len(c.Broke) != 0 || !maps.Equal(c.Working, map[string]bool{"c": true}) {
		t.Errorf("broke %+v, working %v", c.Broke, c.Working)
	}
	elsewhere := recordAt(3, 2, map[string]model.E2EOutcome{"a": model.E2EFailed})
	elsewhere.Runs[0].Run.Tests[0].Ran = &model.E2ERan{Outcome: model.E2EPassed}
	if c := b.add(elsewhere, nil); len(c.Broke) != 0 || len(c.Working) != 0 {
		t.Errorf("a test that passed here and still fails on another machine: %+v", c)
	}
	if got := len(withRun(nil, keep(recordAt(4, 2, map[string]model.E2EOutcome{"a": model.E2EPassed}), "a"), nil)); got != 0 {
		t.Errorf("an attempt that ran no test counts as %d runs", got)
	}
}

func TestAnIgnoredTestNeverBreaks(t *testing.T) {
	t.Parallel()
	b := &branch{}
	ignored := func(m model.E2ETest) bool { return m.ID == "a" }
	for id, o := range []model.E2EOutcome{model.E2EPassed, model.E2EFailed, model.E2EFailed} {
		c := b.add(recordAt(int64(id+1), 1, map[string]model.E2EOutcome{"a": o, "b": o}), ignored)
		if id == 2 && (len(c.Broke) != 1 || c.Broke[0].Test.ID != "b") {
			t.Errorf("broke = %+v", c.Broke)
		}
		if !c.Working["a"] {
			t.Error("an ignored test holds nothing open")
		}
	}
}

func TestTheFlakyShareCountsTheNewestRunsThatCanTell(t *testing.T) {
	t.Parallel()
	b := &branch{}
	var c model.E2EChange
	for id := int64(1); id <= 80; id++ {
		o := model.E2EPassed
		if id%4 == 0 {
			o = model.E2EFlaky
		}
		rec := recordAt(id, 1, map[string]model.E2EOutcome{"a": o})
		if id%10 == 5 {
			rec.Runs[0].Run.Totals.Flaky = nil
		}
		c = b.add(rec, nil)
		telling := int(id - (id+5)/10)
		if want := max(0, min(20, telling-19)); len(c.After) != want {
			t.Fatalf("run %d: %d shares, want %d", id, len(c.After), want)
		}
	}
	if now := c.After[0]; now.Runs != 50 || now.Flaky != 14 || !now.Above(27) || now.Above(28) || now.Percent() != 28 {
		t.Errorf("share = %+v", now)
	}
	if before := c.Before[0]; before != c.After[1] {
		t.Errorf("before = %+v, one run ago = %+v", before, c.After[1])
	}
}

func TestTheWorstFlakyTestComesFirst(t *testing.T) {
	t.Parallel()
	b := &branch{}
	for id := int64(1); id <= 6; id++ {
		at := func(every int64) model.E2EOutcome {
			if id%every == 0 {
				return model.E2EFlaky
			}
			return model.E2EPassed
		}
		b.add(recordAt(id, 1, map[string]model.E2EOutcome{"sometimes": at(3), "often": at(2), "never": model.E2EPassed}), nil)
	}
	got := WorstFlaky("o/r", b.facts, model.Quarantine{})
	if len(got) != 2 || got[0].ID != "often" || *got[0].Flaky != 3 || got[1].ID != "sometimes" {
		t.Errorf("worst = %+v", got)
	}
}
