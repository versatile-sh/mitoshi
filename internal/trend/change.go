package trend

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// The method that finds a change; the guide states the same numbers.
const (
	Alpha         = 0.005
	MinSide       = 5
	MaxSeries     = 120
	minSeparation = 0.85
	minLasts      = 24 * time.Hour
	splitPenalty  = 3
	maxDependence = 0.6
	rhoMargin     = 0.5
	exactPairs    = 600
	fewRuns       = 20
)

// Change is a step in the duration of one workflow: the runs from First on took AfterS where those before took BeforeS, both medians.
// Standing is false when a later change ended it.
type Change struct {
	Repo       string       `json:"repo"`
	Workflow   string       `json:"workflow"`
	Event      string       `json:"event"`
	Ref        string       `json:"ref"`
	At         time.Time    `json:"at"`
	First      model.RunRef `json:"first"`
	Number     int          `json:"number"`
	SHA        string       `json:"sha"`
	BeforeS    float64      `json:"before_s"`
	AfterS     float64      `json:"after_s"`
	DeltaS     float64      `json:"delta_s"`
	DeltaPct   float64      `json:"delta_pct"`
	RunsBefore int          `json:"runs_before"`
	RunsAfter  int          `json:"runs_after"`
	P          float64      `json:"p"`
	Standing   bool         `json:"standing"`
}

type cut struct {
	at int
	p  float64
}

type series struct {
	runs []Run
	cuts []cut
}

type gates struct{ pct, seconds float64 }

func (r Run) comparable() bool {
	return r.Conclusion == model.ConclusionSuccess && r.Attempt <= 1 && r.DurationS > 0
}

func seriesOf(runs []Run) []*series {
	type key struct{ repo, workflow, event, ref string }
	byKey := map[key]*series{}
	var keys []key
	for _, r := range runs {
		if !r.comparable() {
			continue
		}
		k := key{r.Repo, r.Workflow, r.Event, r.Ref}
		if byKey[k] == nil {
			byKey[k] = &series{}
			keys = append(keys, k)
		}
		byKey[k].runs = append(byKey[k].runs, r)
	}
	out := make([]*series, 0, len(keys))
	for _, k := range keys {
		s := byKey[k]
		if len(s.runs) < 2*MinSide {
			continue
		}
		slices.SortStableFunc(s.runs, func(a, b Run) int {
			return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
		})
		s.runs = s.runs[max(0, len(s.runs)-MaxSeries):]
		out = append(out, s)
	}
	return out
}

func durations(runs []Run) []float64 {
	out := make([]float64, len(runs))
	for i, r := range runs {
		out[i] = r.DurationS
	}
	return out
}

// Changes finds the steps in the duration of each workflow, newest first. Only first attempts that succeeded are compared, apart by event and kind of branch.
// A step is named when a rank test that allows for the search and for runs that resemble the one before finds it, across everything looked at, and it is large enough.
func Changes(runs []Run, cfg model.Config) []Change {
	cfg = detect.Resolve(cfg)
	g := gates{pct: cfg.RegressionPct, seconds: cfg.RegressionMinS}
	all := seriesOf(runs)
	tests := 0
	type found struct {
		s *series
		i int
	}
	var list []found
	for _, s := range all {
		s.find(g)
		tests += max(1, len(s.cuts))
		for i := range s.cuts {
			list = append(list, found{s, i})
		}
	}
	slices.SortStableFunc(list, func(a, b found) int { return cmp.Compare(a.s.cuts[a.i].p, b.s.cuts[b.i].p) })
	out := []Change{}
	for i, f := range list {
		if f.s.cuts[f.i].p*float64(tests-i) > Alpha {
			break
		}
		out = append(out, f.s.change(f.i))
	}
	slices.SortFunc(out, func(a, b Change) int {
		return cmp.Or(b.At.Compare(a.At), strings.Compare(a.Repo+"\x00"+a.Workflow+"\x00"+a.Event, b.Repo+"\x00"+b.Workflow+"\x00"+b.Event))
	})
	return out
}

func (s *series) bounds(i int) (from, at, to int) {
	from, to = 0, len(s.runs)
	if i > 0 {
		from = s.cuts[i-1].at
	}
	if i+1 < len(s.cuts) {
		to = s.cuts[i+1].at
	}
	return from, s.cuts[i].at, to
}

func (s *series) change(i int) Change {
	from, at, to := s.bounds(i)
	first := s.runs[at]
	before, after := detect.Median(durations(s.runs[from:at])), detect.Median(durations(s.runs[at:to]))
	return Change{
		Repo: first.Repo, Workflow: first.Workflow, Event: first.Event, Ref: first.Ref, At: first.At, First: first.RunRef, Number: first.Number, SHA: first.SHA,
		BeforeS: round1(before), AfterS: round1(after), DeltaS: round1(after - before), DeltaPct: round1(100 * (after - before) / before),
		RunsBefore: at - from, RunsAfter: to - at, P: s.cuts[i].p, Standing: i == len(s.cuts)-1,
	}
}

func (s *series) find(g gates) {
	d := durations(s.runs)
	for _, at := range segment(ranks(d)) {
		s.cuts = append(s.cuts, cut{at: at})
	}
	for {
		worst := -1
		for i := range s.cuts {
			from, at, to := s.bounds(i)
			at = refine(d, from, at, to)
			s.cuts[i].at = at
			s.cuts[i].p = s.judge(d, from, at, to, g)
			if s.cuts[i].p > Alpha && (worst < 0 || s.cuts[i].p > s.cuts[worst].p) {
				worst = i
			}
		}
		if worst < 0 {
			return
		}
		s.cuts = slices.Delete(s.cuts, worst, worst+1)
	}
}

func refine(d []float64, from, at, to int) int {
	was, is := detect.Median(d[from:at]), detect.Median(d[at:to])
	cost, least, best := 0.0, 0.0, at
	for i := at; i < min(to-1, at+MinSide); i++ {
		if cost += math.Abs(d[i]-was) - math.Abs(d[i]-is); cost < least {
			least, best = cost, i+1
		}
	}
	cost = 0
	for i := at - 1; i > max(from, at-MinSide); i-- {
		if cost += math.Abs(d[i]-is) - math.Abs(d[i]-was); cost < least {
			least, best = cost, i
		}
	}
	return best
}

func (s *series) judge(d []float64, from, at, to int, g gates) float64 {
	if at-from < MinSide || to-at < MinSide {
		return 1
	}
	before, after := d[from:at], d[at:to]
	was, is := detect.Median(before), detect.Median(after)
	low := math.Min(was, is)
	if math.Abs(is-was) < g.seconds || 100*math.Abs(is-was)/low < g.pct {
		return 1
	}
	if to < len(s.runs) && s.runs[to].At.Sub(s.runs[at].At) < minLasts {
		return 1
	}
	u := above(before, after)
	separation := u / float64(len(before)*len(after))
	if math.Max(separation, 1-separation) < minSeparation {
		return 1
	}
	z := score(before, after, u) / math.Sqrt(dependence(before, after))
	positions := float64(to - from - 2*MinSide + 1)
	return math.Min(1, positions*math.Erfc(z/math.Sqrt2))
}

func ranks(v []float64) []float64 {
	order := make([]int, len(v))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(v[a], v[b]) })
	out := make([]float64, len(v))
	for i := 0; i < len(order); {
		j := i
		for j < len(order) && v[order[j]] == v[order[i]] {
			j++
		}
		for k := i; k < j; k++ {
			out[order[k]] = float64(i+j+1) / 2
		}
		i = j
	}
	return out
}

func segment(r []float64) []int {
	n := len(r)
	sum, square := make([]float64, n+1), make([]float64, n+1)
	for i, v := range r {
		sum[i+1], square[i+1] = sum[i]+v, square[i]+v*v
	}
	spread := func(i, j int) float64 {
		t := sum[j] - sum[i]
		return square[j] - square[i] - t*t/float64(j-i)
	}
	variance := spread(0, n) / float64(n-1)
	if variance == 0 {
		return nil
	}
	penalty := splitPenalty * math.Log(float64(n)) * variance
	best, last := make([]float64, n+1), make([]int, n+1)
	for j := 1; j <= n; j++ {
		best[j] = math.Inf(1)
		for i := 0; i <= j-MinSide; i++ {
			if i > 0 && i < MinSide {
				continue
			}
			c := best[i] + spread(i, j)
			if i > 0 {
				c += penalty
			}
			if c < best[j]-1e-9 {
				best[j], last[j] = c, i
			}
		}
	}
	var out []int
	for j := last[n]; j > 0; j = last[j] {
		out = append(out, j)
	}
	slices.Reverse(out)
	return out
}

func above(before, after []float64) (u float64) {
	for _, a := range after {
		for _, b := range before {
			switch {
			case a > b:
				u++
			case a == b:
				u += 0.5
			}
		}
	}
	return u
}

func score(before, after []float64, u float64) float64 {
	n, m := len(before), len(after)
	if n*m <= exactPairs {
		return math.Sqrt2 * math.Erfinv(1-math.Max(1e-15, exactP(min(n, m), max(n, m), u)))
	}
	all := append(slices.Clone(before), after...)
	slices.Sort(all)
	ties, total := 0.0, float64(n+m)
	for i := 0; i < len(all); {
		j := i
		for j < len(all) && all[j] == all[i] {
			j++
		}
		t := float64(j - i)
		ties += t*t*t - t
		i = j
	}
	product := float64(n * m)
	variance := product / 12 * (total + 1 - ties/(total*(total-1)))
	if variance <= 0 {
		return 0
	}
	return math.Max(0, math.Abs(u-product/2)-0.5) / math.Sqrt(variance)
}

func exactP(n, m int, u float64) float64 {
	far := int(math.Floor(math.Max(u, float64(n*m)-u)))
	count := make([][]float64, n+1)
	for i := range count {
		count[i] = make([]float64, n*m+1)
	}
	count[0][0] = 1
	for value := 1; value <= n+m; value++ {
		for i := min(n, value); i >= 1; i-- {
			for s := n * m; s >= value-i; s-- {
				count[i][s] += count[i-1][s-(value-i)]
			}
		}
	}
	total, tail := 0.0, 0.0
	for s, c := range count[n] {
		total += c
		if s >= far {
			tail += c
		}
	}
	return math.Min(1, 2*tail/total)
}

func dependence(before, after []float64) float64 {
	var pairs, square float64
	for _, side := range [][]float64{before, after} {
		m := detect.Median(side)
		scale := make([]float64, len(side))
		for i, v := range side {
			scale[i] = math.Abs(v - m)
		}
		limit := 3 * detect.Median(scale)
		prev := 0.0
		for i, v := range side {
			e := math.Max(-limit, math.Min(limit, v-m))
			square += e * e
			if i > 0 {
				pairs += e * prev
			}
			prev = e
		}
	}
	if square == 0 {
		return 1
	}
	n := float64(len(before) + len(after))
	rho := math.Max(0, math.Min(maxDependence, pairs/square*n/(n+fewRuns)+rhoMargin/math.Sqrt(n)))
	return (1 + rho) / (1 - rho)
}
