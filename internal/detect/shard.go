package detect

import (
	"math"
	"time"

	"github.com/versatile-sh/versatile-actions/internal/model"
)

// Imbalanced is the PAR001 rule: max/mean above ShardRatio and max-mean at least ShardMinGapS seconds.
func Imbalanced(maxS, meanS float64, cfg model.Config) bool {
	return meanS > 0 && maxS/meanS > cfg.ShardRatio && maxS-meanS >= cfg.ShardMinGapS
}

// ShardSets groups started, non-skipped jobs by Job.Group and describes every group of two or more, in order of first appearance.
func ShardSets(r model.Run, now time.Time, cfg model.Config) []model.ShardSet {
	var order []string
	groups := map[string]*model.ShardSet{}
	for _, j := range r.Jobs {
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
		if len(g.JobIDs) < 2 {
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
