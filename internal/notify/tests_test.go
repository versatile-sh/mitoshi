package notify_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

const testsPage = "https://mitoshi.example.com/#/tests/results/acme/app"

func broke(n int) []model.E2EBroken {
	since := model.E2EResult{RunID: 5, RunAttempt: 1, SHA: "0a1b2c3d4e5f", At: now.Add(-2 * time.Hour)}
	var out []model.E2EBroken
	for i := range n {
		out = append(out, model.E2EBroken{Framework: "playwright", Since: since, Test: model.E2ETest{
			ID: fmt.Sprintf("%032x", i+1), Spec: "tests/checkout.spec.ts", Project: "chromium", TitlePath: []string{"checkout", fmt.Sprintf("pays <%d> & leaves", i+1)},
		}})
	}
	return out
}

func testsView(run int64, change model.E2EChange) notify.TestsView {
	v := view(run, model.ConclusionFailure)
	change.At = now.Add(time.Duration(run) * time.Minute)
	return notify.TestsView{Run: v.Run, Change: change, Page: testsPage}
}

func shares(flaky ...int) []model.E2EFlakyShare {
	var out []model.E2EFlakyShare
	for _, n := range flaky {
		out = append(out, model.E2EFlakyShare{Flaky: n, Runs: 50})
	}
	return out
}

func working(ids ...int) map[string]bool {
	out := map[string]bool{}
	for _, i := range ids {
		out[fmt.Sprintf("%032x", i)] = true
	}
	return out
}

func TestBrokenTestsAreOneMessageForEverySink(t *testing.T) {
	t.Parallel()
	hook, slack := newRecorder(t), newRecorder(t)
	n, _ := start(t, []notify.Spec{
		{Type: notify.TypeGeneric, URLEnv: "HOOK", On: []string{notify.EventBrokenTest}},
		{Type: notify.TypeSlack, URLEnv: "SLACK", On: []string{"failure", notify.EventBrokenTest}},
	}, map[string]string{"HOOK": hook.srv.URL, "SLACK": slack.srv.URL}, notify.Options{})
	v := testsView(7, model.E2EChange{Broke: broke(12)})
	n.ObserveTests(v)
	n.ObserveTests(v)

	d := hook.next(t)
	var p notify.Payload
	if err := json.Unmarshal(d.body, &p); err != nil {
		t.Fatal(err)
	}
	if d.header.Get(notify.HeaderEvent) != "broken_test" || p.Event != "broken_test" || p.Run.ID != 7 || p.BrokenTests.Total != 12 || len(p.BrokenTests.Tests) != 10 || p.FlakyRate != nil {
		t.Errorf("payload = %s", d.body)
	}
	first := p.BrokenTests.Tests[0]
	if first.Title != "checkout › pays <1> & leaves" || first.URL != testsPage+"/test/"+first.ID || first.FailingSince.ID != 5 || !first.FailingSince.At.Equal(now.Add(-2*time.Hour)) {
		t.Errorf("test = %+v", first)
	}
	if strings.Contains(string(d.body), "null") {
		t.Errorf("a list is null: %s", d.body)
	}
	var message struct{ Text string }
	if err := json.Unmarshal(slack.next(t).body, &message); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(message.Text, "\n")
	want := "- <" + testsPage + "/test/" + first.ID + "|tests/checkout.spec.ts › checkout › pays &lt;1&gt; &amp; leaves [chromium]>, failing since 2026-12-18 10:00 UTC, commit 0a1b2c3"
	if len(lines) != 13 || !strings.HasPrefix(lines[0], "*broken_test* acme/app #7 ci (failure) <") || lines[1] != "12 browser tests broke on the default branch" || lines[2] != want || lines[12] != "and 2 more" {
		t.Errorf("text = %s", message.Text)
	}
	hook.none(t)
	slack.none(t)
}

func TestWithoutAPublicAddressATestHasNoLink(t *testing.T) {
	t.Parallel()
	slack := newRecorder(t)
	n, _ := start(t, []notify.Spec{{Type: notify.TypeSlack, URLEnv: "U", On: []string{notify.EventBrokenTest}}}, map[string]string{"U": slack.srv.URL}, notify.Options{})
	v := testsView(7, model.E2EChange{Broke: broke(1)})
	v.Page = ""
	n.ObserveTests(v)
	if body := string(slack.next(t).body); !strings.Contains(body, `1 browser test broke on the default branch\n- tests/checkout.spec.ts`) || strings.Contains(body, "/test/") {
		t.Errorf("text = %s", body)
	}
}

func TestTheFlakyRateIsToldOnceUntilItCalmsDown(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := start(t, []notify.Spec{{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"flaky_rate:30", "flaky_rate:20"}}}, map[string]string{"U": rec.srv.URL}, notify.Options{})
	asked := 0
	tell := func(run int64, before, after []model.E2EFlakyShare) {
		v := testsView(run, model.E2EChange{Before: before, After: after})
		v.Flaky = func() []model.E2ETestStat {
			asked++
			nine := 9
			return []model.E2ETestStat{{ID: "a", Framework: "playwright", Spec: "tests/a.spec.ts", TitlePath: []string{"finds"}, Flaky: &nine}}
		}
		n.ObserveTests(v)
	}
	tell(1, nil, shares(12))
	tell(2, shares(10), shares(10, 10))
	tell(3, shares(12, 10), shares(13, 12, 10))
	tell(4, shares(9, 12, 10), shares(11, 9, 12, 10))
	rec.none(t)
	if asked != 0 {
		t.Errorf("the flaky tests were listed %d times for no message", asked)
	}
	tell(5, shares(10, 9), shares(11, 10, 9))
	var p notify.Payload
	if err := json.Unmarshal(rec.next(t).body, &p); err != nil {
		t.Fatal(err)
	}
	if r := p.FlakyRate; p.Event != "flaky_rate" || p.Run.ID != 5 || r.Percent != 22 || r.Above != 20 || r.FlakyRuns != 11 || r.Runs != 50 || r.Total != 1 || r.Tests[0].FlakyRuns != 9 {
		t.Errorf("payload = %+v", p)
	}
	rec.none(t)
}

func TestAnIncidentOfBrokenTestsClosesWhenAllOfThemPassAgain(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := start(t, []notify.Spec{{Type: notify.TypePagerDuty, URLEnv: "PD", RoutingKeyEnv: "KEY", On: []string{notify.EventBrokenTest, "flaky_rate:20"}}},
		map[string]string{"PD": rec.srv.URL, "KEY": "k"}, notify.Options{})
	n.ObserveTests(testsView(1, model.E2EChange{Working: working(1, 2)}))
	rec.none(t)
	n.ObserveTests(testsView(3, model.E2EChange{Broke: broke(2)}))
	opened := decode(t, rec.next(t))
	details, _ := opened["payload"].(map[string]any)
	if opened["event_action"] != "trigger" || opened["dedup_key"] != "mitoshi:acme/app:broken_test" || details["summary"] != "2 browser tests broke in acme/app" || details["severity"] != "error" {
		t.Errorf("opened = %v", opened)
	}
	n.ObserveTests(testsView(4, model.E2EChange{Working: working(1)}))
	n.ObserveTests(testsView(2, model.E2EChange{Working: working(2)}))
	n.ObserveTests(testsView(5, model.E2EChange{Working: working(7)}))
	rec.none(t)
	n.ObserveTests(testsView(6, model.E2EChange{Working: working(2)}))
	if closed := decode(t, rec.next(t)); closed["event_action"] != "resolve" || closed["dedup_key"] != "mitoshi:acme/app:broken_test" {
		t.Errorf("closed = %v", closed)
	}
	n.ObserveTests(testsView(7, model.E2EChange{Working: working(1, 2)}))
	rec.none(t)

	n.ObserveTests(testsView(8, model.E2EChange{Before: shares(9), After: shares(11, 9)}))
	if opened := decode(t, rec.next(t)); opened["event_action"] != "trigger" || opened["dedup_key"] != "mitoshi:acme/app:flaky_rate" {
		t.Errorf("opened = %v", opened)
	}
	n.ObserveTests(testsView(9, model.E2EChange{Before: shares(11, 9), After: shares(10, 11, 9)}))
	rec.none(t)
	n.ObserveTests(testsView(10, model.E2EChange{Before: shares(10, 11), After: shares(9, 10)}))
	if closed := decode(t, rec.next(t)); closed["event_action"] != "resolve" || closed["dedup_key"] != "mitoshi:acme/app:flaky_rate" {
		t.Errorf("closed = %v", closed)
	}
}

func TestOnlyASinkThatAskedHearsOfTests(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	vars := map[string]string{"U": rec.srv.URL}
	n, _ := start(t, []notify.Spec{
		{Type: notify.TypeGeneric, URLEnv: "U", On: []string{"failure", "regression", "finding:low"}},
		{Type: notify.TypeGeneric, URLEnv: "U", On: []string{notify.EventBrokenTest, "flaky_rate:5"}, Repos: []string{"beta/*"}},
	}, vars, notify.Options{})
	n.ObserveTests(testsView(1, model.E2EChange{Broke: broke(1), Before: shares(0), After: shares(40, 0)}))
	rec.none(t)
	for repo, want := range map[string]bool{"acme/app": false, "beta/shop": true} {
		if n.TakesTests(repo) != want {
			t.Errorf("TakesTests(%s) = %v", repo, !want)
		}
	}
	other, _ := start(t, []notify.Spec{{Type: notify.TypeGeneric, URLEnv: "U", On: []string{notify.EventBrokenTest, "flaky_rate:5"}}}, vars, notify.Options{})
	if v := view(2, model.ConclusionFailure, finding("PAR001", "high")); other.Wants(v.Run) {
		t.Error("a sink on tests needs nothing of what the detectors say")
	} else {
		other.Observe(v)
	}
	rec.none(t)
	var off *notify.Notifier
	off.ObserveTests(testsView(1, model.E2EChange{Broke: broke(1)}))
	if off.TakesTests("acme/app") {
		t.Error("no notifier takes nothing")
	}
}

func TestTheNumberOfTheFlakyRateIsChecked(t *testing.T) {
	t.Parallel()
	for on, ok := range map[string]bool{
		"broken_test": true, "flaky_rate:0": true, "flaky_rate:20": true, "flaky_rate:99": true,
		"broken_tests": false, "flaky_rate": false, "flaky_rate:": false, "flaky_rate:100": false, "flaky_rate:-1": false, "flaky_rate:2.5": false, "flaky_rate:20%": false, "flaky_rate:05": false,
	} {
		if err := (notify.Spec{Type: notify.TypeSlack, URLEnv: "U", On: []string{on}}).Validate(); (err == nil) != ok {
			t.Errorf("on %q: %v", on, err)
		}
	}
}
