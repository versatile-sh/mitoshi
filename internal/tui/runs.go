package tui

import (
	"fmt"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/textx"
)

const minTitle = 14

type glyph struct {
	r     string
	color string
}

func statusGlyph(st model.Status, c model.Conclusion) glyph {
	if st != model.StatusCompleted {
		if st == model.StatusInProgress {
			return glyph{"●", colAccent}
		}
		return glyph{"◌", colDim}
	}
	switch c {
	case model.ConclusionSuccess:
		return glyph{"✔", colGreen}
	case model.ConclusionFailure, model.ConclusionTimedOut:
		return glyph{"✘", colRed}
	case model.ConclusionCancelled:
		return glyph{"⊘", colAmber}
	}
	return glyph{"–", colDim}
}

func trendArrow(t *model.Trend) (string, string) {
	if t == nil {
		return "", colDim
	}
	switch t.Verdict {
	case model.TrendWorse:
		return "▲", colRed
	case model.TrendBetter:
		return "▼", colGreen
	case model.TrendSame:
		return "≈", colDim
	}
	return "", colDim
}

func sevShort(sev string) string {
	switch sev {
	case "critical":
		return "crit"
	case "medium":
		return "med"
	}
	return sev
}

type runColumn struct {
	name  string
	w     int
	right bool
}

func runColumns(w int) map[string]int {
	avail := w - 2
	planned := map[string]int{}
	order := []runColumn{{"dur", 9, true}, {"age", 5, true}, {"workflow", 14, false}, {"jobs", 11, false}, {"findings", 8, false}, {"branch", 16, false}}
	for _, c := range order {
		if avail-(c.w+1)-1 >= minTitle {
			planned[c.name] = c.w
			avail -= c.w + 1
		}
	}
	planned["title"] = max(1, avail-1)
	return planned
}

func renderRuns(s state, w, h int) string {
	t := s.th
	rows := s.visible()
	cp := runColumns(w)
	lines := make([]string, 0, h)
	total := 0
	for _, r := range s.repos {
		total += len(s.runs[r])
	}
	lines = append(lines, clip(brand(t)+t.dim("  "+clean(strings.Join(s.repos, ", ")))+t.dim(fmt.Sprintf("  %d/%d runs", len(rows), total)), w))
	lines = append(lines, filterLine(s, w))
	if s.help {
		return frame(append(lines, helpLines(t, screenRuns)...), w, h)
	}
	lines = append(lines, t.dim(clip(runHeader(cp), w)))
	body := h - len(lines) - 1
	if len(rows) == 0 {
		msg := "no runs yet"
		if total == 0 && !s.allPolled() {
			msg = "loading runs"
		}
		if total > 0 {
			msg = "no runs match the filter"
		}
		if why := s.problem(); why != "" && total == 0 {
			for _, row := range textx.Rows(clean(why), w-2, body) {
				lines = append(lines, "  "+t.fg(colRed, row))
			}
		} else {
			lines = append(lines, "  "+t.dim(msg))
		}
	}
	from, to := window(s.cursor, len(rows), body)
	for i := from; i < to; i++ {
		lines = append(lines, runRow(s, rows[i], i == s.cursor, cp, w))
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	lines = append(lines, footer(s, "j/k move  enter open  a/r/f/s filter  / search  p prs  ? help  q quit", w))
	return frame(lines, w, h)
}

func filterLine(s state, w int) string {
	t := s.th
	parts := make([]string, 0, len(filterNames)+1)
	keys := []string{"a", "r", "f", "s"}
	for i, n := range filterNames {
		label := keys[i] + ":" + n
		if statusFilter(i) == s.filter {
			parts = append(parts, t.accent("["+label+"]"))
		} else {
			parts = append(parts, t.dim(" "+label+" "))
		}
	}
	line := strings.Join(parts, "")
	switch {
	case s.searching:
		line += "  " + t.paper("/"+clean(s.query)) + t.accent("_")
	case s.query != "":
		line += "  " + t.paper("/"+clean(s.query))
	}
	return clip(line, w)
}

func runHeader(cp map[string]int) string {
	var b strings.Builder
	b.WriteString("   ")
	if n, ok := cp["workflow"]; ok {
		b.WriteString(fit("workflow", n) + " ")
	}
	b.WriteString(fit("title", cp["title"]) + " ")
	if n, ok := cp["branch"]; ok {
		b.WriteString(fit("branch", n) + " ")
	}
	if n, ok := cp["age"]; ok {
		b.WriteString(fitRight("age", n) + " ")
	}
	if n, ok := cp["dur"]; ok {
		b.WriteString(fitRight("took", n) + " ")
	}
	if n, ok := cp["jobs"]; ok {
		b.WriteString(fit("jobs", n) + " ")
	}
	if n, ok := cp["findings"]; ok {
		b.WriteString(fit("findings", n))
	}
	return strings.TrimRight(b.String(), " ")
}

func runRow(s state, r model.RunSummary, sel bool, cp map[string]int, w int) string {
	t := s.th
	if sel {
		t = theme{}
	}
	g := statusGlyph(r.Status, r.Conclusion)
	marker := " "
	if sel {
		marker = ">"
	}
	var b strings.Builder
	b.WriteString(marker + t.fg(g.color, g.r) + " ")
	if n, ok := cp["workflow"]; ok {
		b.WriteString(fit(clean(model.WorkflowOf(r.Workflow)), n) + " ")
	}
	title := clean(model.TitleOf(r.Title))
	if title == "" {
		title = fmt.Sprintf("run %d", r.ID)
	}
	b.WriteString(fit(title, cp["title"]) + " ")
	if n, ok := cp["branch"]; ok {
		b.WriteString(t.dim(fit(clean(r.Branch), n)) + " ")
	}
	if n, ok := cp["age"]; ok {
		b.WriteString(t.dim(fitRight(ago(s.now, r.CreatedAt), n)) + " ")
	}
	if n, ok := cp["dur"]; ok {
		arrow, color := trendArrow(r.Trend)
		if arrow == "" {
			arrow = " "
		}
		d := fmtDur(r.DurationS)
		b.WriteString(strings.Repeat(" ", max(0, n-cols(d)-2)) + d + " " + t.fg(color, arrow) + " ")
	}
	if n, ok := cp["jobs"]; ok {
		b.WriteString(jobsCell(t, r, n) + " ")
	}
	if n, ok := cp["findings"]; ok {
		b.WriteString(findingsCell(t, r, n))
	}
	line := strings.TrimRight(b.String(), " ")
	if sel {
		return s.th.selected(clip(line, w))
	}
	return clip(line, w)
}

func jobsCell(t theme, r model.RunSummary, n int) string {
	if r.JobsTotal == 0 {
		return fit("–", n)
	}
	frac := float64(r.JobsDone) / float64(r.JobsTotal)
	color := colAccent
	if r.Status == model.StatusCompleted {
		color = colDim
	}
	cell := t.fg(color, bar(frac, 5)) + fmt.Sprintf(" %d/%d", r.JobsDone, r.JobsTotal)
	return cell + strings.Repeat(" ", max(0, n-cols(cell)))
}

func findingsCell(t theme, r model.RunSummary, n int) string {
	if r.Findings == 0 {
		return fit("·", n)
	}
	label := fmt.Sprintf("%d %s", r.Findings, sevShort(r.TopSeverity))
	return t.fg(severityColor(r.TopSeverity), fit(label, n))
}

func footer(s state, keys string, w int) string {
	t := s.th
	msg := ""
	switch {
	case s.err != "":
		msg = t.fg(colRed, clean(s.err))
	case s.note != "":
		msg = t.fg(colGreen, clean(s.note))
	case s.screen == screenRuns && len(s.visible()) > 0 && s.problem() != "":
		msg = t.fg(colRed, clean(s.problem()))
	}
	if msg == "" {
		return t.dim(clip(keys, w))
	}
	return clip(msg+"  "+t.dim(keys), w)
}

func helpLines(t theme, sc screen) []string {
	lines := []string{"", t.accent("keys"), ""}
	rows := [][2]string{
		{"j / k, arrows", "move"},
		{"?", "toggle this help"},
		{"ctrl+c", "quit"},
	}
	if sc == screenRuns {
		rows = append(rows,
			[2]string{"enter", "open the selected run"},
			[2]string{"a r f s", "all, running, failed, success"},
			[2]string{"/", "search workflow, title, branch, actor (enter keeps, esc clears)"},
			[2]string{"g / G", "first / last run"},
			[2]string{"p", "pull requests with their check rollup"},
			[2]string{"q", "quit"},
		)
	} else if sc == screenPRs {
		rows = append(rows,
			[2]string{"r", "refresh the pull requests"},
			[2]string{"g / G", "first / last pull request"},
			[2]string{"p, q, esc", "back to the runs list"},
		)
	} else {
		rows = append(rows,
			[2]string{"tab / shift+tab", "cycle panes: jobs, findings, why it failed"},
			[2]string{"enter", "on a red job: why it failed, with the lines of its log"},
			[2]string{"c", "copy the analysis JSON to the clipboard (OSC 52)"},
			[2]string{"q, esc", "back to the runs list"},
		)
	}
	for _, r := range rows {
		lines = append(lines, "  "+fit(r[0], 16)+t.dim(r[1]))
	}
	return lines
}

func (s state) allPolled() bool {
	for _, r := range s.repos {
		if !s.polled[r] {
			return false
		}
	}
	return true
}
