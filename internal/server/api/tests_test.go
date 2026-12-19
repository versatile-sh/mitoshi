package api

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func runOf(repo string, id int64, sha string, cases ...model.TestCase) runTests {
	return runTests{
		Run:   model.Run{RunRef: model.RunRef{Repo: repo, ID: id}, Workflow: "ci", SHA: sha},
		Tests: model.RunTests{Cases: cases, Artifacts: 1},
	}
}

func TestBuildTestsRanksSlowFailingAndFlaky(t *testing.T) {
	t.Parallel()
	pass := func(name string, d float64) model.TestCase {
		return model.TestCase{Suite: "s", Name: name, DurationS: d, Status: model.TestPassed}
	}
	fail := func(name string) model.TestCase {
		return model.TestCase{Suite: "s", Name: name, DurationS: 1, Status: model.TestFailed}
	}
	rep := buildTests([]runTests{
		runOf("o/r", 1, "a", pass("slow", 9), pass("fast", 1), fail("broken"), fail("rerun")),
		runOf("o/r", 2, "a", pass("slow", 11), pass("fast", 1), fail("broken"), pass("rerun", 1)),
		runOf("o/r", 3, "b", model.TestCase{Suite: "s", Name: "retry", Status: model.TestPassed, Flaky: true}),
		{Run: model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 4}, Workflow: "ci"}, Tests: model.RunTests{Cases: []model.TestCase{}}},
	}, nil)
	if len(rep.Slowest) == 0 || rep.Slowest[0].Name != "slow" || rep.Slowest[0].P95S != 11 {
		t.Fatalf("slowest = %+v", rep.Slowest)
	}
	if len(rep.Failing) != 2 || rep.Failing[0].Name != "broken" || rep.Failing[0].Failed != 2 {
		t.Fatalf("failing = %+v", rep.Failing)
	}
	names := map[string]int{}
	for _, f := range rep.Flaky {
		names[f.Name] = f.Flaky
	}
	if names["rerun"] != 1 || names["retry"] != 1 || names["broken"] != 0 {
		t.Fatalf("flaky = %+v", rep.Flaky)
	}
	c := rep.Coverage
	if c.RunsScanned != 4 || c.RunsWithReports != 3 || c.RunsWithoutReports != 1 || c.Cases != 9 {
		t.Fatalf("coverage = %+v", c)
	}
}

func TestBuildTestsEmptyListsAreNotNull(t *testing.T) {
	t.Parallel()
	rep := buildTests(nil, nil)
	if rep.Slowest == nil || rep.Failing == nil || rep.Flaky == nil {
		t.Fatalf("report = %+v", rep)
	}
}

func TestBuildTestsListsQuarantinedTestsApartAndKeepsThemSlow(t *testing.T) {
	t.Parallel()
	runOf := func(id int64, sha string, cases ...model.TestCase) runTests {
		return runTests{
			Run:   model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id}, Workflow: "ci", SHA: sha},
			Tests: model.RunTests{Cases: cases, Artifacts: 1},
		}
	}
	fail := model.TestCase{Suite: "s", Name: "known", DurationS: 9, Status: model.TestFailed}
	other := model.TestCase{Suite: "s", Name: "new", DurationS: 1, Status: model.TestFailed}
	rep := buildTests([]runTests{runOf(1, "a", fail, other), runOf(2, "b", fail, other)}, func(ts model.TestStat) bool { return ts.Name == "known" })
	if len(rep.Failing) != 1 || rep.Failing[0].Name != "new" {
		t.Fatalf("failing = %+v", rep.Failing)
	}
	if len(rep.Quarantined) != 1 || rep.Quarantined[0].Name != "known" || rep.Quarantined[0].Failed != 2 {
		t.Fatalf("quarantined = %+v", rep.Quarantined)
	}
	if len(rep.Slowest) == 0 || rep.Slowest[0].Name != "known" {
		t.Fatalf("a quarantined test still counts for the slowest list: %+v", rep.Slowest)
	}
}
