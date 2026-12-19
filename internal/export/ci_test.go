package export_test

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func render(c *export.CI, rates map[string]int) string {
	var b bytes.Buffer
	export.WritePrometheus(&b, c.Snapshot(), rates)
	return b.String()
}

func completedAfter(v model.RunView, secs int) model.RunView {
	end := t0.Add(time.Duration(secs) * time.Second)
	v.Run.CompletedAt, v.Run.UpdatedAt = &end, end
	return v
}

func asPullRequest(v model.RunView, branch string) model.RunView {
	v.Run.Event, v.Run.Branch = "pull_request", branch
	return v
}

func matrixJobs(names ...string) []model.JobView {
	out := make([]model.JobView, 0, len(names))
	for i, name := range names {
		j := model.Job{ID: int64(100 + i), Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, StartedAt: at(5), CompletedAt: at(35)}
		out = append(out, model.JobView{Job: j, DurationS: 30, BilledMin: 1})
	}
	return out
}

func requireLines(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w+"\n") {
			t.Errorf("missing %q in:\n%s", w, out)
		}
	}
}

func TestCISeriesCarryOnlyBoundedLabels(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	for i := range 50 {
		c.Observe(fixtureView(int64(9000+i), 1, model.ConclusionFailure), costOf(0.016))
	}
	out := render(c, map[string]int{"acme-app (7)": 4800})

	allowed := map[string]bool{
		"org": true, "repo": true, "workflow": true, "ref_class": true, "conclusion": true, "rule": true, "severity": true,
		"currency": true, "identity": true, "le": true, "job": true, "reason": true, "runner": true, "os": true, "state": true,
	}
	label := regexp.MustCompile(`(\w+)="`)
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}
		for _, m := range label.FindAllStringSubmatch(line, -1) {
			if !allowed[m[1]] {
				t.Fatalf("label %q is not in the bounded set: %s", m[1], line)
			}
		}
	}
	for _, m := range regexp.MustCompile(`="([^"]*)"`).FindAllStringSubmatch(out, -1) {
		switch m[1] {
		case "9000", "9049", "4242", "11", "12":
			t.Fatalf("a run or job id (%s) leaked into the labels:\n%s", m[1], out)
		}
	}
}

func TestCICountsRunsByConclusionAndDerivesTheRest(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionFailure), costOf(0.016))
	c.Observe(fixtureView(2, 1, model.ConclusionSuccess), nil)
	c.Observe(fixtureView(3, 2, model.ConclusionSuccess), costOf(0.016))
	out := render(c, nil)

	requireLines(t, out,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="default",conclusion="failure"} 1`,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="default",conclusion="success"} 2`,
		`mitoshi_ci_flaky_reruns_total{org="acme",repo="app",workflow="ci",ref_class="default"} 1`,
		`mitoshi_ci_cost_minor_units_total{org="acme",repo="app",workflow="ci",ref_class="default",currency="USD"} 4`,
		`mitoshi_ci_findings_total{org="acme",repo="app",rule="PAR001",severity="high"} 3`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",ref_class="default",le="120"} 0`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",ref_class="default",le="180"} 3`,
		`mitoshi_ci_run_duration_seconds_bucket{org="acme",repo="app",workflow="ci",ref_class="default",le="+Inf"} 3`,
		`mitoshi_ci_run_duration_seconds_count{org="acme",repo="app",workflow="ci",ref_class="default"} 3`,
		`mitoshi_ci_run_duration_seconds_sum{org="acme",repo="app",workflow="ci",ref_class="default"} 390`,
		`mitoshi_ci_run_queue_seconds_bucket{org="acme",repo="app",workflow="ci",ref_class="default",le="2"} 0`,
		`mitoshi_ci_run_queue_seconds_bucket{org="acme",repo="app",workflow="ci",ref_class="default",le="5"} 3`,
		`mitoshi_ci_run_queue_seconds_sum{org="acme",repo="app",workflow="ci",ref_class="default"} 12`,
		`mitoshi_ci_series_dropped_total 0`,
	)
}

func TestCIReportsJobsRunnersWasteAndFreshness(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionFailure), nil)
	c.Observe(fixtureView(2, 1, model.ConclusionSuccess), nil)
	c.Observe(fixtureView(3, 2, model.ConclusionSuccess), nil)
	out := render(c, nil)

	requireLines(t, out,
		`mitoshi_ci_job_runs_total{org="acme",repo="app",workflow="ci",job="build",ref_class="default",conclusion="failure"} 1`,
		`mitoshi_ci_job_runs_total{org="acme",repo="app",workflow="ci",job="build",ref_class="default",conclusion="success"} 2`,
		`mitoshi_ci_job_runs_total{org="acme",repo="app",workflow="ci",job="lint",ref_class="default",conclusion="success"} 3`,
		`mitoshi_ci_job_duration_seconds_bucket{org="acme",repo="app",workflow="ci",job="build",ref_class="default",le="90"} 0`,
		`mitoshi_ci_job_duration_seconds_bucket{org="acme",repo="app",workflow="ci",job="build",ref_class="default",le="120"} 3`,
		`mitoshi_ci_job_duration_seconds_sum{org="acme",repo="app",workflow="ci",job="build",ref_class="default"} 360`,
		`mitoshi_ci_job_duration_seconds_sum{org="acme",repo="app",workflow="ci",job="lint",ref_class="default"} 108`,
		`mitoshi_ci_runner_seconds_total{org="acme",repo="app",runner="self-hosted",os="linux"} 360`,
		`mitoshi_ci_runner_seconds_total{org="acme",repo="app",runner="linux",os="linux"} 108`,
		`mitoshi_ci_runner_billed_minutes_total{org="acme",repo="app",runner="self-hosted",os="linux"} 6`,
		`mitoshi_ci_runner_billed_minutes_total{org="acme",repo="app",runner="linux",os="linux"} 3`,
		`mitoshi_ci_runner_cost_minor_units_total{org="acme",repo="app",runner="self-hosted",os="linux",currency="USD"} 0`,
		`mitoshi_ci_runner_cost_minor_units_total{org="acme",repo="app",runner="linux",os="linux",currency="USD"} 3`,
		`mitoshi_ci_wasted_runner_seconds_total{org="acme",repo="app",workflow="ci",reason="rerun"} 156`,
		`mitoshi_ci_export_start_timestamp_seconds 1797595200`,
		`mitoshi_ci_last_run_timestamp_seconds 1797595330`,
	)
	if strings.Contains(out, `reason="cancelled"}`) {
		t.Fatalf("no job was cancelled:\n%s", out)
	}
}

func TestCIWastesTheRunnerSecondsOfCancelledJobs(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(fixtureView(1, 1, model.ConclusionCancelled), nil)
	requireLines(t, render(c, nil),
		`mitoshi_ci_wasted_runner_seconds_total{org="acme",repo="app",workflow="ci",reason="cancelled"} 120`,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="default",conclusion="cancelled"} 1`,
	)
}

func TestCISplitsTheRefClassAndLearnsTheDefaultBranch(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.SetDefaultBranch(func(repo string) string {
		if repo == "acme/app" {
			return "develop"
		}
		return ""
	})
	onMain := fixtureView(1, 1, model.ConclusionSuccess)
	onDevelop := fixtureView(2, 1, model.ConclusionSuccess)
	onDevelop.Run.Branch = "develop"
	c.Observe(onMain, nil)
	c.Observe(onDevelop, nil)
	c.Observe(asPullRequest(fixtureView(3, 1, model.ConclusionFailure), "feat/x"), nil)
	requireLines(t, render(c, nil),
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="default",conclusion="success"} 1`,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="other",conclusion="success"} 1`,
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="pr",conclusion="failure"} 1`,
	)
}

func TestCIBoundsTheJobLabelsToTheFirstTwelveNames(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.ConclusionSuccess)
	names := make([]string, 0, 20)
	for i := range 20 {
		names = append(names, fmt.Sprintf("job-%02d", i))
	}
	v.Jobs = matrixJobs(names...)
	c.Observe(v, nil)
	jobs := map[string]bool{}
	for _, p := range c.Snapshot().JobRuns {
		for _, l := range p.Labels {
			if l.Name == "job" {
				jobs[l.Value] = true
			}
		}
	}
	if len(jobs) != 13 || !jobs["other"] || !jobs["job-00"] || !jobs["job-11"] || jobs["job-12"] {
		t.Fatalf("job labels = %v, want the first 12 names plus other", jobs)
	}
}

func TestCIFoldsMatrixExpansionsIntoOneJob(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.ConclusionSuccess)
	v.Jobs = matrixJobs("unit (ubuntu, 1)", "unit (ubuntu, 2)", "unit (windows, 3)")
	c.Observe(v, nil)
	requireLines(t, render(c, nil),
		`mitoshi_ci_job_runs_total{org="acme",repo="app",workflow="ci",job="unit",ref_class="default",conclusion="success"} 3`,
	)
}

func TestCITimeToGreenRunsFromTheFirstDefaultBranchFailureToTheNextGreen(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(completedAfter(fixtureView(1, 1, model.ConclusionSuccess), 100), nil)
	c.Observe(completedAfter(fixtureView(2, 1, model.ConclusionFailure), 200), nil)
	c.Observe(completedAfter(fixtureView(3, 1, model.ConclusionFailure), 300), nil)
	c.Observe(completedAfter(fixtureView(4, 1, model.ConclusionCancelled), 400), nil)
	c.Observe(asPullRequest(completedAfter(fixtureView(5, 1, model.ConclusionSuccess), 450), "feat/x"), nil)
	out := render(c, nil)
	requireLines(t, out, `mitoshi_ci_default_branch_red{org="acme",repo="app",workflow="ci"} 1`)
	if strings.Contains(out, "mitoshi_ci_time_to_green_seconds_count{") {
		t.Fatalf("the workflow is still red, nothing recovered yet:\n%s", out)
	}
	c.Observe(completedAfter(fixtureView(6, 1, model.ConclusionSuccess), 800), nil)
	requireLines(t, render(c, nil),
		`mitoshi_ci_default_branch_red{org="acme",repo="app",workflow="ci"} 0`,
		`mitoshi_ci_time_to_green_seconds_bucket{org="acme",repo="app",workflow="ci",le="300"} 0`,
		`mitoshi_ci_time_to_green_seconds_bucket{org="acme",repo="app",workflow="ci",le="900"} 1`,
		`mitoshi_ci_time_to_green_seconds_sum{org="acme",repo="app",workflow="ci"} 600`,
		`mitoshi_ci_time_to_green_seconds_count{org="acme",repo="app",workflow="ci"} 1`,
	)
}

func TestCITimeToGreenIgnoresRunsThatSettledOutOfOrder(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(completedAfter(fixtureView(1, 1, model.ConclusionFailure), 500), nil)
	c.Observe(completedAfter(fixtureView(2, 1, model.ConclusionSuccess), 100), nil)
	requireLines(t, render(c, nil), `mitoshi_ci_default_branch_red{org="acme",repo="app",workflow="ci"} 1`)
}

func TestCICountsEachPullRequestOnceWhenARerunPassed(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	c.Observe(asPullRequest(fixtureView(1, 2, model.ConclusionSuccess), "feat/x"), nil)
	c.Observe(asPullRequest(fixtureView(2, 3, model.ConclusionSuccess), "feat/x"), nil)
	c.Observe(asPullRequest(fixtureView(3, 2, model.ConclusionSuccess), "feat/y"), nil)
	c.Observe(asPullRequest(fixtureView(4, 1, model.ConclusionSuccess), "feat/z"), nil)
	c.Observe(fixtureView(5, 2, model.ConclusionSuccess), nil)
	requireLines(t, render(c, nil),
		`mitoshi_ci_flaky_prs_total{org="acme",repo="app"} 2`,
		`mitoshi_ci_flaky_reruns_total{org="acme",repo="app",workflow="ci",ref_class="pr"} 3`,
		`mitoshi_ci_flaky_reruns_total{org="acme",repo="app",workflow="ci",ref_class="default"} 1`,
	)
}

func TestCIReportsRateLimitPerIdentity(t *testing.T) {
	t.Parallel()
	out := render(export.NewCI(t0), map[string]int{"b-app (2)": 10, "a-app (1)": 20})
	a := strings.Index(out, `mitoshi_ci_rate_limit_remaining{identity="a-app (1)"} 20`)
	b := strings.Index(out, `mitoshi_ci_rate_limit_remaining{identity="b-app (2)"} 10`)
	if a < 0 || b < 0 || a > b {
		t.Fatalf("rate series missing or unsorted:\n%s", out)
	}
}

func TestCIEscapesLabelValues(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.ConclusionSuccess)
	v.Run.Workflow = "say \"hi\"\\\nnow"
	c.Observe(v, nil)
	if out := render(c, nil); !strings.Contains(out, `workflow="say \"hi\"\\\nnow"`) {
		t.Fatalf("workflow label not escaped:\n%s", out)
	}
}

func TestCIFoldsUnknownConclusionsAndRepos(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	v := fixtureView(1, 1, model.Conclusion("startup_failure"))
	v.Run.Repo = "orphan"
	c.Observe(v, nil)
	out := render(c, nil)
	if !strings.Contains(out, `org="unknown",repo="orphan",workflow="ci",ref_class="default",conclusion="other"`) {
		t.Fatalf("unexpected folding:\n%s", out)
	}
}

func TestCICapsTheSeriesAndCountsTheDropped(t *testing.T) {
	t.Parallel()
	c := export.NewCI(t0)
	for i := range 12000 {
		v := fixtureView(int64(i), 1, model.ConclusionSuccess)
		v.Run.Repo = fmt.Sprintf("acme/repo-%d", i)
		c.Observe(v, nil)
	}
	s := c.Snapshot()
	if total := s.Series(); total > 10000 {
		t.Fatalf("series = %d, the cap is 10000", total)
	}
	if s.Dropped == 0 {
		t.Fatal("no drop was counted past the cap")
	}
	c.Observe(fixtureView(1, 1, model.ConclusionSuccess), nil)
	again := c.Snapshot()
	if again.Dropped == 0 {
		t.Fatal("the dropped counter must never reset")
	}
}
