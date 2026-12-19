package export

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
)

var promEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func pl(pairs ...string) string {
	var b strings.Builder
	b.WriteByte('{')
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(pairs[i])
		b.WriteString(`="`)
		b.WriteString(promEscaper.Replace(pairs[i+1]))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}

func plabels(ls []Label, extra ...string) string {
	pairs := make([]string, 0, 2*len(ls)+len(extra))
	for _, l := range ls {
		pairs = append(pairs, l.Name, l.Value)
	}
	return pl(append(pairs, extra...)...)
}

func fnum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func head(w *bytes.Buffer, name, help, kind string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

func writeCounts(w *bytes.Buffer, name, help, kind string, pts []CountPoint) {
	head(w, name, help, kind)
	for _, p := range pts {
		fmt.Fprintf(w, "%s%s %d\n", name, plabels(p.Labels), p.Value)
	}
}

func writeHist(w *bytes.Buffer, name, help string, pts []HistPoint) {
	head(w, name, help, "histogram")
	for _, p := range pts {
		var cum uint64
		for i, b := range p.Hist.Bounds {
			cum += p.Hist.Counts[i]
			fmt.Fprintf(w, "%s_bucket%s %d\n", name, plabels(p.Labels, "le", fnum(b)), cum)
		}
		fmt.Fprintf(w, "%s_bucket%s %d\n", name, plabels(p.Labels, "le", "+Inf"), p.Hist.Count)
		fmt.Fprintf(w, "%s_sum%s %s\n", name, plabels(p.Labels), fnum(p.Hist.Sum))
		fmt.Fprintf(w, "%s_count%s %d\n", name, plabels(p.Labels), p.Hist.Count)
	}
}

// WritePrometheus renders the CI series in Prometheus text format; rates maps an identity name to its remaining GitHub quota.
func WritePrometheus(w io.Writer, s Snapshot, rates map[string]int) {
	b := &bytes.Buffer{}
	writeCounts(b, MetricRuns, "Completed runs by org, repo, workflow, ref class and conclusion.", "counter", s.Runs)
	writeHist(b, MetricDuration, "Run duration in seconds, from creation to completion.", s.Duration)
	writeHist(b, MetricQueue, "Seconds a run waited before its first job started.", s.Queue)
	writeCounts(b, MetricFlaky, "Reruns (attempt above 1) that ended in success.", "counter", s.Flaky)
	writeCounts(b, MetricCost, "Run cost in minor currency units (cents).", "counter", s.Cost)
	head(b, MetricFindings, "Findings of completed runs by detector rule and severity.", "counter")
	for _, p := range s.Findings {
		fmt.Fprintf(b, "%s%s %d\n", MetricFindings, pl("org", p.Org, "repo", p.Repo, "rule", p.Rule, "severity", p.Severity), p.Value)
	}
	head(b, MetricRate, "GitHub API rate limit remaining per identity.", "gauge")
	for _, n := range sortedKeys(rates) {
		fmt.Fprintf(b, "%s%s %d\n", MetricRate, pl("identity", n), rates[n])
	}
	writeHist(b, MetricJobDuration, "Job runner seconds by workflow and job; the first 12 job names of a workflow keep a label, the rest are other.", s.JobDuration)
	writeCounts(b, MetricJobRuns, "Completed jobs by workflow, job, ref class and conclusion.", "counter", s.JobRuns)
	writeHist(b, MetricTimeToGreen, "Seconds from the first failed default branch run of a workflow to the next green one.", s.TimeToGreen)
	writeCounts(b, MetricDefaultRed, "1 while the latest settled default branch run of the workflow failed, else 0.", "gauge", s.Red)
	writeCounts(b, MetricFlakyPRs, "Pull requests, counted once per head branch, whose run needed a rerun to pass.", "counter", s.FlakyPRs)
	writeCounts(b, MetricWasted, "Runner seconds spent on reruns (attempt above 1) and on cancelled jobs.", "counter", s.Wasted)
	writeCounts(b, MetricRunnerSeconds, "Runner seconds of started jobs by runner class and OS.", "counter", s.RunnerSeconds)
	writeCounts(b, MetricRunnerBilled, "Billed runner minutes, rounded up per job, by runner class and OS.", "counter", s.RunnerBilled)
	writeCounts(b, MetricRunnerCost, "Runner cost in minor currency units (cents) by runner class and OS.", "counter", s.RunnerCost)
	writeCounts(b, MetricInFlight, "Runs queued or running now, by repository.", "gauge", s.InFlight)
	head(b, MetricExportStart, "Unix time the CI series started counting; runs completed earlier are not exported.", "gauge")
	fmt.Fprintf(b, "%s %d\n", MetricExportStart, s.Since.Unix())
	head(b, MetricLastRun, "Unix time the latest exported run completed.", "gauge")
	if !s.LastRun.IsZero() {
		fmt.Fprintf(b, "%s %d\n", MetricLastRun, s.LastRun.Unix())
	}
	head(b, MetricDropped, "CI series refused because the series cap was reached.", "counter")
	fmt.Fprintf(b, "%s %d\n", MetricDropped, s.Dropped)
	_, _ = w.Write(b.Bytes())
}
