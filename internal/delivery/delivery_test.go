package delivery

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
)

var t0 = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

func at(hours float64) time.Time { return t0.Add(time.Duration(hours * float64(time.Hour))) }

func deployment(id int64, sha string, hour float64, states ...string) model.Deployment {
	d := model.Deployment{ID: id, Environment: "production", SHA: sha, CreatedAt: at(hour)}
	for i, s := range states {
		d.States = append(d.States, model.DeployState{State: s, At: at(hour).Add(time.Duration(i+1) * 6 * time.Minute)})
	}
	return d
}

func pull(number int, title, sha string, first, merged float64) model.MergedPull {
	start := at(first)
	return model.MergedPull{Number: number, Title: title, Base: "main", MergeSHA: sha, CreatedAt: at(first + 1), MergedAt: at(merged), FirstCommitAt: &start}
}

func facts() model.DeliveryFacts {
	return model.DeliveryFacts{
		DefaultBranch: "main",
		Deployments: []model.Deployment{
			deployment(1, "a", 10, "in_progress", "success", "inactive"),
			deployment(2, "b", 20, "in_progress", "failure"),
			deployment(3, "c", 24, "success", "inactive"),
			deployment(4, "d", 40, "success", "inactive"),
			deployment(5, "c", 42, "success"),
			deployment(6, "e", 44, "queued"),
			{ID: 7, Environment: "preview", SHA: "z", CreatedAt: at(30), States: []model.DeployState{{State: "SUCCESS", At: at(30)}}},
		},
		Pulls: []model.MergedPull{pull(11, "one", "a", 2, 9), pull(12, "two", "b", 4, 19), pull(13, "three", "d", 30, 39), pull(14, "later", "f", 45, 50)},
	}
}

func measured(f model.DeliveryFacts, d Definition) Report {
	return Build(Input{Repo: "o/r", Facts: f, Definition: d, Since: t0, Until: at(72)})
}

func outcomes(r Report) string {
	var out []string
	for _, d := range slices.Backward(r.Deploys) {
		out = append(out, d.ID+"="+d.Outcome)
	}
	return strings.Join(out, " ")
}

func TestDeploymentsGiveTheFourFigures(t *testing.T) {
	t.Parallel()
	r := measured(facts(), Definition{})
	if r.Definition != (Definition{Kind: ByEnvironment, Name: "production", Auto: true}) || r.Reason != "" || r.Merged != 4 {
		t.Fatalf("report = %+v", r)
	}
	if got := outcomes(r); got != "1=success 2=failed 3=success 4=rolled_back 5=success" {
		t.Fatalf("deploys = %s", got)
	}
	f := r.Now
	if f.Deploys != 4 || *f.PerDay != 1.33 || f.Finished != 5 || f.Failures != 2 || *f.FailurePct != 40 || f.Restores != 2 || f.Unrestored != 0 {
		t.Errorf("figures = %+v", f)
	}
	if want := (14040 + 7200) / 2.0; *f.RestoreP50S != want {
		t.Errorf("restore = %v, want %v", *f.RestoreP50S, want)
	}
	if f.Changes != 3 || len(r.Changes) != 3 || r.Changes[0].Number != 13 || r.Changes[1].Number != 12 || r.Changes[1].Deploy != "3" {
		t.Errorf("changes = %+v", r.Changes)
	}
	if lead := r.Changes[2]; lead.LeadS != 8.2*3600 || lead.MergeS != 7*3600 {
		t.Errorf("lead = %+v", lead)
	}
	good, bad := 0, 0
	for _, s := range r.Slots {
		good, bad = good+s.Good, bad+s.Bad
	}
	if good != 3 || bad != 2 || r.SlotS != 86400 {
		t.Errorf("slots = %+v", r.Slots)
	}
}

func TestARevertedChangeFailsTheDeployThatCarriedIt(t *testing.T) {
	t.Parallel()
	f := facts()
	f.Pulls = append(f.Pulls, pull(15, `Revert "one"`, "g", 12, 13), pull(16, `Revert "nobody knows (#99)"`, "h", 12, 13))
	if got := outcomes(measured(f, Definition{})); !strings.HasPrefix(got, "1=reverted 2=failed") {
		t.Errorf("deploys = %s", got)
	}
}

func TestDeployingTheSameVersionAgainIsNotARollback(t *testing.T) {
	t.Parallel()
	f := model.DeliveryFacts{Deployments: []model.Deployment{
		deployment(1, "a", 1, "success"), deployment(2, "a", 2, "success"), deployment(3, "b", 3, "success"), deployment(4, "a", 4, "success"), deployment(5, "b", 5, "success"),
	}}
	if got := outcomes(measured(f, Definition{})); got != "1=success 2=success 3=rolled_back 4=success 5=success" {
		t.Errorf("deploys = %s", got)
	}
}

func TestAFailureThatWasNeverRestoredHasNoTime(t *testing.T) {
	t.Parallel()
	f := model.DeliveryFacts{Deployments: []model.Deployment{deployment(1, "a", 1, "success"), deployment(2, "b", 3, "error")}}
	r := measured(f, Definition{})
	if r.Now.Unrestored != 1 || r.Now.RestoreP50S != nil || r.Deploys[0].RestoreS != nil || r.Now.LeadP50S != nil {
		t.Errorf("figures = %+v", r.Now)
	}
}

func run(id int64, workflow, event, branch, sha string, hour float64, c model.Conclusion) model.Run {
	end := at(hour + 0.5)
	return model.Run{RunRef: model.RunRef{Repo: "o/r", ID: id, Attempt: 1}, Workflow: workflow, Event: event, Branch: branch, SHA: sha, Status: model.StatusCompleted, Conclusion: c, CreatedAt: at(hour), CompletedAt: &end}
}

func TestAVersionTagIsNotOfferedAsABranch(t *testing.T) {
	t.Parallel()
	runs := model.RunHistory{Runs: []model.Run{
		run(5, "docker in /deploy - Update #1802087609", "dynamic", "main", "e", 31, model.ConclusionSuccess),
		run(4, "Release", "push", "v1.24.0", "d", 30, model.ConclusionSuccess),
		run(3, "Release", "push", "2.0.0-rc.1", "c", 20, model.ConclusionSuccess),
		run(2, "Release", "push", "release/2.0", "b", 15, model.ConclusionSuccess),
		run(1, "Release", "push", "v2", "a", 10, model.ConclusionSuccess),
	}}
	var got []string
	for _, o := range Build(Input{Repo: "o/r", Runs: runs, Since: t0, Until: at(72)}).Options {
		got = append(got, o.Kind+":"+o.Name)
	}
	if want := "workflow:Release branch:release/2.0 branch:v2"; strings.Join(got, " ") != want {
		t.Errorf("options = %q, want %q", got, want)
	}
}

func TestAWorkflowOrABranchCanBeTheDeploy(t *testing.T) {
	t.Parallel()
	runs := model.RunHistory{Runs: []model.Run{
		run(9, "Deploy", "push", "main", "c", 30, model.ConclusionSuccess),
		run(8, "Deploy", "push", "main", "b", 20, model.ConclusionFailure),
		run(7, "CI", "push", "main", "b", 20, model.ConclusionSuccess),
		run(6, "Deploy", "push", "main", "a", 10, model.ConclusionCancelled),
		run(5, "Deploy", "pull_request", "fix", "x", 9, model.ConclusionSuccess),
	}}
	in := Input{Repo: "o/r", Runs: runs, Since: t0, Until: at(72)}
	if r := Build(in); r.Reason != NoDefinition || r.Now.PerDay != nil || len(r.Options) != 3 || r.Options[0].Name != "Deploy" || !r.Options[0].Likely {
		t.Errorf("nobody named the deploy: %+v", r)
	}
	in.Definition, _ = ParseDefinition("workflow:deploy")
	if r := Build(in); r.Now.Deploys != 1 || r.Now.Failures != 1 || r.Now.LeadP50S != nil || r.Deploys[0].Run == nil || r.Deploys[0].Run.ID != 9 {
		t.Errorf("workflow = %+v", r.Now)
	}
	in.Definition, _ = ParseDefinition("branch:main")
	if r := Build(in); r.Now.Finished != 2 || r.Now.Failures != 1 || r.Deploys[1].Run.ID != 8 {
		t.Errorf("branch = %+v %+v", r.Now, r.Deploys)
	}
	in.Definition, _ = ParseDefinition("workflow:Nightly")
	if r := Build(in); r.Reason != NoDeploys || r.Now.PerDay != nil || r.Now.FailurePct != nil {
		t.Errorf("no deploy is not a rate of zero: %+v", r)
	}
}

func TestThePeriodBeforeIsComparedOnlyWhenItWasReadWhole(t *testing.T) {
	t.Parallel()
	f := facts()
	if r := measured(f, Definition{}); r.Before == nil || r.Before.Finished != 0 || r.PartialBefore != nil {
		t.Errorf("before = %+v", r.Before)
	}
	f.DeploymentsFrom = t0.Add(-24 * time.Hour)
	if r := measured(f, Definition{}); r.Before != nil || r.PartialBefore != nil {
		t.Errorf("before = %+v", r.Before)
	}
	f.PullsFrom = at(5)
	if r := measured(f, Definition{}); r.PartialBefore == nil || !r.PartialBefore.Equal(at(5)) {
		t.Errorf("partial = %v", r.PartialBefore)
	}
}

func TestADefinitionIsReadStrictly(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"", "workflow", "workflow:", "tag:v1", "branch:" + strings.Repeat("x", 201), ":x"} {
		if d, ok := ParseDefinition(bad); ok {
			t.Errorf("%q = %+v", bad, d)
		}
	}
	d, ok := ParseDefinition("environment:eu: production")
	if !ok || d.Name != "eu: production" || d.String() != "environment:eu: production" || (Definition{}).String() != "" {
		t.Errorf("definition = %+v", d)
	}
}

func TestSeveralRepositoriesAreMeasuredAsOne(t *testing.T) {
	t.Parallel()
	one := measured(facts(), Definition{})
	none := measured(model.DeliveryFacts{}, Definition{})
	now, before, slotS, sum := Total([]Report{one, none, one}, t0, at(72))
	if now.Deploys != 2*one.Now.Deploys || now.Changes != 2*one.Now.Changes || *now.LeadP50S != *one.Now.LeadP50S || *now.FailurePct != *one.Now.FailurePct {
		t.Errorf("total = %+v, one = %+v", now, one.Now)
	}
	if before == nil || slotS != one.SlotS || len(sum) != len(one.Slots) {
		t.Errorf("before = %+v, %d slots", before, len(sum))
	}
	if now, _, _, _ := Total(nil, t0, at(72)); now.PerDay != nil {
		t.Errorf("nothing measured = %+v", now)
	}
	if b := one.Brief(); b.Deploys == nil || len(b.Deploys) != 0 || len(one.Deploys) == 0 {
		t.Errorf("brief = %+v", b)
	}
}

func TestTheListsOfSeveralRepositoriesBecomeOne(t *testing.T) {
	t.Parallel()
	one := measured(facts(), Definition{})
	other := Build(Input{Repo: "o/s", Facts: facts(), Definition: Definition{Kind: ByEnvironment, Name: "preview"}, Since: t0, Until: at(72)})
	f := FleetOf([]Report{one, other, {Repo: "o/none", Reason: NoDefinition}}, t0, at(72)).Together()
	if len(f.Deploys) != f.Now.Finished || len(f.Changes) != f.Now.Changes {
		t.Fatalf("lists hold %d deploys and %d changes, the figures were counted from %d and %d", len(f.Deploys), len(f.Changes), f.Now.Finished, f.Now.Changes)
	}
	if !slices.IsSortedFunc(f.Deploys, func(a, b RepoDeploy) int { return b.DoneAt.Compare(a.DoneAt) }) {
		t.Fatalf("deploys are not newest first: %+v", f.Deploys)
	}
	if !slices.ContainsFunc(f.Deploys, func(d RepoDeploy) bool { return d.Repo == "o/s" && d.ID == "7" }) {
		t.Fatalf("the deploy of the other repository is missing: %+v", f.Deploys)
	}
	for _, r := range f.Repositories {
		if len(r.Deploys)+len(r.Changes) != 0 {
			t.Fatalf("%s still carries its lists", r.Repo)
		}
	}
	many := Report{Repo: "o/r", Deploys: make([]Deploy, maxTogether), Changes: make([]Change, maxTogether)}
	if f := (Fleet{Repositories: []Report{many, many}}).Together(); len(f.Deploys) != maxTogether || len(f.Changes) != maxTogether {
		t.Fatalf("an answer lists %d deploys and %d changes, the limit is %d", len(f.Deploys), len(f.Changes), maxTogether)
	}
}
