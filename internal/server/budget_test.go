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

func TestTheBudgetShowsTheNewestNumbersOfGitHub(t *testing.T) {
	reset := time.Date(2026, 12, 22, 21, 42, 0, 0, time.UTC)
	rate := func(left int, reset time.Time) github.RateStatus {
		return github.RateStatus{Limit: 5000, Remaining: left, Reset: reset}
	}
	for name, tt := range map[string]struct {
		probed github.RateStatus
		seen   int
		until  time.Time
		want   github.RateStatus
	}{
		"an answer came after the last look at the limit": {rate(4998, reset), 4950, reset, rate(4950, reset)},
		"another program spent since the last answer":     {rate(4000, reset), 4950, reset, rate(4000, reset)},
		"the look is from the hour before":                {rate(12, reset.Add(-time.Hour)), 4950, reset, rate(4950, reset)},
		"the answer is from the hour before":              {rate(4999, reset), 12, reset.Add(-time.Hour), rate(4999, reset)},
	} {
		gov := github.NewGovernor(10, func() time.Time { return reset.Add(-2 * time.Hour) })
		gov.Observe(5000, tt.seen, tt.until, true)
		got := requestBudget(func(context.Context) github.Status { return github.Status{Rate: &tt.probed} }, gov)(t.Context())
		if got.Rate == nil || *got.Rate != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got.Rate, tt.want)
		}
	}
}

func TestTheBudgetIsEmptyWithoutALimitToShow(t *testing.T) {
	budget := func(st github.Status) Options {
		return Options{Budget: requestBudget(func(context.Context) github.Status { return st }, github.NewGovernor(10, nil))}
	}
	for name, c := range map[string]struct {
		o    Options
		want RequestBudget
	}{
		"no credential":                       {Options{Budget: requestBudget(nil, nil)}, RequestBudget{}},
		"GitHub did not answer":               {budget(github.Status{Problem: "unreachable"}), RequestBudget{}},
		"a GitHub that counts no requests":    {budget(github.Status{Connected: true, NoLimit: true}), RequestBudget{NoLimit: true}},
		"GitHub said nothing about its limit": {budget(github.Status{Connected: true}), RequestBudget{}},
	} {
		if got := readBudget(t, c.o); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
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
