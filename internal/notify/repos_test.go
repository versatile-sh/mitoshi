package notify_test

import (
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/notify"
)

func of(repo string, v model.RunView) model.RunView {
	v.Run.Repo = repo
	return v
}

func TestTheRunOfOneOrganizationNeverReachesTheSinkOfAnother(t *testing.T) {
	t.Parallel()
	acme, beta, incident := newRecorder(t), newRecorder(t), newRecorder(t)
	specs := []notify.Spec{
		{Type: notify.TypeSlack, URLEnv: "ACME", On: []string{"failure"}, Repos: []string{"acme/*"}},
		{Type: notify.TypeGeneric, URLEnv: "BETA", On: []string{"failure", "finding:low"}, Repos: []string{"beta/shop", "Beta/API"}},
		{Type: notify.TypePagerDuty, URLEnv: "PD", RoutingKeyEnv: "KEY", On: []string{"failure"}, Repos: []string{"beta/*"}},
	}
	n, _ := start(t, specs, map[string]string{"ACME": acme.srv.URL, "BETA": beta.srv.URL, "PD": incident.srv.URL, "KEY": "k"}, notify.Options{})

	n.Observe(of("acme/app", view(1, model.ConclusionFailure, finding("PAR001", "high"))))
	acme.next(t)
	beta.none(t)
	incident.none(t)

	n.Observe(of("beta/api", view(2, model.ConclusionFailure)))
	beta.next(t)
	incident.next(t)
	acme.none(t)

	n.Observe(of("beta/other", view(3, model.ConclusionFailure)))
	incident.next(t)
	n.Observe(of("acme-beta/shop", view(4, model.ConclusionFailure)))
	n.Observe(of("betas/shop", view(5, model.ConclusionFailure)))
	acme.none(t)
	beta.none(t)
	incident.none(t)

	for repo, want := range map[string]bool{"ACME/App": true, "beta/shop": true, "beta/other": true, "gamma/app": false, "beta": false} {
		run := of(repo, view(6, model.ConclusionFailure)).Run
		if got := n.Wants(run); got != want {
			t.Errorf("Wants(%s) = %v", repo, got)
		}
	}
}

func TestASinkWithoutRepositoriesTakesEveryRun(t *testing.T) {
	t.Parallel()
	s := notify.Spec{Type: notify.TypeSlack, URLEnv: "U"}
	if !s.Takes("any/repo") {
		t.Fatal("a sink that lists no repository takes them all")
	}
}

func TestTheRepositoriesOfASinkAreChecked(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"", "acme", "*", "*/*", "acme/", "/app", "acme/app/x", "acme/ap*", "acme/a b"} {
		if err := (notify.Spec{Type: notify.TypeSlack, URLEnv: "U", Repos: []string{bad}}).Validate(); err == nil {
			t.Errorf("repos %q was accepted", bad)
		}
	}
	if err := (notify.Spec{Type: notify.TypeSlack, URLEnv: "U", Repos: make([]string, 201)}).Validate(); err == nil {
		t.Error("201 repositories were accepted")
	}
}
