package e2estats

import (
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func failing(run int64, framework string, groups ...model.E2EFailureGroup) model.E2ERunFailures {
	out := model.E2ERunFailures{
		Run: model.E2ERunSummary{
			Repo: "O/R", RunID: run, RunAttempt: 1, RunNumber: int(run), Workflow: "e2e", Branch: "main", SHA: "abc", Framework: framework, At: at.Add(time.Duration(run) * time.Hour),
		},
		Groups: groups,
	}
	for _, g := range groups {
		for _, id := range g.Tests {
			out.Tests = append(out.Tests, model.E2ETestName{ID: id, Spec: id + ".spec.ts", Project: "chromium", TitlePath: []string{"suite", id}})
		}
	}
	return out
}

func cause(id string, count int, took *int64, tests ...string) model.E2EFailureGroup {
	return model.E2EFailureGroup{ID: id, Rule: 2, Message: "text of " + id, Count: count, DurationMS: took, Tests: tests}
}

func TestAnErrorIsCountedOverTheRunsThatHadIt(t *testing.T) {
	t.Parallel()
	second := failing(4, model.E2ECypress, cause("x", 1, nil, "c1"))
	got := Errors("o/r", []model.E2ERunFailures{
		failing(5, model.E2EPlaywright),
		failing(4, model.E2EPlaywright, cause("y", 3, nil, "a"), cause("x", 2, ptr(int64(900)), "a", "b")), second,
		failing(2, model.E2EPlaywright, cause("x", 1, ptr(int64(100)), "b")),
	})
	if len(got) != 2 {
		t.Fatalf("errors = %+v", got)
	}
	x, y := got[0], got[1]
	if x.ID != "x" || x.Repo != "o/r" || x.Count != 4 || x.Tests != 3 || x.Runs != 2 || *x.DurationMS != 1000 || x.Message != "text of x" || !slices.Equal(x.Frameworks, []string{"cypress", "playwright"}) {
		t.Errorf("x = %+v", x)
	}
	if !x.FirstAt.Equal(at.Add(2*time.Hour)) || !x.LastAt.Equal(at.Add(4*time.Hour)) || x.Last != (model.E2EErrorRun{RunID: 4, RunAttempt: 1, RunNumber: 4, Workflow: "e2e", Branch: "main", SHA: "abc"}) {
		t.Errorf("x was seen from %s to %s, last in %+v", x.FirstAt, x.LastAt, x.Last)
	}
	if y.Count != 3 || y.Runs != 1 || y.DurationMS != nil {
		t.Errorf("an error without times must not have a duration: %+v", y)
	}
	if none := Errors("o/r", nil); none == nil || len(none) != 0 {
		t.Errorf("no runs = %+v", none)
	}
}

func TestAnErrorOfAnOlderRuleShowsNoPattern(t *testing.T) {
	t.Parallel()
	group := func(rule int) model.E2ERunFailures {
		return failing(1, model.E2EPlaywright, model.E2EFailureGroup{ID: "x", Rule: rule, Message: "waited <duration> for row <n>", Count: 1, Tests: []string{"a"}})
	}
	for rule, want := range map[int]string{2: "waited … for row …", 3: "waited <duration> for row <n>"} {
		if got := Errors("o/r", []model.E2ERunFailures{group(rule)}); len(got) != 1 || got[0].Message != want {
			t.Errorf("rule %d: %+v", rule, got)
		}
	}
}

func TestErrorsWithOneCountPutTheWidestFirst(t *testing.T) {
	t.Parallel()
	got := Errors("o/r", []model.E2ERunFailures{
		failing(3, model.E2EPlaywright, cause("once", 2, nil, "a"), cause("new", 1, nil, "a")),
		failing(2, model.E2EPlaywright, cause("twice", 1, nil, "a")),
		failing(1, model.E2EPlaywright, cause("twice", 1, nil, "a"), cause("old", 1, nil, "a")),
	})
	var ids []string
	for _, e := range got {
		ids = append(ids, e.ID)
	}
	if want := []string{"twice", "once", "new", "old"}; !slices.Equal(ids, want) {
		t.Errorf("order = %v, want %v", ids, want)
	}
}

func TestTheTestsOfAnErrorAreThoseOfEveryRun(t *testing.T) {
	t.Parallel()
	nameless := failing(1, model.E2EPlaywright, cause("x", 1, nil, "gone"))
	nameless.Tests = nil
	got := ErrorTests([]model.E2ERunFailures{
		failing(3, model.E2EPlaywright, cause("x", 2, nil, "a", "b"), cause("y", 1, nil, "other")),
		failing(2, model.E2EPlaywright, cause("x", 1, nil, "b")),
		nameless,
	}, "x")
	if len(got) != 3 || got[0].ID != "b" || got[1].ID != "a" || got[2].ID != "gone" {
		t.Fatalf("tests = %+v", got)
	}
	if b := got[0]; b.Runs != 2 || b.Spec != "b.spec.ts" || b.Framework != model.E2EPlaywright || b.Last.RunID != 3 || !b.FirstAt.Equal(at.Add(2*time.Hour)) {
		t.Errorf("b = %+v", b)
	}
	if g := got[2]; g.TitlePath == nil || g.Last.RunID != 1 {
		t.Errorf("a test whose name was not kept = %+v", g)
	}
	if none := ErrorTests(nil, "x"); none == nil || len(none) != 0 {
		t.Errorf("no runs = %+v", none)
	}
}
