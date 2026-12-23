package figures

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var noon = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func runAt(repo string, id int64, ago time.Duration, status model.Status, end model.Conclusion) model.RunSummary {
	return model.RunSummary{
		RunRef: model.RunRef{Provider: "github", Repo: repo, ID: id, Attempt: 1}, Number: int(id), Workflow: "CI", Branch: "main",
		SHA: "abc1234", Event: "push", RefClass: model.RefDefault, Title: fmt.Sprintf("Change %d", id), Actor: "ana",
		Status: status, Conclusion: end, CreatedAt: noon.Add(-ago),
	}
}

func idsOf(p Page) []int64 {
	out := make([]int64, 0, len(p.Runs))
	for _, r := range p.Runs {
		out = append(out, r.ID)
	}
	return out
}

func TestAPageBeginsWithWhatStillGoesAndCountsTheRest(t *testing.T) {
	t.Parallel()
	lists := []List{
		{Runs: []model.RunSummary{
			runAt("acme/api", 5, time.Minute, model.StatusCompleted, model.ConclusionSuccess),
			runAt("acme/api", 4, 3*time.Hour, model.StatusInProgress, ""),
			runAt("acme/api", 1, 30*time.Hour, model.StatusCompleted, model.ConclusionFailure),
		}},
		{Runs: []model.RunSummary{
			runAt("acme/web", 7, 2*time.Minute, model.StatusCompleted, model.ConclusionTimedOut),
			runAt("acme/web", 6, 5*time.Minute, model.StatusQueued, ""),
			runAt("acme/web", 2, 4*time.Hour, model.StatusCompleted, model.ConclusionCancelled),
		}},
		{},
	}
	day := Ask{Since: noon.Add(-24 * time.Hour)}
	p := PageOf(lists, day, 100)
	if got := idsOf(p); !slices.Equal(got, []int64{6, 4, 5, 7, 2}) {
		t.Fatalf("order %v", got)
	}
	if p.Total != 5 || p.Found != 5 || p.InRange != 5 || p.Running != 2 || p.Failed != 1 || p.Passed != 1 || p.Repos != 3 || !p.Newest.Equal(noon.Add(-time.Minute)) {
		t.Fatalf("%+v", p)
	}
	if few := PageOf(lists, day, 3); !slices.Equal(idsOf(few), []int64{6, 4, 5}) || few.Total != 5 {
		t.Fatalf("three of %d: %v", few.Total, idsOf(few))
	}
	failed := day
	failed.Status = Failed
	if p := PageOf(lists, failed, 100); !slices.Equal(idsOf(p), []int64{7}) || p.Total != 1 || p.Found != 5 || p.Running != 2 {
		t.Fatalf("failed only: %+v", p)
	}
	if p := PageOf(nil, day, 100); p.Runs == nil || p.Newest != nil {
		t.Fatalf("an empty answer is a list without a time: %+v", p)
	}
}

func TestTheNewestAreFoundAmongManyInAnyOrder(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(1, 2))
	var lists []List
	var all []model.RunSummary
	for repo := range 300 {
		var l List
		for range 1 + rng.IntN(40) {
			id := int64(len(all) + 1)
			r := runAt(fmt.Sprintf("acme/r%d", repo), id, time.Duration(rng.IntN(90*24*60))*time.Minute, model.StatusCompleted, model.ConclusionSuccess)
			if rng.IntN(50) == 0 {
				r.Status, r.Conclusion = model.StatusInProgress, ""
			}
			l.Runs, all = append(l.Runs, r), append(all, r)
		}
		lists = append(lists, l)
	}
	slices.SortStableFunc(all, func(a, b model.RunSummary) int {
		if x, y := a.Status == model.StatusCompleted, b.Status == model.StatusCompleted; x != y {
			if y {
				return -1
			}
			return 1
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	for _, most := range []int{1, 7, 100, 1000, len(all) + 1} {
		p := PageOf(lists, Ask{}, most)
		if p.Total != len(all) || !slices.EqualFunc(p.Runs, all[:min(most, len(all))], func(a, b model.RunSummary) bool { return a.RunRef == b.RunRef }) {
			t.Fatalf("%d of %d: not the first of the whole list", most, p.Total)
		}
	}
}

func TestFiltersAndSearchDecideWhatIsCounted(t *testing.T) {
	t.Parallel()
	dependabot := runAt("acme/api", 1810799403, time.Hour, model.StatusCompleted, model.ConclusionFailure)
	dependabot.Workflow, dependabot.Title = "npm_and_yarn in /web for vite - Update #1810799403", ""
	pull := runAt("acme/api", 2, 2*time.Hour, model.StatusCompleted, model.ConclusionSuccess)
	pull.Branch, pull.Event, pull.RefClass, pull.Actor, pull.Title = "feat/cart", "pull_request", "", "bob", "Empty the Cart"
	plain := runAt("acme/api", 3, 3*time.Hour, model.StatusCompleted, model.ConclusionSuccess)
	plain.Title = "CI"
	lists := []List{{Runs: []model.RunSummary{dependabot, pull, plain}}}
	for name, c := range map[string]struct {
		ask  Ask
		want []int64
	}{
		"workflow of the updates":  {Ask{Workflows: []string{"Dependabot"}}, []int64{1810799403}},
		"one of two workflows":     {Ask{Workflows: []string{"CI", "Release"}}, []int64{2, 3}},
		"branch":                   {Ask{Branches: []string{"feat/cart"}}, []int64{2}},
		"event and actor":          {Ask{Events: []string{"pull_request"}, Actors: []string{"bob"}}, []int64{2}},
		"event of another actor":   {Ask{Events: []string{"pull_request"}, Actors: []string{"ana"}}, nil},
		"ref without a stamp":      {Ask{Refs: []string{model.RefPR}}, []int64{2}},
		"words in any case":        {Ask{Search: " empty the CART "}, []int64{2}},
		"what an update is called": {Ask{Search: "npm in /web for vite"}, []int64{1810799403}},
		"a workflow with number":   {Ask{Search: "ci #3"}, []int64{3}},
		"a number":                 {Ask{Search: "#2"}, []int64{2}},
		"an id":                    {Ask{Search: "1810799403"}, []int64{1810799403}},
		"nothing":                  {Ask{Search: "no such run"}, nil},
	} {
		if got := idsOf(PageOf(lists, c.ask, 100)); !slices.Equal(got, c.want) && len(got)+len(c.want) > 0 {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestARepositoryWithMoreRunsThanAreHeldIsCounted(t *testing.T) {
	t.Parallel()
	runs := []model.RunSummary{
		runAt("acme/api", 2, time.Hour, model.StatusCompleted, model.ConclusionSuccess),
		runAt("acme/api", 1, 30*time.Hour, model.StatusCompleted, model.ConclusionSuccess),
	}
	lists := []List{{Runs: runs, Full: true}, {Runs: runs}, {Full: true, Runs: runs[:1]}}
	for since, want := range map[time.Duration]int{24 * time.Hour: 1, 48 * time.Hour: 2} {
		if got := PageOf(lists, Ask{Since: noon.Add(-since)}, 100).Cut; got != want {
			t.Errorf("range of %v: %d repositories are cut, want %d", since, got, want)
		}
	}
	if got := PageOf(lists, Ask{}, 100); got.Cut != 2 || got.Kept != 2 {
		t.Errorf("all time: %d repositories are cut at %d runs, want 2 at 2", got.Cut, got.Kept)
	}
}

func TestOptionsAreWhatTheRunsHave(t *testing.T) {
	t.Parallel()
	var l List
	for i, branch := range []string{"main", "main", "main", "b", "b", "a", "", "Fix/cart"} {
		r := runAt("acme/api", int64(i+1), time.Hour, model.StatusCompleted, model.ConclusionSuccess)
		r.Branch = branch
		l.Runs = append(l.Runs, r)
	}
	for name, c := range map[string]struct {
		search string
		most   int
		want   Options
	}{
		"all":             {"", 10, Options{Options: []string{"Fix/cart", "a", "b", "main"}, Total: 4}},
		"the most used":   {"", 2, Options{Options: []string{"b", "main"}, Total: 4}},
		"in any case":     {"FIX", 10, Options{Options: []string{"Fix/cart"}, Total: 1}},
		"nothing like it": {"zzz", 10, Options{Options: []string{}, Total: 0}},
	} {
		got := FiltersOf([]List{l}, c.search, c.most).Branch
		if got.Total != c.want.Total || !slices.Equal(got.Options, c.want.Options) || got.Options == nil {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	l.Runs[0].Workflow, l.Runs[1].Event, l.Runs[2].Actor = "npm_and_yarn in / for vite - Update #1", "schedule", ""
	if got, want := FiltersOf([]List{l}, "", 10), [][]string{{"CI", "Dependabot"}, {"push", "schedule"}, {"ana"}}; !slices.Equal(got.Workflow.Options, want[0]) ||
		!slices.Equal(got.Event.Options, want[1]) || !slices.Equal(got.Actor.Options, want[2]) {
		t.Errorf("%+v, want %v", got, want)
	}
}

type webCases struct {
	Newest time.Time            `json:"newest"`
	Lists  [][]model.RunSummary `json:"lists"`
	Asks   []struct {
		Name string `json:"name"`
		Vars struct {
			Workflow, Branch, Event, Actor, Ref []string
		} `json:"vars"`
		Status string `json:"status"`
		Search string `json:"search"`
		Limit  int    `json:"limit"`
		Want   struct {
			IDs     []int64 `json:"ids"`
			Total   int     `json:"total"`
			Found   int     `json:"found"`
			InRange int     `json:"in_range"`
			Running int     `json:"running"`
			Failed  int     `json:"failed"`
			Passed  int     `json:"passed"`
		} `json:"want"`
	} `json:"asks"`
	Filters map[string][]string `json:"filters"`
}

func TestTheWebCountsTheSampleDataTheSameWay(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../../../web/src/features/fleet/runsPage.cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases webCases
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	lists := make([]List, len(cases.Lists))
	for i, runs := range cases.Lists {
		lists[i].Runs = runs
	}
	sorted := func(names []string) []string { return slices.Sorted(slices.Values(names)) }
	for _, c := range cases.Asks {
		ask := Ask{Workflows: sorted(c.Vars.Workflow), Branches: sorted(c.Vars.Branch), Events: sorted(c.Vars.Event), Actors: sorted(c.Vars.Actor), Refs: sorted(c.Vars.Ref), Search: c.Search}
		if c.Status != "all" {
			ask.Status = c.Status
		}
		p := PageOf(lists, ask, c.Limit)
		if !slices.Equal(idsOf(p), c.Want.IDs) || p.Total != c.Want.Total || p.Found != c.Want.Found || p.InRange != c.Want.InRange ||
			p.Running != c.Want.Running || p.Failed != c.Want.Failed || p.Passed != c.Want.Passed || p.Repos != 2 || !p.Newest.Equal(cases.Newest) {
			t.Errorf("%s: runs %v and %+v, want %+v", c.Name, idsOf(p), p, c.Want)
		}
	}
	got := FiltersOf(lists, "", 100)
	for key, o := range map[string]Options{"workflow": got.Workflow, "branch": got.Branch, "event": got.Event, "actor": got.Actor} {
		if !slices.Equal(o.Options, cases.Filters[key]) || o.Total != len(cases.Filters[key]) {
			t.Errorf("%s: %+v, want %v", key, o, cases.Filters[key])
		}
	}
}
