package notify_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

type teamsCard struct {
	Type        string `json:"type"`
	Attachments []struct {
		ContentType string           `json:"contentType"`
		ContentURL  *json.RawMessage `json:"contentUrl"`
		Content     struct {
			Schema   string            `json:"$schema"`
			Type     string            `json:"type"`
			Version  string            `json:"version"`
			Speak    string            `json:"speak"`
			Fallback string            `json:"fallbackText"`
			Teams    map[string]string `json:"msteams"`
			Body     []struct {
				Type    string `json:"type"`
				Inlines []struct {
					Type   string            `json:"type"`
					Text   string            `json:"text"`
					Select map[string]string `json:"selectAction"`
				} `json:"inlines"`
			} `json:"body"`
			Actions []map[string]string `json:"actions"`
		} `json:"content"`
	} `json:"attachments"`
}

func (c teamsCard) lines(t *testing.T) []string {
	t.Helper()
	if c.Type != "message" || len(c.Attachments) != 1 || c.Attachments[0].ContentType != "application/vnd.microsoft.card.adaptive" ||
		c.Attachments[0].Content.Type != "AdaptiveCard" || c.Attachments[0].Content.Version != "1.2" || c.Attachments[0].Content.Teams["width"] != "Full" {
		t.Fatalf("not an Adaptive Card message: %+v", c)
	}
	var out []string
	for _, b := range c.Attachments[0].Content.Body {
		if b.Type != "RichTextBlock" {
			t.Errorf("block %q: text from a run must stay out of blocks that read Markdown", b.Type)
		}
		line := ""
		for _, i := range b.Inlines {
			if i.Type != "TextRun" {
				t.Errorf("inline %q", i.Type)
			}
			line += i.Text
		}
		out = append(out, line)
	}
	return out
}

func startTeams(t *testing.T, rec *recorder, on ...string) (*notify.Notifier, *sleeps) {
	t.Helper()
	return start(t, []notify.Spec{{Type: notify.TypeTeams, URLEnv: "TEAMS", On: on}}, map[string]string{"TEAMS": rec.srv.URL + "/workflows/abc?sig=secret-signature"}, notify.Options{})
}

func readCard(t *testing.T, d delivery) (teamsCard, []string) {
	t.Helper()
	var c teamsCard
	if err := json.Unmarshal(d.body, &c); err != nil {
		t.Fatal(err)
	}
	return c, c.lines(t)
}

func TestTeamsGetsACardForEveryEvent(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := startTeams(t, rec, "failure", "regression", "finding:high", notify.EventBrokenTest, "flaky_rate:20")
	same := func(want ...string) teamsCard {
		t.Helper()
		c, got := readCard(t, rec.next(t))
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("card =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if card := c.Attachments[0].Content; card.Speak != want[0] || card.Fallback != want[0] || len(card.Actions) != 1 ||
			card.Actions[0]["type"] != "Action.OpenUrl" || card.Actions[0]["url"] != "https://github.com/acme/app/actions/runs/1" {
			t.Errorf("card = %+v", card)
		}
		return c
	}
	n.Observe(view(1, model.ConclusionFailure, finding("PAR001", "low")))
	same("A run failed in acme/app", "#1 ci on main, failure", "low PAR001: PAR001 title: build/2")
	n.Observe(unread(view(2, model.ConclusionFailure)))
	same("A run failed in acme/app", "#2 ci on main, failure", "Mitoshi did not read the findings of this run")
	n.Observe(view(3, model.ConclusionSuccess, finding("REG001", "medium")))
	same("A run of acme/app has a regression", "#3 ci on main, success", "medium REG001: REG001 title: build/2")
	n.Observe(view(4, model.ConclusionSuccess, finding("PAR001", "high"), finding("PAR002", "critical")))
	same("A run of acme/app has 2 findings", "#4 ci on main, success", "high PAR001: PAR001 title: build/2", "critical PAR002: PAR002 title: build/2")
	n.ObserveTests(testsView(5, model.E2EChange{Broke: broke(11)}))
	want := []string{"11 tests broke in acme/app", "#5 ci on main, failure"}
	for _, b := range broke(10) {
		want = append(want, "tests/checkout.spec.ts › checkout › "+b.Test.TitlePath[1]+" [chromium], failing since 2026-12-18 10:00 UTC, commit 0a1b2c3")
	}
	c := same(append(want, "and 1 more")...)
	if link := c.Attachments[0].Content.Body[2].Inlines[0].Select; link["type"] != "Action.OpenUrl" || link["url"] != testsPage+"/test/"+broke(1)[0].Test.ID {
		t.Errorf("link = %v", link)
	}
	n.ObserveTests(testsView(6, model.E2EChange{Before: shares(9), After: shares(11, 9)}))
	same("The flaky rate of acme/app is 22%, above 20%", "#6 ci on main, failure", "11 of the last 50 runs of the default branch had a flaky test: 22%, above 20%")
}

func TestATeamsMessageStaysUnderTheLimit(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := startTeams(t, rec, notify.EventBrokenTest)
	hostile := broke(12)
	for i := range hostile {
		hostile[i].Test.TitlePath = []string{strings.Repeat("\x01<\"\\", 2000)}
		hostile[i].Test.Spec = strings.Repeat("\x02", 5000)
	}
	n.ObserveTests(testsView(1, model.E2EChange{Broke: hostile}))
	d := rec.next(t)
	_, lines := readCard(t, d)
	if len(d.body) > 28_000 || len(d.body) < 20_000 {
		t.Errorf("%d bytes", len(d.body))
	}
	kept := len(lines) - 3
	if last := lines[len(lines)-1]; kept < 3 || last != fmt.Sprintf("and %d more", 12-kept) {
		t.Errorf("%d tests kept, last line %q", kept, last)
	}
}

func TestTheTextOfATestIsNeverMarkupInTeams(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	n, _ := startTeams(t, rec, notify.EventBrokenTest)
	one := broke(1)
	one[0].Test.TitlePath = []string{"[click](https://evil.example) <at>everyone</at>\n**now**"}
	v := testsView(1, model.E2EChange{Broke: one})
	v.Page = "javascript:alert(1)//"
	v.Run.URL = "javascript:alert(1)"
	n.ObserveTests(v)
	c, lines := readCard(t, rec.next(t))
	if want := "tests/checkout.spec.ts › [click](https://evil.example) <at>everyone</at> **now** [chromium], failing"; !strings.HasPrefix(lines[2], want) {
		t.Errorf("line = %q", lines[2])
	}
	if card := c.Attachments[0].Content; len(card.Actions) != 0 || card.Body[2].Inlines[0].Select != nil {
		t.Errorf("only an https address becomes a link: %+v", card)
	}
}

func TestTeamsIsRetriedAndItsAddressStaysSecret(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t, http.StatusTooManyRequests, http.StatusBadGateway, http.StatusAccepted)
	n, slept := startTeams(t, rec, "failure")
	n.Observe(view(1, model.ConclusionFailure))
	for range 3 {
		if d := rec.next(t); d.path != "/workflows/abc?sig=secret-signature" || d.header.Get(notify.HeaderEvent) != "" {
			t.Errorf("sent to %s with %v", d.path, d.header)
		}
	}
	rec.none(t)
	slept.mu.Lock()
	defer slept.mu.Unlock()
	if len(slept.d) != 2 {
		t.Errorf("waited %v", slept.d)
	}
	for address, want := range map[string]string{
		"": "is empty", "http://prod.example.com/x": "must be https", "https://acme.webhook.office.com/webhookb2/secret-path": "retired", "https://outlook.office.com/webhook/secret-path": "retired",
	} {
		_, err := notify.New(t.Context(), []notify.Spec{{Type: notify.TypeTeams, URLEnv: "TEAMS"}}, notify.Options{Now: time.Now, Getenv: env(map[string]string{"TEAMS": address})})
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "secret-path") || !strings.Contains(err.Error(), "TEAMS") {
			t.Errorf("%q: %v", address, err)
		}
	}
	for _, sp := range []notify.Spec{{Type: notify.TypeTeams}, {Type: notify.TypeTeams, URLEnv: "https://x"}, {Type: notify.TypeTeams, URLEnv: "U", SecretEnv: "S"}, {Type: notify.TypeTeams, URLEnv: "U", TokenEnv: "T"}} {
		if err := sp.Validate(); err == nil || errors.Unwrap(err) != nil {
			t.Errorf("%+v: %v", sp, err)
		}
	}
}
