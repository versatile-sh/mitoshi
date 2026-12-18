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

func fnum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func writeHist(w *bytes.Buffer, name string, pts []HistPoint) {
	for _, p := range pts {
		var cum uint64
		for i, b := range p.Hist.Bounds {
			cum += p.Hist.Counts[i]
			fmt.Fprintf(w, "%s_bucket%s %d\n", name, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow, "le", fnum(b)), cum)
		}
		fmt.Fprintf(w, "%s_bucket%s %d\n", name, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow, "le", "+Inf"), p.Hist.Count)
		fmt.Fprintf(w, "%s_sum%s %s\n", name, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow), fnum(p.Hist.Sum))
		fmt.Fprintf(w, "%s_count%s %d\n", name, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow), p.Hist.Count)
	}
}

// WritePrometheus renders the CI series in Prometheus text format; rates maps an identity name to its remaining GitHub quota.
func WritePrometheus(w io.Writer, s Snapshot, rates map[string]int) {
	b := &bytes.Buffer{}
	fmt.Fprintf(b, "# HELP %s Completed runs by org, repo, workflow and conclusion.\n# TYPE %s counter\n", MetricRuns, MetricRuns)
	for _, p := range s.Runs {
		fmt.Fprintf(b, "%s%s %d\n", MetricRuns, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow, "conclusion", p.Conclusion), p.Value)
	}
	fmt.Fprintf(b, "# HELP %s Run duration in seconds, from creation to completion.\n# TYPE %s histogram\n", MetricDuration, MetricDuration)
	writeHist(b, MetricDuration, s.Duration)
	fmt.Fprintf(b, "# HELP %s Seconds a run waited before its first job started.\n# TYPE %s histogram\n", MetricQueue, MetricQueue)
	writeHist(b, MetricQueue, s.Queue)
	fmt.Fprintf(b, "# HELP %s Reruns (attempt above 1) that ended in success.\n# TYPE %s counter\n", MetricFlaky, MetricFlaky)
	for _, p := range s.Flaky {
		fmt.Fprintf(b, "%s%s %d\n", MetricFlaky, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow), p.Value)
	}
	fmt.Fprintf(b, "# HELP %s Run cost in minor currency units (cents).\n# TYPE %s counter\n", MetricCost, MetricCost)
	for _, p := range s.Cost {
		fmt.Fprintf(b, "%s%s %d\n", MetricCost, pl("org", p.Org, "repo", p.Repo, "workflow", p.Workflow, "currency", CostCurrency), p.Value)
	}
	fmt.Fprintf(b, "# HELP %s Findings of completed runs by detector rule and severity.\n# TYPE %s counter\n", MetricFindings, MetricFindings)
	for _, p := range s.Findings {
		fmt.Fprintf(b, "%s%s %d\n", MetricFindings, pl("org", p.Org, "repo", p.Repo, "rule", p.Rule, "severity", p.Severity), p.Value)
	}
	fmt.Fprintf(b, "# HELP %s GitHub API rate limit remaining per identity.\n# TYPE %s gauge\n", MetricRate, MetricRate)
	for _, n := range sortedKeys(rates) {
		fmt.Fprintf(b, "%s%s %d\n", MetricRate, pl("identity", n), rates[n])
	}
	fmt.Fprintf(b, "# HELP %s CI series refused because the series cap was reached.\n# TYPE %s counter\n%s %d\n", MetricDropped, MetricDropped, MetricDropped, s.Dropped)
	_, _ = w.Write(b.Bytes())
}
