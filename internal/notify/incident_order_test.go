package notify_test

import (
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func endedAt(v model.RunView, after time.Duration) model.RunView {
	at := now.Add(after)
	v.Run.CompletedAt, v.Run.UpdatedAt = &at, at
	return v
}

func TestAnIncidentFollowsTheNewestRunWhateverTheOrder(t *testing.T) {
	t.Parallel()
	rec := newRecorder(t)
	spec := notify.Spec{Type: notify.TypePagerDuty, URLEnv: "U", RoutingKeyEnv: "K", On: []string{"failure"}}
	n, _ := start(t, []notify.Spec{spec}, map[string]string{"U": rec.srv.URL, "K": "key"}, notify.Options{})
	action := func() any { return decode(t, rec.next(t))["event_action"] }

	n.Observe(endedAt(view(5, model.ConclusionFailure), 5*time.Minute))
	if got := action(); got != "trigger" {
		t.Fatalf("a failed run sent %v", got)
	}
	n.Observe(endedAt(view(4, model.ConclusionSuccess), 4*time.Minute))
	rec.none(t)
	n.Observe(endedAt(view(7, model.ConclusionSuccess), 7*time.Minute))
	if got := action(); got != "resolve" {
		t.Fatalf("a newer green run sent %v", got)
	}
	n.Observe(endedAt(view(6, model.ConclusionFailure), 6*time.Minute))
	rec.none(t)
}
