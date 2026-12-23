package server

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/delivery"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/trend"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

func csvOf(t *testing.T, s *Server, target string) [][]string {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, target, nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("%s = %d %s: %s", target, rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	rows, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestTheCostOfTheWindowCountsTheRunsNobodyRead(t *testing.T) {
	t.Parallel()
	o := newOrg(60, 2*time.Hour, evenly(100))
	o.facts["o/r"] = model.DeliveryFacts{Pulls: []model.MergedPull{{Number: 1, MergedAt: orgNow.Add(-24 * time.Hour)}, {Number: 2, MergedAt: orgNow.Add(-40 * 24 * time.Hour)}}}
	got := ask[cost.Window](t, o.server(t, Options{}), "/api/cost/window?since=7d")
	if got.Runs != 60 || got.EstimatedRuns != 40 || got.Coverage.RunsAnalysed != 20 || !got.Coverage.Truncated {
		t.Fatalf("runs = %d, %d estimated, coverage %+v", got.Runs, got.EstimatedRuns, got.Coverage)
	}
	one := got.TotalMicros / 60
	if one == 0 || got.TotalMicros != 60*one || got.EstimatedMicros != 40*one || got.Tables.Workflows[0].Runs != 60 {
		t.Errorf("cost = %d with %d estimated", got.TotalMicros, got.EstimatedMicros)
	}
	if got.Jobs[0].Job != "test" || got.Jobs[0].Jobs != 120 || got.Lost.Rounding.Jobs == 0 {
		t.Errorf("jobs = %+v, lost = %+v", got.Jobs, got.Lost)
	}
	if got.Pulls.Merged != 1 || *got.Pulls.PerPullMicros != got.TotalMicros || got.PullReads.Read != 1 || got.PartialBefore != nil {
		t.Errorf("pulls = %+v, %+v", got.Pulls, got.PullReads)
	}
}

func TestTheCostSaysWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	o := newOrg(60, 2*time.Hour, evenly(100))
	o.most = 30
	s := o.server(t, Options{})
	got := ask[cost.Window](t, s, "/api/cost/window?since=7d")
	if got.Runs != 60 || got.PartialBefore != nil {
		t.Errorf("the days that were counted are part of the cost: %d runs, partial before %v", got.Runs, got.PartialBefore)
	}
	if got.Pulls.PerPullMicros != nil || got.PullReads.Unavailable != 1 || !strings.Contains(got.PullReads.Reason, "HTTP 403") {
		t.Errorf("pulls = %+v, %+v", got.Pulls, got.PullReads)
	}
	one := ask[cost.Window](t, s, "/api/cost/window?since=7d&workflow=ci")
	if one.PartialBefore == nil || one.Runs != 30 {
		t.Errorf("a count of the day does not know the workflow: %d runs, partial before %v", one.Runs, one.PartialBefore)
	}
	o.err = errors.New("down")
	none := ask[cost.Window](t, o.server(t, Options{}), "/api/cost/window?since=7d")
	if none.Runs != 0 || none.Reads.Unavailable != 1 || none.Reads.Reason != "The runs could not be read." {
		t.Errorf("reads = %+v", none.Reads)
	}
}

func TestTheCostIsExportedWithItsTables(t *testing.T) {
	t.Parallel()
	o := newOrg(4, 2*time.Hour, evenly(100))
	rows := csvOf(t, o.server(t, Options{}), "/api/cost/window?since=2d&format=csv")
	kinds := map[string]int{}
	for _, r := range rows[1:] {
		kinds[r[0]]++
	}
	if rows[0][0] != "dimension" || kinds["total"] != 1 || kinds["repository"] != 1 || kinds["workflow"] != 1 || kinds["runner"] != 1 || kinds["day"] != 3 {
		t.Errorf("rows = %v", kinds)
	}
}

func TestTheMonthIsHeldAgainstTheBudgetThatWasSaved(t *testing.T) {
	t.Parallel()
	o := newOrg(400, 2*time.Hour, evenly(100))
	s := o.server(t, Options{})
	got := ask[cost.MonthReport](t, s, "/api/cost/month")
	if got.Month.Month != "2026-12" || got.Budget != nil || got.Forecast == nil || got.Forecast.Micros <= got.SoFarMicros {
		t.Fatalf("month = %+v", got)
	}
	save := func(version int, budget *cost.Budget) {
		t.Helper()
		prices := cost.DefaultPrices()
		prices.Budget = budget
		body, _ := json.Marshal(map[string]any{"version": version, "prices": prices})
		if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(body)); rec.Code != http.StatusOK {
			t.Fatalf("PUT = %d: %s", rec.Code, rec.Body)
		}
	}
	save(0, &cost.Budget{MonthlyMicros: 1000000, Repositories: map[string]int64{"o/r": 2000000}})
	save(1, nil)
	all := ask[cost.MonthReport](t, s, "/api/cost/month")
	if all.Budget == nil || all.Budget.Micros != 1000000 || all.Budget.Chance != cost.OverSure || len(all.Repositories) != 1 || all.Repositories[0].Budget.Micros != 2000000 {
		t.Fatalf("a save of the prices keeps the budget: %+v", all)
	}
	if one := ask[cost.MonthReport](t, s, "/api/cost/month?repo=o/r"); one.Budget.Micros != 2000000 || len(one.Repositories) != 0 {
		t.Errorf("repository = %+v", one)
	}
	for _, part := range []string{"workflow=CI", "ref=default", "repo=o/r&workflow=ci"} {
		if got := ask[cost.MonthReport](t, s, "/api/cost/month?"+part); got.SoFarMicros != all.SoFarMicros || got.Budget != nil || len(got.Repositories) != 0 {
			t.Errorf("%s: a part of the runs has no budget: %+v", part, got)
		}
	}
	for _, part := range []string{"workflow=release", "ref=pr"} {
		if got := ask[cost.MonthReport](t, s, "/api/cost/month?"+part); got.SoFarMicros != 0 {
			t.Errorf("%s: cost = %d, want that of none of the runs", part, got.SoFarMicros)
		}
	}
	save(2, &cost.Budget{})
	if none := ask[cost.MonthReport](t, s, "/api/cost/month"); none.Budget != nil {
		t.Errorf("a budget of zero is no budget: %+v", none.Budget)
	}
}

func TestTheFleetTrendMarksTheRunThatMadeAWorkflowSlower(t *testing.T) {
	t.Parallel()
	o := newOrg(60, 3*time.Hour, func(i int) int {
		if i < 20 {
			return 300 + i%3
		}
		return 200 + i%3
	})
	s := o.server(t, Options{})
	got := ask[trend.Report](t, s, "/api/trends/fleet?since=7d")
	if len(got.Changes) != 1 || got.Changes[0].First.ID != 981 || !got.Changes[0].Standing || got.Changes[0].SHA != "abc981" {
		t.Fatalf("changes = %+v", got.Changes)
	}
	if got.Totals.Now.Runs == 0 || got.Totals.Before == nil || got.Reads.Read != 1 || len(got.Repositories) != 1 || len(got.Workflows) != 1 {
		t.Errorf("report = %+v", got)
	}
	o.most = 58
	if cut := ask[trend.Report](t, o.server(t, Options{}), "/api/trends/fleet?since=7d"); cut.Totals.Before != nil || cut.Totals.Now.Runs != got.Totals.Now.Runs {
		t.Errorf("a period that was not read whole is not compared: %+v", cut.Totals)
	}
	rows := csvOf(t, s, "/api/trends/fleet?since=7d&format=csv&table=changes")
	if len(rows) != 2 || !slices.Contains(rows[1], "abc981") {
		t.Errorf("changes = %v", rows)
	}
	if rows := csvOf(t, s, "/api/trends/fleet?since=7d&format=csv"); len(rows) < 5 {
		t.Errorf("figures = %v", rows)
	}
}

func TestTheQueuePlanReplaysTheRunsItReadWithoutAGap(t *testing.T) {
	t.Parallel()
	o := newOrg(60, 2*time.Hour, evenly(100))
	got := ask[model.QueuePlan](t, o.server(t, Options{}), "/api/queue/plan?since=7d&offset_min=-180")
	if got.Heat.OffsetMin != -180 || len(got.Capacity) != 1 || got.Capacity[0].Jobs != 180 || got.Capacity[0].AtLeast {
		t.Fatalf("plan = %+v", got)
	}
	if !got.ReplayedSince.Equal(orgNow.Add(-7*24*time.Hour)) || got.Capacity[0].Curve[0].WaitP95S <= got.Capacity[0].Curve[len(got.Capacity[0].Curve)-1].WaitP95S {
		t.Errorf("since %v, curve %+v", got.ReplayedSince, got.Capacity[0].Curve)
	}
	many := newOrg(200, 30*time.Minute, evenly(100))
	some := ask[model.QueuePlan](t, many.server(t, Options{}), "/api/queue/plan?since=7d")
	if some.Coverage.RunsAnalysed != 150 || !some.ReplayedSince.Equal(orgNow.Add(-time.Hour-99*30*time.Minute)) || some.Capacity[0].Jobs != 300 {
		t.Errorf("coverage %+v, replayed since %v, %d jobs", some.Coverage, some.ReplayedSince, some.Capacity[0].Jobs)
	}
	for _, bad := range []string{"900", "-841", "x"} {
		if rec := do(o.server(t, Options{}).Handler(), http.MethodGet, "/api/queue/plan?offset_min="+bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("offset %s = %d", bad, rec.Code)
		}
	}
}

func deployFacts() model.DeliveryFacts {
	deploy := func(id int64, sha string, hours int, state string) model.Deployment {
		at := orgNow.Add(-time.Duration(hours) * time.Hour)
		return model.Deployment{ID: id, Environment: "production", SHA: sha, CreatedAt: at, States: []model.DeployState{{State: state, At: at.Add(time.Minute)}}}
	}
	first := orgNow.Add(-60 * time.Hour)
	return model.DeliveryFacts{
		DefaultBranch: "main",
		Deployments:   []model.Deployment{deploy(3, "c", 10, "success"), deploy(2, "b", 12, "failure"), deploy(1, "a", 48, "success")},
		Pulls:         []model.MergedPull{{Number: 7, Title: "=1+1", Base: "main", MergeSHA: "a", CreatedAt: first, MergedAt: orgNow.Add(-50 * time.Hour), FirstCommitAt: &first}},
	}
}

func TestDeliveryCountsWhatTheRepositoryCallsADeploy(t *testing.T) {
	t.Parallel()
	o := newOrg(30, 2*time.Hour, evenly(100))
	o.facts["o/r"] = deployFacts()
	s := o.server(t, Options{})
	got := ask[delivery.Fleet](t, s, "/api/delivery?since=7d&repo=o/r")
	if got.Now.Deploys != 2 || got.Now.Failures != 1 || got.Now.Restores != 1 || got.Now.Changes != 1 || *got.Now.LeadP50S != 12*3600+60 {
		t.Fatalf("figures = %+v", got.Now)
	}
	rep := got.Repositories[0]
	if !rep.Definition.Auto || rep.Definition.String() != "environment:production" || len(rep.Deploys) != 3 || len(rep.Changes) != 1 {
		t.Errorf("report = %+v", rep)
	}
	named := ask[delivery.Fleet](t, s, "/api/delivery?since=7d&repo=o/r&deploy="+url.QueryEscape("workflow:ci"))
	if named.Now.Deploys != 30 || named.Repositories[0].Definition.Auto {
		t.Errorf("named = %+v", named.Now)
	}
	fleet := ask[delivery.Fleet](t, s, "/api/delivery?since=7d&deploy="+url.QueryEscape("o/r=workflow:ci"))
	if fleet.Now.Deploys != 30 || len(fleet.Repositories[0].Deploys) != 0 || fleet.Measured != 1 {
		t.Errorf("fleet = %+v", fleet)
	}
	rows := csvOf(t, s, "/api/delivery?since=7d&repo=o/r&format=csv&table=changes")
	if len(rows) != 2 || rows[1][1] != "'=1+1" {
		t.Errorf("a title cannot start a formula: %v", rows)
	}
	for _, bad := range []string{"deploy=workflow:ci", "repo=o/r&deploy=ci", "deploy=o=workflow:ci"} {
		if rec := do(s.Handler(), http.MethodGet, "/api/delivery?"+bad, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", bad, rec.Code)
		}
	}
}

func TestDeliveryOfARepositoryWithoutADeployHasNoFigures(t *testing.T) {
	t.Parallel()
	o := newOrg(5, 2*time.Hour, evenly(100))
	o.facts["o/r"] = model.DeliveryFacts{DefaultBranch: "main", DeploymentsUnread: true}
	got := ask[delivery.Fleet](t, o.server(t, Options{}), "/api/delivery?since=7d")
	rep := got.Repositories[0]
	if got.Measured != 0 || got.Now.PerDay != nil || got.Now.LeadP50S != nil || got.Now.FailurePct != nil || rep.Reason != delivery.NoDefinition || !rep.Unread || len(rep.Options) == 0 {
		t.Errorf("report = %+v", got)
	}
}

func TestTuningSaysWhereTheTimeWentAndWhatToChange(t *testing.T) {
	t.Parallel()
	o := newOrg(30, 2*time.Hour, evenly(240))
	for i := range 6 {
		o.change(i, func(r *model.Run) { r.Event, r.Branch = "pull_request", "docs/guide" })
	}
	o.facts["o/r"] = model.DeliveryFacts{Pulls: []model.MergedPull{{Number: 1, Head: "docs/guide", Files: []string{"docs/guide.md"}, FileCount: 1}}}
	s := o.server(t, Options{})
	got := ask[tuning.Report](t, s, "/api/tuning?since=7d")
	if got.Map.Runs != 30 || got.Map.Analysed != 20 || got.Workflows[0].Reason != "" || got.Workflows[0].Check.ErrorPct > 1 {
		t.Fatalf("map = %d of %d runs, workflow = %+v", got.Map.Analysed, got.Map.Runs, got.Workflows[0])
	}
	if !slices.ContainsFunc(got.Losses, func(l tuning.Loss) bool { return l.Kind == tuning.LossDocs && l.Runs == 6 }) {
		t.Errorf("losses = %+v", got.Losses)
	}
	if len(got.Suggestions) == 0 || slices.ContainsFunc(got.Suggestions, func(s tuning.Suggestion) bool {
		return s.YAML == "" || s.Method == "" || s.Confidence == "" || s.Title == ""
	}) {
		t.Errorf("suggestions = %+v", got.Suggestions)
	}
	if rows := csvOf(t, s, "/api/tuning?since=7d&format=csv"); len(rows) != len(got.Suggestions)+1 {
		t.Errorf("%d rows, want %d", len(rows)-1, len(got.Suggestions))
	}
	if rows := csvOf(t, s, "/api/tuning?since=7d&format=csv&table=losses"); len(rows) != len(got.Losses)+1 {
		t.Errorf("%d rows, want %d", len(rows)-1, len(got.Losses))
	}
}

func TestTheUpdatesOfDependabotAreOneWorkflowThatNobodyIsAskedToChange(t *testing.T) {
	t.Parallel()
	o := newOrg(30, 2*time.Hour, evenly(240))
	update := func(i int) string { return "npm_and_yarn in /web for vite - Update #" + strconv.Itoa(1810799401+i) }
	for i := range 6 {
		o.change(i, func(r *model.Run) {
			r.Workflow, r.WorkflowPath, r.Event = update(i), "dynamic/dependabot/dependabot-updates", "dynamic"
		})
	}
	s := o.server(t, Options{})
	paid := map[string]int{}
	for _, w := range ask[cost.Window](t, s, "/api/cost/window?since=7d").Tables.Workflows {
		paid[w.Workflow] = w.Runs
	}
	if len(paid) != 2 || paid["ci"] != 24 || paid[model.Dependabot] != 6 {
		t.Errorf("cost by workflow = %v", paid)
	}
	for _, asked := range []string{model.Dependabot, update(3)} {
		if one := ask[cost.Window](t, s, "/api/cost/window?since=7d&workflow="+url.QueryEscape(asked)); one.Runs != 6 {
			t.Errorf("%q = %d runs", asked, one.Runs)
		}
	}
	took := map[string]int{}
	for _, g := range ask[trend.Report](t, s, "/api/trends/fleet?since=7d").Workflows {
		took[g.Workflow] = g.Now.Runs
	}
	if len(took) != 2 || took[model.Dependabot] != 6 {
		t.Errorf("trends by workflow = %v", took)
	}
	got := ask[tuning.Report](t, s, "/api/tuning?since=7d")
	if len(got.Workflows) != 1 || got.Workflows[0].Workflow != "ci" {
		t.Errorf("workflows to change = %+v", got.Workflows)
	}
	if len(got.Map.Workflows) != 2 {
		t.Errorf("the time of the updates is part of the whole: %+v", got.Map.Workflows)
	}
	for _, j := range ask[tuning.RunnerReport](t, s, "/api/tuning/runners?since=7d").Jobs {
		if j.Workflow != "ci" {
			t.Errorf("a runner to change for %q", j.Workflow)
		}
	}
}

func TestWhatIfAnswersAChangeAndRefusesOneItCannotMake(t *testing.T) {
	t.Parallel()
	o := newOrg(12, 2*time.Hour, evenly(240))
	s := o.server(t, Options{})
	base := "/api/tuning/whatif?since=7d&repo=o/r&workflow=ci"
	got := ask[tuning.WhatIf](t, s, base)
	if got.Reason != "" || got.Today == nil || got.After != nil || got.Check.ErrorPct > 1 || len(got.Jobs) != 2 || got.Rate.Runs != 12 {
		t.Fatalf("answer = %+v", got)
	}
	four := ask[tuning.WhatIf](t, s, base+"&edit=shards:test:4")
	if four.After == nil || four.After.WallS >= four.Today.WallS || len(four.Assumptions) <= len(tuning.Standing) {
		t.Errorf("after = %+v", four.After)
	}
	for target, want := range map[string]int{
		base + "&edit=shards:test:0":               http.StatusBadRequest,
		base + "&edit=shards:nope:4":               http.StatusBadRequest,
		"/api/tuning/whatif?repo=o/r":              http.StatusBadRequest,
		"/api/tuning/whatif?repo=x/y&workflow=ci":  http.StatusNotFound,
		base + strings.Repeat("&edit=cache:x", 40): http.StatusBadRequest,
	} {
		if rec := do(s.Handler(), http.MethodGet, target, nil); rec.Code != want {
			t.Errorf("%s = %d, want %d: %s", target, rec.Code, want, rec.Body)
		}
	}
	if none := ask[tuning.WhatIf](t, s, "/api/tuning/whatif?since=7d&repo=o/r&workflow=gone"); none.Reason != tuning.ReasonNoRuns || none.Today != nil {
		t.Errorf("a workflow without runs = %+v", none)
	}
}

func TestRunnersAreJudgedOnlyBySamples(t *testing.T) {
	t.Parallel()
	o := newOrg(10, 2*time.Hour, evenly(240))
	none := ask[tuning.RunnerReport](t, o.server(t, Options{}), "/api/tuning/runners?since=7d")
	if none.Sampled != 0 || len(none.Jobs) != 2 || none.Jobs[0].Sizing.Verdict != tuning.VerdictNoSamples || none.Jobs[0].Usage != nil {
		t.Fatalf("without samples = %+v", none)
	}
	for i := range 3 {
		o.sampled(i, 4, 15, 3)
	}
	s := o.server(t, Options{})
	got := ask[tuning.RunnerReport](t, s, "/api/tuning/runners?since=7d")
	if got.Sampled != 3 || got.Jobs[0].Usage == nil || got.Jobs[0].Usage.Runs != 3 || got.SizesAsOf == "" {
		t.Errorf("with samples = %+v", got)
	}
	if rows := csvOf(t, s, "/api/tuning/runners?since=7d&format=csv"); len(rows) != 3 || rows[1][6] == "" {
		t.Errorf("rows = %v", rows)
	}
}

func TestRunnerSizesAndWhatIfJudgeAJobByTheSameRuns(t *testing.T) {
	t.Parallel()
	o := newOrg(10, 2*time.Hour, evenly(240))
	for i := range 10 {
		used := uint64(3)
		o.change(i, func(r *model.Run) {
			for k := range r.Jobs {
				r.Jobs[k].Labels = []string{"ubuntu-latest-8-cores"}
			}
			if i == 0 {
				r.Conclusion, used = model.ConclusionFailure, 31
			}
		})
		o.sampled(i, 8, 15, used)
	}
	s := o.server(t, Options{})
	sizes := ask[tuning.RunnerReport](t, s, "/api/tuning/runners?since=7d")
	answer := ask[tuning.WhatIf](t, s, "/api/tuning/whatif?since=7d&repo=o/r&workflow=ci")
	if len(sizes.Jobs) != 2 || len(answer.Jobs) != 2 {
		t.Fatalf("jobs = %+v and %+v", sizes.Jobs, answer.Jobs)
	}
	for _, m := range sizes.Jobs {
		i := slices.IndexFunc(answer.Jobs, func(j tuning.JobView) bool { return j.ID == m.Job })
		if i < 0 || m.Usage == nil || answer.Jobs[i].Usage == nil || m.Usage.MemPeak != answer.Jobs[i].Usage.MemPeak || m.Usage.Runs != answer.Jobs[i].Usage.Runs {
			t.Fatalf("%s used %+v, and in the model %+v", m.Job, m.Usage, answer.Jobs)
		}
		if m.Sizing.Verdict != tuning.VerdictSmaller || !slices.ContainsFunc(answer.Ideas, func(i tuning.Idea) bool {
			return i.Kind == tuning.EditRunner && i.Job == m.Job && i.Arg == m.Sizing.Class
		}) {
			t.Errorf("%s: sizes say %+v, the model offers %+v", m.Job, m.Sizing, answer.Ideas)
		}
	}
}

func TestStorageSaysWhyItCannotBeRead(t *testing.T) {
	t.Parallel()
	o := newOrg(6, 2*time.Hour, evenly(100))
	old := orgNow.Add(-5 * 24 * time.Hour)
	o.caches["o/r"] = model.CacheStore{Count: 2, SizeBytes: 9 << 30, LimitBytes: model.DefaultCacheLimit, Whole: true, Entries: []model.StoredCache{
		{ID: 1, Key: "npm-linux-abc1234567", Ref: "refs/heads/main", SizeBytes: 5 << 30, CreatedAt: old, LastUsedAt: old},
		{ID: 2, Key: "npm-linux-abd1234567", Ref: "refs/pull/1/merge", SizeBytes: 4 << 30, CreatedAt: old, LastUsedAt: orgNow},
	}}
	s := o.server(t, Options{Repos: []string{"o/r", "o/closed"}})
	all := ask[tuning.StorageReport](t, s, "/api/tuning/storage")
	if len(all.Usage) != 1 || all.Usage[0].UsedPct != 90 || all.UsageReads.Unavailable != 1 || !strings.Contains(all.UsageReads.Reason, "HTTP 403") {
		t.Errorf("usage = %+v, %+v", all.Usage, all.UsageReads)
	}
	if all.UsageReads.RetryAfterS != 0 {
		t.Errorf("a missing permission is tried again in %d seconds", all.UsageReads.RetryAfterS)
	}
	one := ask[tuning.StorageReport](t, s, "/api/tuning/storage?repo=o/r&since=7d")
	if one.Caches == nil || one.Caches.NeverUsed != 1 || one.Artifacts != nil || one.ArtifactsReason != "The GitHub request budget is spent until 12:30 UTC, so the artifacts were not read." {
		t.Errorf("storage = %+v", one)
	}
	if one.Coverage.RunsConsidered == 0 || one.Coverage.RunsAnalysed != one.Coverage.RunsConsidered {
		t.Errorf("what the caches save was read from %+v", one.Coverage)
	}
	if one.UsageReads.Read != 1 || one.CachesReason != "" || one.UsageReads.RetryAfterS != 1800 {
		t.Errorf("the caches were read and the artifacts wait for the budget until 12:30, but it says %+v", one.UsageReads)
	}
	shut := ask[tuning.StorageReport](t, s, "/api/tuning/storage?repo=o/closed&since=7d")
	if shut.Caches != nil || !strings.HasPrefix(shut.CachesReason, "The token may not read the caches (HTTP 403).") || shut.UsageReads.Unavailable != 1 {
		t.Errorf("caches that may not be read = %+v", shut)
	}
	if rows := csvOf(t, s, "/api/tuning/storage?repo=o/r&format=csv"); len(rows) != 2 || rows[1][0] != "npm-linux-*" {
		t.Errorf("rows = %v", rows)
	}
}

func TestTheTuningEndpointsRejectBadInput(t *testing.T) {
	t.Parallel()
	s := newOrg(1, time.Hour, evenly(100)).server(t, Options{})
	for _, path := range []string{"/api/cost/window", "/api/cost/month", "/api/queue/plan", "/api/trends/fleet", "/api/delivery", "/api/tuning", "/api/tuning/runners", "/api/tuning/storage"} {
		for query, want := range map[string]int{
			"since=soon": http.StatusBadRequest, "since=500d": http.StatusBadRequest, "ref=main": http.StatusBadRequest, "format=xml": http.StatusBadRequest,
			"repo=x/y": http.StatusNotFound, "repo=../etc": http.StatusNotFound, "org=a/b": http.StatusBadRequest,
		} {
			if rec := do(s.Handler(), http.MethodGet, path+"?"+query, nil); rec.Code != want {
				t.Errorf("%s?%s = %d, want %d: %s", path, query, rec.Code, want, rec.Body)
			}
		}
	}
}

func TestAHistoryIsReadOnceAndThenOnlyWhatIsNew(t *testing.T) {
	t.Parallel()
	o := newOrg(20, 2*time.Hour, evenly(100))
	s := o.server(t, Options{})
	ask[trend.Report](t, s, "/api/trends/fleet?since=7d")
	ask[cost.Window](t, s, "/api/cost/window?since=7d")
	if len(o.asked) != 1 {
		t.Fatalf("two pages read the history %d times", len(o.asked))
	}
	o.mu.Lock()
	o.later = 6 * time.Minute
	o.mu.Unlock()
	ask[trend.Report](t, s, "/api/trends/fleet?since=7d")
	if len(o.asked) != 2 || !o.asked[1].Equal(o.runs["o/r"][0].CreatedAt) {
		t.Errorf("asked since %v", o.asked)
	}
	ask[trend.Report](t, s, "/api/trends/fleet?since=30d")
	if len(o.asked) != 3 || !o.asked[2].Before(orgNow.Add(-59*24*time.Hour)) {
		t.Errorf("a wider window reads further back: %v", o.asked)
	}
}
