package report

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const (
	nameCap        = 80
	cellCap        = 120
	storyCap       = 400
	topSteps       = 5
	maxShardsN     = 8
	maxFindingRows = 50
)

// Markdown renders a RunView as the summary shared by the step summary, the pull request comment and --format md.
func Markdown(v model.RunView) string { return markdown(v, nil) }

func markdown(v model.RunView, tests *testResults) string {
	var b strings.Builder
	t := v.Analysis.Totals
	state := string(v.Run.Status)
	if v.Run.Conclusion != "" {
		state = string(v.Run.Conclusion)
	}
	parts := []string{
		"**" + esc(model.WorkflowInWords(v.Run.Workflow), nameCap) + "**",
		esc(state, nameCap),
		"duration " + textx.Duration(t.WallS),
		"machine time " + textx.Duration(t.RunnerS),
	}
	if t.CostUSD != nil {
		parts = append(parts, "cost "+fmtUSD(*t.CostUSD))
	}
	if t.SavedS != nil || t.SavedUSD != nil {
		s := "could save"
		if t.SavedS != nil {
			s += " " + textx.Duration(*t.SavedS)
		}
		if t.SavedUSD != nil {
			s += " (" + fmtUSD(*t.SavedUSD) + ")"
		}
		parts = append(parts, s)
	}
	b.WriteString("### " + strings.Join(parts, " · ") + "\n\n")
	writeWhy(&b, v, toldBy(tests))

	writeFindings(&b, v)

	if len(v.Shards) > 0 {
		b.WriteString("| Split jobs | Took | The longest | Evenly split | Even |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, s := range v.Shards {
			fmt.Fprintf(&b, "| %s | %s | %.1f times the average | %s | %s |\n",
				esc(s.Group, nameCap), shardDurations(s.DurationS), s.Ratio, textx.Duration(s.IdealS), yesNo(s.Balanced))
		}
		b.WriteString("\n")
	}

	if steps := slowestSteps(v); len(steps) > 0 {
		b.WriteString("| Slowest steps | Job | Duration | Of its job | Against usual |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, s := range steps {
			fmt.Fprintf(&b, "| %s | %s | %s | %.0f%% | %s |\n",
				esc(s.step.Name, nameCap), esc(s.job, nameCap), textx.Duration(s.step.DurationS), s.step.PctOfJob, trendText(s.step.Trend))
		}
		b.WriteString("\n")
	}

	b.WriteString(coverageLine(v.Analysis.Coverage) + "\n")
	return b.String()
}

func ofFailures(f model.Finding) bool {
	return detect.DescribeOne(f.Detector).Category == detect.CategoryFailures
}

func writeFindings(b *strings.Builder, v model.RunView) {
	findings := v.Analysis.Findings
	if len(diagnosed(v)) > 0 {
		findings = slices.DeleteFunc(slices.Clone(findings), ofFailures)
	}
	if len(findings) == 0 {
		b.WriteString("Nothing to improve was found.\n\n")
		return
	}
	b.WriteString("| Severity | What was found | Where | What to do | Could save | Check |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	shown := topFindings(findings, maxFindingRows)
	for _, f := range shown {
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s |\n",
			esc(f.Severity, nameCap), foundText(f), esc(cmp.Or(detect.Place(f), "-"), 2*cellCap), esc(cmp.Or(f.Action.Text, "-"), storyCap), esc(savingText(f.Savings), nameCap), esc(f.Detector, nameCap))
	}
	b.WriteString("\n")
	if more := len(findings) - len(shown); more > 0 {
		b.WriteString("And " + strconv.Itoa(more) + " more of the least severe. `mitoshi analyze` lists them all.\n\n")
	}
}

func foundText(f model.Finding) string {
	said := "**" + esc(cmp.Or(f.Title, detect.DescribeOne(f.Detector).Name), 2*cellCap) + "**"
	if f.Happened != "" {
		said += "<br>" + esc(f.Happened, storyCap)
	}
	return said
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
		return "-" + textx.Duration(-s)
	}
	return "+" + textx.Duration(s)
}

var sourceNames = map[string]string{"jobs": "the jobs", "history": "earlier runs", "samples": "what the machines measured"}

func coverageLine(c model.Coverage) string {
	read := make([]string, len(c.Sources))
	for i, s := range c.Sources {
		read[i] = esc(cmp.Or(sourceNames[s], s), nameCap)
	}
	said := "Read from: " + cmp.Or(strings.Join(read, ", "), "nothing yet") + "."
	if gaps := notChecked(c); gaps != "" {
		said += " Not checked: " + esc(gaps, 2*storyCap) + "."
	}
	return said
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
		p = append(p, textx.Duration(*s.Seconds))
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
		out[i] = textx.Duration(d[i])
	}
	s := strings.Join(out, ", ")
	if len(d) > n {
		s += ", …"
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
