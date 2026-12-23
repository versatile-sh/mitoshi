package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/answers"
)

type runRefreshHub struct {
	refreshHub
	runs   []string
	person bool
	err    error
}

func (h *runRefreshHub) RefreshRun(ctx context.Context, repo string, id int64, attempt int) (model.RunView, error) {
	h.runs, h.person = append(h.runs, fmt.Sprintf("%s#%d/%d", repo, id, attempt)), github.Asked(ctx)
	return model.RunView{}, h.err
}

func (h *runRefreshHub) Sync(repo string) (model.RepoSync, bool) {
	return model.RepoSync{Repo: repo, Stored: 4}, true
}

func TestRefreshOfARunAsksForThatRunAlone(t *testing.T) {
	t.Parallel()
	hub := &runRefreshHub{refreshHub: refreshHub{fakeHub: newFakeHub()}}
	h := New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/a"}}).Handler()
	rec := do(h, http.MethodPost, "/api/refresh?repo=o/a&id=7&attempt=2", nil)
	var got []model.RepoSync
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s (%v)", rec.Code, rec.Body, err)
	}
	if len(got) != 1 || got[0].Repo != "o/a" || got[0].Stored != 4 {
		t.Errorf("refresh = %+v, want how fresh the runs of the repository are", got)
	}
	if !slices.Equal(hub.runs, []string{"o/a#7/2"}) || len(hub.asked) != 0 {
		t.Errorf("asked for the runs %v and the repositories %v, want the run alone", hub.runs, hub.asked)
	}
	if hub.person {
		t.Error("a request that does not say so was taken for a person who pressed refresh")
	}
	do(h, http.MethodPost, "/api/refresh?repo=o/a&id=7&attempt=2", func(r *http.Request) { r.Header.Set(answers.Header, answers.Fresh) })
	if len(hub.runs) != 2 || !hub.person {
		t.Errorf("a person who pressed refresh: %v, for a person %v", hub.runs, hub.person)
	}
}

func TestRefreshOfARunSaysWhyItWasNotDone(t *testing.T) {
	t.Parallel()
	soon := time.Now().Add(time.Minute)
	for _, tc := range []struct {
		name, query string
		err         error
		want, asked int
	}{
		{"the limit of GitHub is reached", "repo=o/a&id=7", &github.RateLimitError{Reset: soon}, http.StatusTooManyRequests, 1},
		{"the run is gone", "repo=o/a&id=7", &github.APIError{Status: http.StatusNotFound}, http.StatusNotFound, 1},
		{"GitHub does not answer", "repo=o/a&id=7", errors.New("no route"), http.StatusBadGateway, 1},
		{"a run without a number", "repo=o/a&id=last", nil, http.StatusBadRequest, 0},
		{"a repository that is not followed", "repo=o/secret&id=7", nil, http.StatusNotFound, 0},
	} {
		hub := &runRefreshHub{refreshHub: refreshHub{fakeHub: newFakeHub()}, err: tc.err}
		h := New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/a"}}).Handler()
		if rec := do(h, http.MethodPost, "/api/refresh?"+tc.query, nil); rec.Code != tc.want || len(hub.runs) != tc.asked {
			t.Errorf("%s: %d after %d reads, want %d after %d", tc.name, rec.Code, len(hub.runs), tc.want, tc.asked)
		}
	}
}

func TestRefreshOfARunReadsItsRepositoryWhereRunsAreNotReadAlone(t *testing.T) {
	t.Parallel()
	hub := &refreshHub{fakeHub: newFakeHub()}
	h := New(Deps{Hub: hub, UI: testUI}, Options{Repos: []string{"o/a"}}).Handler()
	if rec := do(h, http.MethodPost, "/api/refresh?repo=o/a&id=7", nil); rec.Code != http.StatusOK || !slices.Equal(hub.asked, []string{"o/a"}) {
		t.Errorf("status = %d, asked %v", rec.Code, hub.asked)
	}
}
