package notify_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func unread(v model.RunView) model.RunView {
	v.Analysis.Engine = model.LightEngine
	return v
}

func TestWantsNamesTheRunsWhoseFindingsASinkNeeds(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"U": "https://hooks.example.com/x"}
	sink := func(on ...string) *notify.Notifier {
		n, _ := start(t, []notify.Spec{{Type: notify.TypeSlack, URLEnv: "U", On: on}}, vars, notify.Options{})
		return n
	}
	running := view(1, "")
	running.Run.Status, running.Run.CompletedAt = model.StatusInProgress, nil
	failures, regressions, findings := sink("failure"), sink("regression"), sink("failure", "finding:high")
	for name, c := range map[string]struct {
		n    *notify.Notifier
		v    model.RunView
		want bool
	}{
		"no sink":                            {nil, view(1, model.ConclusionFailure), false},
		"failure sink, failed run":           {failures, view(1, model.ConclusionFailure), true},
		"failure sink, timed out":            {failures, view(1, model.ConclusionTimedOut), true},
		"failure sink, green run":            {failures, view(1, model.ConclusionSuccess), false},
		"failure sink, cancelled run":        {failures, view(1, model.ConclusionCancelled), false},
		"regression sink, green run":         {regressions, view(1, model.ConclusionSuccess), true},
		"finding sink, green run":            {findings, view(1, model.ConclusionSuccess), true},
		"regression sink, running":           {regressions, running, false},
		"regression sink, before this start": {regressions, endedAt(view(1, model.ConclusionFailure), -time.Second), false},
	} {
		if got := c.n.Wants(c.v.Run); got != c.want {
			t.Errorf("%s: Wants = %v", name, got)
		}
	}
}

func TestARunNobodyReadIsNotReportedAsARunWithoutFindings(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{notify.TypeGeneric, notify.TypeSlack, notify.TypeOpsgenie} {
		rec := newRecorder(t)
		spec := notify.Spec{Type: typ, URLEnv: "U", On: []string{"failure"}}
		if typ == notify.TypeOpsgenie {
			spec.TokenEnv = "K"
		}
		n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL, "K": "key"}, notify.Options{})
		says := func(b []byte) bool {
			return bytes.Contains(b, []byte("findings_unread")) || bytes.Contains(b, []byte("did not read the findings"))
		}
		n.Observe(unread(view(1, model.ConclusionFailure)))
		if d := rec.next(t); !says(d.body) {
			t.Errorf("%s: %s", typ, d.body)
		}
		n.Observe(view(2, model.ConclusionFailure))
		if d := rec.next(t); says(d.body) {
			t.Errorf("%s: a run that was read: %s", typ, d.body)
		}
	}
}

func TestAGreenRunNobodyReadResolvesOnlyTheFailure(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "U", RoutingKeyEnv: "K", On: []string{"failure", "regression"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL, "K": "key"}, notify.Options{})
	sent := func() string {
		b := decode(t, rec.next(t))
		return b["event_action"].(string) + " " + b["dedup_key"].(string)
	}
	n.Observe(endedAt(view(8, model.ConclusionFailure, finding("REG001", "high")), 8*time.Minute))
	sent()
	sent()
	n.Observe(unread(endedAt(view(9, model.ConclusionSuccess), 9*time.Minute)))
	if got := sent(); got != "resolve mitoshi:acme/app:ci:failure" {
		t.Fatalf("sent %q", got)
	}
	rec.none(t)
	n.Observe(endedAt(view(10, model.ConclusionSuccess), 10*time.Minute))
	if got := sent(); got != "resolve mitoshi:acme/app:ci:REG001" {
		t.Fatalf("sent %q", got)
	}
}
