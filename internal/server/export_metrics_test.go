package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/export"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/fleet"
)

func exportServer(t *testing.T, spec export.Spec) *Server {
	t.Helper()
	base := time.Unix(1700000000, 0)
	x, err := export.New(context.Background(), spec, export.Options{Now: func() time.Time { return base }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	done := base.Add(time.Minute)
	x.Observe(model.RunView{
		Run: model.Run{
			RunRef:   model.RunRef{Repo: "acme/app", ID: 77, Attempt: 1},
			Workflow: "ci", Status: model.StatusCompleted, Conclusion: model.ConclusionFailure, CreatedAt: base, CompletedAt: &done, UpdatedAt: done,
		},
		At: done,
	}, nil)
	remaining := 4321
	deps := Deps{
		Hub: newFakeHub(), UI: testUI, Now: func() time.Time { return base }, Export: x,
		Identity: func(context.Context, string) fleet.IdentityView {
			return fleet.IdentityView{Kind: "app", Name: "acme-app (7)", Remaining: &remaining}
		},
	}
	return New(deps, Options{Repos: []string{"acme/app"}})
}

func TestMetricsServeTheCISeriesWhenPrometheusExportIsOn(t *testing.T) {
	t.Parallel()
	s := exportServer(t, export.Spec{Prometheus: true})
	body := do(s.Handler(), http.MethodGet, "/metrics", nil).Body.String()
	for _, want := range []string{
		`mitoshi_ci_runs_total{org="acme",repo="app",workflow="ci",ref_class="other",conclusion="failure"} 1`,
		`mitoshi_ci_rate_limit_remaining{identity="acme-app (7) @acme"} 4321`,
		"mitoshi_http_requests_total",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics missing %q in:\n%s", want, body)
		}
	}
}

func TestMetricsHaveNoCISeriesByDefault(t *testing.T) {
	t.Parallel()
	s := newTestServer(t, newFakeHub(), nil, Options{})
	if body := do(s.Handler(), http.MethodGet, "/metrics", nil).Body.String(); strings.Contains(body, "mitoshi_ci_") {
		t.Fatalf("CI series are opt-in:\n%s", body)
	}
}

func TestMetricsOmitTheCISeriesWhenNothingIsExported(t *testing.T) {
	t.Parallel()
	s := exportServer(t, export.Spec{})
	if body := do(s.Handler(), http.MethodGet, "/metrics", nil).Body.String(); strings.Contains(body, "mitoshi_ci_") {
		t.Fatalf("no export is on, /metrics must stay operational only:\n%s", body)
	}
}
