package queue

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	// Buckets is the number of points of every saturation series.
	Buckets = 48
	// MaxSeries is the number of runner labels the saturation view lists, busiest first.
	MaxSeries = 8
)

// Entry is one job with the repository it belongs to.
type Entry struct {
	Repo string
	Job  model.Job
}

type span struct{ from, to time.Time }

type labelAcc struct {
	kind    string
	waits   []float64
	execs   []float64
	running []span
	waiting []span
}

type repoAcc struct{ waits []float64 }

// Inventory is the self-hosted runners read for the report; Read is false when none could be read.
type Inventory struct {
	Read    bool
	Runners []model.RunnerInfo
}

type headcount struct{ online, busy int }

func (inv Inventory) byLabel() map[string]headcount {
	out := map[string]headcount{}
	for _, r := range inv.Runners {
		if !r.Online {
			continue
		}
		label, _ := Label(model.Job{Labels: r.Labels, RunnerName: r.Name})
		h := out[label]
		h.online++
		if r.Busy {
			h.busy++
		}
		out[label] = h
	}
	return out
}

// Build aggregates the jobs into waiting time per label and repository and the saturation over [since, until]; a zero bound is taken from the jobs, and now closes jobs still open.
func Build(entries []Entry, since, until, now time.Time, inv Inventory) model.QueueReport {
	labels := map[string]*labelAcc{}
	repos := map[string]*repoAcc{}
	seen := map[[2]any]bool{}
	var skips model.QueueSkips
	for _, e := range entries {
		key := [2]any{e.Repo, e.Job.ID}
		if e.Job.ID != 0 && seen[key] {
			continue
		}
		seen[key] = true
		j := e.Job
		label, kind := Label(j)
		acc := labels[label]
		if acc == nil {
			acc = &labelAcc{kind: kind}
			labels[label] = acc
		}
		t := Split(j)
		switch {
		case t.Invalid:
			skips.Invalid++
			continue
		case !t.Started:
			if j.Conclusion != model.ConclusionSkipped && j.Conclusion != model.ConclusionCancelled {
				skips.Unstarted++
			}
			if j.Status == model.StatusQueued && !j.CreatedAt.IsZero() && !now.IsZero() {
				acc.waiting = append(acc.waiting, span{j.CreatedAt, now})
			}
			continue
		}
		r := repos[e.Repo]
		if r == nil {
			r = &repoAcc{}
			repos[e.Repo] = r
		}
		r.waits = append(r.waits, t.Wait)
		acc.waits = append(acc.waits, t.Wait)
		acc.waiting = append(acc.waiting, span{j.CreatedAt, *j.StartedAt})
		end := now
		if t.Finished {
			end = *j.CompletedAt
			acc.execs = append(acc.execs, t.Exec)
		}
		if !end.IsZero() {
			acc.running = append(acc.running, span{*j.StartedAt, end})
		}
	}
	rep := model.QueueReport{Labels: []model.QueueGroup{}, Repos: []model.QueueRepo{}, Skipped: skips}
	for name, a := range labels {
		if len(a.waits) == 0 {
			continue
		}
		rep.Labels = append(rep.Labels, model.QueueGroup{
			Label: name, Kind: a.kind, Jobs: len(a.waits),
			WaitP50S: Percentile(a.waits, 50), WaitP95S: Percentile(a.waits, 95), WaitMaxS: maxOf(a.waits),
			ExecP50S: Percentile(a.execs, 50), ExecP95S: Percentile(a.execs, 95),
		})
	}
	for name, a := range repos {
		rep.Repos = append(rep.Repos, model.QueueRepo{
			Repo: name, Jobs: len(a.waits),
			WaitP50S: Percentile(a.waits, 50), WaitP95S: Percentile(a.waits, 95), WaitMaxS: maxOf(a.waits),
		})
	}
	slices.SortFunc(rep.Labels, func(a, b model.QueueGroup) int {
		return cmp.Or(cmp.Compare(b.WaitP95S, a.WaitP95S), cmp.Compare(b.Jobs, a.Jobs), strings.Compare(a.Label, b.Label))
	})
	slices.SortFunc(rep.Repos, func(a, b model.QueueRepo) int {
		return cmp.Or(cmp.Compare(b.WaitP95S, a.WaitP95S), cmp.Compare(b.Jobs, a.Jobs), strings.Compare(a.Repo, b.Repo))
	})
	rep.Saturation = saturation(labels, since, until)
	applyInventory(&rep.Saturation, inv)
	return rep
}

func saturation(labels map[string]*labelAcc, since, until time.Time) model.Saturation {
	out := model.Saturation{Series: []model.SaturationSeries{}}
	names := make([]string, 0, len(labels))
	for name, a := range labels {
		if len(a.running)+len(a.waiting) > 0 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return out
	}
	if since.IsZero() || until.IsZero() {
		lo, hi := bounds(labels)
		if since.IsZero() {
			since = lo
		}
		if until.IsZero() {
			until = hi
		}
	}
	if !until.After(since) {
		return out
	}
	step := until.Sub(since) / Buckets
	if step <= 0 {
		return out
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(labels[b].waits), len(labels[a].waits)), strings.Compare(a, b))
	})
	if len(names) > MaxSeries {
		names = names[:MaxSeries]
	}
	out.Since, out.Until, out.BucketS = since, until, step.Seconds()
	for _, name := range names {
		a := labels[name]
		s := model.SaturationSeries{Label: name, Kind: a.kind, Running: peaks(a.running, since, until, step), Waiting: peaks(a.waiting, since, until, step)}
		s.PeakRunning, s.PeakWaiting = slices.Max(s.Running), slices.Max(s.Waiting)
		out.Series = append(out.Series, s)
	}
	return out
}

func bounds(labels map[string]*labelAcc) (lo, hi time.Time) {
	for _, a := range labels {
		for _, list := range [][]span{a.running, a.waiting} {
			for _, s := range list {
				if lo.IsZero() || s.from.Before(lo) {
					lo = s.from
				}
				if s.to.After(hi) {
					hi = s.to
				}
			}
		}
	}
	return lo, hi
}

type event struct {
	at    time.Time
	delta int
}

func peaks(spans []span, since, until time.Time, step time.Duration) []int {
	events := make([]event, 0, 2*len(spans))
	for _, s := range spans {
		if s.to.After(s.from) {
			events = append(events, event{s.from, 1}, event{s.to, -1})
		}
	}
	slices.SortFunc(events, func(a, b event) int {
		return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.delta, b.delta))
	})
	cur, k := 0, 0
	for k < len(events) && events[k].at.Before(since) {
		cur += events[k].delta
		k++
	}
	out := make([]int, Buckets)
	for i := range out {
		end := since.Add(step * time.Duration(i+1))
		if i == Buckets-1 {
			end = until.Add(time.Nanosecond)
		}
		peak := cur
		for k < len(events) && events[k].at.Before(end) {
			cur += events[k].delta
			peak = max(peak, cur)
			k++
		}
		out[i] = peak
	}
	return out
}

func applyInventory(sat *model.Saturation, inv Inventory) {
	if !inv.Read {
		return
	}
	counts := inv.byLabel()
	total := 0
	for _, h := range counts {
		total += h.online
	}
	sat.RunnersOnline = &total
	for i := range sat.Series {
		s := &sat.Series[i]
		if s.Kind != KindSelf && s.Kind != KindARC {
			continue
		}
		h := counts[s.Label]
		s.RunnersOnline, s.RunnersBusy = &h.online, &h.busy
	}
}
