package cost

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

func lines() []Line {
	p := DefaultPrices()
	day1 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 12, 2, 23, 30, 0, 0, time.UTC)
	mk := func(repo, wf, name string, at time.Time, labels []string, os string, secs float64) Line {
		j := billJob(os, labels, secs)
		return Line{Repo: repo, Workflow: wf, Job: name, At: at, Charge: p.Charge(j, at.Add(time.Hour))}
	}
	return []Line{
		mk("o/api", "ci.yml", "test", day1, nil, "linux", 61),
		mk("o/api", "ci.yml", "test", day2, nil, "linux", 119),
		mk("o/api", "ci.yml", "build", day1, nil, "windows", 61),
		mk("o/web", "release.yml", "pack", day2, nil, "macos", 30),
		mk("o/web", "ci.yml", "lint", day1, []string{"self-hosted"}, "linux", 125),
		mk("o/web", "ci.yml", "lint", day2, []string{"ubuntu-latest-8-cores"}, "linux", 60),
	}
}

func TestBuildReportMatchesTheGoldenRollup(t *testing.T) {
	got, err := json.MarshalIndent(BuildReport(lines()), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile("testdata/report.golden.json", got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/report.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("roll-up drifted from testdata/report.golden.json:\n%s", got)
	}
}

func TestBuildReportIsIndependentOfInputOrder(t *testing.T) {
	in := lines()
	a, _ := json.Marshal(BuildReport(in))
	for i, j := 0, len(in)-1; i < j; i, j = i+1, j-1 {
		in[i], in[j] = in[j], in[i]
	}
	b, _ := json.Marshal(BuildReport(in))
	if string(a) != string(b) {
		t.Errorf("order changed the report:\n%s\n%s", a, b)
	}
}

func TestBuildReportOfNothingHasEmptyListsAndNoShare(t *testing.T) {
	rep := BuildReport(nil)
	if rep.Repositories == nil || rep.Workflows == nil || rep.Runners == nil || rep.Trend == nil || rep.Drivers == nil {
		t.Errorf("nil list in %+v", rep)
	}
	if rep.Totals.Total() != 0 {
		t.Errorf("totals %+v", rep.Totals)
	}
}

func TestRollupsSumToTheTotals(t *testing.T) {
	rep := BuildReport(lines())
	sum := func(rows []Row) (cost int64, billable, selfMin int) {
		for _, r := range rows {
			cost += r.Total()
			billable += r.BillableMinutes
			selfMin += r.SelfHostedMinutes
		}
		return
	}
	for name, rows := range map[string][]Row{"repositories": rep.Repositories, "workflows": rep.Workflows, "runners": rep.Runners} {
		c, b, s := sum(rows)
		if c != rep.Totals.Total() || b != rep.Totals.BillableMinutes || s != rep.Totals.SelfHostedMinutes {
			t.Errorf("%s sum %d/%d/%d, totals %+v", name, c, b, s, rep.Totals)
		}
	}
}
