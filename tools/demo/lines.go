package main

import (
	"path/filepath"
	"regexp"
	"slices"

	"github.com/versatile-sh/mitoshi/internal/diag"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/platform/logs"
)

const (
	searchedRuns = 5
	searchedJobs = 2
)

var rePassedTest = regexp.MustCompile(`^\s+✓\s+\d+ `)

func (g *writer) logs() {
	if g.err != nil {
		return
	}
	var kept, lines []model.LogLine
	if g.err = readJSON(filepath.Join(g.dir, "logs.json"), &kept); g.err != nil {
		return
	}
	for _, l := range kept {
		if l.RunID == newestID || l.JobID == 155229400101 || l.JobID == 155229400118 {
			lines = append(lines, l)
		}
	}
	for _, r := range g.w.repos {
		runs := 0
		for _, s := range r.runs {
			if s.run.ID == newestID || s.run.Status != model.StatusCompleted || runs == searchedRuns {
				continue
			}
			failed := s.run.Conclusion == model.ConclusionFailure
			if !failed && runs > 0 {
				continue
			}
			runs++
			lines = append(lines, linesOf(s)...)
		}
	}
	slices.SortStableFunc(lines, func(a, b model.LogLine) int { return a.T.Compare(b.T) })
	g.value("logs.json", lines)
}

func linesOf(s *simRun) []model.LogLine {
	var out []model.LogLine
	jobs := 0
	for _, want := range []bool{true, false} {
		for _, j := range s.run.Jobs {
			bad := j.Conclusion == model.ConclusionFailure || j.Conclusion == model.ConclusionTimedOut
			if bad != want || j.StartedAt == nil || jobs == searchedJobs {
				continue
			}
			jobs++
			for _, seg := range diag.Split(s.logs[j.ID], 0, j.Steps) {
				for i, raw := range seg.Raw {
					if seg.Lines[i] == "" || seg.Lines[i] == "##[endgroup]" || rePassedTest.MatchString(seg.Lines[i]) {
						continue
					}
					out = append(out, model.LogLine{
						T: logs.LineTime(raw, *j.StartedAt), N: seg.First + i, Repo: s.run.Repo, Workflow: s.run.Workflow, RunID: s.run.ID, Attempt: 1, Job: j.Name, JobID: j.ID,
						Step: seg.Name, Level: logs.LevelOf(seg.Lines[i]), Text: seg.Lines[i],
					})
				}
			}
		}
	}
	return out
}
