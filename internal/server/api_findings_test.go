package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func sec(v float64) *float64 { return &v }

func findingView(id int64, at time.Time, findings ...model.Finding) model.RunView {
	return model.RunView{
		Run:      model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", CreatedAt: at, URL: "https://x/run"},
		Analysis: model.Analysis{Findings: findings},
	}
}

func shard(title, severity string, seconds, usd float64) model.Finding {
	return model.Finding{
		Detector: "PAR001", Target: "test-shard", Title: title, Severity: severity,
		Savings: model.Savings{Seconds: sec(seconds), USD: sec(usd)},
	}
}

func TestAggregateFindingsGroupsByDetectorAndLocation(t *testing.T) {
	t.Parallel()
	d := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	views := []model.RunView{
		findingView(1, d, shard("small", model.SeverityLow, 10, 0.1)),
		findingView(2, d.Add(24*time.Hour), shard("big", model.SeverityHigh, 100, 1), model.Finding{Detector: "SET001", Target: "build", Title: "setup", Severity: model.SeverityLow}),
		findingView(3, d.Add(48*time.Hour), shard("mid", model.SeverityMedium, 50, 0.5)),
	}
	groups := aggregateFindings(views)
	if len(groups) != 2 {
		t.Fatalf("groups = %+v", groups)
	}
	g := groups[0]
	if g.Detector != "PAR001" || g.Count != 3 || g.Runs != 3 || g.SavingS != 160 || g.SavingUSD < 1.59 || g.SavingUSD > 1.61 {
		t.Fatalf("group = %+v", g)
	}
	if g.Worst.RunID != 2 || g.Worst.SavingS != 100 || g.Title != "big" || g.Severity != model.SeverityHigh {
		t.Fatalf("worst = %+v title=%q severity=%q", g.Worst, g.Title, g.Severity)
	}
	if !g.FirstSeen.Equal(d) || !g.LastSeen.Equal(d.Add(48*time.Hour)) {
		t.Fatalf("seen = %v .. %v", g.FirstSeen, g.LastSeen)
	}
	if g.Trend != model.TrendRising {
		t.Fatalf("trend = %q", g.Trend)
	}
	if groups[1].Detector != "SET001" || groups[1].Trend != model.TrendNew {
		t.Fatalf("second = %+v", groups[1])
	}
}

func TestTrendOf(t *testing.T) {
	t.Parallel()
	cases := []struct {
		early, late int
		want        string
	}{{0, 2, model.TrendNew}, {3, 0, model.TrendFalling}, {3, 1, model.TrendFalling}, {1, 3, model.TrendRising}, {2, 2, model.TrendSteady}}
	for _, c := range cases {
		if got := trendOf(c.early, c.late); got != c.want {
			t.Errorf("trendOf(%d,%d) = %q, want %q", c.early, c.late, got, c.want)
		}
	}
}

func TestFindingsEndpoint(t *testing.T) {
	t.Parallel()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{
		{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Status: model.StatusCompleted, Findings: 1},
		{RunRef: model.RunRef{Repo: "o/r", ID: 2, Attempt: 1}, Status: model.StatusCompleted},
		{RunRef: model.RunRef{Repo: "o/r", ID: 3, Attempt: 1}, Status: model.StatusInProgress, Findings: 1},
	}
	hub.view = findingView(1, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), shard("s", model.SeverityHigh, 30, 0.3))
	srv := newTestServer(t, hub, nil, Options{})
	rec := do(srv.Handler(), "GET", "/api/findings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep model.FindingsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Coverage.RunsConsidered != 1 || rep.Coverage.RunsAnalysed != 1 || rep.Totals.Groups != 1 || rep.Totals.Findings != 1 || rep.Totals.SavingS != 30 {
		t.Fatalf("report = %+v", rep)
	}
	if do(srv.Handler(), "GET", "/api/findings?repo=x/y", nil).Code != http.StatusNotFound {
		t.Fatal("repo outside the allowlist must be 404")
	}
	if do(srv.Handler(), "GET", "/api/findings?until=bad", nil).Code != http.StatusBadRequest {
		t.Fatal("bad until must be 400")
	}
}
