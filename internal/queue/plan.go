package queue

import (
	"cmp"
	"container/heap"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// MinReplay is how many finished jobs a label needs before its queue is replayed.
	MinReplay = 10
	// MaxRunners is the most runners a replay tries.
	MaxRunners = 256
	maxLabels  = 12
	heldWait   = 30
	startRank  = 10
)

type arrival struct {
	at   time.Time
	wait float64
	exec float64
}

func unique(entries []Entry) []Entry {
	seen := map[[2]any]bool{}
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		key := [2]any{e.Repo, e.Job.ID}
		if e.Job.ID != 0 && seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}

// Heat groups the wait of the started jobs by weekday and hour of the day at offset from UTC.
func Heat(entries []Entry, offset time.Duration) model.QueueHeat {
	var waits [7][24][]float64
	for _, e := range unique(entries) {
		if t := Split(e.Job); t.Started && !t.Invalid {
			at := e.Job.CreatedAt.UTC().Add(offset)
			day := (int(at.Weekday()) + 6) % 7
			waits[day][at.Hour()] = append(waits[day][at.Hour()], t.Wait)
		}
	}
	out := model.QueueHeat{OffsetMin: int(offset.Minutes()), Jobs: make([][]int, 7), P50S: make([][]*float64, 7), P95S: make([][]*float64, 7)}
	for d := range waits {
		out.Jobs[d], out.P50S[d], out.P95S[d] = make([]int, 24), make([]*float64, 24), make([]*float64, 24)
		for h, v := range waits[d] {
			out.Jobs[d][h] = len(v)
			if len(v) > 0 {
				p50, p95 := Percentile(v, 50), Percentile(v, 95)
				out.P50S[d][h], out.P95S[d][h] = &p50, &p95
			}
		}
	}
	return out
}

// Capacity replays the finished jobs of each label, first come first served, on every number of runners up to the one that leaves nobody waiting.
// cut says that some runs were not read, so that the real demand is at least the one replayed.
func Capacity(entries []Entry, inv Inventory, cut bool) []model.QueueCapacity {
	kinds := map[string]string{}
	jobs := map[string][]arrival{}
	for _, e := range unique(entries) {
		t := Split(e.Job)
		if !t.Finished {
			continue
		}
		label, kind := Label(e.Job)
		kinds[label] = kind
		jobs[label] = append(jobs[label], arrival{e.Job.CreatedAt, t.Wait, t.Exec})
	}
	online := inv.byLabel()
	out := []model.QueueCapacity{}
	for label, list := range jobs {
		if len(list) < MinReplay {
			continue
		}
		c := replayed(list)
		c.Label, c.Kind, c.AtLeast = label, kinds[label], cut
		if own := c.Kind == KindSelf || c.Kind == KindARC; own && inv.Read && online[label].online > 0 {
			n := online[label].online
			c.Now, c.NowSource = &n, model.CapacityOnline
		} else if n := held(list); !own && n > 0 && c.MeasuredS >= heldWait {
			c.Now, c.NowSource = &n, model.CapacitySeen
		}
		if c.Now != nil {
			_, p95 := replay(list, min(*c.Now, MaxRunners), c.StartS)
			c.ReplayP95S = &p95
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b model.QueueCapacity) int {
		return cmp.Or(cmp.Compare(b.MeasuredS, a.MeasuredS), cmp.Compare(b.Jobs, a.Jobs), strings.Compare(a.Label, b.Label))
	})
	return out[:min(len(out), maxLabels)]
}

func replayed(list []arrival) model.QueueCapacity {
	slices.SortStableFunc(list, func(a, b arrival) int { return a.at.Compare(b.at) })
	waits := make([]float64, len(list))
	demand := make([]span, len(list))
	for i, a := range list {
		waits[i] = a.wait
		demand[i] = span{a.at, a.at.Add(time.Duration(a.exec * float64(time.Second)))}
	}
	c := model.QueueCapacity{Jobs: len(list), StartS: Percentile(waits, startRank), MeasuredS: Percentile(waits, 95), BusiestJobs: busiest(demand)}
	for n := 1; n <= min(MaxRunners, max(1, c.BusiestJobs)); n++ {
		p50, p95 := replay(list, n, c.StartS)
		c.Curve = append(c.Curve, model.QueuePoint{Runners: n, WaitP50S: p50, WaitP95S: p95})
	}
	return c
}

func busiest(spans []span) int {
	events := make([]event, 0, 2*len(spans))
	for _, s := range spans {
		if s.to.After(s.from) {
			events = append(events, event{s.from, 1}, event{s.to, -1})
		}
	}
	slices.SortFunc(events, func(a, b event) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.delta, b.delta)) })
	cur, most := 0, 0
	for _, e := range events {
		cur += e.delta
		most = max(most, cur)
	}
	return most
}

func held(list []arrival) int {
	spans := make([]span, len(list))
	for i, a := range list {
		from := a.at.Add(time.Duration(a.wait * float64(time.Second)))
		spans[i] = span{from, from.Add(time.Duration(a.exec * float64(time.Second)))}
	}
	most := 0
	for i, a := range list {
		if a.wait < heldWait {
			continue
		}
		running := 0
		for _, s := range spans {
			if !s.from.After(spans[i].from) && s.to.After(spans[i].from) {
				running++
			}
		}
		most = max(most, running)
	}
	return most
}

type machines []time.Time

func (m machines) Len() int           { return len(m) }
func (m machines) Less(i, j int) bool { return m[i].Before(m[j]) }
func (m machines) Swap(i, j int)      { m[i], m[j] = m[j], m[i] }

func (m *machines) Push(x any) { *m = append(*m, x.(time.Time)) }

func (m *machines) Pop() any {
	old := *m
	last := old[len(old)-1]
	*m = old[:len(old)-1]
	return last
}

func replay(list []arrival, runners int, start float64) (p50, p95 float64) {
	free := make(machines, 0, runners)
	waits := make([]float64, len(list))
	for i, a := range list {
		from := a.at
		if len(free) == runners {
			if next := heap.Pop(&free).(time.Time); next.After(from) {
				from = next
			}
		}
		waits[i] = from.Sub(a.at).Seconds() + start
		heap.Push(&free, from.Add(time.Duration((a.exec+start)*float64(time.Second))))
	}
	return Percentile(waits, 50), Percentile(waits, 95)
}
