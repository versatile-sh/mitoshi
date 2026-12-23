package notify_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func decode(t *testing.T, d delivery) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(d.body, &m); err != nil {
		t.Fatalf("body is not JSON: %v: %s", err, d.body)
	}
	return m
}

func TestPagerDutyTriggersThenResolvesWhenTheWorkflowGoesGreen(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "routing-key-1"}, notify.Options{})

	n.Observe(view(1, model.ConclusionFailure))
	trig := decode(t, rec.next(t))
	if trig["event_action"] != "trigger" || trig["routing_key"] != "routing-key-1" || trig["dedup_key"] != "mitoshi:acme/app:ci:failure" {
		t.Fatalf("trigger = %v", trig)
	}
	payload := trig["payload"].(map[string]any)
	if payload["severity"] != "error" || payload["source"] != "acme/app" || payload["component"] != "ci" {
		t.Fatalf("payload = %v", payload)
	}

	n.Observe(view(2, model.ConclusionFailure))
	again := decode(t, rec.next(t))
	if again["dedup_key"] != trig["dedup_key"] || again["event_action"] != "trigger" {
		t.Fatalf("second failure must reuse the dedup key: %v", again)
	}

	n.Observe(view(3, model.ConclusionSuccess))
	res := decode(t, rec.next(t))
	if res["event_action"] != "resolve" || res["dedup_key"] != trig["dedup_key"] {
		t.Fatalf("resolve = %v", res)
	}
	if _, has := res["payload"]; has {
		t.Fatalf("a resolve carries no payload: %v", res)
	}

	n.Observe(view(4, model.ConclusionSuccess))
	rec.none(t)
}

func TestSendTellsAnIncidentToolOfARunThatEndedBefore(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY"}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "routing-key-1"}, notify.Options{})
	before := now.Add(-time.Hour)
	red := view(9, model.ConclusionFailure)
	red.Run.CompletedAt = &before
	n.Observe(red)
	rec.none(t)
	red.Run.ID = 10
	n.Send(context.Background(), red)
	if trig := decode(t, rec.next(t)); trig["event_action"] != "trigger" {
		t.Errorf("an incident tool is told %v", trig)
	}
	rec.none(t)
}

func TestSendClosesAnAlertThatAnEarlierProcessOpened(t *testing.T) {
	t.Parallel()
	pager := func(on, repos []string) notify.Spec {
		return notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY", On: on, Repos: repos}
	}
	red, green, stopped := view(1, model.ConclusionFailure), view(2, model.ConclusionSuccess), view(3, model.ConclusionCancelled)
	for name, tc := range map[string]struct {
		spec notify.Spec
		runs []model.RunView
		did  []string
	}{
		"a failure, then a success":   {pager(nil, nil), []model.RunView{red, green}, []string{"trigger", "resolve"}},
		"a success alone":             {pager([]string{"failure", "finding:high"}, nil), []model.RunView{green}, []string{"resolve"}},
		"a run that was cancelled":    {pager(nil, nil), []model.RunView{stopped}, nil},
		"it hears of findings only":   {pager([]string{"finding:high"}, nil), []model.RunView{green}, nil},
		"it takes another one":        {pager(nil, []string{"acme/other"}), []model.RunView{green}, nil},
		"a chat has nothing to close": {notify.Spec{Type: notify.TypeSlack, URLEnv: "PD_URL"}, []model.RunView{green}, nil},
	} {
		rec := newRecorder(t)
		var did []string
		told := 0
		for _, v := range tc.runs {
			n, _ := start(t, []notify.Spec{tc.spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "k"}, notify.Options{})
			n.Send(t.Context(), v)
			told += notify.Raises([]notify.Spec{tc.spec}, v)
		}
		for range tc.did {
			sent := decode(t, rec.next(t))
			did = append(did, sent["event_action"].(string))
			if sent["dedup_key"] != "mitoshi:acme/app:ci:failure" {
				t.Errorf("%s: key %v", name, sent["dedup_key"])
			}
		}
		rec.none(t)
		if !slices.Equal(did, tc.did) || told != len(tc.did) {
			t.Errorf("%s: the tool was told %q, want %q; counted %d", name, did, tc.did, told)
		}
	}
}

func TestIncidentIOSendsABearerTokenAndResolvesTheSameKey(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeIncidentIO, URLEnv: "IIO_URL", TokenEnv: "IIO_TOKEN", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"IIO_URL": rec.srv.URL, "IIO_TOKEN": "tok-1"}, notify.Options{})

	n.Observe(view(1, model.ConclusionFailure))
	d := rec.next(t)
	if got := d.header.Get("Authorization"); got != "Bearer tok-1" {
		t.Fatalf("Authorization = %q", got)
	}
	fire := decode(t, d)
	if fire["status"] != "firing" || fire["deduplication_key"] != "mitoshi:acme/app:ci:failure" || fire["source_url"] == nil {
		t.Fatalf("fire = %v", fire)
	}

	n.Observe(view(2, model.ConclusionSuccess))
	done := decode(t, rec.next(t))
	if done["status"] != "resolved" || done["deduplication_key"] != fire["deduplication_key"] {
		t.Fatalf("resolve = %v", done)
	}
}

func TestOpsgenieOpensByAliasAndClosesThroughTheAliasEndpoint(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypeOpsgenie, URLEnv: "OG_URL", TokenEnv: "OG_KEY", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"OG_URL": rec.srv.URL + "/v2/alerts", "OG_KEY": "genie-1"}, notify.Options{})

	n.Observe(view(1, model.ConclusionFailure))
	d := rec.next(t)
	if got := d.header.Get("Authorization"); got != "GenieKey genie-1" {
		t.Fatalf("Authorization = %q", got)
	}
	open := decode(t, d)
	if d.path != "/v2/alerts" || open["alias"] != "mitoshi:acme/app:ci:failure" || open["priority"] != "P2" {
		t.Fatalf("open = %s %v", d.path, open)
	}

	n.Observe(view(2, model.ConclusionSuccess))
	closed := rec.next(t)
	want := "/v2/alerts/mitoshi:acme%2Fapp:ci:failure/close?identifierType=alias"
	if closed.path != want {
		t.Fatalf("close path = %q, want %q", closed.path, want)
	}
}

func TestFindingAlertsKeyOnTheRuleAndResolveIndependently(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY", On: []string{"finding:high"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "k"}, notify.Options{})

	n.Observe(view(1, model.ConclusionSuccess, finding("PAR001", model.SeverityHigh), finding("PAR004", model.SeverityCritical), finding("PAR006", model.SeverityLow)))
	keys := map[string]string{}
	for range 2 {
		m := decode(t, rec.next(t))
		keys[m["dedup_key"].(string)] = m["payload"].(map[string]any)["severity"].(string)
	}
	rec.none(t)
	if keys["mitoshi:acme/app:ci:PAR001"] != "error" || keys["mitoshi:acme/app:ci:PAR004"] != "critical" || len(keys) != 2 {
		t.Fatalf("keys = %v", keys)
	}

	n.Observe(view(2, model.ConclusionSuccess, finding("PAR001", model.SeverityHigh)))
	again := decode(t, rec.next(t))
	if again["event_action"] != "trigger" || again["dedup_key"] != "mitoshi:acme/app:ci:PAR001" {
		t.Fatalf("PAR001 must stay open: %v", again)
	}
	res := decode(t, rec.next(t))
	if res["event_action"] != "resolve" || res["dedup_key"] != "mitoshi:acme/app:ci:PAR004" {
		t.Fatalf("PAR004 must resolve: %v", res)
	}
	rec.none(t)
}

func TestAWorkflowGreenDoesNotResolveAnotherWorkflow(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY"}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "k"}, notify.Options{})

	n.Observe(view(1, model.ConclusionFailure))
	rec.next(t)
	other := view(2, model.ConclusionSuccess)
	other.Run.Workflow = "release"
	n.Observe(other)
	rec.none(t)
}

func TestIncidentSinksNeverLogTheirSecrets(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, 500, 500)
	logs := &syncBuffer{}
	spec := notify.Spec{Type: notify.TypeIncidentIO, URLEnv: "IIO_URL", TokenEnv: "IIO_TOKEN"}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"IIO_URL": rec.srv.URL, "IIO_TOKEN": "tok-secret-9"}, notify.Options{
		Attempts: 2,
		Logger:   slog.New(slog.NewTextHandler(logs, nil)),
	})
	n.Observe(view(1, model.ConclusionFailure))
	rec.next(t)
	rec.next(t)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(logs.String(), "not delivered") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	out := logs.String()
	if !strings.Contains(out, "not delivered") {
		t.Fatal("the failed delivery was not logged")
	}
	for _, secret := range []string{"tok-secret-9", rec.srv.URL} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaks %q: %s", secret, out)
		}
	}
}

func TestIncidentSpecsNeedTheirCredentialVariables(t *testing.T) {
	t.Parallel()
	cases := map[string]notify.Spec{
		"incident_io without a token variable": {Type: notify.TypeIncidentIO, URLEnv: "U"},
		"pagerduty without a routing variable": {Type: notify.TypePagerDuty},
		"opsgenie without a token variable":    {Type: notify.TypeOpsgenie},
		"a webhook with a token variable":      {Type: notify.TypeWebhook, URLEnv: "U", TokenEnv: "T"},
		"incident_io without a url variable":   {Type: notify.TypeIncidentIO, TokenEnv: "T"},
		"a lowercase token variable":           {Type: notify.TypeOpsgenie, TokenEnv: "token"},
		"pagerduty with a token variable":      {Type: notify.TypePagerDuty, RoutingKeyEnv: "R", TokenEnv: "T"},
		"an unknown type":                      {Type: "pager", URLEnv: "U"},
		"opsgenie with a routing key variable": {Type: notify.TypeOpsgenie, TokenEnv: "T", RoutingKeyEnv: "R"},
	}
	for name, sp := range cases {
		if err := sp.Validate(); err == nil {
			t.Errorf("%s: Validate accepted %+v", name, sp)
		}
	}
	for _, sp := range []notify.Spec{
		{Type: notify.TypePagerDuty, RoutingKeyEnv: "PD_KEY"},
		{Type: notify.TypeOpsgenie, TokenEnv: "OG_KEY"},
		{Type: notify.TypeIncidentIO, URLEnv: "IIO_URL", TokenEnv: "IIO_TOKEN"},
	} {
		if err := sp.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v", sp, err)
		}
	}
}

func TestIncidentSinkFailsAtStartWhenACredentialIsEmpty(t *testing.T) {
	t.Parallel()
	spec := notify.Spec{Type: notify.TypePagerDuty, RoutingKeyEnv: "PD_KEY"}
	_, err := notify.New(context.Background(), []notify.Spec{spec}, notify.Options{Getenv: env(nil), Now: func() time.Time { return now }})
	if err == nil || !strings.Contains(err.Error(), "PD_KEY") {
		t.Fatalf("New error = %v", err)
	}
}

func TestTheNextTryOfAnUpdateOfDependabotClosesItsAlert(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "PD_URL", RoutingKeyEnv: "PD_KEY", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"PD_URL": rec.srv.URL, "PD_KEY": "k"}, notify.Options{})
	update := func(id int64, name string, end model.Conclusion) {
		v := view(id, end)
		v.Run.Workflow, v.Run.Title = name, name
		n.Observe(v)
	}
	update(1, "npm_and_yarn in /web for vite - Update #12", model.ConclusionFailure)
	red := decode(t, rec.next(t))
	if told := red["payload"].(map[string]any)["summary"]; told != "Dependabot: npm in /web for vite failed in acme/app" {
		t.Errorf("the alert says %v", told)
	}
	update(2, "go_modules in /. - Update #13", model.ConclusionSuccess)
	rec.none(t)
	update(3, "npm_and_yarn in /web for vite - Update #14", model.ConclusionSuccess)
	if green := decode(t, rec.next(t)); green["event_action"] != "resolve" || green["dedup_key"] != red["dedup_key"] {
		t.Errorf("the next try that passes says %v, the alert was %v", green, red["dedup_key"])
	}
}
