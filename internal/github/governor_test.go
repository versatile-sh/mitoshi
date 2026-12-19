package github

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestGovernorLeavesTheRestOfTheLimitToTheOperator(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	reset := now.Add(30 * time.Minute)
	g.Observe(5000, 5000, reset)
	if s := g.Snapshot(); s.Floor != 4000 || s.Paused || s.Stretch != 1 {
		t.Fatalf("full budget = %+v", s)
	}
	g.Observe(5000, 4000+inflightMargin, reset)
	if p := g.Pace(); !p.Paused || !p.Until.Equal(reset) {
		t.Fatalf("at the floor = %+v, want paused until the reset", p)
	}
}

func TestGovernorStretchesIntervalsProgressivelyAsTheBudgetRunsOut(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	reset := now.Add(time.Hour)
	last := 1.0
	for _, remaining := range []int{4900, 4700, 4500, 4300, 4150, 4050} {
		g.Observe(5000, remaining, reset)
		p := g.Pace()
		if p.Paused {
			t.Fatalf("paused at %d remaining", remaining)
		}
		if p.Stretch < last {
			t.Fatalf("stretch fell from %.2f to %.2f at %d remaining", last, p.Stretch, remaining)
		}
		last = p.Stretch
	}
	if last <= 4 {
		t.Fatalf("stretch near the floor = %.2f, want a clear slow-down", last)
	}
	if last > maxStretch {
		t.Fatalf("stretch %.2f above the cap %.0f", last, maxStretch)
	}
}

func TestGovernorResumesWhenTheWindowResets(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	g.Observe(5000, 3900, now.Add(10*time.Minute))
	if !g.Pace().Paused {
		t.Fatal("below the floor but not paused")
	}
	now = now.Add(10*time.Minute + time.Second)
	if p := g.Pace(); p.Paused || p.Stretch != 1 {
		t.Fatalf("after the reset = %+v", p)
	}
}

func TestGovernorDefaultsAndIgnoresUnknownRates(t *testing.T) {
	t.Parallel()
	g := NewGovernor(0, nil)
	if g.Percent() != DefaultBudgetPercent {
		t.Fatalf("percent = %d", g.Percent())
	}
	g.Observe(0, -1, time.Time{})
	if p := g.Pace(); p.Paused || p.Stretch != 1 {
		t.Fatalf("pace before any response = %+v", p)
	}
}

func TestClientRefusesRequestsWhilePausedAndReadsTheRateHeaders(t *testing.T) {
	t.Parallel()
	srv := newRateServer(1000, 805)
	defer srv.Close()
	g := NewGovernor(20, nil)
	c := NewClient("tok", srv.URL)
	c.SetGovernor(g)
	var out struct{}
	if err := c.GetJSON(t.Context(), "/repos/o/r/x", &out); err != nil {
		t.Fatal(err)
	}
	if s := g.Snapshot(); s.Limit != 1000 || s.Remaining != 804 || !s.Paused {
		t.Fatalf("snapshot = %+v", s)
	}
	before := srv.hits()
	err := c.GetJSON(t.Context(), "/repos/o/r/y", &out)
	if _, ok := err.(*RateLimitError); !ok {
		t.Fatalf("err = %v, want a rate limit error without a request", err)
	}
	if srv.hits() != before {
		t.Fatal("a request was sent while the budget was spent")
	}
}

func TestGovernorMetricsExposeFloorPauseAndStretch(t *testing.T) {
	g := NewGovernor(20, nil)
	g.Observe(5000, 4100, time.Now().Add(time.Hour))
	c := NewClient("tok", "http://127.0.0.1:1")
	c.SetGovernor(g)
	var buf bytes.Buffer
	WriteGovernorMetrics(&buf)
	for _, want := range []string{"mitoshi_github_budget_floor{", "mitoshi_github_budget_paused{", "mitoshi_github_budget_stretch{"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("metrics lack %s: %s", want, buf.String())
		}
	}
}
