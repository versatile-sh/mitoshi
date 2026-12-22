package e2estats

import (
	"cmp"
	"container/heap"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	maxSpans = 5000
	maxLanes = 1000
)

type placed struct {
	span   model.E2ESpan
	start  time.Time
	line   int
	repeat int
	lane   int
}

func (p placed) end() time.Time {
	return p.start.Add(time.Duration(p.span.DurationMS) * time.Millisecond)
}

type extent struct{ from, to time.Time }

func (e extent) with(list []placed) extent {
	for _, p := range list {
		if e.from.IsZero() || p.start.Before(e.from) {
			e.from = p.start
		}
		if end := p.end(); end.After(e.to) {
			e.to = end
		}
	}
	return e
}

func (e extent) ms() int64 { return e.to.Sub(e.from).Milliseconds() }

type laneKey struct {
	framework string
	shard     int
	attempt   int
	machine   string
	slot      int
	specs     bool
}

func (a laneKey) compare(b laneKey) int {
	return cmp.Or(
		cmp.Compare(a.framework, b.framework), cmp.Compare(a.shard, b.shard), cmp.Compare(a.attempt, b.attempt),
		natural(a.machine, b.machine), cmp.Compare(a.machine, b.machine), cmp.Compare(a.slot, b.slot),
	)
}

func natural(a, b string) int {
	digits := func(s string) int { return len(s) - len(strings.TrimLeft(s, "0123456789")) }
	for a != "" && b != "" {
		m, n := digits(a), digits(b)
		if m == 0 || n == 0 {
			if a[0] != b[0] {
				return cmp.Compare(a[0], b[0])
			}
			a, b = a[1:], b[1:]
			continue
		}
		x, y := strings.TrimLeft(a[:m], "0"), strings.TrimLeft(b[:n], "0")
		if c := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); c != 0 {
			return c
		}
		a, b = a[m:], b[n:]
	}
	return cmp.Compare(len(a), len(b))
}

// Timeline places every attempt on the worker slot of the machine that ran it. A tool that times whole specs gets, for each machine,
// the fewest lanes on which its specs do not overlap. What an earlier attempt of the run did is on lanes of its own, from the start of that attempt.
func Timeline(report model.E2ERunReport, details []model.E2ETestDetail) model.E2ETimeline {
	out := model.E2ETimeline{Unit: "test", Lanes: []model.E2ELane{}, MissingShards: []int{}}
	lanes := lanesOf(report, details)
	for _, r := range report.Runs {
		if r.Shards != nil {
			for _, n := range r.Shards.Missing {
				if !slices.Contains(out.MissingShards, n) {
					out.MissingShards = append(out.MissingShards, n)
				}
			}
		}
	}
	slices.Sort(out.MissingShards)
	if len(lanes) == 0 {
		out.Unavailable = true
		return out
	}
	keys := make([]laneKey, 0, len(lanes))
	byAttempt, specs := map[int]extent{}, true
	for k, list := range lanes {
		keys, specs = append(keys, k), specs && k.specs
		byAttempt[k.attempt] = byAttempt[k.attempt].with(list)
	}
	if specs {
		out.Unit = "spec"
	}
	for _, n := range slices.Sorted(maps.Keys(byAttempt)) {
		if e := byAttempt[n]; n > 0 {
			out.Earlier = append(out.Earlier, model.E2EEarlierAttempt{FromAttempt: n, StartedAt: e.from, DurationMS: e.ms()})
		} else {
			out.StartedAt, out.DurationMS = &e.from, e.ms()
		}
	}
	slices.SortFunc(keys, laneKey.compare)
	spans, nth := 0, 0
	for i, k := range keys {
		if nth++; i == 0 || k.framework != keys[i-1].framework || k.shard != keys[i-1].shard || k.attempt != keys[i-1].attempt {
			nth = 1
		}
		list := lanes[k]
		if i >= maxLanes {
			out.Truncated += len(list)
			continue
		}
		lane := model.E2ELane{
			ID: fmt.Sprintf("%s-%d-%s-%d", k.framework, k.shard, k.machine, k.slot), Framework: k.framework, Label: k.label(nth),
			Shard: k.shard, Machine: k.machine, Spans: []model.E2ESpan{}, FromAttempt: k.attempt,
		}
		if k.attempt > 0 {
			lane.ID = fmt.Sprintf("%s-from-%d", lane.ID, k.attempt)
		}
		if !k.specs {
			lane.Parallel = ptr(k.slot)
		}
		slices.SortStableFunc(list, func(a, b placed) int { return a.start.Compare(b.start) })
		for _, p := range list {
			lane.BusyMS += p.span.DurationMS
			if spans >= maxSpans {
				out.Truncated++
				continue
			}
			spans++
			p.span.OffsetMS = p.start.Sub(byAttempt[k.attempt].from).Milliseconds()
			lane.Spans = append(lane.Spans, p.span)
		}
		out.Lanes = append(out.Lanes, lane)
	}
	return out
}

func lanesOf(report model.E2ERunReport, details []model.E2ETestDetail) map[laneKey][]placed {
	lanes, timed := map[laneKey][]placed{}, map[string]bool{}
	for _, d := range details {
		for i, a := range d.Attempts {
			if a.StartedAt == nil || a.DurationMS == nil || a.Parallel == nil {
				continue
			}
			k := laneKey{framework: d.Framework, shard: a.Shard, attempt: a.FromAttempt, machine: a.Machine, slot: *a.Parallel}
			timed[d.Framework] = true
			lanes[k] = append(lanes[k], placed{start: *a.StartedAt, line: d.Test.Line, repeat: a.Repeat, span: model.E2ESpan{
				Test: d.Test.ID, Spec: d.Test.Spec, Project: d.Test.Project, Title: strings.Join(d.Test.TitlePath, " › "),
				Attempt: i, Retry: a.Retry, Status: a.Status, DurationMS: *a.DurationMS,
			}})
		}
	}
	for _, r := range report.Runs {
		if timed[r.Framework] {
			continue
		}
		for k, list := range specsByMachine(r) {
			for i, lane := range pack(list) {
				k.slot = i
				lanes[k] = lane
			}
		}
	}
	return lanes
}

func (k laneKey) label(nth int) string {
	switch {
	case k.specs && k.shard > 0 && nth == 1:
		return fmt.Sprintf("Shard %d", k.shard)
	case k.specs && k.shard > 0:
		return fmt.Sprintf("Shard %d, machine %d", k.shard, nth)
	case k.specs:
		return fmt.Sprintf("Machine %d", nth)
	case k.shard > 0:
		return fmt.Sprintf("Shard %d, worker slot %d", k.shard, k.slot)
	}
	return fmt.Sprintf("Worker slot %d", k.slot)
}

func specsByMachine(r model.E2ERun) map[laneKey][]placed {
	out := map[laneKey][]placed{}
	for _, s := range r.Specs {
		runs := s.Runs
		if len(runs) == 0 && s.StartedAt != nil {
			runs = []model.E2ESpecRun{{StartedAt: *s.StartedAt, DurationMS: s.DurationMS, Failed: s.Totals.Failed > 0, FromAttempt: s.FromAttempt}}
			if len(s.Shards) == 1 {
				runs[0].Shard = s.Shards[0]
			}
		}
		for _, run := range runs {
			status := model.E2EAttemptPassed
			if run.Failed {
				status = model.E2EAttemptFailed
			}
			k := laneKey{framework: r.Framework, shard: run.Shard, attempt: run.FromAttempt, machine: run.Machine, specs: true}
			out[k] = append(out[k], placed{start: run.StartedAt, span: model.E2ESpan{Spec: s.Path, Project: s.Project, Title: s.Path, Status: status, DurationMS: run.DurationMS}})
		}
	}
	return out
}

type laneEnd struct {
	at   time.Time
	lane int
}

type laneHeap []laneEnd

func (h laneHeap) Len() int { return len(h) }
func (h laneHeap) Less(i, j int) bool {
	return cmp.Or(h[i].at.Compare(h[j].at), cmp.Compare(h[i].lane, h[j].lane)) < 0
}
func (h laneHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *laneHeap) Push(x any)   { *h = append(*h, x.(laneEnd)) }
func (h *laneHeap) Pop() any {
	last := (*h)[len(*h)-1]
	*h = (*h)[:len(*h)-1]
	return last
}

func pack(list []placed) [][]placed {
	slices.SortStableFunc(list, func(a, b placed) int { return a.start.Compare(b.start) })
	var lanes [][]placed
	var busy, free laneHeap
	for _, p := range list {
		for len(busy) > 0 && !busy[0].at.After(p.start) {
			heap.Push(&free, laneEnd{lane: heap.Pop(&busy).(laneEnd).lane})
		}
		i := maxLanes
		if len(free) > 0 {
			i = heap.Pop(&free).(laneEnd).lane
		} else if len(lanes) <= maxLanes {
			lanes, i = append(lanes, nil), len(lanes)
		}
		lanes[i] = append(lanes[i], p)
		if i < maxLanes {
			heap.Push(&busy, laneEnd{p.end(), i})
		}
	}
	return lanes
}
