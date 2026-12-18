package tui

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func elapsed(s state) float64 {
	v := s.view
	e := v.ElapsedS
	if v.Run.Status != model.StatusCompleted && !s.now.IsZero() && s.now.After(v.At) && !v.At.IsZero() {
		e += s.now.Sub(v.At).Seconds()
	}
	return e
}

func overallPct(v model.RunView) float64 {
	if v.Run.Status == model.StatusCompleted {
		return 100
	}
	if len(v.Jobs) == 0 {
		return 0
	}
	sum := 0.0
	for _, j := range v.Jobs {
		switch {
		case j.Status == model.StatusCompleted:
			sum += 100
		case j.Progress != nil:
			sum += j.Progress.Pct
		}
	}
	return sum / float64(len(v.Jobs))
}

func renderRun(s state, w, h int) string {
	t := s.th
	if s.help {
		return frame(append([]string{brand(t)}, helpLines(t, screenRun)...), w, h)
	}
	if !s.loaded {
		msg := "loading run…"
		if s.err != "" {
			msg = clean(s.err)
		}
		lines := []string{brand(t) + t.dim(fmt.Sprintf("  %s #%d", clean(s.ref.Repo), s.ref.ID)), "", "  " + msg}
		for len(lines) < h-1 {
			lines = append(lines, "")
		}
		return frame(append(lines, footer(s, "q back  ? help", w)), w, h)
	}
	v := s.view
	head := runHead(s, w)
	avail := h - len(head) - 1

	job := selectedJob(s)
	nSteps := 0
	if job != nil {
		nSteps = len(job.StepViews)
	}
	des := map[string]int{
		"jobs":   3 + len(v.Jobs),
		"steps":  2 + nSteps,
		"fp":     4,
		"shards": 0,
		"finds":  2 + len(v.Analysis.Findings),
		"diag":   2 + len(s.failures()),
		"prof":   0,
	}
	floor := map[string]int{"jobs": 4, "steps": 3, "fp": 3, "shards": 2, "finds": 3, "diag": 3, "prof": 0}
	if n := len(profiledSteps(job)); n > 0 {
		des["prof"], floor["prof"] = 1+min(n, profileRows), 2
	}
	if len(s.failures()) > 0 {
		des["diag"]++
	}
	if len(v.Shards) > 0 {
		des["shards"] = 1 + len(v.Shards)
	} else {
		floor["shards"] = 0
	}
	if len(v.Analysis.Findings) > 0 {
		des["finds"]++
	}
	order := []string{"finds", "shards", "prof", "steps", "jobs", "fp", "diag"}
	switch s.pane {
	case paneFindings:
		order = []string{"jobs", "steps", "prof", "shards", "fp", "diag", "finds"}
	case paneDiagnosis:
		order = []string{"finds", "shards", "prof", "steps", "jobs", "fp", "diag"}
	}
	total := 0
	for _, n := range des {
		total += n
	}
	for _, k := range order {
		if total <= avail {
			break
		}
		cut := total - avail
		if room := des[k] - floor[k]; cut > room {
			cut = max(room, 0)
		}
		des[k] -= cut
		total -= cut
	}

	lines := append([]string{}, head...)
	lines = append(lines, jobsSection(s, w, des["jobs"])...)
	lines = append(lines, diagnosisSection(s, w, des["diag"])...)
	lines = append(lines, stepsSection(s, job, w, des["steps"])...)
	lines = append(lines, profileSection(s, job, w, des["prof"])...)
	lines = append(lines, footprintSection(s, job, w, des["fp"])...)
	lines = append(lines, shardsSection(s, w, des["shards"])...)
	lines = append(lines, findingsSection(s, w, des["finds"])...)
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	if len(lines) > h-1 {
		lines = lines[:h-1]
	}
	return frame(append(lines, footer(s, "tab pane  j/k move  c copy json  q back  ? help", w)), w, h)
}

func selectedJob(s state) *model.JobView {
	if s.job < 0 || s.job >= len(s.view.Jobs) {
		return nil
	}
	return &s.view.Jobs[s.job]
}

func runHead(s state, w int) []string {
	t := s.th
	v := s.view
	r := v.Run
	g := statusGlyph(r.Status, r.Conclusion)
	title := clean(r.Title)
	if title == "" {
		title = fmt.Sprintf("run %d", r.ID)
	}
	l1 := t.fg(g.color, g.r) + " " + t.bold(title) + t.dim(fmt.Sprintf("  #%d", r.ID))
	sha := r.SHA
	if len(sha) > 7 {
		sha = sha[:7]
	}
	meta := []string{clean(r.Workflow), clean(r.Branch), sha, clean(r.Event), clean(r.Actor)}
	kept := meta[:0]
	for _, m := range meta {
		if m != "" {
			kept = append(kept, m)
		}
	}
	l2 := t.dim(strings.Join(kept, " · "))
	e := elapsed(s)
	pct := overallPct(v)
	l3 := fmt.Sprintf("%s %s  %s %s", t.dim("elapsed"), fmtDur(e), t.dim("eta"), etaText(s))
	l3 += "  " + t.fg(colAccent, bar(pct/100, max(8, min(w/6, 30)))) + fmt.Sprintf(" %3.0f%%", pct)
	done := 0
	for _, j := range v.Jobs {
		if j.Status == model.StatusCompleted {
			done++
		}
	}
	l3 += t.dim(fmt.Sprintf("  jobs %d/%d", done, len(v.Jobs)))
	if tr := v.Trend; tr != nil && tr.Verdict != model.TrendUnknown {
		arrow, color := trendArrow(tr)
		l3 += "  " + t.fg(color, fmt.Sprintf("%s %+.0f%%", arrow, tr.DeltaPct)) + t.dim(fmt.Sprintf(" vs p50 %s (n=%d)", fmtDur(tr.P50S), tr.N))
	}
	return []string{clip(l1, w), clip(l2, w), clip(l3, w)}
}

func etaText(s state) string {
	v := s.view
	if v.Run.Status == model.StatusCompleted {
		return "done"
	}
	if v.ETAS <= 0 {
		return "unknown"
	}
	left := v.ETAS
	if !s.now.IsZero() && !v.At.IsZero() && s.now.After(v.At) {
		left -= s.now.Sub(v.At).Seconds()
	}
	return "~" + fmtDur(math.Max(left, 0))
}

type cell struct {
	r     string
	color string
}

func jobBar(s state, jv model.JobView, total float64, bw int) string {
	t := s.th
	cells := make([]cell, bw)
	for i := range cells {
		cells[i] = cell{" ", ""}
	}
	per := total / float64(bw)
	at := func(sec float64) int { return min(max(int(sec/per), 0), bw) }
	paint := func(from, to float64, r, color string) {
		a, b := at(from), at(to)
		if b <= a && to > from {
			b = a + 1
		}
		for i := a; i < b && i < bw; i++ {
			cells[i] = cell{r, color}
		}
	}
	start := jv.OffsetS
	if jv.Status == model.StatusCompleted || jv.StartedAt != nil {
		paint(start-jv.QueueS, start, "·", colFaint)
	} else {
		paint(start, start+jv.QueueS, "·", colFaint)
	}
	if jv.DurationS > 0 && jv.StartedAt != nil {
		jc := colDim
		if jv.Conclusion == model.ConclusionFailure || jv.Conclusion == model.ConclusionTimedOut {
			jc = colRed
		}
		paint(start, start+jv.DurationS, "▁", jc)
		for _, sv := range jv.StepViews {
			if sv.StartedAt == nil || sv.DurationS <= 0 {
				continue
			}
			off := start + sv.StartedAt.Sub(*jv.StartedAt).Seconds()
			r, color := "█", kindColor(sv.Kind)
			switch {
			case sv.Status == model.StatusInProgress:
				r, color = "▓", colAccent
				if s.frame%2 == 1 {
					r = "▒"
				}
			case sv.Conclusion == model.ConclusionFailure || sv.Conclusion == model.ConclusionTimedOut:
				color = colRed
			case sv.Conclusion == model.ConclusionSkipped:
				r, color = "░", colFaint
			}
			paint(off, off+sv.DurationS, r, color)
		}
	}
	if s.view.Run.Status != model.StatusCompleted {
		i := at(elapsed(s))
		if i >= bw {
			i = bw - 1
		}
		cells[i] = cell{"┃", colAccent}
	}
	var b strings.Builder
	for i := 0; i < len(cells); {
		j := i
		var run strings.Builder
		for j < len(cells) && cells[j].color == cells[i].color {
			run.WriteString(cells[j].r)
			j++
		}
		b.WriteString(t.fg(cells[i].color, run.String()))
		i = j
	}
	return b.String()
}

func axis(t theme, total float64, bw int) string {
	buf := []rune(strings.Repeat(" ", bw))
	last := -1
	for i := 0; i <= 4; i++ {
		label := []rune(fmtDur(total * float64(i) / 4))
		x := i * bw / 4
		if i == 4 {
			x = bw - len(label)
		}
		if x <= last || x < 0 || x+len(label) > bw {
			continue
		}
		copy(buf[x:], label)
		last = x + len(label)
	}
	return t.dim(string(buf))
}

func timelineTotal(v model.RunView, e float64) float64 {
	total := math.Max(e, 1)
	for _, j := range v.Jobs {
		total = math.Max(total, j.OffsetS+j.DurationS)
	}
	return total
}

func jobsSection(s state, w, n int) []string {
	if n <= 0 {
		return nil
	}
	t := s.th
	v := s.view
	nameW := min(max(w/4, 16), 34)
	bw := max(10, w-nameW-11)
	out := []string{rule(t, fmt.Sprintf("jobs (%d)", len(v.Jobs)), w, s.pane == paneJobs)}
	rows := n - 2
	if n < 3 {
		rows = n - 1
	}
	total := timelineTotal(v, elapsed(s))
	from, to := window(s.job, len(v.Jobs), rows)
	for i := from; i < to; i++ {
		jv := v.Jobs[i]
		g := statusGlyph(jv.Status, jv.Conclusion)
		crit := " "
		if jv.Critical {
			crit = "◆"
		}
		name := fit(crit+clean(jv.Name), nameW)
		marker := " "
		if i == s.job {
			marker = ">"
			if s.pane == paneJobs {
				name = t.selected(name)
			} else {
				name = t.bold(name)
			}
		}
		out = append(out, marker+t.fg(g.color, g.r)+" "+name+" "+jobBar(s, jv, total, bw)+" "+fitRight(fmtDur(jv.DurationS), 6))
	}
	if len(out) < n {
		out = append(out, strings.Repeat(" ", nameW+4)+axis(t, total, bw))
	}
	return out
}

func stepsSection(s state, job *model.JobView, w, n int) []string {
	if n <= 0 || job == nil {
		return nil
	}
	t := s.th
	out := []string{rule(t, "steps · "+clean(job.Name), w, false)}
	wide := w >= 120
	basisW := 0
	if wide {
		basisW = 26
	}
	fixed := 4 + 8 + 6 + 15 + 9 + 6 + 6
	if wide {
		fixed += basisW + 1
	}
	nameW := max(10, w-fixed)
	hdr := "  " + fit("#", 3) + fit("step", nameW) + " " + fitRight("took", 7) + fitRight("%job", 6) + "  " + fit("progress", 14)
	if wide {
		hdr += fit("basis", basisW+1)
	}
	hdr += fit("trend", 9) + fit("sat", 6)
	out = append(out, t.dim(clip(hdr, w)))
	rows := n - 2
	shown := job.StepViews
	extra := 0
	if len(shown) > rows {
		if rows > 0 {
			extra = len(shown) - (rows - 1)
			shown = shown[:rows-1]
		} else {
			shown = nil
		}
	}
	for _, sv := range shown {
		g := statusGlyph(sv.Status, sv.Conclusion)
		line := " " + t.fg(g.color, g.r) + fit(fmt.Sprintf("%d", sv.Number), 3) + fit(clean(sv.Name), nameW) + " " + fitRight(fmtDur(sv.DurationS), 7) + fitRight(fmt.Sprintf("%.0f%%", sv.PctOfJob), 6) + "  "
		prog, basis := progressCells(sv)
		line += fit(prog, 14)
		if wide {
			line += t.dim(fit(basis, basisW+1))
		}
		line += trendCell(t, sv.Trend)
		line += satCell(t, sv.Footprint)
		out = append(out, clip(line, w))
	}
	if extra > 0 {
		out = append(out, t.dim(fmt.Sprintf("  … %d more steps", extra)))
	}
	return out
}

func progressCells(sv model.StepView) (string, string) {
	p := sv.Progress
	if p == nil {
		return "·", ""
	}
	if p.Level == model.ProgressDone {
		return "done", clean(p.Basis)
	}
	if p.Level == model.ProgressIndeterminate {
		return "indeterminate", clean(p.Basis)
	}
	return fmt.Sprintf("%s %.0f%%", p.Level, p.Pct), clean(p.Basis)
}

func trendCell(t theme, tr *model.Trend) string {
	if tr == nil || tr.Verdict == model.TrendUnknown {
		return fit("·", 9)
	}
	arrow, color := trendArrow(tr)
	txt := arrow
	if tr.Verdict != model.TrendSame {
		txt = fmt.Sprintf("%s%+.0fs", arrow, tr.DeltaS)
	}
	return t.fg(color, fit(txt, 9))
}

func satCell(t theme, fp *model.Footprint) string {
	if fp == nil || fp.Saturation == "" {
		return fit("", 6)
	}
	return t.fg(colAmber, fit(clean(fp.Saturation), 6))
}

func levelGlyph(pct float64) string {
	levels := []rune("▁▂▃▄▅▆▇█")
	i := int(pct / 100 * 7.999)
	return string(levels[min(max(i, 0), len(levels)-1)])
}

func loadColor(pct float64) string {
	switch {
	case pct >= 90:
		return colRed
	case pct >= 70:
		return colAmber
	}
	return colGreen
}

func footprintSection(s state, job *model.JobView, w, n int) []string {
	if n <= 0 {
		return nil
	}
	t := s.th
	title := "footprint · cpu % and memory % per step"
	out := []string{rule(t, title, w, false)}
	var steps []model.StepView
	if job != nil {
		for _, sv := range job.StepViews {
			if sv.DurationS > 0 && sv.Conclusion != model.ConclusionSkipped {
				steps = append(steps, sv)
			}
		}
	}
	if !s.view.HasSample || len(steps) == 0 {
		return append(out, t.dim("  no runner samples for this job: add the sampler to see cpu and memory"))
	}
	wc := max(w-5, 8)
	for len(steps) > 1 && len(steps)*2-1 > wc {
		drop := 0
		for i, sv := range steps {
			if sv.DurationS < steps[drop].DurationS {
				drop = i
			}
		}
		steps = append(steps[:drop], steps[drop+1:]...)
	}
	widths := segmentWidths(steps, wc-(len(steps)-1))
	lines := []string{"cpu  ", "mem  "}
	for i, sv := range steps {
		for r := range lines {
			if i > 0 {
				lines[r] += t.dim("│")
			}
			val, ok := 0.0, false
			if fp := sv.Footprint; fp != nil && fp.Samples > 0 {
				ok = true
				val = fp.CPUAvg
				if r == 1 {
					val = fp.MemPeakPct
				}
			}
			if !ok {
				lines[r] += t.dim(strings.Repeat("·", widths[i]))
				continue
			}
			lines[r] += t.fg(loadColor(val), strings.Repeat(levelGlyph(val), widths[i]))
		}
	}
	out = append(out, lines...)
	if n >= 4 {
		out = append(out, t.dim("  ▁ 0%  █ 100%  │ step boundary  · no samples in step"))
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func segmentWidths(steps []model.StepView, total int) []int {
	widths := make([]int, len(steps))
	sum := 0.0
	for _, sv := range steps {
		sum += sv.DurationS
	}
	used := 0
	longest := 0
	for i, sv := range steps {
		widths[i] = max(1, int(sv.DurationS/sum*float64(total)))
		used += widths[i]
		if sv.DurationS > steps[longest].DurationS {
			longest = i
		}
	}
	if used < total {
		widths[longest] += total - used
	}
	for used > total {
		k := longest
		for i := range widths {
			if widths[i] > widths[k] {
				k = i
			}
		}
		if widths[k] <= 1 {
			break
		}
		widths[k]--
		used--
	}
	return widths
}

func shardsSection(s state, w, n int) []string {
	if n <= 0 || len(s.view.Shards) == 0 {
		return nil
	}
	t := s.th
	out := []string{rule(t, "shard sets", w, false)}
	for _, sh := range s.view.Shards {
		if len(out) >= n {
			break
		}
		tag := t.fg(colGreen, "balanced")
		if !sh.Balanced {
			tag = t.fg(colAmber, "imbalanced")
		}
		line := fmt.Sprintf("  %s  %d jobs  ratio %.2fx  max %s  mean %s  ",
			fit(clean(sh.Group), max(10, min(w/3, 32))), len(sh.JobIDs), sh.Ratio, fmtDur(sh.MaxS), fmtDur(sh.MeanS))
		out = append(out, clip(line+tag, w))
	}
	return out
}

func sevBadge(sev string) string {
	switch sev {
	case "critical":
		return "CRIT"
	case "medium":
		return "MED "
	}
	return fit(strings.ToUpper(sev), 4)
}

func findingsSection(s state, w, n int) []string {
	if n <= 0 {
		return nil
	}
	t := s.th
	fs := s.view.Analysis.Findings
	out := []string{rule(t, fmt.Sprintf("findings (%d)", len(fs)), w, s.pane == paneFindings)}
	if len(fs) == 0 {
		return append(out, t.dim("  no findings"))
	}
	rows := n - 1
	detail := rows >= 3
	if detail {
		rows--
	}
	from, to := window(s.finding, len(fs), rows)
	for i := from; i < to; i++ {
		f := fs[i]
		marker := " "
		if i == s.finding {
			marker = ">"
		}
		saving := ""
		if f.Savings.Seconds != nil && *f.Savings.Seconds > 0 {
			saving = "save " + fmtDur(*f.Savings.Seconds)
		}
		vsW := min(max(w/4, 12), 40)
		titleW := max(10, w-8-vsW-11-3)
		line := marker + " " + t.fg(severityColor(f.Severity), sevBadge(f.Severity)) + " " + fit(clean(f.Title), titleW) + " " + t.dim(fit(clean(f.Vs), vsW)) + " " + fitRight(saving, 10)
		if i == s.finding && s.pane == paneFindings {
			line = t.bold(line)
		}
		out = append(out, clip(line, w))
	}
	if detail {
		f := fs[s.finding]
		out = append(out, t.dim(clip("  fix: "+clean(f.Action.Text), w)))
	}
	return out
}

func failureLoc(f model.Failure) string {
	if f.File == "" {
		return ""
	}
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", clean(f.File), f.Line)
	}
	return clean(f.File)
}

func diagnosisSection(s state, w, n int) []string {
	if n <= 0 {
		return nil
	}
	t := s.th
	fs := s.failures()
	out := []string{rule(t, fmt.Sprintf("diagnosis (%d)", len(fs)), w, s.pane == paneDiagnosis)}
	if len(fs) == 0 {
		msg := "no failures diagnosed"
		if s.view.Diagnosis == nil {
			msg = "diagnosis unavailable until the job logs are read"
		}
		return append(out, t.dim("  "+msg))
	}
	rows := n - 1
	detail := rows >= 3
	if detail {
		rows--
	}
	locW := min(max(w/3, 14), 44)
	titleW := max(10, w-15-locW-10)
	from, to := window(s.failure, len(fs), rows)
	for i := from; i < to; i++ {
		f := fs[i]
		marker := " "
		if i == s.failure {
			marker = ">"
		}
		jobs := ""
		if c := max(f.Count, len(f.JobIDs)); c > 1 {
			jobs = fmt.Sprintf("in %d jobs", c)
		}
		line := marker + " " + t.fg(failureColor(f.Kind), fit(clean(f.Kind), 10)) + " " + fit(clean(f.Title), titleW) + " " + t.dim(fit(failureLoc(f), locW)) + " " + fitRight(jobs, 10)
		if i == s.failure && s.pane == paneDiagnosis {
			line = t.bold(line)
		}
		out = append(out, clip(line, w))
	}
	if detail {
		out = append(out, t.dim(clip("  hint: "+clean(fs[s.failure].Hint), w)))
	}
	return out
}

const profileRows = 4

func profiledSteps(job *model.JobView) []model.StepView {
	if job == nil {
		return nil
	}
	var out []model.StepView
	for _, sv := range job.StepViews {
		if sv.Profile != nil && len(sv.Profile.Procs) > 0 {
			out = append(out, sv)
		}
	}
	return out
}

func fmtBytes(b uint64) string {
	const unit = 1024.0
	v := float64(b)
	for _, suffix := range []string{"B", "K", "M", "G"} {
		if v < unit || suffix == "G" {
			return fmt.Sprintf("%.0f%s", v, suffix)
		}
		v /= unit
	}
	return ""
}

func profileSection(s state, job *model.JobView, w, n int) []string {
	steps := profiledSteps(job)
	if n <= 1 || len(steps) == 0 {
		return nil
	}
	t := s.th
	out := []string{rule(t, "profile · top processes per step", w, false)}
	rows := n - 1
	if len(steps) > rows {
		heavy := append([]model.StepView{}, steps...)
		sort.SliceStable(heavy, func(i, j int) bool { return heavy[i].DurationS > heavy[j].DurationS })
		keep := map[int]bool{}
		for _, sv := range heavy[:rows] {
			keep[sv.Number] = true
		}
		kept := steps[:0:0]
		for _, sv := range steps {
			if keep[sv.Number] {
				kept = append(kept, sv)
			}
		}
		steps = kept
	}
	nameW := min(max(w/4, 12), 30)
	for _, sv := range steps {
		procs := sv.Profile.Procs[:min(len(sv.Profile.Procs), 3)]
		parts := make([]string, len(procs))
		for i, p := range procs {
			parts[i] = fmt.Sprintf("%s %.0f%% %s", clean(p.Name), p.CPUSharePct, fmtBytes(p.RSSPeak))
		}
		out = append(out, clip("  "+fit(clean(sv.Name), nameW)+" "+t.dim(strings.Join(parts, "  ")), w))
	}
	return out
}
