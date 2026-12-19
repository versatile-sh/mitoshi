package report

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	nameCap        = 80
	cellCap        = 120
	topSteps       = 5
	maxShardsN     = 8
	maxFindingRows = 50
)

// Markdown renders a RunView as the summary shared by the step summary, the pull request comment and --format md.
func Markdown(v model.RunView) string {
	var b strings.Builder
	t := v.Analysis.Totals
	state := string(v.Run.Status)
	if v.Run.Conclusion != "" {
		state = string(v.Run.Conclusion)
	}
	parts := []string{
		"**" + esc(v.Run.Workflow, nameCap) + "**",
		esc(state, nameCap),
		"wall " + fmtDur(t.WallS),
		"runner " + fmtDur(t.RunnerS),
	}
	if t.CostUSD != nil {
		parts = append(parts, "cost "+fmtUSD(*t.CostUSD))
	}
	if t.SavedS != nil || t.SavedUSD != nil {
		s := "saved"
		if t.SavedS != nil {
			s += " " + fmtDur(*t.SavedS)
		}
		if t.SavedUSD != nil {
			s += " (" + fmtUSD(*t.SavedUSD) + ")"
		}
		parts = append(parts, s)
	}
	b.WriteString("### " + strings.Join(parts, " · ") + "\n\n")

	findings := v.Analysis.Findings
	if len(findings) == 0 {
		b.WriteString("No findings.\n\n")
	} else {
		b.WriteString("| Severity | Detector | Target | Versus | Evidence | Saving |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		shown := topFindings(findings, maxFindingRows)
		for _, f := range shown {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
				esc(f.Severity, nameCap), esc(f.Detector, nameCap), esc(f.Target, cellCap),
				esc(f.Vs, cellCap), esc(evidenceText(f.Evidence), cellCap), esc(savingText(f.Savings), nameCap))
		}
		b.WriteString("\n")
		if more := len(findings) - len(shown); more > 0 {
			fmt.Fprintf(&b, "and %d more findings, lowest severity first omitted; read the full list with `mitoshi analyze`.\n\n", more)
		}
	}

	if len(v.Shards) > 0 {
		b.WriteString("| Shard set | Durations | Max/mean | Ideal | Balanced |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, s := range v.Shards {
			fmt.Fprintf(&b, "| %s | %s | %.2f | %s | %s |\n",
				esc(s.Group, nameCap), shardDurations(s.DurationS), s.Ratio, fmtDur(s.IdealS), yesNo(s.Balanced))
		}
		b.WriteString("\n")
	}

	if steps := slowestSteps(v); len(steps) > 0 {
		b.WriteString("| Slowest steps | Job | Duration | % of job | Trend |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, s := range steps {
			fmt.Fprintf(&b, "| %s | %s | %s | %.0f%% | %s |\n",
				esc(s.step.Name, nameCap), esc(s.job, nameCap), fmtDur(s.step.DurationS), s.step.PctOfJob, trendText(s.step.Trend))
		}
		b.WriteString("\n")
	}

	b.WriteString(coverageLine(v.Analysis.Coverage) + "\n")
	return b.String()
}

func topFindings(fs []model.Finding, n int) []model.Finding {
	if len(fs) <= n {
		return fs
	}
	out := append([]model.Finding(nil), fs...)
	sort.SliceStable(out, func(i, k int) bool { return model.SeverityRank(out[i].Severity) > model.SeverityRank(out[k].Severity) })
	return out[:n]
}

type rankedStep struct {
	job  string
	step model.StepView
}

func slowestSteps(v model.RunView) []rankedStep {
	var all []rankedStep
	for _, j := range v.Jobs {
		for _, s := range j.StepViews {
			if s.DurationS > 0 {
				all = append(all, rankedStep{job: j.Name, step: s})
			}
		}
	}
	sort.SliceStable(all, func(i, k int) bool {
		a, c := all[i], all[k]
		if a.step.DurationS != c.step.DurationS {
			return a.step.DurationS > c.step.DurationS
		}
		if a.job != c.job {
			return a.job < c.job
		}
		return a.step.Number < c.step.Number
	})
	if len(all) > topSteps {
		all = all[:topSteps]
	}
	return all
}

func trendText(t *model.Trend) string {
	if t == nil {
		return "-"
	}
	switch t.Verdict {
	case model.TrendWorse:
		return "▲ " + signedDur(t.DeltaS)
	case model.TrendBetter:
		return "▼ " + signedDur(t.DeltaS)
	case model.TrendSame:
		return "="
	}
	return "-"
}

func signedDur(s float64) string {
	if s < 0 {
		return "-" + fmtDur(-s)
	}
	return "+" + fmtDur(s)
}

func coverageLine(c model.Coverage) string {
	sources := "none"
	if len(c.Sources) > 0 {
		ss := make([]string, len(c.Sources))
		for i, s := range c.Sources {
			ss[i] = esc(s, nameCap)
		}
		sources = strings.Join(ss, ", ")
	}
	line := "Coverage: sources " + sources
	if len(c.Skipped) > 0 {
		ks := make([]string, len(c.Skipped))
		for i, s := range c.Skipped {
			ks[i] = esc(s.ID, nameCap) + " (" + esc(s.Reason, cellCap) + ")"
		}
		line += "; skipped " + strings.Join(ks, ", ")
	}
	return line + "."
}

func evidenceText(ev map[string]model.Metric) string {
	keys := make([]string, 0, len(ev))
	for k := range ev {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 2 {
		keys = keys[:2]
	}
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k + " " + metricText(ev[k])
	}
	return strings.Join(out, ", ")
}

func metricText(m model.Metric) string {
	n := trimFloat(m.V)
	switch m.U {
	case "pct":
		return n + "%"
	case "usd":
		return "$" + n
	case "":
		return n
	}
	return n + " " + m.U
}

func trimFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

func savingText(s model.Savings) string {
	var p []string
	if s.Seconds != nil {
		p = append(p, fmtDur(*s.Seconds))
	}
	if s.USD != nil {
		p = append(p, fmtUSD(*s.USD))
	}
	if len(p) == 0 {
		return "-"
	}
	return strings.Join(p, " / ")
}

func shardDurations(d []float64) string {
	n := len(d)
	if n > maxShardsN {
		n = maxShardsN
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = fmtDur(d[i])
	}
	s := strings.Join(out, " ")
	if len(d) > n {
		s += " …"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func fmtUSD(v float64) string {
	return "$" + strconv.FormatFloat(v, 'f', 2, 64)
}

func fmtDur(s float64) string {
	if s < 0 {
		s = 0
	}
	n := int(s + 0.5)
	switch {
	case n < 60:
		return fmt.Sprintf("%ds", n)
	case n < 3600:
		return fmt.Sprintf("%dm%02ds", n/60, n%60)
	}
	return fmt.Sprintf("%dh%02dm", n/3600, n%3600/60)
}

func esc(s string, limit int) string {
	var b strings.Builder
	n := 0
	for _, r := range s {
		if n >= limit {
			b.WriteString("…")
			break
		}
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
			continue
		case r == '|', r == '\\', r == '[', r == ']', r == '*', r == '_', r == '~':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '`':
			b.WriteByte('\'')
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '&':
			b.WriteString("&amp;")
		case r == '@':
			b.WriteString("@\u200b")
		case r == '#':
			b.WriteString("#\u200b")
		default:
			b.WriteRune(r)
		}
		n++
	}
	return strings.ReplaceAll(b.String(), "://", ":\u200b//")
}
