package server

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/api"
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
	groups := api.AggregateFindings(views)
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
		if got := api.TrendOf(c.early, c.late); got != c.want {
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

func TestAggregateKeepsTheWorstOccurrenceAndTheLowestConfidence(t *testing.T) {
	t.Parallel()
	d := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	big := shard("big", model.SeverityHigh, 100, 1)
	big.Confidence, big.Rule = "high", "slowest job above 1.25x"
	big.Evidence = map[string]model.Metric{"ratio": {V: 2.7, U: "ratio"}}
	small := shard("small", model.SeverityLow, 10, 0.1)
	small.Confidence = "medium"
	groups := api.AggregateFindings([]model.RunView{findingView(1, d, small), findingView(2, d.Add(time.Hour), big)})
	if len(groups) != 1 {
		t.Fatalf("groups = %+v", groups)
	}
	g := groups[0]
	if g.Confidence != "medium" {
		t.Errorf("confidence = %q, want the lowest of the occurrences", g.Confidence)
	}
	if g.Occurrence.Title != "big" || g.Occurrence.Rule != "slowest job above 1.25x" || g.Occurrence.Evidence["ratio"].V != 2.7 {
		t.Errorf("occurrence = %+v", g.Occurrence)
	}
}

func TestLowerConfidence(t *testing.T) {
	t.Parallel()
	cases := []struct{ a, b, want string }{
		{"", "high", "high"}, {"high", "medium", "medium"}, {"medium", "high", "medium"}, {"low", "high", "low"}, {"high", "", "high"}, {"high", "weird", "high"},
	}
	for _, c := range cases {
		if got := api.LowerConfidence(c.a, c.b); got != c.want {
			t.Errorf("lowerConfidence(%q, %q) = %q, want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestRateGroupsExtrapolatesOnlyOverAtLeastADay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	mk := func() []model.FindingGroup {
		return []model.FindingGroup{{Repo: "o/r", SavingS: 600, SavingUSD: 2}}
	}
	week := mk()
	api.RateGroups(week, map[string]time.Time{"o/r": now.Add(-14 * 24 * time.Hour)}, time.Time{}, now)
	if week[0].PerWeekS == nil || *week[0].PerWeekS != 300 || *week[0].PerWeekUSD != 1 || week[0].BasisDays != 14 {
		t.Fatalf("two weeks = %+v", week[0])
	}
	short := mk()
	api.RateGroups(short, map[string]time.Time{"o/r": now.Add(-6 * time.Hour)}, time.Time{}, now)
	if short[0].PerWeekS != nil || short[0].PerWeekUSD != nil || short[0].BasisDays != 0.3 {
		t.Fatalf("six hours = %+v", short[0])
	}
	unknown := mk()
	api.RateGroups(unknown, map[string]time.Time{}, time.Time{}, now)
	if unknown[0].PerWeekS != nil || unknown[0].BasisDays != 0 {
		t.Fatalf("no window = %+v", unknown[0])
	}
	capped := mk()
	api.RateGroups(capped, map[string]time.Time{"o/r": now.Add(-7 * 24 * time.Hour)}, now.Add(48*time.Hour), now)
	if capped[0].PerWeekS == nil || *capped[0].PerWeekS != 600 {
		t.Fatalf("until in the future must stop at now: %+v", capped[0])
	}
}

func TestFindingTargetsReportWhereTheCoverageStarts(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	hub := newFakeHub()
	var runs []model.RunSummary
	for i := 0; i < api.FindingsRunsPerRepo+5; i++ {
		runs = append(runs, model.RunSummary{
			RunRef: model.RunRef{Repo: "o/r", ID: int64(100 - i), Attempt: 1}, Status: model.StatusCompleted, Findings: 1,
			CreatedAt: since.Add(time.Duration(100-i) * time.Hour),
		})
	}
	hub.runs["o/r"] = runs
	hub.runs["o/q"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/q", ID: 1, Attempt: 1}, Status: model.StatusCompleted, Findings: 1, CreatedAt: since.Add(time.Hour)}}
	srv := newTestServer(t, hub, nil, Options{})
	refs, truncated, starts := srv.api.FindingTargets([]string{"o/r", "o/q"}, since, time.Time{})
	if !truncated || len(refs) != api.FindingsRunsPerRepo+1 {
		t.Fatalf("refs = %d truncated = %v", len(refs), truncated)
	}
	if want := since.Add(time.Duration(100-(api.FindingsRunsPerRepo-1)) * time.Hour); !starts["o/r"].Equal(want) {
		t.Errorf("cut repo starts at %v, want the oldest analysed run %v", starts["o/r"], want)
	}
	if !starts["o/q"].Equal(since) {
		t.Errorf("complete repo starts at %v, want the window start", starts["o/q"])
	}
}
