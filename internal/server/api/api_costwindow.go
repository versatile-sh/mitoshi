package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
)

type spending struct {
	runs     []cost.RunCost
	read     []model.Run
	weight   cost.Weight
	unpriced int
	reach    time.Time
	coverage model.StatsCoverage
	state    model.ReadState
}

func (s *Handlers) spending(ctx context.Context, repos []string, filter runFilter, since, until time.Time, prices cost.Prices) spending {
	p := s.past(ctx, repos, since)
	listed := s.finished(p, filter, since, until)
	sample := s.sample(ctx, listed)
	out := spending{read: sample.runs(), coverage: sample.coverage, state: p.state}
	out.weight = weights(listed, out.read)
	gaps := s.gapsIn(ctx, p, listed, out.read, filter == runFilter{}, since, until)
	out.reach, out.coverage.Pending = gaps.reach, out.coverage.Pending+gaps.pending
	measured := make([]cost.RunCost, len(out.read))
	for i, r := range out.read {
		measured[i] = prices.OfRun(r)
	}
	out.runs, out.unpriced = cost.Estimate(measured, gaps.unread)
	return out
}

func weights(listed []finishedRun, read []model.Run) cost.Weight {
	all, seen := map[flowKey]float64{}, map[flowKey]float64{}
	for _, r := range listed {
		all[flowKey{r.Repo, r.Workflow}]++
	}
	for _, r := range read {
		seen[flowKey{r.Repo, r.Workflow}]++
	}
	return func(repo, workflow string) float64 {
		k := flowKey{repo, workflow}
		if seen[k] == 0 {
			return 1
		}
		return max(1, all[k]/seen[k])
	}
}

func partial(reach, since time.Time) *time.Time {
	if !reach.After(since) {
		return nil
	}
	return &reach
}

// CostWindow serves the cost of every run of the window by day and stacked by repository, workflow and runner class, what was spent for nothing and the cost of a merged pull request; format=csv exports the tables.
func (s *Handlers) CostWindow(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	prices, version, ok := s.askedPrices(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	for _, repo := range ask.repos[:min(len(ask.repos), historyRepos)] {
		s.tuning.facts.early(ctx, repo, dayFloor(ask.since))
	}
	spent := s.spending(ctx, ask.repos, ask.filter, ask.since, ask.until, prices)
	out := cost.Window{
		Since: ask.since, Until: ask.until, MicrosPerUnit: cost.MicrosPerUnit, PricesVersion: version,
		Daily: cost.ByDay(spent.runs, ask.since, ask.until), Jobs: prices.TopJobs(spent.read, spent.weight), Lost: prices.LostIn(spent.read, spent.weight),
		Unpriced: spent.unpriced, PartialBefore: partial(spent.reach, ask.since), Coverage: spent.coverage, Reads: spent.state,
	}
	if ask.csv {
		writeCSV(w, "ci-cost-window", costWindowCSV, costWindowRows(out.Daily))
		return
	}
	merged, state := s.merged(ctx, out.Tables.Repositories, ask.since, ask.until)
	out.Pulls, out.PullReads = cost.PerPull(out.Tables.Repositories, merged), state
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) merged(ctx context.Context, repos []cost.Share, since, until time.Time) (map[string]int, model.ReadState) {
	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = r.Repo
	}
	got := s.tuning.facts.gather(ctx, names, dayFloor(since))
	out := map[string]int{}
	for repo, f := range got {
		if f.err != nil || f.val.PullsFrom.After(since) {
			continue
		}
		out[repo] = 0
		for _, p := range f.val.Pulls {
			if within(p.MergedAt, since, until) {
				out[repo]++
			}
		}
	}
	return out, stateOf(s.now(), names, got, factsWhat, factsNeeds)
}

type costWindowRow struct {
	dimension, day string
	cost.Share
}

func costWindowRows(d cost.Daily) []costWindowRow {
	rows := []costWindowRow{{dimension: "total", Share: cost.Share{Runs: d.Runs, EstimatedRuns: d.EstimatedRuns, Micros: d.TotalMicros, Estimated: d.EstimatedMicros, Minutes: d.Minutes}}}
	for _, t := range []struct {
		name string
		rows []cost.Share
	}{{"repository", d.Tables.Repositories}, {"workflow", d.Tables.Workflows}, {"runner", d.Tables.Runners}} {
		for _, r := range t.rows {
			rows = append(rows, costWindowRow{dimension: t.name, Share: r})
		}
	}
	for i, day := range d.Days {
		rows = append(rows, costWindowRow{dimension: "day", day: day, Share: cost.Share{Micros: d.Measured[i] + d.Estimated[i], Estimated: d.Estimated[i]}})
	}
	return rows
}

var costWindowCSV = []csvColumn[costWindowRow]{
	{"dimension", func(r costWindowRow) string { return r.dimension }},
	{"day", func(r costWindowRow) string { return r.day }},
	{"repo", func(r costWindowRow) string { return r.Repo }},
	{"workflow", func(r costWindowRow) string { return r.Workflow }},
	{"runner", func(r costWindowRow) string { return r.Runner }},
	{"runs", func(r costWindowRow) string { return csvNumber(r.Runs) }},
	{"estimated_runs", func(r costWindowRow) string { return csvNumber(r.EstimatedRuns) }},
	{"billed_minutes", func(r costWindowRow) string { return minutesCell(r) }},
	{"cost_usd", func(r costWindowRow) string { return UsdOf(r.Micros) }},
	{"estimated_usd", func(r costWindowRow) string { return UsdOf(r.Estimated) }},
}

func minutesCell(r costWindowRow) string {
	if r.dimension == "day" {
		return ""
	}
	return strconv.FormatInt(r.Minutes, 10)
}

const learnDays = 28

// CostMonth serves the spend of the calendar month so far, what it will be at the end and how sure that is, against the monthly budget.
// The runs of one workflow or branch type have no budget: a budget is for all of them.
func (s *Handlers) CostMonth(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, false)
	if !ok {
		return
	}
	prices, _, ok := s.askedPrices(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	now := s.now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if learn := dayFloor(now.Add(-learnDays * 24 * time.Hour)); learn.Before(from) {
		from = learn
	}
	spent := s.spending(ctx, ask.repos, ask.filter, from, now, prices)
	if spent.reach.After(from) {
		from = spent.reach
	}
	budgetOf := func(repo string) int64 {
		if ask.filter != (runFilter{}) {
			return 0
		}
		return s.budgetOf(prices, repo)
	}
	one := r.URL.Query().Get("repo")
	out := cost.MonthReport{
		Month: cost.MonthOf(spent.runs, from, now, budgetOf(one)), MicrosPerUnit: cost.MicrosPerUnit, Unpriced: spent.unpriced,
		Repositories: []cost.RepoMonth{}, Coverage: spent.coverage, Reads: spent.state,
	}
	for _, repo := range ask.repos {
		budget := budgetOf(repo)
		if one != "" || budget == 0 {
			continue
		}
		var own []cost.RunCost
		for _, c := range spent.runs {
			if c.Repo == repo {
				own = append(own, c)
			}
		}
		m := cost.MonthOf(own, from, now, budget)
		out.Repositories = append(out.Repositories, cost.RepoMonth{Repo: repo, SoFarMicros: m.SoFarMicros, Forecast: m.Forecast, Budget: m.Budget})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Handlers) budgetOf(p cost.Prices, repo string) int64 {
	if p.Budget != nil {
		return p.Budget.Of(repo)
	}
	return s.actions().Budget(repo)
}

func csvMicros(v *int64) string {
	if v == nil {
		return ""
	}
	return UsdOf(*v)
}

func csvSeconds(v float64) string { return strconv.FormatFloat(roundTo(v, 1), 'f', -1, 64) }
