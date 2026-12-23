package diag

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const createdSlack = 2 * time.Second

var kindOrder = []string{
	model.FailInfra, model.FailTimeout, model.FailBuild, model.FailDependency, model.FailPermission,
	model.FailTest, model.FailLint, model.FailUnknown, model.FailCancelled, model.FailGate,
}

type needGraph struct {
	run   model.Run
	named map[string][]model.Job
	depth map[int64]int
}

func graphOf(run model.Run) needGraph {
	g := needGraph{run: run, named: map[string][]model.Job{}, depth: map[int64]int{}}
	for _, j := range run.Jobs {
		base, _, _ := strings.Cut(j.Name, " (")
		names := []string{j.Name, j.Group, base}
		slices.Sort(names)
		for _, n := range slices.Compact(names) {
			g.named[n] = append(g.named[n], j)
		}
	}
	return g
}

func (g needGraph) failedNeeds(j model.Job, past map[int64]bool) (failed []model.Job, known bool) {
	known = len(j.Needs) > 0
	seen := map[int64]bool{j.ID: true}
	var walk func(model.Job)
	walk = func(j model.Job) {
		for _, n := range j.Needs {
			known = known && len(g.named[n]) > 0
			for _, need := range g.named[n] {
				if seen[need.ID] {
					continue
				}
				seen[need.ID] = true
				if failedJob(need) && !past[need.ID] {
					failed = append(failed, need)
					continue
				}
				walk(need)
			}
		}
	}
	walk(j)
	return failed, known
}

func (g needGraph) failedBefore(j model.Job) []model.Job {
	if j.Kept {
		return nil
	}
	var out []model.Job
	for _, p := range g.run.Ran() {
		if p.ID == j.ID || !failedJob(p) || p.CompletedAt == nil || j.CreatedAt.IsZero() {
			continue
		}
		if !j.CreatedAt.Before(p.CompletedAt.Add(-createdSlack)) {
			out = append(out, p)
		}
	}
	return out
}

func (g needGraph) depthOf(j model.Job) int {
	if d, ok := g.depth[j.ID]; ok {
		return d
	}
	g.depth[j.ID] = 0
	first, known := g.failedNeeds(j, nil)
	if len(first) == 0 && !known {
		first = g.failedBefore(j)
	}
	d := 0
	for _, p := range first {
		d = max(d, g.depthOf(p)+1)
	}
	g.depth[j.ID] = d
	return d
}

func brokeEarlier(j model.Job, step int) bool {
	return slices.ContainsFunc(j.Steps, func(s model.Step) bool {
		return s.Number < step && (s.Conclusion == model.ConclusionFailure || s.Conclusion == model.ConclusionTimedOut)
	})
}

func jobsHit(f model.Failure) []int64 {
	if len(f.JobIDs) > 0 {
		return f.JobIDs
	}
	return []int64{f.JobID}
}

func (g needGraph) rank(f model.Failure) []int {
	place := []int{math.MaxInt, 0}
	for _, id := range jobsHit(f) {
		j, _ := jobByID(g.run, id)
		at := []int{g.depthOf(j), 0}
		if brokeEarlier(j, f.StepNumber) {
			at[1] = 1
		}
		if slices.Compare(at, place) < 0 {
			place = at
		}
	}
	gate, soft := 0, 0
	switch {
	case f.Kind == model.FailGate:
		gate = 1
	case f.Kind == model.FailCancelled:
		soft = 2
	case f.Flaky:
		soft = 1
	}
	return []int{gate, place[0], place[1], soft, slices.Index(kindOrder, f.Kind)}
}

// Order ranks the failures of a run, the best place to start first: the failures of a job come after those of the failed jobs it waits for, and gates come last.
// At one depth, the first step that broke leads, then what broke by itself leads flaky failures and cancelled jobs, and a known cause leads an unknown one.
func Order(run model.Run, fs []model.Failure) []model.Failure {
	type ranked struct {
		f    model.Failure
		rank []int
	}
	g := graphOf(run)
	rows := make([]ranked, len(fs))
	for i, f := range fs {
		rows[i] = ranked{f, g.rank(f)}
	}
	slices.SortStableFunc(rows, func(a, b ranked) int { return slices.Compare(a.rank, b.rank) })
	out := make([]model.Failure, len(rows))
	for i, r := range rows {
		out[i] = r.f
	}
	return out
}
