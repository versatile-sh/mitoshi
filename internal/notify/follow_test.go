package notify_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/notify"
)

func endedRun(conclusion string) (notify.RunInfo, notify.FollowedRun) {
	return notify.RunInfo{
		Repo: "acme/app", ID: 50322554217, Attempt: 2, Workflow: "ci", Branch: "fix/674", Title: "fix: <!channel> of a\ncart | *all*", Conclusion: conclusion,
		URL: "https://github.com/acme/app/actions/runs/50322554217",
	}, notify.FollowedRun{
		Number: 1117, StartedAt: now.Add(-1300 * time.Second), EndedAt: now, DurationS: 1300, JobsTotal: 28, JobsFailed: 3, FirstFailure: "test (28), step <Run>",
		Page: "http://127.0.0.1:7788/#/run/acme/app/50322554217/2",
	}
}

func slackSays(t *testing.T, d delivery) string {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(d.body, &body); err != nil || len(body) != 1 {
		t.Fatalf("body = %s, %v", d.body, err)
	}
	return body["text"]
}

func TestAFollowedRunTellsTheChosenSinkHowItEnded(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := start(t, []notify.Spec{{Name: "team", Type: notify.TypeSlack, URLEnv: "SLACK"}, {Name: "ops", Type: notify.TypeSlack, URLEnv: "SLACK"}}, map[string]string{"SLACK": rec.srv.URL + "/hook"}, notify.Options{})
	run, end := endedRun("failure")
	if err := n.SendFollowed(t.Context(), "team", run, end); err != nil {
		t.Fatal(err)
	}
	want := "*ci failed in acme/app after 21m 40s*\n" +
		"#1117 fix: &lt;!channel&gt; of a cart | *all*, on fix/674\n" +
		"3 of 28 jobs failed, first test (28), step &lt;Run&gt;\n" +
		"<http://127.0.0.1:7788/#/run/acme/app/50322554217/2|Open in Mitoshi> · <https://github.com/acme/app/actions/runs/50322554217|Open on GitHub>"
	if got := slackSays(t, rec.next(t)); got != want {
		t.Errorf("text =\n%s\nwant\n%s", got, want)
	}
	rec.none(t)
	if last := n.Recent(); len(last) != 1 || last[0].Event != notify.EventFollowed || last[0].Sink != "team" || last[0].Outcome != notify.OutcomeSent || last[0].Repo != "acme/app" || last[0].Attempt != 2 {
		t.Errorf("the list of messages holds %+v", last)
	}
}

func TestTheEndOfAFollowedRunSaysWhatIsKnown(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := start(t, []notify.Spec{{Name: "team", Type: notify.TypeSlack, URLEnv: "SLACK"}}, map[string]string{"SLACK": rec.srv.URL}, notify.Options{})
	for name, tc := range map[string]struct {
		run  notify.RunInfo
		end  notify.FollowedRun
		want string
	}{
		"passed":     {notify.RunInfo{Workflow: "ci", Title: "x", Conclusion: "success"}, notify.FollowedRun{Number: 4, DurationS: 3900, JobsTotal: 2}, "*ci passed in acme/app after 1h 05m*\n#4 x"},
		"cancelled":  {notify.RunInfo{Workflow: "ci", Conclusion: "cancelled"}, notify.FollowedRun{DurationS: 42}, "*ci was cancelled in acme/app after 42s*\n#9"},
		"no name":    {notify.RunInfo{Conclusion: "timed_out"}, notify.FollowedRun{DurationS: -5, JobsFailed: 1, JobsTotal: 1}, "*A run timed out in acme/app after 0s*\n#9\n1 of 1 job failed"},
		"new word":   {notify.RunInfo{Workflow: "ci", Conclusion: "action_required"}, notify.FollowedRun{DurationS: 60}, "*ci ended with action_required in acme/app after 1m 00s*\n#9"},
		"bad links":  {notify.RunInfo{Workflow: "ci", Conclusion: "success", URL: "https://x/|y>"}, notify.FollowedRun{Page: "javascript:alert(1)"}, "*ci passed in acme/app after 0s*\n#9"},
		"plain http": {notify.RunInfo{Workflow: "ci", Conclusion: "success", URL: "http://github.com/x"}, notify.FollowedRun{Page: "https://ci.acme.dev/#/run/acme/app/9/1"}, "*ci passed in acme/app after 0s*\n#9\n<https://ci.acme.dev/#/run/acme/app/9/1|Open in Mitoshi>"},
	} {
		tc.run.Repo, tc.run.ID, tc.run.Attempt = "acme/app", 9, 1
		if err := n.SendFollowed(t.Context(), "team", tc.run, tc.end); err != nil {
			t.Fatal(err)
		}
		if got := slackSays(t, rec.next(t)); got != tc.want {
			t.Errorf("%s: text =\n%s\nwant\n%s", name, got, tc.want)
		}
	}
}

func TestTheEndOfAFollowedRunAsJSONAndAsACard(t *testing.T) {
	t.Parallel()
	hook, teams := newRecorder(t, http.StatusBadGateway), newRecorder(t)
	n, _ := start(t, []notify.Spec{{Name: "hook", Type: notify.TypeWebhook, URLEnv: "HOOK"}, {Name: "teams", Type: notify.TypeTeams, URLEnv: "TEAMS"}},
		map[string]string{"HOOK": hook.srv.URL, "HOOK_SECRET": "s3cret", "TEAMS": teams.srv.URL}, notify.Options{})
	run, end := endedRun("failure")
	for _, sink := range []string{"hook", "teams"} {
		if err := n.SendFollowed(t.Context(), sink, run, end); err != nil {
			t.Fatal(err)
		}
	}
	first, second := hook.next(t), hook.next(t)
	if id := first.header.Get(notify.HeaderDelivery); id == "" || id != second.header.Get(notify.HeaderDelivery) || first.header.Get(notify.HeaderEvent) != "followed" {
		t.Errorf("a message that is tried again needs one id: %v, %v", first.header, second.header)
	}
	if !notify.Verify([]byte("s3cret"), second.header.Get(notify.HeaderTimestamp), second.body, second.header.Get(notify.HeaderSignature)) {
		t.Error("the message is not signed")
	}
	var p notify.Payload
	if err := json.Unmarshal(second.body, &p); err != nil {
		t.Fatal(err)
	}
	if p.Event != notify.EventFollowed || p.Run != run || p.Followed == nil || *p.Followed != end || p.Findings == nil || p.FindingsUnread {
		t.Errorf("payload = %s", second.body)
	}
	card, lines := readCard(t, teams.next(t))
	if got := strings.Join(lines, "\n"); got != "ci failed in acme/app after 21m 40s\n#1117 fix: <!channel> of a cart | *all*, on fix/674\n3 of 28 jobs failed, first test (28), step <Run>" {
		t.Errorf("card =\n%s", got)
	}
	if a := card.Attachments[0].Content.Actions; len(a) != 2 || a[0]["url"] != end.Page || a[0]["title"] != "Open in Mitoshi" || a[1]["url"] != run.URL || a[1]["title"] != "Open on GitHub" {
		t.Errorf("actions = %v", a)
	}
}

func TestASinkThatCannotSayHowARunEnded(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, http.StatusNotFound)
	n, _ := start(t, []notify.Spec{
		{Name: "team", Type: notify.TypeSlack, URLEnv: "SLACK", Repos: []string{"acme/*"}},
		{Name: "pager", Type: notify.TypePagerDuty, RoutingKeyEnv: "KEY"},
	}, map[string]string{"SLACK": rec.srv.URL, "KEY": "k"}, notify.Options{})
	run, end := endedRun("failure")
	other := run
	other.Repo = "beta/app"
	var none *notify.Notifier
	for name, err := range map[string]error{
		"unknown": n.SendFollowed(t.Context(), "nobody", run, end), "of another repository": n.SendFollowed(t.Context(), "team", other, end),
		"for incidents": n.SendFollowed(t.Context(), "pager", run, end), "of no notifier": none.SendFollowed(t.Context(), "team", run, end),
	} {
		if !errors.Is(err, notify.ErrNoSink) {
			t.Errorf("a sink %s: %v", name, err)
		}
	}
	rec.none(t)
	if err := n.SendFollowed(t.Context(), "team", run, end); err == nil || errors.Is(err, notify.ErrNoSink) {
		t.Errorf("an address that is gone: %v", err)
	}
	if last := n.Recent(); len(last) != 1 || last[0].Outcome != notify.OutcomeFailed || last[0].Status != http.StatusNotFound {
		t.Errorf("the list of messages holds %+v", last)
	}
}
