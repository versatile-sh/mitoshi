package uicover

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/a11y"
	"github.com/versatile-sh/mitoshi/internal/model"
)

const (
	voucher = `{"role":"textbox","name":"Voucher","box":[10,130,200,40],"count":1}`
	apply   = `{"role":"button","name":"Apply","box":[220,130,60,40],"count":1,"used":true}`
)

func reportOf(t *testing.T, checks []a11y.Check, lines ...string) model.UIReport {
	t.Helper()
	b := NewBuilder()
	if err := b.Read(strings.NewReader(strings.Join(lines, "\n"))); err != nil {
		t.Fatal(err)
	}
	return Report([]*Artifact{{Name: "ui", Coverage: b.Part(), Checks: checks, Notes: b.Notes}})
}

func brokenButton(view string, names ...string) a11y.Check {
	c := a11y.Check{Tool: "axe", View: view}
	for _, n := range names {
		c.Found = append(c.Found, a11y.Finding{Rule: "color-contrast", Severity: model.A11ySerious, Nodes: []a11y.Node{{Role: "button", Name: n}}})
	}
	return c
}

func runOf(id int64) model.Run {
	return model.Run{RunRef: model.RunRef{Provider: "github", Repo: "acme/shop", ID: id, Attempt: 1}, Number: int(id), Workflow: "E2E", Status: model.StatusCompleted, CreatedAt: time.Unix(id, 0)}
}

func rowNamed(t *testing.T, rows []model.UIControlRow, name string) model.UIControlRow {
	t.Helper()
	i := slices.IndexFunc(rows, func(r model.UIControlRow) bool { return r.Name == name })
	if i < 0 {
		t.Fatalf("no control %s in %+v", name, rows)
	}
	return rows[i]
}

func TestCoverageTellsWhatARunAddsAndLoses(t *testing.T) {
	t.Parallel()
	before := Base{Run: runOf(1), Report: reportOf(t, nil, lineOf("/cart", "pays", home, pay, field), lineOf("/", "pays", home))}
	here := reportOf(t, nil, lineOf("/cart", "opens", home, pay0, field, voucher, apply), lineOf("/", "opens", home), lineOf("/help", "opens", home))
	got := Coverage(runOf(2), here, before, false)
	if got.Change == nil || *got.Change != (model.UIChange{New: 2, Untested: 1, Lost: 1}) {
		t.Fatalf("change = %+v", got.Change)
	}
	if *got.Total != (model.UICount{Controls: 5, Used: 1}) || *got.Base.Total != (model.UICount{Controls: 3, Used: 1}) || got.Shared != (model.UICount{Controls: 1}) {
		t.Errorf("total %+v, base %+v, shared %+v", got.Total, got.Base.Total, got.Shared)
	}
	for name, want := range map[string]struct {
		state string
		lost  bool
		tests int
	}{"Voucher": {model.UINew, false, 0}, "Apply": {model.UINew, false, 1}, "Pay": {model.UIKnown, true, 0}, "Card number": {model.UIKnown, false, 0}, "Home": {model.UIKnown, false, 0}} {
		if row := rowNamed(t, got.Controls, name); row.State != want.state || row.Lost != want.lost || row.Tests != want.tests {
			t.Errorf("%s = %+v, want %+v", name, row, want)
		}
	}
	if got.Controls[0].Name != "Voucher" || got.Controls[1].Name != "Pay" {
		t.Errorf("the list starts with %s and %s: what is new and untested comes first, then what lost its test", got.Controls[0].Name, got.Controls[1].Name)
	}
	states := map[string]string{}
	for _, v := range got.Views {
		states[v.View] = v.State
	}
	if states["/help"] != model.UINew || states["/cart"] != model.UIKnown {
		t.Errorf("views %v", states)
	}
	if len(got.Gaps) != 0 || got.Base.Partial {
		t.Errorf("gaps %v, partial base %v", got.Gaps, got.Base.Partial)
	}
}

func TestCoverageOfAControlThatBecameShared(t *testing.T) {
	t.Parallel()
	used := strings.Replace(home, `"count":1`, `"count":1,"used":true`, 1)
	before := Base{Run: runOf(1), Report: reportOf(t, nil, lineOf("/cart", "x", used))}
	got := Coverage(runOf(2), reportOf(t, nil, lineOf("/cart", "x", home), lineOf("/", "x", home)), before, false)
	if row := got.Controls[0]; row.State != model.UIKnown || !row.Lost || row.View != "" || row.Views != 2 || row.On != "/" {
		t.Errorf("a link that stands on one more view now = %+v", row)
	}
}

func TestCoverageWithoutABaseCallsNothingNew(t *testing.T) {
	t.Parallel()
	here := reportOf(t, nil, lineOf("/cart", "x", pay, field))
	got := Coverage(runOf(2), here, Base{Why: model.E2ENoBaseReport}, false)
	if got.Change != nil || got.Base != nil || got.NoBase != model.E2ENoBaseReport || got.Controls[0].State != "" || got.Views[0].New != nil {
		t.Errorf("answer = %+v", got)
	}
	none := Coverage(runOf(2), model.UIReport{}, Base{}, false)
	if none.Total != nil || none.Controls == nil || none.Views == nil || none.Notes == nil || none.Sources == nil {
		t.Errorf("a run without files = %+v", none)
	}
}

func TestGapsNameWhatMayBeMissing(t *testing.T) {
	t.Parallel()
	r := reportOf(t, nil, strings.Replace(lineOf("/", "x", home), `"view"`, `"shard":[1,2],"view"`, 1))
	r.Notes = []model.CoverageNote{{Reason: model.SkipExpired}, {Reason: model.SkipExpired}}
	r.Failed = 2
	run := runOf(1)
	run.Status = model.StatusInProgress
	want := []string{model.UIGapRunning, model.SkipMissingShard, model.SkipExpired, model.UIGapFailed}
	if got := Gaps(run, r); !slices.Equal(got, want) || !Partial(r) {
		t.Errorf("gaps %v, want %v", got, want)
	}
	if whole := reportOf(t, nil, lineOf("/", "x", home)); Partial(whole) || len(Gaps(runOf(1), whole)) != 0 {
		t.Error("a whole report has gaps")
	}
}

func TestAccessTellsNewKnownAndFixed(t *testing.T) {
	t.Parallel()
	review := brokenButton("/cart", "Apply")
	review.Found[0].Review = true
	before := Base{Run: runOf(1), Report: reportOf(t, []a11y.Check{brokenButton("/cart", "Pay", "Back")})}
	got := Access(runOf(2), reportOf(t, []a11y.Check{brokenButton("/cart", "Pay", "Voucher"), brokenButton("/new", "Go"), review}), before, false)
	if got.Change == nil || *got.Change != (model.A11yChange{New: 1, Known: 1, Unknown: 1, Fixed: 1}) {
		t.Fatalf("change = %+v", got.Change)
	}
	if got.Total[model.A11ySerious] != 3 || got.Review != 1 || *got.Base.Problems != 2 || got.Problems[0].Name != "Voucher" || !got.Problems[3].Review {
		t.Errorf("total %v, review %d, base %d, problems %+v", got.Total, got.Review, *got.Base.Problems, got.Problems)
	}
	if len(got.Fixed) != 1 || got.Fixed[0].Name != "Back" || got.Rules[0].Problems != 3 || got.Rules[0].Views != 2 {
		t.Errorf("fixed %+v, rules %+v", got.Fixed, got.Rules)
	}
	none := Access(runOf(2), model.UIReport{}, Base{}, false)
	if none.Total != nil || none.Problems == nil || none.Rules == nil {
		t.Errorf("a run that checked nothing = %+v", none)
	}
}

func TestAProblemOnManyViewsCountsOnce(t *testing.T) {
	t.Parallel()
	before := Base{Run: runOf(1), Report: reportOf(t, []a11y.Check{brokenButton("/cart", "Search"), brokenButton("/", "Search"), brokenButton("/help")})}
	got := Access(runOf(2), reportOf(t, []a11y.Check{brokenButton("/cart", "Search", "Menu"), brokenButton("/", "Menu"), brokenButton("/help", "Search", "Menu"), brokenButton("/new", "Menu")}), before, false)
	if got.Total[model.A11ySerious] != 2 || *got.Change != (model.A11yChange{New: 2, Fixed: 1}) || got.Rules[0].Problems != 2 || got.Rules[0].Views != 4 {
		t.Fatalf("total %v, change %+v, rule %+v", got.Total, got.Change, got.Rules[0])
	}
	search := got.Problems[slices.IndexFunc(got.Problems, func(p model.A11yProblemRow) bool { return p.Name == "Search" })]
	if want := []model.A11yPlace{{View: "/cart", State: model.UIKnown}, {View: "/help", State: model.UINew}}; !slices.Equal(search.Places, want) || search.State != model.UINew {
		t.Errorf("Search = %+v, want %+v", search, want)
	}
	if len(got.Fixed[0].Places) != 1 || got.Fixed[0].Places[0].View != "/" {
		t.Errorf("fixed = %+v", got.Fixed)
	}
	if row := Record(runOf(2), "", reportOf(t, []a11y.Check{brokenButton("/", "Menu"), brokenButton("/a", "Menu")})).Summary; row.Problems[model.A11ySerious] != 1 || row.Checked != 2 {
		t.Errorf("summary = %+v", row)
	}
}

func TestViewShowsASharedControlWhereItStandsThere(t *testing.T) {
	t.Parallel()
	short := strings.Replace(help, "[0,1900,60,20]", "[0,700,60,20]", 1)
	hidden := strings.Replace(help, `"box":[0,1900,60,20],`, "", 1)
	here := reportOf(t, nil, lineOf("/", "a", help), lineOf("/short", "a", short), lineOf("/hidden", "a", hidden))
	if c := here.Coverage; len(c.Shared) != 1 || len(c.Shared[0].Places) != 0 {
		t.Fatalf("shared = %+v, want one control without a place of its own", c.Shared)
	}
	for view, want := range map[string][]model.UIPlace{
		"/":       {{Box: model.UIBox{0, 1900, 60, 20}, Look: true}},
		"/short":  {{Box: model.UIBox{0, 700, 60, 20}, Look: true}},
		"/hidden": {},
	} {
		got, _ := View(here, Base{Why: model.E2ENoBaseRun}, Base{Why: model.E2ENoBaseRun}, view)
		if len(got.Controls) != 1 || !got.Controls[0].Shared || !slices.Equal(got.Controls[0].Places, want) {
			t.Errorf("%s has %+v, want it at %+v", view, got.Controls, want)
		}
	}
}

func TestViewShowsWhatStandsWhere(t *testing.T) {
	t.Parallel()
	phone := strings.Replace(lineOf("/cart", "pays on a phone", strings.Replace(pay, "[10.4,20.6,100,40]", "[5,600,380,48]", 1)), "[1280,720]", "[390,844]", 1)
	here := reportOf(t, []a11y.Check{brokenButton("/cart", "Pay")}, lineOf("/cart", "pays", home, pay, field), phone, lineOf("/", "pays", home))
	got, ok := View(here, Base{Why: model.E2ENoBaseRun}, Base{Why: model.E2ENoBaseRun}, "/cart")
	if !ok || len(got.Screens) != 2 || len(got.Controls) != 3 || len(got.Tests) != 2 || len(got.Opened) != 2 || !got.Checked {
		t.Fatalf("map = %+v", got)
	}
	button := got.Controls[slices.IndexFunc(got.Controls, func(c model.UIMapControl) bool { return c.Name == "Pay" })]
	if len(button.Places) != 2 || len(button.UsedBy) != 2 || !slices.Equal(button.Problems, []int{0}) || got.Problems[0].Rule != "color-contrast" {
		t.Errorf("Pay = %+v", button)
	}
	link := got.Controls[slices.IndexFunc(got.Controls, func(c model.UIMapControl) bool { return c.Name == "Home" })]
	if !link.Shared || len(link.UsedBy) != 0 {
		t.Errorf("Home = %+v", link)
	}
	for _, s := range got.Screens {
		if s.Viewport == (model.UISize{}) || s.Page[1] == 0 {
			t.Errorf("screen = %+v", s)
		}
	}
	if _, ok := View(here, Base{}, Base{}, "/nowhere"); ok {
		t.Error("a view that nobody opened has a map")
	}
	if _, ok := View(model.UIReport{}, Base{}, Base{}, "/cart"); ok {
		t.Error("a run without files has a map")
	}
}

func TestPullPutsBothPartsTogether(t *testing.T) {
	t.Parallel()
	before := Base{Run: runOf(1), Report: reportOf(t, []a11y.Check{brokenButton("/cart", "Pay")}, lineOf("/cart", "x", pay))}
	r := reportOf(t, []a11y.Check{brokenButton("/cart", "Pay", "Apply")}, lineOf("/cart", "x", pay, voucher))
	run := runOf(2)
	got := Pull(run, Coverage(run, r, before, true), Access(run, r, before, true))
	if got.Change.Untested != 1 || got.Access.New != 1 || *got.Problems != 2 || got.Base.RunID != 1 || got.Workflow != "E2E" {
		t.Errorf("pull = %+v", got)
	}
	only := reportOf(t, []a11y.Check{brokenButton("/cart", "Pay")})
	if got := Pull(run, Coverage(run, only, Base{}, true), Access(run, only, before, true)); got.Total != nil || got.Base == nil || got.Access == nil {
		t.Errorf("a run with accessibility results alone = %+v", got)
	}
}

func TestRecordKeepsTheRowOfTheLists(t *testing.T) {
	t.Parallel()
	r := reportOf(t, []a11y.Check{brokenButton("/cart", "Pay")}, lineOf("/cart", "x", pay, field, voucher), lineOf("/", "x", home, help))
	got := Record(runOf(3), model.RefDefault, r).Summary
	if got.RunID != 3 || got.RefClass != model.RefDefault || *got.Total != (model.UICount{Controls: 5, Used: 1}) || got.Unopened != 1 || got.Checked != 1 {
		t.Errorf("summary = %+v", got)
	}
	if got.Views[0].View != "/" && got.Views[0].View != "/cart" || got.Views[0].Controls-got.Views[0].Used < got.Views[1].Controls-got.Views[1].Used {
		t.Errorf("views = %+v", got.Views)
	}
	if got.Problems[model.A11ySerious] != 1 || got.Rules[0].ID != "color-contrast" {
		t.Errorf("problems %v, rules %+v", got.Problems, got.Rules)
	}
}

func summaryOf(repo string, id int64, day int, used, controls int, partial bool, problems int) model.UIRunSummary {
	s := model.UIRunSummary{
		Repo: repo, RunID: id, RunAttempt: 1, RunNumber: int(100 + id), Workflow: "E2E", At: time.Date(2026, 12, day, 10, 0, int(id), 0, time.UTC), Partial: partial,
		Total: &model.UICount{Controls: controls, Used: used}, Views: []model.UIViewCount{{View: "/a", UICount: model.UICount{Controls: controls, Used: used}}, {View: "/empty"}},
		Rules: []model.A11yRuleCount{},
	}
	if problems >= 0 {
		s.Problems = map[string]int{model.A11ySerious: problems}
		if problems > 0 {
			s.Rules = append(s.Rules, model.A11yRuleCount{ID: "color-contrast", Tool: "axe", Severity: model.A11ySerious, Problems: problems, Views: 1})
		}
	}
	return s
}

func TestFleetTellsTheNewestStateAndWhatComesBack(t *testing.T) {
	t.Parallel()
	shops := []model.UIRunSummary{
		summaryOf("acme/shop", 5, 20, 1, 10, true, -1),
		summaryOf("acme/shop", 4, 20, 6, 10, false, 0),
		summaryOf("acme/shop", 3, 19, 5, 10, false, 2),
		summaryOf("acme/shop", 2, 19, 4, 10, false, 3),
	}
	blog := summaryOf("acme/blog", 1, 18, 0, 4, false, -1)
	got := Together([]model.UIFleet{Fleet(shops), Fleet([]model.UIRunSummary{blog})}, model.UIFleetNote{Repos: 2})
	if all := Fleet(append(shops, blog)); !reflect.DeepEqual(got.Repos, all.Repos) || !reflect.DeepEqual(got.Trend, all.Trend) || !reflect.DeepEqual(got.Views, all.Views) || !reflect.DeepEqual(got.Rules, all.Rules) {
		t.Errorf("repositories read one by one = %+v, together %+v", got, all)
	}
	if got.Coverage != (model.UIFleetNote{Repos: 2, Runs: 5, Partial: 1, Views: 2, Untouched: 1, Rules: 1}) {
		t.Errorf("coverage = %+v", got.Coverage)
	}
	shop := got.Repos[1]
	if shop.Repo != "acme/shop" || shop.Runs != 4 || shop.Latest.RunID != 4 || shop.First.Used != 4 {
		t.Errorf("shop = %+v, latest %+v, first %+v: a partial run must not stand for the repository", shop, shop.Latest, shop.First)
	}
	var days []string
	for _, p := range got.Trend {
		days = append(days, p.Day+" "+p.Repo)
	}
	if want := []string{"2026-12-18 acme/blog", "2026-12-19 acme/shop", "2026-12-20 acme/shop"}; !slices.Equal(days, want) || *got.Trend[2].Share != 0.6 || *got.Trend[1].Problems != 2 || got.Trend[0].Problems != nil {
		t.Errorf("trend = %v %+v", days, got.Trend)
	}
	if len(got.Views) != 2 || got.Views[0].Repo != "acme/blog" || got.Views[1].RunID != 4 || got.Views[1].RunNumber != 104 || !got.Views[1].At.Equal(shops[1].At) {
		t.Errorf("views = %+v: the least used comes first and an empty one does not count", got.Views)
	}
	if len(got.Rules) != 1 || got.Rules[0].Runs != 2 || got.Rules[0].Checked != 3 || got.Rules[0].Problems != 0 || got.Rules[0].RunID != 3 || got.Rules[0].RunNumber != 103 || !got.Rules[0].At.Equal(shops[2].At) {
		t.Errorf("rules = %+v: found in 2 of 3 checked runs and gone in the newest", got.Rules)
	}
	if none := Together(nil, model.UIFleetNote{}); none.Repos == nil || none.Trend == nil || none.Views == nil || none.Rules == nil {
		t.Errorf("an empty fleet = %+v", none)
	}
}
