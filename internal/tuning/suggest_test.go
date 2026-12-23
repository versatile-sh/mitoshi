package tuning

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func suggestionOf(list []Suggestion, kind string) *Suggestion {
	for i := range list {
		if list[i].Kind == kind {
			return &list[i]
		}
	}
	return nil
}

func advised(t *testing.T) []Suggestion {
	t.Helper()
	specs := pipeline(0)
	var runs []model.Run
	for i := range 6 {
		runs = append(runs, onBranch(shifted(runOf(int64(100-i), specs), time.Duration(-i)*5*time.Minute), "fix"))
	}
	flow := Flows(runs, mainOf)[0]
	m, why := Fit(runs, pipelineDefs)
	flow.Rate = Rate{Runs: 60, Days: 6, PerMonth: 300}
	return Suggest([]Subject{{Flow: flow, Model: m, Why: why}}, Losses([]Flow{flow}, nil, cost.DefaultPrices(), model.Config{}), cost.DefaultPrices())
}

func TestEverySuggestionHasASavingAMethodAConfidenceAndYAML(t *testing.T) {
	t.Parallel()
	list := advised(t)
	for _, kind := range []string{EditShards, EditUndep, SuggestConcurrency, SuggestShare} {
		if suggestionOf(list, kind) == nil {
			t.Errorf("no %s in %d suggestions", kind, len(list))
		}
	}
	seen := map[string]bool{}
	for _, s := range list {
		if s.Title == "" || s.Method == "" || s.YAML == "" || !slices.Contains([]string{High, Medium, Low}, s.Confidence) || s.Edits == nil {
			t.Errorf("incomplete: %+v", s)
		}
		if s.Saving.WallS <= 0 && s.Saving.RunnerS <= 0 && s.Saving.CostMicros <= 0 {
			t.Errorf("saves nothing: %+v", s)
		}
		if s.Saving.MonthCostMicros == nil || *s.Saving.MonthCostMicros != s.Saving.CostMicros*300 {
			t.Errorf("month of %s = %v", s.Kind, s.Saving.MonthCostMicros)
		}
		if seen[s.ID] {
			t.Errorf("the same id twice: %s", s.ID)
		}
		seen[s.ID] = true
	}
	c := suggestionOf(list, SuggestConcurrency)
	if c.Confidence != High || !strings.Contains(c.YAML, "refs/heads/main") || !strings.Contains(c.Method, "5 of the last 6 runs") {
		t.Errorf("concurrency = %+v", c)
	}
}

var insideWords = regexp.MustCompile(`(?i)\b(shards?|matrix|median|mean|p95|percentile|samples?|sampled|unbalanced|imbalance|saturated|consecutive|insights?)\b|\d\.\d+ ?x\b`)

func TestWhatASuggestionSaysNeedsNoExplanation(t *testing.T) {
	t.Parallel()
	list := advised(t)
	for _, kind := range []string{LossSuperseded, LossDocs, LossRepeated} {
		if s, ok := (Subject{Flow: Flow{Repo: "o/r", Workflow: "ci"}}).fromLoss(Loss{Kind: kind, Detector: repeatedID, Runs: 6, Of: 7, Jobs: 27, RunnerS: 700, Pct: 50}, "main"); ok {
			list = append(list, s)
		}
	}
	for _, best := range []bool{true, false} {
		list = append(list, Subject{}.runner(Suggestion{}, Job{Usage: &Usage{Samples: 40, Runs: 6, Cores: 2}}, Idea{Job: "unit", Arg: "ubuntu-latest", BestCase: best}))
	}
	list = append(list, SuggestStorage("o/r",
		&CacheReport{Listed: 9, NeverUsed: 4, NeverUsedBytes: 3 * gib},
		&ArtifactReport{Days: 10, Families: []ArtifactFamily{{Name: "report-*", Entries: 20, RetentionDays: 90, PerDayBytes: 100 * mib, KeptBytes: 9000 * mib}}})...)
	for _, s := range list {
		for _, text := range []string{s.Title, s.Method, s.Caution} {
			if word := insideWords.FindString(text); word != "" {
				t.Errorf("%s says %q in: %s", s.Kind, word, text)
			}
		}
	}
}

func TestAWorkflowWithoutAModelStillGetsWhatItsRunsShow(t *testing.T) {
	t.Parallel()
	runs := []model.Run{
		onBranch(shifted(runOf(2, pipeline(0)), time.Minute), "fix"),
		onBranch(runOf(1, pipeline(0)), "fix"),
	}
	list := Suggest([]Subject{{Flow: Flows(runs, mainOf)[0], Why: ReasonFewRuns}}, losses(runs, nil), cost.DefaultPrices())
	if suggestionOf(list, SuggestConcurrency) == nil || suggestionOf(list, EditShards) != nil {
		t.Errorf("suggestions = %+v", list)
	}
	if s := suggestionOf(list, SuggestConcurrency); s.Saving.MonthRunnerS != nil {
		t.Errorf("a rate that is not known gives no month: %+v", s.Saving)
	}
}

func TestTextOfTheRepositoryCannotWriteTheYAML(t *testing.T) {
	t.Parallel()
	hostile := "x:\n    runs-on: evil\n  y"
	for name, text := range map[string]string{
		"shards":      shardYAML(hostile, 2),
		"cache":       cacheYAML(hostile, hostile),
		"needs":       needsYAML(hostile, []string{hostile, "a"}, "a"),
		"split":       splitYAML(hostile, []string{hostile}),
		"merge":       mergeYAML(hostile),
		"runner":      runnerYAML(hostile, "linux-8-cores"),
		"concurrency": concurrencyYAML("main' }}\nrun: evil"),
		"share":       shareYAML(hostile),
		"retention":   retentionYAML("a\nb: evil"),
	} {
		if strings.Contains(text, "evil") {
			t.Errorf("%s let it through:\n%s", name, text)
		}
	}
	if !strings.Contains(shardYAML("e2e", 3), "  e2e:\n") || !strings.Contains(shardYAML("e2e", 3), "shard: [1, 2, 3]") {
		t.Error(shardYAML("e2e", 3))
	}
}

func TestTheRateNeedsADayOfRuns(t *testing.T) {
	t.Parallel()
	short := RateOf([]time.Time{t0, t0.Add(-time.Hour)}, t0.Add(time.Hour))
	if short.PerMonth != 0 || short.Runs != 2 {
		t.Errorf("rate = %+v", short)
	}
	var many []time.Time
	for i := range 20 {
		many = append(many, t0.Add(-time.Duration(i)*12*time.Hour))
	}
	if r := RateOf(many, t0.Add(12*time.Hour)); r.Days != 10 || r.PerMonth != 60 {
		t.Errorf("rate = %+v", r)
	}
	if r := RateOf(nil, t0); r != (Rate{}) {
		t.Errorf("rate = %+v", r)
	}
}

func TestStorageSuggestionsNeedSomethingWorthRemoving(t *testing.T) {
	t.Parallel()
	artifacts := &ArtifactReport{Days: 10, Families: []ArtifactFamily{
		{Name: "report-*", Entries: 20, RetentionDays: 90, PerDayBytes: 100 * mib, KeptBytes: 9000 * mib},
		{Name: "small", Entries: 20, RetentionDays: 90, PerDayBytes: 1 << 10, KeptBytes: 90 << 10},
		{Name: "short", Entries: 20, RetentionDays: 5, PerDayBytes: gib, KeptBytes: 5 * gib},
	}}
	caches := &CacheReport{Listed: 9, NeverUsed: 4, NeverUsedBytes: 3 * gib}
	list := SuggestStorage("o/r", caches, artifacts)
	if len(list) != 2 {
		t.Fatalf("suggestions = %+v", list)
	}
	if list[0].Saving.StorageBytes != 8300*mib || !strings.Contains(list[0].YAML, "name: report\n") {
		t.Errorf("retention = %+v", list[0])
	}
	if list[1].Kind != SuggestCacheScope || list[1].Saving.StorageBytes != 3*gib {
		t.Errorf("caches = %+v", list[1])
	}
	if got := SuggestStorage("o/r", nil, nil); got == nil || len(got) != 0 {
		t.Errorf("nothing read = %+v", got)
	}
}

func TestALossSeenInOneRunIsNoCertainty(t *testing.T) {
	t.Parallel()
	flow := Flow{Repo: "o/r", Workflow: "ci", Runs: []model.Run{runOf(1, pipeline(0))}, Rate: Rate{Runs: 7, Days: 7, PerMonth: 30}}
	for _, kind := range []string{LossSuperseded, LossDocs, LossRepeated} {
		confidence := func(runs int) Suggestion {
			l := Loss{Kind: kind, Repo: "o/r", Workflow: "ci", Detector: repeatedID, Runs: runs, Of: 7, Jobs: 27, RunnerS: 700, CostMicros: 70_000, Pct: 50}
			list := Suggest([]Subject{{Flow: flow, Why: ReasonFewRuns}}, []Loss{l}, cost.DefaultPrices())
			if len(list) != 1 {
				t.Fatalf("%s: %d suggestions", kind, len(list))
			}
			return list[0]
		}
		if one, many := confidence(1), confidence(sureRuns); one.Confidence != Low || many.Confidence == Low || strings.Contains(one.Method, "1 runs") {
			t.Errorf("%s: seen in one run %s (%s), in %d runs %s", kind, one.Confidence, one.Method, sureRuns, many.Confidence)
		}
	}
}
