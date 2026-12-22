package e2estats

import (
	"fmt"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func bigRun(framework string, tests int, outcome func(int) model.E2EOutcome) model.E2ERun {
	r := model.E2ERun{Framework: framework}
	for i := range tests {
		took := int64(i)
		r.Tests = append(r.Tests, model.E2ETest{ID: fmt.Sprint(framework, i), Spec: fmt.Sprintf("pkg%d", i%10), TitlePath: []string{fmt.Sprint("Test", i)}, Outcome: outcome(i), DurationMS: &took})
	}
	return r
}

func TestAShortReportKeepsWhatFailedAndTheSlowest(t *testing.T) {
	t.Parallel()
	runs := []model.E2ERun{
		bigRun("go", 1000, func(i int) model.E2EOutcome {
			switch i {
			case 3:
				return model.E2EFailed
			case 5:
				return model.E2ENotRun
			case 7:
				return model.E2EFlaky
			}
			return model.E2EPassed
		}),
		bigRun("rust", 500, func(int) model.E2EOutcome { return model.E2EPassed }),
	}
	runs[0].Tests[9].FlakyReasons = []string{model.E2EFlakyCommit}
	Shorten(runs, 100)
	kept := map[string]bool{}
	for _, r := range runs {
		for i, x := range r.Tests {
			kept[x.ID] = true
			if i > 0 && *r.Tests[i-1].DurationMS > *x.DurationMS {
				t.Fatalf("the order of %s changed at %s", r.Framework, x.ID)
			}
		}
	}
	if len(kept) != 100 || runs[0].TestsCut+runs[1].TestsCut != 1400 || len(runs[1].Tests) != 0 || runs[1].TestsCut != 500 {
		t.Errorf("%d tests kept, %d and %d cut", len(kept), runs[0].TestsCut, runs[1].TestsCut)
	}
	for _, id := range []string{"go3", "go5", "go7", "go9", "go999"} {
		if !kept[id] {
			t.Errorf("%s was left out", id)
		}
	}
	whole := []model.E2ERun{bigRun("go", 100, func(int) model.E2EOutcome { return model.E2EPassed })}
	if Shorten(whole, 100); len(whole[0].Tests) != 100 || whole[0].TestsCut != 0 {
		t.Error("a list that fits must stay whole")
	}
}

func TestAShortReportKeepsTheFilesThatFailed(t *testing.T) {
	t.Parallel()
	r := model.E2ERun{Framework: "java"}
	for i := range 50 {
		r.Specs = append(r.Specs, model.E2ESpec{Path: fmt.Sprint("C", i), DurationMS: int64(i)})
	}
	r.Specs[1].Totals.Failed, r.Specs[2].NotRunReason = 1, "stopped"
	runs := []model.E2ERun{r}
	Shorten(runs, 10)
	if s := runs[0].Specs; len(s) != 10 || runs[0].SpecsCut != 40 || s[0].Path != "C1" || s[1].Path != "C2" || s[9].Path != "C49" {
		t.Errorf("%d cut, kept %+v", runs[0].SpecsCut, s)
	}
}

func TestPickFiltersTheTestsOfARun(t *testing.T) {
	t.Parallel()
	runs := []model.E2ERun{
		bigRun("go", 20, func(i int) model.E2EOutcome {
			if i%5 == 0 {
				return model.E2ESkipped
			}
			return model.E2EPassed
		}),
		bigRun("rust", 3, func(int) model.E2EOutcome { return model.E2EFailed }),
	}
	runs[0].Tests[4].Tags, runs[0].Tests[4].Project = []string{"slow"}, "arm"
	for name, c := range map[string]struct {
		f     RunFilter
		total int
		first string
	}{
		"all": {RunFilter{}, 23, "go0"}, "tool": {RunFilter{Framework: "rust"}, 3, "rust0"}, "outcome": {RunFilter{Outcome: []string{"skipped"}}, 4, "go0"},
		"tag": {RunFilter{Tag: []string{"slow"}}, 1, "go4"}, "project": {RunFilter{Project: []string{"arm"}}, 1, "go4"}, "file": {RunFilter{Spec: []string{"pkg2"}}, 3, "go2"},
		"two files": {RunFilter{Spec: []string{"pkg2", "pkg3"}}, 5, "go2"},
		"text":      {RunFilter{Text: "TEST1"}, 12, "go1"}, "slowest": {RunFilter{Framework: "go", Sort: SortSlowest}, 20, "go19"}, "worst": {RunFilter{Sort: SortWorst}, 23, "rust2"}, "nothing": {RunFilter{Text: "none"}, 0, ""},
	} {
		got := Pick(runs, c.f)
		if len(got) != c.total || got == nil || c.total > 0 && got[0].ID != c.first {
			t.Errorf("%s: %d tests, first %+v", name, len(got), got[:min(1, len(got))])
		}
	}
}
