package api

import (
	"context"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const week = 7 * 24 * time.Hour

type workflowKey struct{ repo, workflow string }

type weekBefore struct {
	known             map[findingKey]bool
	read, open        map[workflowKey]int
	compared, waiting map[string]int
}

func (s *Handlers) weekBefore(ctx context.Context, repos []string, end time.Time) weekBefore {
	b := weekBefore{
		known: map[findingKey]bool{}, read: map[workflowKey]int{}, open: map[workflowKey]int{},
		compared: map[string]int{}, waiting: map[string]int{},
	}
	scan := s.scan.or(Scan{PerRepo: failedRunsPerRepo, Total: readableRunsTotal})
	refs, _ := s.finishedRuns(repos, end.Add(-2*week), end.Add(-week), scan, func(scanRef) bool { return true })
	for i, o := range s.heldFacts(ctx, refs) {
		wf := workflowKey{refs[i].repo, model.WorkflowOf(refs[i].rs.Workflow)}
		if !o.val.current() {
			b.open[wf]++
			if o.pending {
				b.waiting[wf.repo]++
			}
			continue
		}
		b.read[wf]++
		b.compared[wf.repo]++
		for _, f := range o.val.findings {
			b.known[findingKey{wf.repo, wf.workflow, f.Detector, recurringTarget(f)}] = true
		}
	}
	return b
}

func (b weekBefore) comparable(wf workflowKey) bool {
	if b.waiting[wf.repo] > 0 {
		return false
	}
	return b.read[wf] > 0 || (b.open[wf] == 0 && b.compared[wf.repo] > 0)
}

func (b weekBefore) mark(groups []model.FindingGroup, end time.Time) {
	for i := range groups {
		g := &groups[i]
		g.New = !g.FirstSeen.Before(end.Add(-week)) && b.comparable(workflowKey{g.Repo, g.Workflow}) &&
			!b.known[findingKey{g.Repo, g.Workflow, g.Detector, g.Target}]
	}
}

func (b weekBefore) cover(cov *model.FindingsCoverage, repos []string) {
	at := make(map[string]int, len(cov.Repos))
	for i, c := range cov.Repos {
		at[c.Repo] = i
	}
	for _, repo := range repos {
		cov.Compared += b.compared[repo]
		cov.Comparing += b.waiting[repo]
		if i, ok := at[repo]; ok {
			cov.Repos[i].Compared = b.compared[repo]
		}
	}
}
