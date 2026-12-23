package detect

import (
	"math"
	"sort"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

// Imbalanced is the PAR001 rule: max/mean above ShardRatio and max-mean at least ShardMinGapS seconds.
func Imbalanced(maxS, meanS float64, cfg model.Config) bool {
	return meanS > 0 && maxS/meanS > cfg.ShardRatio && maxS-meanS >= cfg.ShardMinGapS
}

// ShardSets describes every job that is split into parts: a group whose numbers count up, with two or more jobs that started and were not skipped, all in this attempt.
// Ordered by group name, members by index.
func ShardSets(r model.Run, now time.Time, cfg model.Config) []model.ShardSet {
	var order []string
	groups, members, apart := map[string]*model.ShardSet{}, map[string][]model.Job{}, map[string]bool{}
	for _, j := range r.Jobs {
		apart[j.Group] = apart[j.Group] || j.Kept
	}
	jobs := append([]model.Job(nil), CurrentJobs(r)...)
	sort.SliceStable(jobs, func(a, b int) bool {
		if jobs[a].Group != jobs[b].Group {
			return jobs[a].Group < jobs[b].Group
		}
		if jobs[a].Index != jobs[b].Index {
			return jobs[a].Index < jobs[b].Index
		}
		return jobs[a].ID < jobs[b].ID
	})
	for _, j := range jobs {
		members[j.Group] = append(members[j.Group], j)
		if j.Group == "" || j.StartedAt == nil || skippedJob(j) {
			continue
		}
		g, ok := groups[j.Group]
		if !ok {
			g = &model.ShardSet{Group: j.Group}
			groups[j.Group] = g
			order = append(order, j.Group)
		}
		g.JobIDs = append(g.JobIDs, j.ID)
		g.DurationS = append(g.DurationS, JobDurationS(j, now))
	}
	var out []model.ShardSet
	for _, name := range order {
		g := groups[name]
		if len(g.JobIDs) < 2 || apart[name] || !countUp(members[name]) {
			continue
		}
		m := mean(g.DurationS)
		var sq float64
		for _, d := range g.DurationS {
			g.MaxS = math.Max(g.MaxS, d)
			sq += (d - m) * (d - m)
		}
		g.MeanS, g.IdealS = m, m
		if m > 0 {
			g.Ratio = g.MaxS / m
			g.CV = math.Sqrt(sq/float64(len(g.DurationS))) / m
		}
		g.Balanced = !Imbalanced(g.MaxS, m, cfg)
		out = append(out, *g)
	}
	return out
}

// countUp tells the parts of one job from a matrix of versions or systems: the numbers of the members, in their order, go up by one from 0 or 1.
func countUp(members []model.Job) bool {
	first := members[0].Index
	for i, j := range members {
		if first > 1 || j.Index != first+i {
			return false
		}
	}
	return true
}
