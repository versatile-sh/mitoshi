package tuning

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
)

func tried(t *testing.T, m Model, edits ...string) (Plan, []string) {
	t.Helper()
	list := make([]Edit, 0, len(edits))
	for _, text := range edits {
		e, err := ParseEdit(text)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		list = append(list, e)
	}
	after, assumed, err := m.Apply(list)
	if err != nil {
		t.Fatalf("%v: %v", edits, err)
	}
	for _, text := range assumed {
		if word := insideWords.FindString(text); word != "" {
			t.Errorf("%v says %q in: %s", edits, word, text)
		}
	}
	return after.Plan(cost.DefaultPrices()), assumed
}

func steady(t *testing.T) Model {
	t.Helper()
	m, why := Fit(history(4, func(int) []jobSpec { return pipeline(0) }), pipelineDefs)
	if why != "" {
		t.Fatal(why)
	}
	return m
}

func TestMoreShardsShortenTheTestsAndKeepTheirSetup(t *testing.T) {
	t.Parallel()
	m := steady(t)
	today := m.Plan(cost.DefaultPrices())
	six, said := tried(t, m, "shards:test:6")
	const work, skew = 480.0, 200 * 3 / 480.0
	near(t, "wall", today.WallS-six.WallS, 200-work/6*skew, 0.01)
	if len(said) != 1 || !strings.Contains(said[0], "25% more than with an even split") {
		t.Errorf("assumptions = %q", said)
	}
	if six.MachinesMax != 6 {
		t.Errorf("machines = %d", six.MachinesMax)
	}
	near(t, "machine time", six.RunnerS-today.RunnerS, 3*50, 0.01)
	same, _ := tried(t, m, "shards:test:3")
	near(t, "same number", same.WallS, today.WallS, 0)
	one, said := tried(t, m, "shards:test:1")
	near(t, "one machine", one.WallS-today.WallS, work-200, 0.01)
	if !slices.Contains(said, "One machine does what 3 machines share today.") {
		t.Errorf("assumptions = %q", said)
	}
}

func TestAJobWithoutShardsIsSplitWithAStatedGuess(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(3, func(int) []jobSpec {
		return []jobSpec{{name: "unit", steps: []any{"Checkout", 10, "Run tests", 400}}}
	}), nil)
	if why != "" {
		t.Fatal(why)
	}
	p, said := tried(t, m, "shards:unit:4")
	near(t, "wall", p.WallS, 10+100*evenSkew, 0.01)
	if len(said) != 1 || !strings.Contains(said[0], "one machine does all of it today") {
		t.Errorf("assumptions = %q", said)
	}
}

func TestDroppingADependencyStartsTheJobSooner(t *testing.T) {
	t.Parallel()
	m := steady(t)
	today := m.Plan(cost.Prices{})
	p, _ := tried(t, m, "undep:test:build")
	near(t, "wall", today.WallS-p.WallS, 155, 2)
	if got := strings.Join(p.Critical, " "); got != "test deploy" {
		t.Errorf("critical = %s", got)
	}
}

func TestRemovingAndMovingAStep(t *testing.T) {
	t.Parallel()
	m := steady(t)
	today := m.Plan(cost.DefaultPrices())
	p, _ := tried(t, m, "drop:build:Install%20dependencies")
	near(t, "without the install", today.WallS-p.WallS, 45, 0.01)
	p, said := tried(t, m, "split:build:Build")
	near(t, "a job of its own", today.WallS-p.WallS, 0, 0.01)
	if !slices.ContainsFunc(p.Legs, func(l PlanLeg) bool { return l.Job == "build: Build" && l.EndS-l.StartS == 150 }) {
		t.Errorf("legs = %+v", p.Legs)
	}
	if len(said) != 1 {
		t.Errorf("assumptions = %q", said)
	}
}

func TestMergingShortJobsSavesTheirRounding(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(3, func(int) []jobSpec {
		return []jobSpec{
			{name: "fmt", steps: []any{"Checkout", 5, "Lint", 10}},
			{name: "vet", steps: []any{"Checkout", 5, "Vet", 12}},
			{name: "ship", needs: []string{"fmt", "vet"}, steps: []any{"Publish", 5}},
		}
	}), []model.WorkflowJob{{ID: "fmt"}, {ID: "vet"}, {ID: "ship", Needs: []string{"fmt", "vet"}}})
	if why != "" {
		t.Fatal(why)
	}
	today := m.Plan(cost.DefaultPrices())
	p, _ := tried(t, m, "merge:fmt:vet")
	if today.Minutes != 3 || p.Minutes != 2 {
		t.Errorf("minutes %d then %d", today.Minutes, p.Minutes)
	}
	near(t, "wall", p.WallS-today.WallS, 10, 0.01)
	after, _, err := m.Apply([]Edit{{Kind: EditMerge, Job: "fmt", Arg: "vet"}})
	if err != nil || !slices.Equal(after.job("ship").Needs, []string{"vet"}) {
		t.Errorf("err %v jobs %+v", err, after.Jobs)
	}
}

func TestACacheHitUsesTheFastestQuarterOfTheRuns(t *testing.T) {
	t.Parallel()
	m, why := Fit(history(8, func(i int) []jobSpec {
		install := 80
		if i%4 == 0 {
			install = 8
		}
		return []jobSpec{{name: "build", steps: []any{"Install dependencies", install, "Build", 200}}}
	}), nil)
	if why != "" {
		t.Fatal(why)
	}
	near(t, "gain", m.job("build").CacheGainS(), 72, 0.01)
	p, _ := tried(t, m, "cache:build")
	near(t, "wall", p.WallS, 208, 0.01)
	if _, _, err := steady(t).Apply([]Edit{{Kind: EditCache, Job: "build"}}); err == nil {
		t.Error("a steady install shows no hit and must be refused")
	}
}

func TestARunnerChangeFollowsTheSamples(t *testing.T) {
	t.Parallel()
	m := steady(t)
	today := m.Plan(cost.DefaultPrices())
	p, said := tried(t, m, "runner:build:linux-8-cores")
	near(t, "no samples keep the time", p.WallS, today.WallS, 0)
	if p.CostMicros-today.CostMicros != 3*(22000-6000) || !strings.Contains(said[0], "not measured") {
		t.Errorf("cost %d then %d, %q", today.CostMicros, p.CostMicros, said)
	}
	m.job("build").Usage = usageOf(busy(2, 100, 20))
	p, said = tried(t, m, "runner:build:linux-8-cores")
	near(t, "a full CPU gets four times the cores", today.WallS-p.WallS, 150*0.75, 0.01)
	if !strings.Contains(said[0], "best case") {
		t.Errorf("assumptions = %q", said)
	}
}

func TestChangesGiveOneAnswerInAnyOrder(t *testing.T) {
	t.Parallel()
	m := steady(t)
	edits := []string{"shards:test:6", "drop:build:Checkout", "undep:deploy:lint", "runner:lint:linux-4-cores", "shards:test:2"}
	want, _ := tried(t, m, edits...)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 20 {
		last := edits[len(edits)-1]
		rest := slices.Clone(edits[:len(edits)-1])
		rng.Shuffle(len(rest), func(a, b int) { rest[a], rest[b] = rest[b], rest[a] })
		got, _ := tried(t, m, append(rest, last)...)
		near(t, "wall", got.WallS, want.WallS, 1e-9)
	}
	if m.Plan(cost.Prices{}).WallS != steady(t).Plan(cost.Prices{}).WallS {
		t.Error("a question must not change the model")
	}
}

func TestEditsReadAndWriteTheSameText(t *testing.T) {
	t.Parallel()
	for _, e := range []Edit{
		{Kind: EditShards, Job: "test", N: 6},
		{Kind: EditRunner, Job: "build: all / x", Arg: "linux-8-cores"},
		{Kind: EditDrop, Job: "a:b%", Arg: "Run: go test ./... (100%)"},
		{Kind: EditCache, Job: "ação"},
	} {
		got, err := ParseEdit(e.String())
		if err != nil || got != e {
			t.Errorf("%+v wrote %q read %+v %v", e, e.String(), got, err)
		}
	}
	for _, bad := range []string{
		"", "x", "shards:test", "shards:test:0", "shards:test:65", "shards:test:-1", "shards:test:six", "cache:build:extra", "drop:build:", "undep::a",
		"drop:build:%zz", strings.Repeat("a", 2000),
	} {
		if _, err := ParseEdit(bad); err == nil {
			t.Errorf("%.20q was accepted", bad)
		}
	}
}

func TestChangesThatMakeNoSenseSayWhy(t *testing.T) {
	t.Parallel()
	m := steady(t)
	for text, want := range map[string]string{
		"shards:nope:3":            `no job "nope"`,
		"shards:deploy:3":          "no tests to spread",
		"undep:deploy:build":       "does not wait for",
		"drop:build:Nope":          "has no step",
		"split:test:Run tests":     "more than one machine",
		"runner:build:macos":       "cannot run on",
		"runner:build:linux-7":     "cannot run on",
		"merge:lint:lint":          "into itself",
		"merge:lint:nope":          `no job "nope"`,
		"merge:lint:test":          "one machine",
		"cache:lint":               "do not show",
		"split:build:Not%20a%20st": "has no step",
	} {
		e, err := ParseEdit(text)
		if err != nil {
			t.Fatalf("%s: %v", text, err)
		}
		if _, _, err := m.Apply([]Edit{e}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
}
