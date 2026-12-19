package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/cost"
	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func costJob(id int64, name string, labels []string, os string, startS, endS int) model.JobView {
	started := statsBase.Add(time.Duration(startS) * time.Second)
	done := statsBase.Add(time.Duration(endS) * time.Second)
	j := model.Job{ID: id, Name: name, Status: model.StatusCompleted, Conclusion: model.ConclusionSuccess, Labels: labels, OS: os, CreatedAt: statsBase, StartedAt: &started, CompletedAt: &done}
	return model.JobView{Job: j}
}

func costServer(t *testing.T, workflow string) (*Server, *fakeStore) {
	t.Helper()
	hub := newFakeHub()
	hub.runs["o/r"] = []model.RunSummary{{RunRef: model.RunRef{Repo: "o/r", ID: 1, Attempt: 1}, Workflow: workflow, Status: model.StatusCompleted, CreatedAt: statsBase}}
	v := statsView(1,
		costJob(1, "unit (a)", []string{"ubuntu-latest"}, "linux", 0, 61),
		costJob(2, "unit (b)", []string{"ubuntu-latest"}, "linux", 0, 119),
		costJob(3, "win", []string{"windows-latest"}, "windows", 0, 61),
		costJob(4, "mac", []string{"macos-latest"}, "macos", 0, 30),
		costJob(5, "own", []string{"self-hosted", "linux"}, "linux", 0, 125),
	)
	v.Run.Workflow = workflow
	hub.view = v
	st := &fakeStore{}
	return New(Deps{Hub: hub, UI: testUI, Store: st, Now: func() time.Time { return statsBase.Add(time.Hour) }}, Options{Repos: []string{"o/r"}}), st
}

type costBody struct {
	Totals        cost.Row `json:"totals"`
	Runners       []cost.Row
	Repositories  []cost.Row
	Drivers       []cost.Driver
	PricesVersion int `json:"prices_version"`
	Coverage      model.StatsCoverage
}

func getCost(t *testing.T, s *Server, target string) costBody {
	t.Helper()
	rec := do(s.Handler(), http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d: %s", target, rec.Code, rec.Body)
	}
	var out costBody
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCostEndpointRollsUpPerJobRoundingAndKeepsSelfHostedApart(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "ci")
	got := getCost(t, s, "/api/cost")
	if got.Totals.Jobs != 5 || got.Totals.Minutes != 2+2+2+1 || got.Totals.BillableMinutes != 2+2+4+10 {
		t.Fatalf("totals = %+v", got.Totals)
	}
	if got.Totals.CostMicros != 4*6000+2*10000+62000 || got.Totals.SelfHostedMinutes != 3 || got.Totals.SelfHostedCostMicros != 0 {
		t.Fatalf("totals cost = %+v", got.Totals)
	}
	if len(got.Repositories) != 1 || got.Repositories[0].Repo != "o/r" || got.Coverage.RunsAnalysed != 1 {
		t.Fatalf("repositories = %+v coverage = %+v", got.Repositories, got.Coverage)
	}
	var unit *cost.Driver
	for i := range got.Drivers {
		if got.Drivers[i].Job == "unit" {
			unit = &got.Drivers[i]
		}
	}
	if unit == nil || unit.Jobs != 2 || unit.Minutes != 4 {
		t.Fatalf("matrix expansions must merge into one driver: %+v", got.Drivers)
	}
}

func TestCostEndpointFollowsPriceEditsWithoutRestart(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "ci")
	before := getCost(t, s, "/api/cost")
	prices := cost.DefaultPrices()
	prices.Classes["linux"] = cost.Rate{Multiplier: 2, RateMicros: 9000}
	prices.SelfHostedRateMicros = 1000
	body, _ := json.Marshal(map[string]any{"version": 0, "prices": prices})
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(body)); rec.Code != http.StatusOK {
		t.Fatalf("put = %d: %s", rec.Code, rec.Body)
	}
	after := getCost(t, s, "/api/cost")
	if after.PricesVersion != 1 || before.PricesVersion != 0 {
		t.Fatalf("versions %d -> %d", before.PricesVersion, after.PricesVersion)
	}
	if after.Totals.CostMicros != 4*9000+2*10000+62000 || after.Totals.SelfHostedCostMicros != 3000 || after.Totals.BillableMinutes != 4*2+4+10 {
		t.Fatalf("totals after the edit = %+v", after.Totals)
	}
}

func TestCostPricesRejectStaleVersionsAndInvalidTables(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "ci")
	good, _ := json.Marshal(map[string]any{"version": 0, "prices": cost.DefaultPrices()})
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(good)); rec.Code != http.StatusOK {
		t.Fatalf("first put = %d: %s", rec.Code, rec.Body)
	}
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(good)); rec.Code != http.StatusConflict {
		t.Fatalf("stale put = %d: %s", rec.Code, rec.Body)
	}
	bad := cost.DefaultPrices()
	bad.Classes["linux"] = cost.Rate{Multiplier: 1, RateMicros: -1}
	body, _ := json.Marshal(map[string]any{"version": 1, "prices": bad})
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(body)); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("negative rate = %d: %s", rec.Code, rec.Body)
	}
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", `{"version":1,"prices":{},"extra":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d", rec.Code)
	}
}

func TestCostPricesViewCarriesDefaultsDateAndHistory(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "ci")
	v := decode(t, do(s.Handler(), http.MethodGet, "/api/settings/cost", nil))
	if v["defaults_as_of"] != cost.DefaultsAsOf || v["defaults_source"] != cost.DefaultsSource || v["version"] != float64(0) || v["persisted"] != false {
		t.Fatalf("view = %v", v)
	}
	body, _ := json.Marshal(map[string]any{"version": 0, "prices": cost.DefaultPrices()})
	send(s.Handler(), http.MethodPut, "/api/settings/cost", string(body))
	v = decode(t, do(s.Handler(), http.MethodGet, "/api/settings/cost", nil))
	versions, _ := v["versions"].([]any)
	if len(versions) != 1 {
		t.Fatalf("versions = %v", v["versions"])
	}
}

func TestCostPricesFailClosedWhenTheAuditWriteFails(t *testing.T) {
	t.Parallel()
	s, st := costServer(t, "ci")
	st.auditErr = errors.New("audit store down")
	body, _ := json.Marshal(map[string]any{"version": 0, "prices": cost.DefaultPrices()})
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/cost", string(body)); rec.Code < 500 {
		t.Fatalf("status %d, want 5xx", rec.Code)
	}
	if s.metrics.AuditFailed.Load() != 1 {
		t.Fatalf("auditFailed = %d", s.metrics.AuditFailed.Load())
	}
	if v := getCost(t, s, "/api/cost"); v.PricesVersion != 0 {
		t.Fatalf("an unaudited edit was kept: version %d", v.PricesVersion)
	}
}

func TestCostPricesAreAdminOnlyInTeamMode(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	if got := f.get("/api/settings/cost", nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", got)
	}
	if got := f.get("/api/settings/cost", carol).Code; got != http.StatusNotFound {
		t.Fatalf("contractor: %d", got)
	}
	if got := f.get("/api/settings/cost", alice).Code; got != http.StatusOK {
		t.Fatalf("admin: %d", got)
	}
}

func TestCostCSVExportsRollupsAndNeutralisesFormulaNames(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "=HYPERLINK(1)")
	rec := do(s.Handler(), http.MethodGet, "/api/cost?format=csv", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	if lines[0] != "dimension,day,repo,workflow,runner,jobs,minutes,billable_minutes,cost_usd,self_hosted_minutes,self_hosted_cost_usd" {
		t.Fatalf("header = %q", lines[0])
	}
	if lines[1] != "total,,,,,5,7,18,0.106000,3,0.000000" {
		t.Fatalf("total row = %q", lines[1])
	}
	body := rec.Body.String()
	if !strings.Contains(body, "'=HYPERLINK(1)") || strings.Contains(body, ",=HYPERLINK") {
		t.Fatalf("workflow cell not neutralised:\n%s", body)
	}
	for _, dim := range []string{"\nrepository,", "\nworkflow,", "\nrunner,", "\nday,2026-12-18,"} {
		if !strings.Contains(body, dim) {
			t.Errorf("missing %q rows", strings.TrimSpace(dim))
		}
	}
}

func TestCostEndpointRejectsBadInput(t *testing.T) {
	t.Parallel()
	s, _ := costServer(t, "ci")
	for target, want := range map[string]int{
		"/api/cost?ref=main":      http.StatusBadRequest,
		"/api/cost?until=bad":     http.StatusBadRequest,
		"/api/cost?format=xml":    http.StatusBadRequest,
		"/api/cost?repo=x/y":      http.StatusNotFound,
		"/api/cost?org=bad%20o":   http.StatusBadRequest,
		"/api/cost?format=csv&x=": http.StatusOK,
	} {
		if got := do(s.Handler(), http.MethodGet, target, nil).Code; got != want {
			t.Errorf("%s = %d, want %d", target, got, want)
		}
	}
}

func TestDatabaseValidatorAcceptsTheDefaultsAndRefusesBadRates(t *testing.T) {
	t.Parallel()
	check := settingsapi.Validators(func(string) string { return "" })[settings.KeyCost]
	if check == nil {
		t.Fatal("no validator for the cost key")
	}
	good, _ := json.Marshal(cost.DefaultPrices())
	if err := check(settings.GlobalScope, good); err != nil {
		t.Fatalf("defaults refused: %v", err)
	}
	if err := check(settings.GlobalScope, []byte(`{"currency":"USD","classes":{"linux":{"multiplier":1,"rate_micros":-3}}}`)); err == nil {
		t.Fatal("negative rate accepted")
	}
}
