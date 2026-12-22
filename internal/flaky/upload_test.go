package flaky

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

type uploaded struct {
	artifact string
	rerun    bool
	status   model.TestStatus
}

func rerunOf(attempt int, list ...uploaded) []Observation {
	start := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	before, after := start.Add(-time.Hour), start.Add(time.Minute)
	run := model.Run{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: attempt}, Workflow: "ci", SHA: "aaa", StartedAt: &start}
	cases := make([]model.TestCase, 0, len(list))
	for i, u := range list {
		c := model.TestCase{Suite: "pkg", Name: "TestA", Status: u.status, Artifact: u.artifact, ArtifactID: int64(i + 1), ArtifactAt: &before}
		if u.rerun {
			c.ArtifactAt = &after
		}
		cases = append(cases, c)
	}
	uploads := UploadsOf(run, cases)
	out := make([]Observation, 0, len(cases))
	for _, c := range cases {
		o := Observation{Repo: "o/r", Workflow: "ci", Suite: c.Suite, Name: c.Name, RunID: 1, Attempt: attempt, SHA: "aaa", At: start, Status: c.Status}
		o.Artifact, o.ArtifactID = uploads.Of(c)
		out = append(out, o)
	}
	return out
}

func TestARerunThatChangesTheResultIsFlakyWhateverTheArtifactName(t *testing.T) {
	t.Parallel()
	const pass, fail = model.TestPassed, model.TestFailed
	for name, tc := range map[string]struct {
		attempt int
		list    []uploaded
		flaky   bool
	}{
		"the same name":                           {2, []uploaded{{"junit", false, fail}, {"junit", true, pass}}, true},
		"the attempt closes the name":             {2, []uploaded{{"junit-1", false, fail}, {"junit-2", true, pass}}, true},
		"the attempt opens the name":              {2, []uploaded{{"1-junit", false, pass}, {"2-junit", true, fail}}, true},
		"a third attempt":                         {3, []uploaded{{"r-1", false, fail}, {"r-2", false, fail}, {"r-3", true, pass}}, true},
		"two earlier attempts":                    {3, []uploaded{{"r-1", false, fail}, {"r-2", false, pass}, {"r-3", true, pass}}, true},
		"a shard and the attempt":                 {2, []uploaded{{"r-1-1", false, pass}, {"r-2-1", false, fail}, {"r-2-2", true, pass}}, true},
		"the sampler on another runner":           {2, []uploaded{{"mitoshi-samples-test-1-GitHub_Actions_7", false, fail}, {"mitoshi-samples-test-2-GitHub_Actions_31", true, pass}}, true},
		"the sampler in a job with a number":      {2, []uploaded{{"mitoshi-samples-e2e-1-1-r_5", false, pass}, {"mitoshi-samples-e2e-2-1-r_6", false, fail}, {"mitoshi-samples-e2e-2-2-r_9", true, pass}}, true},
		"the result did not change":               {2, []uploaded{{"junit-1", false, fail}, {"junit-2", true, fail}}, false},
		"another shard ran again":                 {2, []uploaded{{"r-1-1", false, fail}, {"r-2-1", false, pass}, {"r-2-2", true, pass}}, false},
		"a shard that uploads for the first time": {2, []uploaded{{"r-1", false, fail}, {"r-3", false, fail}, {"r-2", true, pass}}, false},
		"an index that starts at zero":            {2, []uploaded{{"r-0", false, fail}, {"r-1", false, fail}, {"r-2", true, pass}}, false},
		"two numbers that both could be it":       {2, []uploaded{{"r-1-2", false, fail}, {"r-2-1", false, fail}, {"r-2-2", true, pass}}, false},
		"another version of the platform":         {2, []uploaded{{"node-20", false, fail}, {"node-22", true, pass}}, false},
		"another machine":                         {2, []uploaded{{"linux-1", false, fail}, {"mac-2", true, pass}}, false},
		"a sampler of another job":                {2, []uploaded{{"mitoshi-samples-unit-1-r_5", false, fail}, {"mitoshi-samples-e2e-2-r_6", true, pass}}, false},
		"machines of one attempt disagree":        {2, []uploaded{{"mitoshi-samples-test-2-r_5", true, fail}, {"mitoshi-samples-test-2-r_6", true, pass}, {"mitoshi-samples-test-1-r_1", false, fail}}, false},
		"two artifacts of a first attempt":        {1, []uploaded{{"r-1", false, fail}, {"r-2", true, pass}}, false},
		"a number too long to be an attempt":      {2, []uploaded{{"r-99999999999999999999", false, fail}, {"r-2", true, pass}}, false},
	} {
		if got := Rank(rerunOf(tc.attempt, tc.list...)); (len(got) == 1) != tc.flaky {
			t.Errorf("%s: flaky = %v, want %v", name, len(got) == 1, tc.flaky)
		}
	}
}

func TestUploadsOfNeedsTheTimes(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	cases := []model.TestCase{{Artifact: "r-1", ArtifactAt: &at}, {Artifact: "r-2", ArtifactID: 9}, {Name: "live"}}
	if got := UploadsOf(model.Run{RunRef: model.RunRef{Attempt: 2}}, cases); got != nil {
		t.Errorf("a run without a start time: got %v", got)
	}
	got := UploadsOf(model.Run{RunRef: model.RunRef{Attempt: 2}, StartedAt: &at}, cases)
	if name, id := got.Of(cases[1]); len(got) != 0 || name != "r-2" || id != 9 {
		t.Errorf("an artifact without a time stays apart: got %v", got)
	}
}
