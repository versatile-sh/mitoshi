package flaky

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func TestRankIgnoresShardsAndProjectsOfOneRun(t *testing.T) {
	t.Parallel()
	from := func(o Observation, project, artifact string, id int64) Observation {
		o.Project, o.Artifact, o.ArtifactID = project, artifact, id
		return o
	}
	fail, pass := obs("o/r", "TestA", 1, "aaa", model.TestFailed, 0), obs("o/r", "TestA", 1, "aaa", model.TestPassed, 0)
	for name, in := range map[string][]Observation{
		"two shards":   {from(fail, "", "results-1", 1), from(pass, "", "results-2", 2)},
		"two browsers": {from(fail, "chromium", "results", 1), from(pass, "firefox", "results", 1)},
		"two browsers in two runs": {
			from(fail, "chromium", "r", 1), from(obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1), "firefox", "r", 2),
		},
		"two shards in two runs": {
			from(fail, "", "linux", 1), from(pass, "", "mac", 2),
			from(obs("o/r", "TestA", 2, "aaa", model.TestFailed, 1), "", "linux", 3), from(obs("o/r", "TestA", 2, "aaa", model.TestPassed, 1), "", "mac", 4),
		},
	} {
		if got := Rank(in); len(got) != 0 {
			t.Errorf("%s: ranked as flaky: %+v", name, got)
		}
	}
	rerun := []Observation{from(fail, "", "results-1", 1), from(pass, "", "results-1", 9)}
	if got := Rank(rerun); len(got) != 1 || got[0].Flips != 1 {
		t.Errorf("an artifact uploaded again by a rerun that changed the result is flaky, got %+v", got)
	}
}

func TestHistoryMarksFlipsPerProject(t *testing.T) {
	t.Parallel()
	a, b := obs("o/r", "TestA", 1, "aaa", model.TestFailed, 0), obs("o/r", "TestA", 1, "aaa", model.TestPassed, 0)
	a.Project, b.Project = "chromium", "firefox"
	h := History([]Observation{a, b}, "o/r", "pkg", "TestA")
	if len(h) != 2 || h[0].Flip || h[1].Flip || h[0].Project == h[1].Project {
		t.Fatalf("history = %+v", h)
	}
}
