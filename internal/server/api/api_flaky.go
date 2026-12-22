package api

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/flaky"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

const flakyTopN = 50

func observationsOf(runs []runTests) []flaky.Observation {
	var out []flaky.Observation
	for _, rt := range runs {
		if rt.Tests.Artifacts == 0 {
			continue
		}
		at := rt.Run.CreatedAt
		if rt.Run.CompletedAt != nil {
			at = *rt.Run.CompletedAt
		}
		uploads := flaky.UploadsOf(rt.Run, rt.Tests.Cases)
		for _, c := range rt.Tests.Cases {
			artifact, execution := uploads.Of(c)
			out = append(out, flaky.Observation{
				Repo: rt.Run.Repo, Workflow: rt.Run.Workflow, Suite: c.Suite, Name: c.Name, File: c.File,
				RunID: rt.Run.ID, Attempt: rt.Run.Attempt, SHA: rt.Run.SHA, Branch: rt.Run.Branch, At: at,
				Status: c.Status, InReport: c.Flaky, Project: c.Project, Artifact: artifact, ArtifactID: execution,
			})
		}
	}
	return out
}

func scanCoverage(scan testScan) model.TestsCoverage {
	var c model.TestsCoverage
	for _, rt := range scan.runs {
		c.RunsScanned++
		if rt.Tests.Artifacts == 0 {
			c.RunsWithoutReports++
			addSkipped(&c, rt.Tests)
			continue
		}
		c.RunsWithReports++
		addSkipped(&c, rt.Tests)
		c.Cases += len(rt.Tests.Cases)
	}
	return scan.coverage(c)
}

// Flaky serves the tests that failed and passed on the same commit, flakiest first, for one repository or every readable one, and apart every quarantined test.
// A test whose quarantine ended is in both lists.
func (s *Handlers) Flaky(w http.ResponseWriter, r *http.Request) {
	scan, ok := s.scanRequest(w, r)
	if !ok {
		return
	}
	ranked := flaky.Rank(observationsOf(scan.runs))
	aside := s.quarantines(r.Context(), scan.repos)
	rep := model.FlakyReport{Tests: []model.FlakyTest{}, Quarantined: []model.FlakyTest{}, Coverage: scanCoverage(scan)}
	seen := map[string]bool{}
	for _, t := range ranked {
		if e := aside[strings.ToLower(t.Repo)].Find(t.Suite, t.Name); e != nil {
			t.Quarantined, t.Quarantine = e.Holds(), e
			seen[strings.ToLower(t.Repo)+"\x00"+e.Key()] = true
			rep.Quarantined = append(rep.Quarantined, t)
		}
		if !t.Quarantined && len(rep.Tests) < flakyTopN {
			rep.Tests = append(rep.Tests, t)
		}
	}
	for _, repo := range scan.repos {
		for _, e := range s.quarantineOf(r.Context(), repo) {
			if !seen[strings.ToLower(repo)+"\x00"+e.Key()] {
				rep.Quarantined = append(rep.Quarantined, model.FlakyTest{Repo: repo, Suite: e.Suite, Name: e.Name, File: e.File, Quarantined: !e.Expired, Quarantine: &e})
			}
		}
	}
	slices.SortStableFunc(rep.Quarantined, func(a, b model.FlakyTest) int {
		return cmp.Or(cmp.Compare(b.Flips, a.Flips), strings.Compare(a.Repo+"\x00"+a.Suite+"\x00"+a.Name, b.Repo+"\x00"+b.Suite+"\x00"+b.Name))
	})
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// FlakyHistory serves every observation of one test (repo, suite and name are required), newest first.
func (s *Handlers) FlakyHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, suite, name := q.Get("repo"), q.Get("suite"), q.Get("name")
	if repo == "" || name == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo and name are required")
		return
	}
	scan, ok := s.scanRequest(w, r)
	if !ok {
		return
	}
	h := model.FlakyHistory{
		Repo: repo, Suite: suite, Name: name, Coverage: scanCoverage(scan),
		Observations: flaky.History(observationsOf(scan.runs), repo, suite, name),
	}
	h.Quarantine = s.quarantines(r.Context(), []string{repo})[strings.ToLower(repo)].Find(suite, name)
	httpx.WriteJSON(w, http.StatusOK, h)
}
