package api

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/httpx"
	"github.com/versatile-sh/mitoshi/internal/tuning"
)

const (
	modelFlows     = 24
	sampledFlows   = 12
	sampledRuns    = 3
	maxWorkflow    = 300
	whatIfRuns     = tuning.MaxRuns
	storageRepos   = 100
	cachesWhat     = "caches"
	cachesNeeds    = "read access to the Actions of the repository"
	artifactsWhat  = "artifacts"
	artifactsNeeds = "read access to the Actions of the repository"
)

type tuned struct {
	flows    []tuning.Flow
	coverage model.StatsCoverage
	past     runHistory
}

func (s *Handlers) tuned(ctx context.Context, ask tuningAsk) tuned {
	p := s.past(ctx, ask.repos, ask.since)
	listed := s.finished(p, ask.filter, ask.since, ask.until)
	sample := s.sample(ctx, listed)
	created := map[flowKey][]time.Time{}
	for _, r := range listed {
		k := flowKey{r.Repo, r.Workflow}
		created[k] = append(created[k], r.CreatedAt)
	}
	flows := tuning.Flows(sample.runs(), s.deps.Branches.Get)
	for i, f := range flows {
		flows[i].Rate = tuning.RateOf(created[flowKey{f.Repo, f.Workflow}], ask.until)
	}
	return tuned{flows: flows, coverage: sample.coverage, past: p}
}

func (t tuned) partial(since time.Time) *time.Time {
	var latest time.Time
	for _, at := range t.past.reach() {
		if at.After(latest) {
			latest = at
		}
	}
	return partial(latest, since)
}

func succeeded(runs []model.Run) []model.Run {
	var out []model.Run
	for _, r := range runs {
		if r.Conclusion == model.ConclusionSuccess {
			out = append(out, r)
		}
	}
	return out
}

func fileOf(f tuning.Flow) (workflowFile, bool) {
	for _, r := range f.Runs {
		if r.WorkflowPath != "" && r.SHA != "" {
			return workflowFile{f.Repo, r.WorkflowPath, r.SHA}, true
		}
	}
	return workflowFile{}, false
}

func (s *Handlers) subjects(ctx context.Context, flows []tuning.Flow) (out []tuning.Subject, pending int) {
	files := map[workflowFile]readOf[[]model.WorkflowJob]{}
	if s.deps.Workflows != nil {
		var want []workflowFile
		for _, f := range flows[:min(len(flows), modelFlows)] {
			if key, ok := fileOf(f); ok && len(succeeded(f.Runs)) >= tuning.MinRuns {
				want = append(want, key)
			}
		}
		files = s.tuning.files.gather(ctx, want, time.Time{})
		pending = len(want) - len(files)
	}
	for _, f := range flows {
		key, _ := fileOf(f)
		m, why := tuning.Fit(succeeded(f.Runs), files[key].val)
		out = append(out, tuning.Subject{Flow: f, Model: m, Why: why})
	}
	return out, pending
}

func docsOf(facts map[string]readOf[model.DeliveryFacts]) tuning.Docs {
	out := tuning.Docs{}
	for repo, f := range facts {
		branches := map[string]bool{}
		for _, p := range f.val.Pulls {
			if p.Head == "" || (p.FileCount > len(p.Files) && tuning.Documentation(p.Files)) {
				continue
			}
			only := tuning.Documentation(p.Files)
			if before, seen := branches[p.Head]; seen {
				only = only && before
			}
			branches[p.Head] = only
		}
		out[repo] = branches
	}
	return out
}

func measured(f tuning.Flow) []model.Run {
	runs := succeeded(f.Runs)
	if len(runs) == 0 {
		runs = f.Runs
	}
	return runs[:min(len(runs), sampledRuns)]
}

func (s *Handlers) readings(ctx context.Context, flows []tuning.Flow) (tuning.Readings, int) {
	first, more := []model.RunRef{}, []model.RunRef{}
	busiest := slices.Clone(flows)
	slices.SortStableFunc(busiest, func(a, b tuning.Flow) int { return cmp.Compare(b.Rate.Runs, a.Rate.Runs) })
	busiest = busiest[:min(len(busiest), sampledFlows)]
	for _, f := range busiest {
		first = append(first, measured(f)[0].RunRef)
	}
	out := tuning.Readings{}
	got := s.tuning.samples.gather(ctx, first, time.Time{})
	pending := len(first) - len(got)
	for i, ref := range first {
		if len(got[ref].val) == 0 {
			continue
		}
		out[ref] = got[ref].val
		for _, r := range measured(busiest[i])[1:] {
			more = append(more, r.RunRef)
		}
	}
	got = s.tuning.samples.gather(ctx, more, time.Time{})
	for ref, e := range got {
		out[ref] = e.val
	}
	return out, pending + len(more) - len(got)
}

// Tuning serves where the machine time of the window went, what was lost and the changes worth making with their expected saving; format=csv exports the suggestions, and with table=losses the losses.
func (s *Handlers) Tuning(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	prices, _, ok := s.askedPrices(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	for _, repo := range ask.repos[:min(len(ask.repos), historyRepos)] {
		s.tuning.facts.early(ctx, repo, dayFloor(ask.since))
	}
	t := s.tuned(ctx, ask)
	facts := s.tuning.facts.gather(ctx, t.past.repos, dayFloor(ask.since))
	flows := tuning.Changeable(t.flows)
	subjects, pending := s.subjects(ctx, flows)
	losses := tuning.Losses(flows, docsOf(facts), prices, s.modelConfig())
	out := tuning.Report{
		Since: ask.since, Until: ask.until, Map: tuning.MapTime(t.flows, prices), Suggestions: tuning.Suggest(subjects, losses, prices), Losses: losses,
		Workflows: make([]tuning.Tuned, 0, len(subjects)), MicrosPerUnit: cost.MicrosPerUnit, PartialBefore: t.partial(ask.since),
		Coverage: t.coverage, Reads: t.past.state, PullReads: stateOf(s.now(), t.past.repos, facts, factsWhat, factsNeeds),
	}
	out.Coverage.Pending += pending
	for _, sub := range subjects {
		out.Workflows = append(out.Workflows, tuning.Tuned{Repo: sub.Flow.Repo, Workflow: sub.Flow.Workflow, Rate: sub.Flow.Rate, Reason: sub.Why, Check: sub.Model.Check})
	}
	switch {
	case ask.csv && r.URL.Query().Get("table") == "losses":
		writeCSV(w, "ci-losses", lossCSV, out.Losses)
	case ask.csv:
		writeCSV(w, "ci-suggestions", suggestionCSV, out.Suggestions)
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// WhatIf serves the model of one workflow, fitted on its newest successful runs of the window, and what the changes of the edit parameters would do to its time and cost.
func (s *Handlers) WhatIf(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	repo, workflow := q.Get("repo"), q.Get("workflow")
	if repo == "" || workflow == "" || len(workflow) > maxWorkflow {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "repo and workflow are needed")
		return
	}
	if len(q["edit"]) > tuning.MaxEdits {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "at most "+strconv.Itoa(tuning.MaxEdits)+" changes can be tried at once")
		return
	}
	edits := make([]tuning.Edit, 0, len(q["edit"]))
	for _, text := range q["edit"] {
		e, err := tuning.ParseEdit(text)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, err.Error())
			return
		}
		edits = append(edits, e)
	}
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
	p := s.past(ctx, ask.repos, ask.since)
	listed := s.finished(p, ask.filter, ask.since, ask.until)
	var good []finishedRun
	var created []time.Time
	for _, l := range listed {
		created = append(created, l.CreatedAt)
		if l.Conclusion == model.ConclusionSuccess {
			good = append(good, l)
		}
	}
	refs := sampleRuns(good, whatIfRuns, whatIfRuns)
	views, failed, pending := s.lightRuns(ctx, refs)
	runs := sampled{views: views}.runs()
	flow := tuning.Flow{Repo: repo, Workflow: workflow, Runs: runs, Rate: tuning.RateOf(created, ask.until)}
	subjects, waiting := s.subjects(ctx, []tuning.Flow{flow})
	out := tuning.WhatIf{
		Rate: flow.Rate, Reads: p.state,
		Coverage: model.StatsCoverage{RunsConsidered: len(good), RunsAnalysed: len(views), RunsFailed: failed, Truncated: len(refs) < len(good), Pending: pending + waiting},
	}
	m, why := subjects[0].Model, subjects[0].Why
	if why != "" {
		out.Answer = tuning.Refused(repo, workflow, m, why)
	} else {
		seen, unread := s.readings(ctx, []tuning.Flow{flow})
		out.Coverage.Pending += unread
		m.Sampled(runs, seen)
		answer, err := m.Ask(edits, prices)
		if err != nil {
			httpx.WriteProblem(w, r, http.StatusBadRequest, err.Error())
			return
		}
		out.Answer = answer
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Runners serves the runner sizes of the jobs of the window; format=csv exports them.
func (s *Handlers) Runners(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	prices, _, ok := s.askedPrices(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	t := s.tuned(ctx, ask)
	flows := tuning.Changeable(t.flows)
	seen, pending := s.readings(ctx, flows)
	out := tuning.RunnerReport{Jobs: tuning.Machines(flows, seen, prices), SizesAsOf: tuning.SizesAsOf, SizesSource: tuning.SizesSource, MicrosPerUnit: cost.MicrosPerUnit, Coverage: t.coverage, Reads: t.past.state}
	out.Coverage.Pending += pending
	for _, jobs := range seen {
		if len(jobs) > 0 {
			out.Sampled++
		}
	}
	if ask.csv {
		writeCSV(w, "ci-runners", machineCSV, out.Jobs)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Storage serves the caches and artifacts the runs leave on GitHub, read on demand; without repo it only says how much each repository keeps in caches. format=csv exports the caches, and with table=artifacts the artifacts.
func (s *Handlers) Storage(w http.ResponseWriter, r *http.Request) {
	ask, ok := s.tuningAsk(w, r, true)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), logSearchBudget)
	defer cancel()
	out := tuning.StorageReport{Usage: []tuning.RepoUsage{}, Pays: []tuning.CachePay{}, Suggestions: []tuning.Suggestion{}}
	if repo := r.URL.Query().Get("repo"); repo != "" {
		s.storageOf(ctx, repo, ask, &out)
	} else {
		repos := ask.repos[:min(len(ask.repos), storageRepos)]
		got := s.tuning.usage.gather(ctx, repos, time.Time{})
		out.UsageReads = stateOf(s.now(), repos, got, cachesWhat, cachesNeeds)
		out.Pending = out.UsageReads.Pending
		for repo, u := range got {
			if u.err == nil {
				out.Usage = append(out.Usage, tuning.UsageOfStore(repo, u.val))
			}
		}
		slices.SortFunc(out.Usage, func(a, b tuning.RepoUsage) int {
			return cmp.Or(cmp.Compare(b.SizeBytes, a.SizeBytes), strings.Compare(a.Repo, b.Repo))
		})
	}
	switch {
	case ask.csv && r.URL.Query().Get("table") == "artifacts":
		writeCSV(w, "ci-artifacts", artifactCSV, artifactRows(out.Artifacts))
	case ask.csv && out.Repo == "":
		writeCSV(w, "ci-cache-usage", usageCSV, out.Usage)
	case ask.csv:
		writeCSV(w, "ci-caches", cacheCSV, cacheRows(out.Caches))
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

func (s *Handlers) storageOf(ctx context.Context, repo string, ask tuningAsk, out *tuning.StorageReport) {
	out.Repo = repo
	now := s.now()
	var wg sync.WaitGroup
	var caches map[string]readOf[model.CacheStore]
	var artifacts map[string]readOf[model.ArtifactStore]
	var t tuned
	wg.Go(func() { caches = s.tuning.caches.gather(ctx, []string{repo}, time.Time{}) })
	wg.Go(func() { artifacts = s.tuning.artifacts.gather(ctx, []string{repo}, time.Time{}) })
	wg.Go(func() { t = s.tuned(ctx, ask) })
	wg.Wait()
	if c, ok := caches[repo]; ok && c.err == nil {
		rep := tuning.ReadCaches(c.val, now)
		out.Caches = &rep
	}
	if a, ok := artifacts[repo]; ok && a.err == nil {
		rep := tuning.ReadArtifacts(a.val, now)
		out.Artifacts = &rep
	}
	kept := stateOf(now, []string{repo}, artifacts, artifactsWhat, artifactsNeeds)
	out.UsageReads = stateOf(now, []string{repo}, caches, cachesWhat, cachesNeeds)
	out.CachesReason, out.ArtifactsReason = out.UsageReads.Reason, kept.Reason
	out.UsageReads.RetryAfterS = sooner(out.UsageReads.RetryAfterS, kept.RetryAfterS)
	var runs []model.Run
	for _, f := range t.flows {
		runs = append(runs, f.Runs...)
	}
	out.Pays = tuning.CachePays(runs)
	out.Coverage = t.coverage
	out.Suggestions = tuning.SuggestStorage(repo, out.Caches, out.Artifacts)
	out.Pending += out.UsageReads.Pending + kept.Pending + t.coverage.Pending + t.past.state.Pending
}
