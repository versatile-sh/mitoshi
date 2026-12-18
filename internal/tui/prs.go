package tui

import (
	"fmt"
	"strings"

	"github.com/versatile-sh/mitoshi/internal/model"
)

func prColumns(w int) map[string]int {
	avail := w - 2
	planned := map[string]int{"checks": 10}
	avail -= 11
	order := []runColumn{{"state", 6, false}, {"num", 6, true}, {"age", 5, true}, {"branch", 18, false}, {"author", 12, false}}
	for _, c := range order {
		if avail-(c.w+1)-1 >= minTitle {
			planned[c.name] = c.w
			avail -= c.w + 1
		}
	}
	planned["title"] = max(1, avail-1)
	return planned
}

func prStateCell(t theme, p model.PRSummary, n int) string {
	label, color := p.State, colDim
	switch {
	case p.State == model.PRStateOpen && p.Draft:
		label = "draft"
	case p.State == model.PRStateOpen:
		color = colGreen
	case p.State == model.PRStateMerged:
		color = colViolet
	case p.State == model.PRStateClosed:
		color = colRed
	}
	return t.fg(color, fit(label, n))
}

func checksCell(t theme, c model.CheckRollup, n int) string {
	g, color := "–", colDim
	switch c.State {
	case model.RollupSuccess:
		g, color = "✔", colGreen
	case model.RollupFailure:
		g, color = "✘", colRed
	case model.RollupRunning:
		g, color = "●", colAccent
	case model.RollupPending:
		g = "◌"
	}
	if c.Total == 0 {
		return t.dim(fit("–", n))
	}
	return t.fg(color, fit(fmt.Sprintf("%s %d/%d", g, c.Success, c.Total), n))
}

func prHeader(cp map[string]int) string {
	var b strings.Builder
	b.WriteString("  ")
	if n, ok := cp["state"]; ok {
		b.WriteString(fit("state", n) + " ")
	}
	if n, ok := cp["num"]; ok {
		b.WriteString(fitRight("pr", n) + " ")
	}
	b.WriteString(fit("title", cp["title"]) + " ")
	if n, ok := cp["branch"]; ok {
		b.WriteString(fit("branch", n) + " ")
	}
	if n, ok := cp["author"]; ok {
		b.WriteString(fit("author", n) + " ")
	}
	if n, ok := cp["age"]; ok {
		b.WriteString(fitRight("age", n) + " ")
	}
	b.WriteString(fit("checks", cp["checks"]))
	return strings.TrimRight(b.String(), " ")
}

func prRow(s state, p model.PRSummary, sel bool, cp map[string]int, w int) string {
	t := s.th
	if sel {
		t = theme{}
	}
	marker := " "
	if sel {
		marker = ">"
	}
	var b strings.Builder
	b.WriteString(marker + " ")
	if n, ok := cp["state"]; ok {
		b.WriteString(prStateCell(t, p, n) + " ")
	}
	if n, ok := cp["num"]; ok {
		b.WriteString(fitRight(fmt.Sprintf("#%d", p.Number), n) + " ")
	}
	b.WriteString(fit(clean(p.Title), cp["title"]) + " ")
	if n, ok := cp["branch"]; ok {
		b.WriteString(t.dim(fit(clean(p.Branch), n)) + " ")
	}
	if n, ok := cp["author"]; ok {
		b.WriteString(t.dim(fit(clean(p.Author), n)) + " ")
	}
	if n, ok := cp["age"]; ok {
		b.WriteString(t.dim(fitRight(ago(s.now, p.UpdatedAt), n)) + " ")
	}
	b.WriteString(checksCell(t, p.Checks, cp["checks"]))
	line := strings.TrimRight(b.String(), " ")
	if sel {
		return s.th.selected(clip(line, w))
	}
	return clip(line, w)
}

func renderPRs(s state, w, h int) string {
	t := s.th
	rows := s.visiblePRs()
	lines := []string{clip(brand(t)+t.dim("  "+clean(strings.Join(s.repos, ", ")))+t.dim(fmt.Sprintf("  %d open pull requests", len(rows))), w), ""}
	if s.help {
		return frame(append(lines, helpLines(t, screenPRs)...), w, h)
	}
	cp := prColumns(w)
	lines = append(lines, t.dim(clip(prHeader(cp), w)))
	if len(rows) == 0 {
		lines = append(lines, "  "+t.dim("no open pull requests"))
	}
	from, to := window(s.prCursor, len(rows), h-len(lines)-1)
	for i := from; i < to; i++ {
		lines = append(lines, prRow(s, rows[i], i == s.prCursor, cp, w))
	}
	for len(lines) < h-1 {
		lines = append(lines, "")
	}
	return frame(append(lines, footer(s, "j/k move  r refresh  p runs  ? help  q back", w)), w, h)
}
