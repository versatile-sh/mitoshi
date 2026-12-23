package server

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/sources"
)

func TestEveryServerShowsTheWorkflowsOfARepository(t *testing.T) {
	t.Parallel()
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/contents/.github/workflows/ci.yml":
			_, _ = fmt.Fprintf(w, `{"encoding":"base64","content":%q}`, base64.StdEncoding.EncodeToString([]byte("name: ci\n")))
		case "/repos/o/r/actions/workflows":
			_, _ = w.Write([]byte(`{"workflows":[{"id":1,"name":"ci","path":".github/workflows/ci.yml","state":"active"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gh.Close)
	client := github.NewClient("t", gh.URL)
	remote := github.NewDiagSource(github.NewSource(client), client, nil)
	team := &rotating{token: func(context.Context) (string, error) { return "t", nil }, apiURL: gh.URL}
	hub := newFakeHub()
	hub.view = graphView("o/r")
	hub.view.Run.WorkflowPath, hub.view.Run.SHA = ".github/workflows/ci.yml", strings.Repeat("a", 40)
	for name, deps := range map[string]Deps{
		"local": {Hub: hub, UI: testUI, Source: sources.Mux{Local: sources.DisabledSource{}, Remote: remote}, Workflows: workflowsOf(remote)},
		"team":  {Hub: hub, UI: testUI, Source: team, Workflows: team},
	} {
		h := New(deps, Options{Repos: []string{"o/r"}}).Handler()
		for path, shows := range map[string]string{
			"/api/run/workflow?repo=o/r&id=5&attempt=1": `"text":"name: ci\n"`,
			"/api/repo/workflows?repo=o/r":              `"path":".github/workflows/ci.yml"`,
		} {
			if rec := do(h, http.MethodGet, path, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), shows) {
				t.Errorf("%s server: %s = %d %s, want %s", name, path, rec.Code, rec.Body, shows)
			}
		}
	}
}

func TestWorkflowsAreNotFoundWhereNothingCanListThem(t *testing.T) {
	t.Parallel()
	none := sources.Mux{Local: sources.DisabledSource{}, Remote: sources.DisabledSource{}}
	h := New(Deps{Hub: newFakeHub(), UI: testUI, Source: none}, Options{Repos: []string{"o/r"}}).Handler()
	if rec := do(h, http.MethodGet, "/api/repo/workflows?repo=o/r", nil); rec.Code != http.StatusNotFound {
		t.Errorf("a server without a token answers %d", rec.Code)
	}
	gone := errors.New("no token")
	team := &rotating{token: func(context.Context) (string, error) { return "", gone }}
	_, text := team.WorkflowText(t.Context(), model.Run{})
	_, list := team.RepoWorkflows(t.Context(), "o/r")
	if !errors.Is(text, gone) || !errors.Is(list, gone) {
		t.Errorf("without a token: %v and %v", text, list)
	}
}
