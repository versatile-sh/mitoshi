package github

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func spend(g *Governor, n, limit, remaining int, reset time.Time) {
	for range n {
		g.Observe(limit, remaining, reset, true)
	}
}

func TestGovernorPausesBackgroundOnlyWhenItsOwnShareIsSpent(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	reset := now.Add(30 * time.Minute)
	g.Observe(5000, 5000, reset, false)
	if s := g.Snapshot(); s.Allowance != 1000 || s.Paused || s.Stretch != 1 {
		t.Fatalf("full budget = %+v", s)
	}
	spend(g, 1000-inflightMargin, 5000, 3000, reset)
	if p := g.Pace(); !p.Paused || p.Exhausted || !p.Until.Equal(reset) {
		t.Fatalf("own share spent = %+v, want paused until the reset and not exhausted", p)
	}
}

func TestGovernorSetPercentKeepsWhatWasSpent(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(10, func() time.Time { return now })
	reset := now.Add(30 * time.Minute)
	spend(g, 500, 5000, 4000, reset)
	if p := g.Pace(); !p.Paused {
		t.Fatalf("ten percent spent = %+v, want paused", p)
	}
	g.SetPercent(50)
	if p := g.Pace(); p.Paused || g.Percent() != 50 {
		t.Fatalf("half of the limit = %+v, want it to go on", p)
	}
	g.SetPercent(5)
	if p := g.Pace(); !p.Paused {
		t.Fatalf("five percent = %+v, what was spent is forgotten", p)
	}
	if g.SetPercent(0); g.Percent() != DefaultBudgetPercent {
		t.Fatalf("percent = %d, want the default", g.Percent())
	}
}

func TestGovernorIgnoresWhatOtherToolsSpentOfTheToken(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	reset := now.Add(30 * time.Minute)
	spend(g, 4, 5000, 2350, reset)
	if p := g.Pace(); p.Paused || p.Stretch != 1 {
		t.Fatalf("pace with 4 own requests and a low token = %+v, want untouched", p)
	}
	if _, ok := g.Exhaustion(); ok {
		t.Fatal("a token at 2350 of 5000 is not exhausted")
	}
}

func TestGovernorStretchesIntervalsProgressivelyAsItsShareRunsOut(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	reset := now.Add(time.Hour)
	last := 1.0
	for range 9 {
		spend(g, 100, 5000, 4000, reset)
		p := g.Pace()
		if p.Paused {
			break
		}
		if p.Stretch < last {
			t.Fatalf("stretch fell from %.2f to %.2f", last, p.Stretch)
		}
		last = p.Stretch
	}
	if last <= 2 || last > maxStretch {
		t.Fatalf("stretch near the share = %.2f, want a clear slow-down within the cap", last)
	}
}

func TestGovernorCountsAgainFromZeroWhenTheWindowResets(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	g := NewGovernor(20, func() time.Time { return now })
	first := now.Add(10 * time.Minute)
	spend(g, 1000, 5000, 4000, first)
	if !g.Pace().Paused {
		t.Fatal("share spent but not paused")
	}
	now = now.Add(10*time.Minute + time.Second)
	if p := g.Pace(); p.Paused || p.Stretch != 1 {
		t.Fatalf("after the reset = %+v", p)
	}
	g.Observe(5000, 4999, now.Add(time.Hour), true)
	if s := g.Snapshot(); s.Spent != 1 || s.Paused {
		t.Fatalf("new window = %+v", s)
	}
}

func TestGovernorFreeAnswersDoNotCount(t *testing.T) {
	t.Parallel()
	g := NewGovernor(20, nil)
	for range 50 {
		g.Observe(5000, 4000, time.Now().Add(time.Hour), false)
	}
	if s := g.Snapshot(); s.Spent != 0 {
		t.Fatalf("spent = %d, want 0 for conditional answers", s.Spent)
	}
}

func TestGovernorDefaultsAndIgnoresUnknownRates(t *testing.T) {
	t.Parallel()
	g := NewGovernor(0, nil)
	if g.Percent() != DefaultBudgetPercent {
		t.Fatalf("percent = %d", g.Percent())
	}
	g.Observe(0, -1, time.Time{}, false)
	if p := g.Pace(); p.Paused || p.Stretch != 1 {
		t.Fatalf("pace before any response = %+v", p)
	}
}

func TestClientSendsRequestsEvenWhenTheBackgroundShareIsSpent(t *testing.T) {
	t.Parallel()
	srv := newRateServer(1000, 900)
	defer srv.Close()
	g := NewGovernor(20, nil)
	c := NewClient("tok", srv.URL)
	c.SetGovernor(g)
	var out struct{}
	for range 250 {
		if err := c.GetJSON(t.Context(), "/repos/o/r/x", &out); err != nil {
			t.Fatal(err)
		}
	}
	if s := g.Snapshot(); !s.Paused || s.Exhausted {
		t.Fatalf("snapshot = %+v, want background paused", s)
	}
	before := srv.hits()
	if err := c.GetJSON(t.Context(), "/repos/o/r/y", &out); err != nil {
		t.Fatalf("a request asked for by a person failed: %v", err)
	}
	if srv.hits() != before+1 {
		t.Fatal("the request was not sent")
	}
}

func TestAskingGitHubForTheLimitIsNotSpent(t *testing.T) {
	t.Parallel()
	srv := newRateServer(1000, 900)
	defer srv.Close()
	g := NewGovernor(20, nil)
	c := NewClient("tok", srv.URL)
	c.SetGovernor(g)
	for _, step := range []struct {
		path string
		want int
	}{{"/rate_limit", 0}, {"/repos/o/r", 1}, {"/rate_limit", 1}, {"/repos/o/rate_limit/pulls", 2}} {
		resp, err := c.Get(t.Context(), step.path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if s := g.Snapshot(); s.Spent != step.want {
			t.Errorf("after %s: %d spent, want %d", step.path, s.Spent, step.want)
		}
	}
}

func TestClientRefusesOnlyWhenGitHubItselfIsExhausted(t *testing.T) {
	t.Parallel()
	srv := newRateServer(1000, inflightMargin+1)
	defer srv.Close()
	g := NewGovernor(20, nil)
	c := NewClient("tok", srv.URL)
	c.SetGovernor(g)
	var out struct{}
	if err := c.GetJSON(t.Context(), "/repos/o/r/x", &out); err != nil {
		t.Fatal(err)
	}
	before := srv.hits()
	err := c.GetJSON(t.Context(), "/repos/o/r/y", &out)
	if _, ok := err.(*RateLimitError); !ok {
		t.Fatalf("err = %v, want a rate limit error", err)
	}
	if srv.hits() != before {
		t.Fatal("a request was sent with GitHub's limit spent")
	}
}

func TestGovernorMetricsExposeAllowanceSpentPauseAndStretch(t *testing.T) {
	g := NewGovernor(20, nil)
	g.Observe(5000, 4100, time.Now().Add(time.Hour), true)
	c := NewClient("tok", "http://127.0.0.1:1")
	c.SetGovernor(g)
	var buf bytes.Buffer
	WriteGovernorMetrics(&buf)
	for _, want := range []string{"mitoshi_github_budget_allowance{", "mitoshi_github_budget_spent{", "mitoshi_github_budget_paused{", "mitoshi_github_budget_stretch{"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("metrics lack %s: %s", want, buf.String())
		}
	}
}
