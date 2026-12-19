// Package testprofile ranks tests by their stored durations: slowest, most variable, regressed, most failing, and the time share of each package.
package testprofile

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/versatile-sh/mitoshi/internal/detect"
	"github.com/versatile-sh/mitoshi/internal/model"
)

// Defaults of Options.
const (
	DefaultTop          = 20
	DefaultMinRuns      = 3
	DefaultRegression   = 0.5
	minRegressionDeltaS = 0.05
	minVariableMeanS    = 0.05
	maxPackagesReturned = 12
)

// Options tunes a profile; zero fields take the defaults.
type Options struct {
	Top        int
	MinRuns    int
	Regression float64
}

// RepoRows is the stored history of one repository, already limited to the runs to analyse.
type RepoRows struct {
	Repo string
	Rows []model.TestHistoryRow
}

type runKey struct {
	repo    string
	id      int64
	attempt int
}

type testKey struct{ repo, pkg, name string }

type perRun struct {
	sum    float64
	n      int
	failed bool
	at     time.Time
}

func (o Options) top() int {
	if o.Top <= 0 {
		return DefaultTop
	}
	return o.Top
}

func (o Options) minRuns() int {
	if o.MinRuns <= 0 {
		return DefaultMinRuns
	}
	return o.MinRuns
}

func (o Options) regression() float64 {
	if o.Regression <= 0 {
		return DefaultRegression
	}
	return o.Regression
}

func collapse(rows []RepoRows) (map[testKey]map[runKey]*perRun, map[testKey]map[runKey]float64, map[runKey]bool) {
	tests := map[testKey]map[runKey]*perRun{}
	pkgs := map[testKey]map[runKey]float64{}
	runs := map[runKey]bool{}
	for _, rr := range rows {
		for _, r := range rr.Rows {
			rk := runKey{rr.Repo, r.RunID, r.Attempt}
			runs[rk] = true
			if r.Name == "" {
				k := testKey{rr.Repo, r.Pkg, ""}
				if pkgs[k] == nil {
					pkgs[k] = map[runKey]float64{}
				}
				pkgs[k][rk] += r.DurationS
				continue
			}
			if r.Outcome == model.OutcomeSkip {
				continue
			}
			k := testKey{rr.Repo, r.Pkg, r.Name}
			if tests[k] == nil {
				tests[k] = map[runKey]*perRun{}
			}
			p := tests[k][rk]
			if p == nil {
				p = &perRun{}
				tests[k][rk] = p
			}
			p.sum += r.DurationS
			p.n++
			p.failed = p.failed || r.Outcome == model.OutcomeFail
			if r.At.After(p.at) {
				p.at = r.At
			}
		}
	}
	return tests, pkgs, runs
}

func rowOf(k testKey, byRun map[runKey]*perRun) model.TestProfileRow {
	runs := make([]*perRun, 0, len(byRun))
	for _, p := range byRun {
		runs = append(runs, p)
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].at.Before(runs[j].at) })
	secs := make([]float64, len(runs))
	row := model.TestProfileRow{Repo: k.repo, Pkg: k.pkg, Name: k.name, Runs: len(runs)}
	for i, p := range runs {
		secs[i] = p.sum / float64(p.n)
		row.TotalS += secs[i]
		if p.failed {
			row.Failed++
		}
	}
	row.MeanS = row.TotalS / float64(len(secs))
	row.LatestS = secs[len(secs)-1]
	sorted := append([]float64(nil), secs...)
	sort.Float64s(sorted)
	row.P50S, row.P95S = detect.Percentile(sorted, 50), detect.Percentile(sorted, 95)
	if len(secs) >= 2 {
		var ss float64
		for _, v := range secs {
			ss += (v - row.MeanS) * (v - row.MeanS)
		}
		if row.MeanS > 0 {
			row.CV = math.Sqrt(ss/float64(len(secs))) / row.MeanS
		}
		if med := detect.Median(secs[:len(secs)-1]); med > 0 {
			row.RegressionPct = row.LatestS/med - 1
		}
	}
	return row
}

func regressionDelta(r model.TestProfileRow) float64 {
	return r.LatestS - r.LatestS/(1+r.RegressionPct)
}

func topBy(rows []model.TestProfileRow, n int, keep func(model.TestProfileRow) bool, less func(a, b model.TestProfileRow) bool) []model.TestProfileRow {
	out := make([]model.TestProfileRow, 0, len(rows))
	for _, r := range rows {
		if keep(r) {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if less(out[i], out[j]) {
			return true
		}
		if less(out[j], out[i]) {
			return false
		}
		return out[i].Repo+out[i].Pkg+out[i].Name < out[j].Repo+out[j].Pkg+out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

func packageShares(tests map[testKey]map[runKey]*perRun, pkgs map[testKey]map[runKey]float64) []model.PackageShare {
	type acc struct {
		total float64
		tests map[string]bool
	}
	by := map[testKey]*acc{}
	get := func(repo, pkg string) *acc {
		k := testKey{repo: repo, pkg: pkg}
		if by[k] == nil {
			by[k] = &acc{tests: map[string]bool{}}
		}
		return by[k]
	}
	topSum := map[testKey]float64{}
	for k, byRun := range tests {
		get(k.repo, k.pkg).tests[k.name] = true
		if strings.Contains(k.name, "/") {
			continue
		}
		for _, p := range byRun {
			topSum[testKey{repo: k.repo, pkg: k.pkg}] += p.sum / float64(p.n)
		}
	}
	for pk, v := range topSum {
		if _, has := pkgs[pk]; !has {
			get(pk.repo, pk.pkg).total += v
		}
	}
	for pk, byRun := range pkgs {
		a := get(pk.repo, pk.pkg)
		for _, v := range byRun {
			a.total += v
		}
	}
	var sum float64
	for _, a := range by {
		sum += a.total
	}
	out := make([]model.PackageShare, 0, len(by))
	for k, a := range by {
		if a.total <= 0 {
			continue
		}
		out = append(out, model.PackageShare{Repo: k.repo, Pkg: k.pkg, TotalS: a.total, Share: a.total / sum, Tests: len(a.tests)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalS != out[j].TotalS {
			return out[i].TotalS > out[j].TotalS
		}
		return out[i].Pkg < out[j].Pkg
	})
	if len(out) > maxPackagesReturned {
		out = out[:maxPackagesReturned]
	}
	return out
}

// Build ranks the tests of rows.
func Build(rows []RepoRows, opt Options) model.TestProfile {
	tests, pkgs, runs := collapse(rows)
	all := make([]model.TestProfileRow, 0, len(tests))
	var total float64
	for k, byRun := range tests {
		r := rowOf(k, byRun)
		all = append(all, r)
		total += r.TotalS
	}
	n, minRuns, threshold := opt.top(), opt.minRuns(), opt.regression()
	return model.TestProfile{
		Runs: len(runs), Tests: len(all), TotalS: total,
		Slowest: topBy(all, n, func(model.TestProfileRow) bool { return true }, func(a, b model.TestProfileRow) bool { return a.P95S > b.P95S }),
		Variable: topBy(all, n, func(r model.TestProfileRow) bool { return r.Runs >= minRuns && r.MeanS >= minVariableMeanS }, func(a, b model.TestProfileRow) bool {
			return a.CV > b.CV
		}),
		Regressions: topBy(all, n, func(r model.TestProfileRow) bool {
			return r.Runs >= minRuns && r.RegressionPct >= threshold && regressionDelta(r) >= minRegressionDeltaS
		}, func(a, b model.TestProfileRow) bool { return regressionDelta(a) > regressionDelta(b) }),
		Failing: topBy(all, n, func(r model.TestProfileRow) bool { return r.Failed > 0 }, func(a, b model.TestProfileRow) bool {
			if a.Failed != b.Failed {
				return a.Failed > b.Failed
			}
			return float64(a.Failed)/float64(a.Runs) > float64(b.Failed)/float64(b.Runs)
		}),
		Packages: packageShares(tests, pkgs),
	}
}

// History returns the runs of one test, oldest first; a run with several rows shows their mean time and fails if any failed.
func History(rows []model.TestHistoryRow, pkg, name string) []model.TestHistoryPoint {
	type key struct {
		id      int64
		attempt int
	}
	by := map[key]*model.TestHistoryPoint{}
	counts := map[key]int{}
	for _, r := range rows {
		if r.Pkg != pkg || r.Name != name || (r.Outcome == model.OutcomeSkip && name != "") {
			continue
		}
		k := key{r.RunID, r.Attempt}
		p := by[k]
		if p == nil {
			p = &model.TestHistoryPoint{RunID: r.RunID, Attempt: r.Attempt, Outcome: r.Outcome}
			by[k] = p
		}
		p.DurationS += r.DurationS
		counts[k]++
		if r.Outcome == model.OutcomeFail {
			p.Outcome = model.OutcomeFail
		}
		if r.At.After(p.At) {
			p.At = r.At
		}
	}
	out := make([]model.TestHistoryPoint, 0, len(by))
	for k, p := range by {
		p.DurationS /= float64(counts[k])
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}
