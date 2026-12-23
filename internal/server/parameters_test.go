package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/remote"
	"github.com/versatile-sh/mitoshi/internal/server/aiapi"
)

func TestAReadRefusesAParameterItDoesNotTake(t *testing.T) {
	h := newTestServer(t, newFakeHub(), &fakeStore{}, Options{}).Handler()
	for target, want := range map[string]string{
		"/api/runs?repo=o/r&limt=5":             `unknown parameter "limt", did you mean "limit"?`,
		"/api/runs?repo=o/r&limit=100000":       `limit must be a whole number from 1 to 200, not "100000"`,
		"/api/logs?q=panic":                     `unknown parameter "q", did you mean "query"?`,
		"/api/tests/profile?repo=o/r&runs=1000": `runs must be a whole number from 1 to 100, not "1000"`,
		"/api/interface?actor=octocat":          `unknown parameter "actor"; /api/interface takes since, until, repo, org, workflow, ref, list and format`,
	} {
		rec := do(h, http.MethodGet, target, nil)
		var p model.Problem
		if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusBadRequest || p.Code != "bad_request" || p.Detail != want {
			t.Errorf("%s: %d %s, %v", target, rec.Code, rec.Body, err)
		}
	}
	for _, target := range []string{"/api/runs?repo=o/r&limit=200&branch=", "/badge/o/r.svg?cache=1", "/card/mitoshi.png?v=2", "/runs?anything=1"} {
		if rec := do(h, http.MethodGet, target, nil); rec.Code == http.StatusBadRequest {
			t.Errorf("%s is refused: %s", target, rec.Body)
		}
	}
}

func TestTheLinkOfAnAssistantAnswerCanBeOpened(t *testing.T) {
	h := newTestServer(t, newFakeHub(), &fakeStore{}, Options{}).Handler()
	const list = `{"repo":"o/r","branch":"main","workflow":"ci","query":"panic","number":7,"deploy":"branch:main","since":"7d","until":"1d","limit":5000}`
	const run = `{"url":"https://github.com/o/r/actions/runs/12/attempts/2"}`
	for tool, input := range map[string]string{
		"list_runs": list, "get_trend": list, "get_insights": list, "get_cost": list, "get_tuning": list, "get_delivery": list, "search_logs": list, "get_pr": list,
		"get_run": run, "get_diagnosis": run, "analyze_run": run, "get_findings": run,
	} {
		ref := aiapi.RefFor(tool, json.RawMessage(input))
		if ref == nil {
			t.Errorf("%s has no link", tool)
			continue
		}
		q := url.Values{}
		for name, value := range ref.Query {
			q.Set(name, value)
		}
		if rec := do(h, http.MethodGet, ref.Path+"?"+q.Encode(), nil); rec.Code == http.StatusBadRequest {
			t.Errorf("%s: %s?%s is refused: %s", tool, ref.Path, q.Encode(), rec.Body)
		}
	}
	if q := aiapi.RefFor("search_logs", json.RawMessage(list)).Query["query"]; q != `panic repo:"o/r"` {
		t.Errorf("the link of a search in one repository searches for %q", q)
	}
}

func TestTheTerminalAsksOnlyForWhatTheServerTakes(t *testing.T) {
	srv := httptest.NewServer(newTestServer(t, newFakeHub(), &fakeStore{}, Options{}).Handler())
	defer srv.Close()
	c := remote.New(srv.URL, remote.Credential{})
	ctx, ref := t.Context(), model.RunRef{Provider: "github", Repo: "o/r", ID: 12, Attempt: 2}
	for name, ask := range map[string]func() error{
		"repositories": func() error { _, err := c.Repos(ctx); return err },
		"runs":         func() error { _, err := c.Runs(ctx, ref.Repo); return err },
		"runs of a branch": func() error {
			_, err := c.ListRuns(ctx, ref.Repo, model.ListOptions{Workflow: "ci", Branch: "main", Limit: 1000})
			return err
		},
		"runs of a commit": func() error { _, err := c.RunsOf(ctx, ref.Repo, "abc"); return err },
		"run":              func() error { _, err := c.RunView(ctx, ref.Repo, ref.ID, ref.Attempt); return err },
		"pull requests":    func() error { _, err := c.PullRequests(ctx, ref.Repo, "open", 50); return err },
		"pull request":     func() error { _, err := c.PullRequest(ctx, ref.Repo, 7); return err },
		"comparison":       func() error { _, err := c.Comparison(ctx, ref); return err },
		"causes":           func() error { _, err := c.Causes(ctx, ref); return err },
		"quarantine":       func() error { _, err := c.Quarantine(ctx, ref.Repo); return err },
		"tests":            func() error { _, err := c.Tests(ctx, ref.Repo, testsSince); return err },
	} {
		if answer, ok := errors.AsType[*remote.StatusError](ask()); ok && (answer.Code == http.StatusBadRequest || strings.Contains(answer.Detail, "parameter")) {
			t.Errorf("%s: %v", name, answer)
		}
	}
}
