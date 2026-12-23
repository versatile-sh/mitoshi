package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/github"
)

func readBudget(t *testing.T, o Options) RequestBudget {
	t.Helper()
	s := newTestServer(t, newFakeHub(), nil, o)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/github/budget", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var got RequestBudget
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheBudgetSaysWhatGitHubStillAcceptsThisHour(t *testing.T) {
	reset := time.Date(2026, 12, 22, 21, 42, 0, 0, time.UTC)
	gov := github.NewGovernor(10, func() time.Time { return reset.Add(-time.Hour) })
	gov.Observe(5000, 4212, reset, true)
	status := func(context.Context) github.Status {
		return github.Status{Connected: true, Rate: &github.RateStatus{Limit: 5000, Remaining: 4212, Reset: reset}}
	}
	got := readBudget(t, Options{Budget: requestBudget(status, gov)})
	if got.Rate == nil || got.Rate.Remaining != 4212 || !got.Rate.Reset.Equal(reset) {
		t.Fatalf("rate = %+v", got.Rate)
	}
	if got.Share == nil || *got.Share != (RequestShare{Percent: 10, Limit: 500, Spent: 1}) {
		t.Fatalf("share = %+v", got.Share)
	}
}

func TestTheBudgetIsEmptyWithoutALimitToShow(t *testing.T) {
	unlimited := func(context.Context) github.Status { return github.Status{Connected: true} }
	for name, o := range map[string]Options{
		"no credential": {Budget: requestBudget(nil, nil)},
		"no limit":      {Budget: requestBudget(unlimited, github.NewGovernor(10, nil))},
	} {
		if got := readBudget(t, o); got.Rate != nil || got.Share != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestThePageDoesNotWaitForGitHubToCountItsRequests(t *testing.T) {
	var held bool
	readBudget(t, Options{Budget: func(ctx context.Context) RequestBudget {
		held = github.HeldFirst(ctx)
		return RequestBudget{}
	}})
	if !held {
		t.Error("the page waits for the count although the last one is held")
	}
}
