package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

var wantJobs = []string{
	"prepare", "shards (1)", "shards (2)", "shards (3)", "shards (4)", "burn", "profile",
	"go-test-fail", "lint-fail", "tsc-fail", "missing-tool", "oom-kill", "flaky",
	"failfast (boom)", "failfast (slow)", "ci-ok", "oidc-self-test", "darwin",
}

type diagCase struct {
	id, name, job, kind, tool, in string
}

var diagCases = []diagCase{
	{"D01", "diagnosis: go test failure", "go-test-fail", "test", "go test", "TestE2EFail"},
	{"D02", "diagnosis: lint failure", "lint-fail", "lint", "golangci-lint", "ineffassign"},
	{"D03", "diagnosis: tsc error", "tsc-fail", "build", "tsc", "TS2322"},
	{"D04", "diagnosis: exit 127", "missing-tool", "dependency", "", "mitoshi-e2e-missing-tool"},
	{"D05", "diagnosis: out of memory kill", "oom-kill", "infra", "", "memory"},
	{"D06", "diagnosis: cancelled by matrix fail-fast", "failfast (slow)", "cancelled", "", "fail-fast"},
}

func always(config) string { return "" }

func needRun(name string, get func(config) int64) func(config) string {
	return func(c config) string {
		if get(c) <= 0 {
			return "needs " + name
		}
		return ""
	}
}

func needFlag(name string, on func(config) bool) func(config) string {
	return func(c config) string {
		if !on(c) {
			return "needs " + name
		}
		return ""
	}
}

func allChecks() []check {
	var cs []check
	cs = append(cs, runChecks()...)
	cs = append(cs, resourceChecks()...)
	cs = append(cs, diagChecks()...)
	cs = append(cs, graphAndLogChecks()...)
	cs = append(cs, serverChecks()...)
	cs = append(cs, liveChecks()...)
	return cs
}

func runChecks() []check {
	return []check{
		{"R01", "run completed with every expected job", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			if v.Run.Status != "completed" {
				return fail, "run status is " + v.Run.Status
			}
			var missing []string
			for _, n := range wantJobs {
				if v.job(n) == nil {
					missing = append(missing, n)
				}
			}
			if len(missing) > 0 {
				return fail, "missing jobs: " + strings.Join(missing, ", ")
			}
			return pass, fmt.Sprintf("%d jobs, conclusion %s", len(v.Jobs), v.Run.Conclusion)
		}},
		{"R02", "per-step percentage of the job", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			j, st, err := v.step("shards (4)", "Run shard 4")
			if err != nil {
				return fail, err.Error()
			}
			sum := 0.0
			for _, x := range j.StepViews {
				if x.PctOfJob < 0 || x.PctOfJob > 100 {
					return fail, fmt.Sprintf("step %q has pct_of_job %.1f", x.Name, x.PctOfJob)
				}
				sum += x.PctOfJob
			}
			if sum < 90 || sum > 101 {
				return fail, fmt.Sprintf("step percentages add up to %.1f, want about 100", sum)
			}
			if st.PctOfJob < 30 {
				return fail, fmt.Sprintf("Run shard 4 is %.1f%% of its job, want at least 30", st.PctOfJob)
			}
			return pass, fmt.Sprintf("Run shard 4 is %.1f%% of the job, steps add up to %.1f%%", st.PctOfJob, sum)
		}},
		{"R03", "uneven split and ideal", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			for _, sh := range v.Shards {
				if sh.Group != "shards" {
					continue
				}
				if len(sh.JobIDs) != 4 || sh.Balanced || sh.Ratio < 1.5 || sh.IdealS <= 0 || sh.IdealS >= sh.MaxS {
					return fail, fmt.Sprintf("jobs %d, balanced %v, ratio %.2f, ideal %.0fs, max %.0fs", len(sh.JobIDs), sh.Balanced, sh.Ratio, sh.IdealS, sh.MaxS)
				}
				return pass, fmt.Sprintf("ratio %.2f, max %.0fs, ideal %.0fs", sh.Ratio, sh.MaxS, sh.IdealS)
			}
			return fail, "no shard set for group shards"
		}},
		{"R04", "finding now versus ideal (PAR001)", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			fs := v.byDetector("PAR001")
			if len(fs) == 0 {
				return fail, "no PAR001 finding"
			}
			for _, f := range fs {
				if f.Provisional {
					return fail, "PAR001 is still provisional on a completed run"
				}
				if f.Savings.Seconds != nil && *f.Savings.Seconds > 0 && strings.Contains(f.Target, "shards") {
					return pass, fmt.Sprintf("%s saves %.0fs against the ideal", f.Target, *f.Savings.Seconds)
				}
			}
			return fail, "PAR001 exists but none has savings above 0 on group shards"
		}},
		{"R05", "detectors fire only where expected", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			burn := v.job("burn")
			if burn == nil {
				return fail, "no burn job"
			}
			want := map[string]string{"RES002": "CPU burn", "RES003": "Memory alloc"}
			ids := make([]string, 0, len(want))
			for id := range want {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				st := burn.step(want[id])
				if st == nil {
					return fail, "no step " + want[id]
				}
				fs := v.byDetector(id)
				if len(fs) == 0 {
					return fail, "no " + id + " finding"
				}
				for _, f := range fs {
					if f.JobID != burn.ID || f.Step != st.Number {
						return fail, fmt.Sprintf("%s fired on job %d step %d, want burn / %s", id, f.JobID, f.Step, want[id])
					}
				}
			}
			return pass, "RES002 on CPU burn and RES003 on Memory alloc only"
		}},
		{"R06", "regression delta against the slow run", needRun("-slow-run", func(c config) int64 { return c.slowRun }), func(ctx context.Context, s *suite) (status, string) {
			base, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			slow, err := s.view(ctx, s.cfg.slowRun, 1)
			if err != nil {
				return fail, err.Error()
			}
			_, a, err := base.step("shards (1)", "Run shard 1")
			if err != nil {
				return fail, err.Error()
			}
			_, b, err := slow.step("shards (1)", "Run shard 1")
			if err != nil {
				return fail, err.Error()
			}
			delta := b.DurationS - a.DurationS
			if delta < 15 || delta > 30 {
				return fail, fmt.Sprintf("Run shard 1 went from %.0fs to %.0fs, want about +20s", a.DurationS, b.DurationS)
			}
			if b.Trend == nil || b.Trend.N == 0 {
				return skip, "no history behind the slow run yet, so no verdict"
			}
			if b.Trend.Verdict != "worse" {
				return fail, fmt.Sprintf("trend verdict is %q with delta %.0fs, want worse", b.Trend.Verdict, b.Trend.DeltaS)
			}
			return pass, fmt.Sprintf("+%.0fs, verdict worse over %d runs", delta, b.Trend.N)
		}},
	}
}

func resourceChecks() []check {
	step := func(job, name string, f func(j *jobView, st *stepView) (status, string)) func(context.Context, *suite) (status, string) {
		return func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			j, st, err := v.step(job, name)
			if err != nil {
				return fail, err.Error()
			}
			if st.Footprint == nil || st.Footprint.Samples == 0 {
				return fail, "no sampler data in step " + name
			}
			return f(j, st)
		}
	}
	return []check{
		{"S01", "sampler: CPU and saturation", always, step("burn", "CPU burn", func(_ *jobView, st *stepView) (status, string) {
			if st.CPUAvg < 60 || st.Saturation != "cpu" {
				return fail, fmt.Sprintf("cpu_avg %.0f, saturation %q, want at least 60 and cpu", st.CPUAvg, st.Saturation)
			}
			return pass, fmt.Sprintf("cpu_avg %.0f%%, p95 %.0f%%, saturation cpu", st.CPUAvg, st.Footprint.CPUP95)
		})},
		{"S02", "sampler: RAM and saturation", always, step("burn", "Memory alloc", func(_ *jobView, st *stepView) (status, string) {
			if st.Footprint.MemPeakPct < 85 || st.Saturation != "memory" {
				return fail, fmt.Sprintf("mem_peak_pct %.0f, saturation %q, want at least 85 and memory", st.Footprint.MemPeakPct, st.Saturation)
			}
			return pass, fmt.Sprintf("mem peak %.0f%%, saturation memory", st.Footprint.MemPeakPct)
		})},
		{"S03", "sampler: disk write", always, step("burn", "Disk write", func(_ *jobView, st *stepView) (status, string) {
			if st.DiskWrite < 400e6 {
				return fail, fmt.Sprintf("disk_write %.0f bytes, want at least 400 MB", st.DiskWrite)
			}
			return pass, fmt.Sprintf("%.0f MB written", st.DiskWrite/1e6)
		})},
		{"S04", "sampler: idle step stays quiet", always, step("burn", "Idle", func(_ *jobView, st *stepView) (status, string) {
			if st.CPUAvg >= 25 || st.Saturation != "" || len(st.Findings) > 0 {
				return fail, fmt.Sprintf("cpu_avg %.0f, saturation %q, findings %d", st.CPUAvg, st.Saturation, len(st.Findings))
			}
			return pass, fmt.Sprintf("cpu_avg %.0f%%, no saturation, no findings", st.CPUAvg)
		})},
		{"S05", "sampler: samples and sampler overhead", always, func(ctx context.Context, s *suite) (status, string) {
			v, err := s.mainView(ctx)
			if err != nil {
				return fail, err.Error()
			}
			burn := v.job("burn")
			if burn == nil {
				return fail, "no burn job"
			}
			var samples []sample
			q := s.runQuery(s.cfg.run, s.cfg.attempt)
			q.Set("job", fmt.Sprint(burn.ID))
			if err := s.t.getJSON(ctx, "/api/run/samples", q, &samples); err != nil {
				return fail, err.Error()
			}
			if len(samples) < 10 {
				return fail, fmt.Sprintf("%d samples, want at least 10", len(samples))
			}
			sawYes := false
			var last *overhead
			for i, sm := range samples {
				if i > 0 && sm.Seq <= samples[i-1].Seq {
					return fail, "sample seq does not increase"
				}
				for _, p := range sm.Top {
					if p.Name == "yes" {
						sawYes = true
					}
				}
				if sm.Overhead != nil {
					last = sm.Overhead
				}
			}
			if !sawYes {
				return fail, "no sample lists the yes processes of CPU burn among the top processes"
			}
			if samples[0].MemTotal == 0 || samples[0].DiskFree == 0 {
				return fail, "mem_total or disk_free is 0"
			}
			if last == nil || last.CPUS <= 0 || last.RSSPeak == 0 {
				return fail, "no sampler self overhead (cpu_s, rss_peak) in the samples"
			}
			share := 100 * last.CPUS / max(burn.DurationS, 1)
			if share > s.cfg.budgetPct {
				return fail, fmt.Sprintf("sampler used %.2fs CPU, %.2f%% of the job duration, budget %.1f%%", last.CPUS, share, s.cfg.budgetPct)
			}
			return pass, fmt.Sprintf("%d samples, sampler %.2fs CPU (%.2f%% of the job duration), peak RSS %d KiB", len(samples), last.CPUS, share, last.RSSPeak/1024)
		}},
		{"S06", "per-step profile: processes", always, step("profile", "Go tests", func(_ *jobView, st *stepView) (status, string) {
			if st.Profile == nil || len(st.Profile.Procs) == 0 {
				return fail, "step has no process profile"
			}
			cpu := 0.0
			for _, p := range st.Profile.Procs {
				cpu += p.CPUS
			}
			if cpu < 1 {
				return fail, fmt.Sprintf("process profile sums to %.2f CPU-seconds, want at least 1", cpu)
			}
			return pass, fmt.Sprintf("%d process groups, %.1f CPU-seconds, top %s", len(st.Profile.Procs), cpu, st.Profile.Procs[0].Name)
		})},
		{"S07", "per-step profile: tasks", always, step("profile", "Go tests", func(_ *jobView, st *stepView) (status, string) {
			if st.Profile == nil || len(st.Profile.Tasks) == 0 {
				return fail, "step has no tasks"
			}
			for _, t := range st.Profile.Tasks {
				if strings.Contains(t.Name, "TestBurn") {
					return pass, fmt.Sprintf("%d tasks, includes %s (%s)", len(st.Profile.Tasks), t.Name, t.Kind)
				}
			}
			return fail, "no task named TestBurn among " + fmt.Sprint(len(st.Profile.Tasks)) + " tasks"
		})},
	}
}
