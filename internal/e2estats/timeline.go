package e2estats

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const maxSpans = 5000

type placed struct {
	span  model.E2ESpan
	start time.Time
}

type laneKey struct {
	framework       string
	shard, parallel int
}

// Timeline places every attempt on the worker slot of its shard. A tool that times whole specs gets one lane
// per shard it names, else the fewest lanes on which its specs do not overlap.
func Timeline(report model.E2ERunReport, details []model.E2ETestDetail) model.E2ETimeline {
	out := model.E2ETimeline{Unit: "test", Lanes: []model.E2ELane{}, MissingShards: []int{}}
	lanes := map[laneKey][]placed{}
	for _, d := range details {
		for _, a := range d.Attempts {
			if a.StartedAt == nil || a.DurationMS == nil || a.Parallel == nil {
				continue
			}
			k := laneKey{d.Framework, a.Shard, *a.Parallel}
			lanes[k] = append(lanes[k], placed{start: *a.StartedAt, span: model.E2ESpan{
				Test: d.Test.ID, Spec: d.Test.Spec, Project: d.Test.Project, Title: strings.Join(d.Test.TitlePath, " › "),
				Retry: a.Retry, Status: a.Status, DurationMS: *a.DurationMS,
			}})
		}
	}
	timed := map[string]bool{}
	for k := range lanes {
		timed[k.framework] = true
	}
	specs := map[laneKey]bool{}
	for _, r := range report.Runs {
		if r.Shards != nil {
			for _, n := range r.Shards.Missing {
				if !slices.Contains(out.MissingShards, n) {
					out.MissingShards = append(out.MissingShards, n)
				}
			}
		}
		if timed[r.Framework] {
			continue
		}
		for shard, list := range specsByShard(r) {
			for i, lane := range packSpecs(list) {
				k := laneKey{r.Framework, shard, i}
				lanes[k], specs[k] = lane, true
			}
		}
	}
	slices.Sort(out.MissingShards)
	if len(lanes) == 0 {
		out.Unavailable = true
		return out
	}
	if len(specs) == len(lanes) {
		out.Unit = "spec"
	}
	var from, to time.Time
	for _, list := range lanes {
		for _, p := range list {
			if from.IsZero() || p.start.Before(from) {
				from = p.start
			}
			if end := p.start.Add(time.Duration(p.span.DurationMS) * time.Millisecond); end.After(to) {
				to = end
			}
		}
	}
	out.StartedAt, out.DurationMS = &from, to.Sub(from).Milliseconds()
	keys := make([]laneKey, 0, len(lanes))
	for k := range lanes {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b laneKey) int {
		return cmp.Or(cmp.Compare(b.framework, a.framework), cmp.Compare(a.shard, b.shard), cmp.Compare(a.parallel, b.parallel))
	})
	spans := 0
	for _, k := range keys {
		lane := model.E2ELane{ID: fmt.Sprintf("%s-%d-%d", k.framework, k.shard, k.parallel), Framework: k.framework, Shard: k.shard, Spans: []model.E2ESpan{}}
		switch {
		case specs[k] && k.shard > 0 && k.parallel == 0:
			lane.Label = fmt.Sprintf("Shard %d", k.shard)
		case specs[k] && k.shard > 0:
			lane.Label = fmt.Sprintf("Shard %d, machine %d", k.shard, k.parallel+1)
		case specs[k]:
			lane.Label = fmt.Sprintf("Machine %d", k.parallel+1)
		case k.shard > 0:
			lane.Label = fmt.Sprintf("Shard %d, worker slot %d", k.shard, k.parallel)
		default:
			lane.Label = fmt.Sprintf("Worker slot %d", k.parallel)
		}
		if !specs[k] {
			lane.Parallel = ptr(k.parallel)
		}
		list := lanes[k]
		slices.SortStableFunc(list, func(a, b placed) int { return a.start.Compare(b.start) })
		for _, p := range list {
			lane.BusyMS += p.span.DurationMS
			if spans >= maxSpans {
				out.Truncated++
				continue
			}
			spans++
			p.span.OffsetMS = p.start.Sub(from).Milliseconds()
			lane.Spans = append(lane.Spans, p.span)
		}
		out.Lanes = append(out.Lanes, lane)
	}
	return out
}

func specsByShard(r model.E2ERun) map[int][]model.E2ESpec {
	out := map[int][]model.E2ESpec{}
	for _, s := range r.Specs {
		shard := 0
		if len(s.Shards) == 1 {
			shard = s.Shards[0]
		}
		out[shard] = append(out[shard], s)
	}
	return out
}

func packSpecs(specs []model.E2ESpec) [][]placed {
	var list []placed
	for _, s := range specs {
		if s.StartedAt == nil {
			continue
		}
		status := model.E2EAttemptPassed
		if s.Totals.Failed > 0 {
			status = model.E2EAttemptFailed
		}
		list = append(list, placed{start: *s.StartedAt, span: model.E2ESpan{Spec: s.Path, Project: s.Project, Title: s.Path, Status: status, DurationMS: s.DurationMS}})
	}
	slices.SortStableFunc(list, func(a, b placed) int { return a.start.Compare(b.start) })
	var lanes [][]placed
	var free []time.Time
	for _, p := range list {
		end := p.start.Add(time.Duration(p.span.DurationMS) * time.Millisecond)
		i := slices.IndexFunc(free, func(t time.Time) bool { return !t.After(p.start) })
		if i < 0 {
			lanes, free = append(lanes, nil), append(free, time.Time{})
			i = len(lanes) - 1
		}
		lanes[i], free[i] = append(lanes[i], p), end
	}
	return lanes
}
