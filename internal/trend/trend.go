// Package trend turns the finished runs of many repositories into figures over time: duration, success and results per bucket,
// the same figures against the period before, and the points at which the duration of a workflow changed.
package trend

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/queue"
)

const (
	// MaxBuckets is the most buckets a report has.
	MaxBuckets = 120
	// MinRuns is how many runs that passed or failed each period needs before two of them are compared.
	MinRuns = 5
	maxRows = 200
)

// Run is one finished run. Ref says whether it ran for the default branch, a pull request or another branch.
type Run struct {
	model.RunRef
	Workflow   string
	Event      string
	Ref        string
	Number     int
	SHA        string
	At         time.Time
	DurationS  float64
	Conclusion model.Conclusion
}

// Figures sums a set of runs. The durations are those of the runs that passed or failed at their first attempt, and a figure that nothing supports is null.
type Figures struct {
	Runs       int      `json:"runs"`
	Success    int      `json:"success"`
	Failure    int      `json:"failure"`
	Cancelled  int      `json:"cancelled"`
	Other      int      `json:"other"`
	P50S       *float64 `json:"p50_s"`
	P95S       *float64 `json:"p95_s"`
	SuccessPct *float64 `json:"success_pct"`
	timed      int
}

// Bucket is the figures of the runs created in one bucket of time.
type Bucket struct {
	At time.Time `json:"at"`
	Figures
}

// Group is the figures of a repository or of one of its workflows. Before is the period before, null when the runs read do not reach back over all of it;
// the deltas are null when either period has too few runs that passed or failed.
type Group struct {
	Repo           string   `json:"repo"`
	Workflow       string   `json:"workflow,omitempty"`
	Now            Figures  `json:"now"`
	Before         *Figures `json:"before"`
	DeltaS         *float64 `json:"delta_s"`
	DeltaPct       *float64 `json:"delta_pct"`
	SuccessDeltaPt *float64 `json:"success_delta_pt"`
}

// Report is the trends of a set of repositories. PartialBefore is set when the runs of some repository are only read back to that time.
type Report struct {
	Since         time.Time       `json:"since"`
	Until         time.Time       `json:"until"`
	BucketS       int             `json:"bucket_s"`
	Buckets       []Bucket        `json:"buckets"`
	Totals        Group           `json:"totals"`
	Repositories  []Group         `json:"repositories"`
	Workflows     []Group         `json:"workflows"`
	Changes       []Change        `json:"changes"`
	PartialBefore *time.Time      `json:"partial_before"`
	Reads         model.ReadState `json:"reads"`
}

type tally struct {
	fig       Figures
	durations []float64
}

func (t *tally) add(r Run) {
	t.fig.Runs++
	switch r.Conclusion {
	case model.ConclusionSuccess:
		t.fig.Success++
	case model.ConclusionFailure, model.ConclusionTimedOut:
		t.fig.Failure++
	case model.ConclusionCancelled:
		t.fig.Cancelled++
	default:
		t.fig.Other++
	}
	if model.TellsUsual(r.Attempt, r.Conclusion, r.DurationS) {
		t.durations = append(t.durations, r.DurationS)
	}
}

func (t *tally) figures() Figures {
	if t == nil {
		return Figures{}
	}
	f := t.fig
	f.timed = len(t.durations)
	if f.timed > 0 {
		p50, p95 := queue.Percentile(t.durations, 50), queue.Percentile(t.durations, 95)
		f.P50S, f.P95S = &p50, &p95
	}
	if settled := f.Success + f.Failure; settled > 0 {
		pct := round1(100 * float64(f.Success) / float64(settled))
		f.SuccessPct = &pct
	}
	return f
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

func compared(g Group) Group {
	if g.Before == nil {
		return g
	}
	if b := *g.Before; g.Now.timed >= MinRuns && b.timed >= MinRuns && *b.P50S > 0 {
		d, pct := round1(*g.Now.P50S-*b.P50S), round1(100*(*g.Now.P50S-*b.P50S) / *b.P50S)
		g.DeltaS, g.DeltaPct = &d, &pct
	}
	if b := *g.Before; g.Now.Success+g.Now.Failure >= MinRuns && b.Success+b.Failure >= MinRuns {
		pt := round1(*g.Now.SuccessPct - *b.SuccessPct)
		g.SuccessDeltaPt = &pt
	}
	return g
}

// Input is what a report is built from. Reach says how far back the runs of a repository were read; a repository without one was read whole.
// Of is how many of the buckets wanted; now ends a window that has no end.
type Input struct {
	Runs         []Run
	Since, Until time.Time
	Reach        map[string]time.Time
	Config       model.Config
}

func bucketSize(span time.Duration) time.Duration {
	for _, size := range []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour} {
		if span/size <= 60 {
			return size
		}
	}
	days := time.Duration(math.Ceil(span.Hours() / 24 / 60))
	return days * 24 * time.Hour
}

type groupKey struct{ repo, workflow string }

type periods struct{ now, before *tally }

// Build makes the report of the runs created from Since to Until, with those of the equally long period before to compare with.
func Build(in Input) Report {
	span := in.Until.Sub(in.Since)
	size := bucketSize(span)
	start := in.Since.UTC().Truncate(size)
	count := min(MaxBuckets, int(in.Until.Sub(start)/size)+1)
	buckets := make([]tally, count)
	previous := in.Since.Add(-span)
	total := periods{&tally{}, &tally{}}
	repos, flows := map[groupKey]*periods{}, map[groupKey]*periods{}
	var window []Run
	for _, r := range in.Runs {
		if r.At.Before(previous) || r.At.After(in.Until) {
			continue
		}
		inside := !r.At.Before(in.Since)
		if inside {
			buckets[min(count-1, int(r.At.Sub(start)/size))].add(r)
		}
		window = append(window, r)
		for _, p := range []*periods{&total, of(repos, groupKey{repo: r.Repo}), of(flows, groupKey{r.Repo, r.Workflow})} {
			if inside {
				p.now.add(r)
			} else {
				p.before.add(r)
			}
		}
	}
	rep := Report{Since: in.Since, Until: in.Until, BucketS: int(size.Seconds()), Buckets: make([]Bucket, count)}
	for i := range buckets {
		rep.Buckets[i] = Bucket{At: start.Add(time.Duration(i) * size), Figures: buckets[i].figures()}
	}
	whole := true
	for _, at := range in.Reach {
		whole = whole && !at.After(previous)
		if at.After(in.Since) && (rep.PartialBefore == nil || at.After(*rep.PartialBefore)) {
			rep.PartialBefore = &at
		}
	}
	rep.Totals = total.group(groupKey{}, whole)
	rep.Repositories = groups(repos, in.Reach, previous)
	rep.Workflows = groups(flows, in.Reach, previous)
	rep.Changes = inWindow(Changes(window, in.Config), in.Since)
	return rep
}

func of(m map[groupKey]*periods, k groupKey) *periods {
	if m[k] == nil {
		m[k] = &periods{&tally{}, &tally{}}
	}
	return m[k]
}

func (p periods) group(k groupKey, whole bool) Group {
	g := Group{Repo: k.repo, Workflow: k.workflow, Now: p.now.figures()}
	if whole {
		b := p.before.figures()
		g.Before = &b
	}
	return compared(g)
}

func groups(m map[groupKey]*periods, reach map[string]time.Time, previous time.Time) []Group {
	out := make([]Group, 0, len(m))
	for k, p := range m {
		if p.now.fig.Runs == 0 {
			continue
		}
		at, cut := reach[k.repo]
		out = append(out, p.group(k, !cut || !at.After(previous)))
	}
	slices.SortFunc(out, func(a, b Group) int {
		return cmp.Or(cmp.Compare(size(b), size(a)), cmp.Compare(b.Now.Runs, a.Now.Runs), strings.Compare(a.Repo+"\x00"+a.Workflow, b.Repo+"\x00"+b.Workflow))
	})
	return out[:min(len(out), maxRows)]
}

func size(g Group) float64 {
	if g.DeltaS == nil {
		return -1
	}
	return math.Abs(*g.DeltaS)
}

func inWindow(list []Change, since time.Time) []Change {
	return slices.DeleteFunc(list, func(c Change) bool { return c.At.Before(since) })
}
