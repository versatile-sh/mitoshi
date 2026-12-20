package cost

import (
	"math"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

func job(labels []string, secs int, conclusion model.Conclusion) model.Job {
	start := t0
	end := t0.Add(time.Duration(secs) * time.Second)
	return model.Job{Labels: labels, StartedAt: &start, CompletedAt: &end, Status: model.StatusCompleted, Conclusion: conclusion}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestRate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		table  Table
		labels []string
		want   float64
	}{
		{"linux default", Table{}, []string{"ubuntu-latest"}, 0.006},
		{"linux 8 cores", Table{}, []string{"ubuntu-latest-8-cores"}, 0.022},
		{"linux 5 cores rounds down to tier 4", Table{}, []string{"ubuntu-5-cores"}, 0.012},
		{"linux arm", Table{}, []string{"ubuntu-24.04-arm"}, 0.005},
		{"linux 96 cores", Table{}, []string{"ubuntu-latest-96-cores"}, 0.252},
		{"windows 96 cores", Table{}, []string{"windows-latest-96-cores"}, 0.552},
		{"windows default", Table{}, []string{"windows-latest"}, 0.010},
		{"windows 16 cores", Table{}, []string{"windows-latest-16-cores"}, 0.082},
		{"macos default", Table{}, []string{"macos-latest"}, 0.062},
		{"macos large", Table{}, []string{"macos-13-large"}, 0.077},
		{"macos xlarge", Table{}, []string{"macos-14-xlarge"}, 0.102},
		{"self hosted free", Table{}, []string{"self-hosted", "linux", "x64"}, 0},
		{"self hosted priced by label", New(map[string]float64{"gpu-box": 0.5}), []string{"self-hosted", "gpu-box"}, 0.5},
		{"label override wins", New(map[string]float64{"UBUNTU-LATEST": 0.01}), []string{"ubuntu-latest"}, 0.01},
		{"family override on unsized", New(map[string]float64{"linux": 0.009}), []string{"ubuntu-22.04"}, 0.009},
		{"family override ignored on sized", New(map[string]float64{"linux": 0.009}), []string{"ubuntu-4-cores"}, 0.012},
		{"invalid override dropped", New(map[string]float64{"ubuntu-latest": -1}), []string{"ubuntu-latest"}, 0.006},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := c.table.Rate(model.Job{Labels: c.labels}); !near(got, c.want) {
				t.Fatalf("rate = %v, want %v", got, c.want)
			}
		})
	}
}

func TestMinutesRoundUp(t *testing.T) {
	t.Parallel()
	cases := []struct {
		secs int
		want int
	}{{1, 1}, {60, 1}, {61, 2}, {119, 2}, {3600, 60}}
	for _, c := range cases {
		if got := Minutes(job(nil, c.secs, model.ConclusionSuccess), t0); got != c.want {
			t.Fatalf("%ds = %d, want %d", c.secs, got, c.want)
		}
	}
	if Minutes(model.Job{}, t0) != 0 || Minutes(job(nil, 90, model.ConclusionSkipped), t0) != 0 {
		t.Fatal("unstarted or skipped jobs must not bill")
	}
}

func TestRunSumsPerJobRounding(t *testing.T) {
	t.Parallel()
	run := model.Run{Jobs: []model.Job{
		job([]string{"ubuntu-latest"}, 61, model.ConclusionSuccess),
		job([]string{"ubuntu-latest"}, 30, model.ConclusionSuccess),
		job([]string{"windows-latest"}, 120, model.ConclusionFailure),
		job([]string{"self-hosted"}, 600, model.ConclusionSuccess),
	}}
	var tb Table
	got := tb.Run(run, t0)
	want := 2*0.006 + 1*0.006 + 2*0.010
	if got == nil || !near(*got, want) {
		t.Fatalf("run cost = %v, want %v", got, want)
	}
}

func TestRunNilUntilAJobStarts(t *testing.T) {
	t.Parallel()
	var tb Table
	if tb.Run(model.Run{}, t0) != nil || tb.Run(model.Run{Jobs: []model.Job{{}}}, t0) != nil {
		t.Fatal("expected nil cost")
	}
	only := model.Run{Jobs: []model.Job{job([]string{"self-hosted"}, 90, model.ConclusionSuccess)}}
	if got := tb.Run(only, t0); got == nil || *got != 0 {
		t.Fatalf("self-hosted only = %v, want 0", got)
	}
}

func TestClassNamesTheRunnerWithABoundedVocabulary(t *testing.T) {
	t.Parallel()
	cases := []struct {
		labels []string
		os     string
		want   string
	}{
		{[]string{"ubuntu-latest"}, "", "linux"},
		{[]string{"ubuntu-22.04-arm"}, "", "linux-arm"},
		{[]string{"ubuntu-latest-8-cores"}, "", "linux-8-cores"},
		{[]string{"ubuntu-latest-100-cores"}, "", "linux-96-cores"},
		{[]string{"windows-2022"}, "", "windows"},
		{[]string{"windows-latest-16-cores"}, "", "windows-16-cores"},
		{[]string{"macos-14"}, "", "macos"},
		{[]string{"macos-13-large"}, "", "macos-large"},
		{[]string{"macos-14-xlarge"}, "", "macos-xl"},
		{[]string{"self-hosted", "linux", "x64", "gpu"}, "", "self-hosted"},
		{nil, "Windows", "windows"},
		{nil, "", "linux"},
	}
	for _, c := range cases {
		j := model.Job{Labels: c.labels, OS: c.os}
		if got := Class(j); got != c.want {
			t.Errorf("Class(%v, os=%q) = %q, want %q", c.labels, c.os, got, c.want)
		}
	}
}

func TestBuildReportRollUpsAddUpToTheTotal(t *testing.T) {
	t.Parallel()
	lines := []Line{
		{Repo: "o/a", Workflow: "ci", Job: "unit", At: t0, Charge: Charge{Class: "linux", Minutes: 3, Billable: 3, CostMicros: 18000}},
		{Repo: "o/a", Workflow: "ci", Job: "mac", At: t0, Charge: Charge{Class: "macos", Minutes: 2, Billable: 20, CostMicros: 82000}},
		{Repo: "o/b", Workflow: "release", Job: "pub", At: t0.AddDate(0, 0, 1), Charge: Charge{Class: "self-hosted", Minutes: 7, CostMicros: 7000, SelfHosted: true}},
	}
	rep := BuildReport(lines)
	sum := func(n int, get func(i int) int64) int64 {
		var s int64
		for i := range n {
			s += get(i)
		}
		return s
	}
	want := rep.Totals.Total()
	if got := sum(len(rep.Repositories), func(i int) int64 { return rep.Repositories[i].Total() }); got != want {
		t.Errorf("repositories add up to %d, want %d", got, want)
	}
	if got := sum(len(rep.Workflows), func(i int) int64 { return rep.Workflows[i].Total() }); got != want {
		t.Errorf("workflows add up to %d, want %d", got, want)
	}
	if got := sum(len(rep.Runners), func(i int) int64 { return rep.Runners[i].Total() }); got != want {
		t.Errorf("runners add up to %d, want %d", got, want)
	}
	if got := sum(len(rep.Trend), func(i int) int64 { return rep.Trend[i].Total() }); got != want {
		t.Errorf("trend adds up to %d, want %d", got, want)
	}
}
