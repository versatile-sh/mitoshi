// Package flaky finds the tests that failed and passed on the same commit and ranks them by how often that happens.
package flaky

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// MaxHistory caps the observations returned for one test.
const MaxHistory = 100

// Observation is one test case read from the report of one run.
// InReport is true when the report itself shows a rerun of the case that failed then passed.
type Observation struct {
	Repo     string
	Workflow string
	Suite    string
	Name     string
	File     string
	RunID    int64
	Attempt  int
	Number   int
	SHA      string
	Branch   string
	At       time.Time
	Status   model.TestStatus
	InReport bool

	Project    string
	Artifact   string
	ArtifactID int64
}

type testKey struct{ repo, suite, project, name string }

type commitKey struct{ workflow, sha string }

type commitState struct {
	tally    *Tally
	inReport bool
	last     time.Time
}

func (c commitState) flipped() bool { return c.inReport || c.tally.Mixed() }

func (o Observation) failing() bool {
	return o.Status == model.TestFailed || o.Status == model.TestError
}

func (o Observation) key() testKey { return testKey{o.Repo, o.Suite, o.Project, o.Name} }

func (o Observation) commit() commitKey {
	if o.SHA == "" {
		return commitKey{o.Workflow, "run:" + strconv.FormatInt(o.RunID, 10)}
	}
	return commitKey{o.Workflow, o.SHA}
}

func fold(obs []Observation) map[commitKey]commitState {
	out := map[commitKey]commitState{}
	for _, o := range obs {
		if o.Status == model.TestSkipped {
			continue
		}
		c := out[o.commit()]
		if c.tally == nil {
			c.tally = &Tally{}
		}
		c.tally.Add(o.RunID, o.Artifact, o.ArtifactID, o.failing())
		c.inReport = c.inReport || o.InReport
		if o.At.After(c.last) {
			c.last = o.At
		}
		out[o.commit()] = c
	}
	return out
}

// Rank returns the tests with at least one flip, flakiest first: most flips, then highest flip rate, then most recent flip.
// A flip is a commit of one workflow where the test failed in one report and passed in another, or where a report shows it failing then passing.
func Rank(obs []Observation) []model.FlakyTest {
	groups := map[testKey][]Observation{}
	for _, o := range obs {
		groups[o.key()] = append(groups[o.key()], o)
	}
	out := make([]model.FlakyTest, 0, len(groups))
	for k, g := range groups {
		t := model.FlakyTest{Repo: k.repo, Suite: k.suite, Project: k.project, Name: k.name}
		newest := g[0]
		for _, o := range g {
			t.Runs++
			if o.At.After(t.LastSeen) || (o.At.Equal(t.LastSeen) && o.RunID > newest.RunID) {
				t.LastSeen, newest = o.At, o
			}
			if t.File == "" {
				t.File = o.File
			}
		}
		t.Workflow = newest.Workflow
		for _, c := range fold(g) {
			t.SHAs++
			if c.flipped() {
				t.Flips++
				if c.last.After(t.LastFlip) {
					t.LastFlip = c.last
				}
			}
		}
		if t.Flips == 0 {
			continue
		}
		t.FlipRate = float64(t.Flips) / float64(t.SHAs)
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b model.FlakyTest) int {
		return cmp.Or(
			cmp.Compare(b.Flips, a.Flips),
			cmp.Compare(b.FlipRate, a.FlipRate),
			b.LastFlip.Compare(a.LastFlip),
			strings.Compare(a.Repo+"\x00"+a.Suite+"\x00"+a.Name+"\x00"+a.Project, b.Repo+"\x00"+b.Suite+"\x00"+b.Name+"\x00"+b.Project),
		)
	})
	return out
}

// History returns the observations of one test under every project, newest first and at most MaxHistory, each marked when its commit flipped in that project.
func History(obs []Observation, repo, suite, name string) []model.FlakyObservation {
	var own []Observation
	projects := map[string][]Observation{}
	for _, o := range obs {
		if o.Repo == repo && o.Suite == suite && o.Name == name {
			own = append(own, o)
			projects[o.Project] = append(projects[o.Project], o)
		}
	}
	commits := map[string]map[commitKey]commitState{}
	for p, list := range projects {
		commits[p] = fold(list)
	}
	out := make([]model.FlakyObservation, 0, len(own))
	for _, o := range own {
		out = append(out, model.FlakyObservation{
			RunID: o.RunID, Attempt: o.Attempt, RunNumber: o.Number, Project: o.Project, SHA: o.SHA, Workflow: o.Workflow, Branch: o.Branch, At: o.At,
			Status: o.Status, Flip: commits[o.Project][o.commit()].flipped(), Retried: o.InReport,
		})
	}
	slices.SortFunc(out, func(a, b model.FlakyObservation) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(b.RunID, a.RunID))
	})
	if len(out) > MaxHistory {
		out = out[:MaxHistory]
	}
	return out
}
