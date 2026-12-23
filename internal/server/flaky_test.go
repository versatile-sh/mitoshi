package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/core"
)

type reportSource struct {
	model.Source
	cases map[int64][]model.TestCase
}

func (r reportSource) RunTests(_ context.Context, _ string, id int64, _ []string) (model.RunTests, error) {
	return model.RunTests{Cases: r.cases[id], Artifacts: 1}, nil
}

var flakySince = time.Unix(1700000000, 0)

func flakyServer(t *testing.T) (http.Handler, *fakeStore) {
	t.Helper()
	hub := newFakeHub()
	hub.views = map[int64]model.RunView{}
	cases := map[int64][]model.TestCase{}
	at := flakySince
	for i, run := range []struct {
		sha    string
		status model.TestStatus
	}{{"a", model.TestFailed}, {"a", model.TestPassed}, {"b", model.TestPassed}, {"c", model.TestFailed}, {"c", model.TestPassed}} {
		id := int64(i + 1)
		created := at.Add(time.Duration(i) * time.Minute)
		ended := created.Add(10 * time.Minute)
		hub.runs["o/r"] = append(hub.runs["o/r"], model.RunSummary{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", Status: model.StatusCompleted, CreatedAt: at})
		hub.views[id] = model.RunView{Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", SHA: run.sha, CreatedAt: created, CompletedAt: &ended}}
		cases[id] = []model.TestCase{
			{Suite: "pkg", Name: "TestWobbly", Status: run.status},
			{Suite: "pkg", Name: "TestSteady", Status: model.TestPassed},
		}
	}
	st := &fakeStore{}
	srv := New(Deps{
		Hub: hub, Store: st, Source: reportSource{cases: cases}, UI: testUI,
		Now: func() time.Time { return at.Add(time.Hour) },
	}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	return srv.Handler(), st
}

func getJSON[T any](t *testing.T, h http.Handler, target string) T {
	t.Helper()
	rec := do(h, http.MethodGet, target, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", target, rec.Code, rec.Body)
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFlakyRanksHistoryAndQuarantineEndToEnd(t *testing.T) {
	t.Parallel()
	h, st := flakyServer(t)
	rep := getJSON[model.FlakyReport](t, h, "/api/flaky")
	if len(rep.Tests) != 1 || rep.Tests[0].Name != "TestWobbly" || rep.Tests[0].Flips != 2 || rep.Tests[0].SHAs != 3 {
		t.Fatalf("ranking = %+v", rep.Tests)
	}
	if rep.Coverage.RunsWithReports != 5 {
		t.Errorf("coverage = %+v", rep.Coverage)
	}
	one := getJSON[model.FlakyReport](t, h, "/api/flaky?repo=o/r")
	if len(one.Tests) != 1 {
		t.Fatalf("per repository ranking = %+v", one.Tests)
	}
	hist := getJSON[model.FlakyHistory](t, h, "/api/flaky/history?repo=o/r&suite=pkg&name=TestWobbly")
	if len(hist.Observations) != 5 || hist.Observations[0].RunID != 5 || !hist.Observations[0].Flip {
		t.Fatalf("history = %+v", hist.Observations)
	}
	if created := flakySince.Add(4 * time.Minute); !hist.Observations[0].At.Equal(created) || !one.Tests[0].LastSeen.Equal(created) {
		t.Errorf("the newest result is at %v and was last seen at %v, not when its run was created", hist.Observations[0].At, one.Tests[0].LastSeen)
	}
	if code := do(h, http.MethodGet, "/api/flaky/history?repo=o/r", nil).Code; code != http.StatusBadRequest {
		t.Errorf("history without a name: %d", code)
	}
	if code := do(h, http.MethodGet, "/api/flaky?repo=o/other", nil).Code; code != http.StatusNotFound {
		t.Errorf("unknown repository: %d", code)
	}

	put := `{"repo":"o/r","suite":"pkg","name":"TestWobbly","reason":"tracked in an issue"}`
	if code, body := doBody(h, http.MethodPut, "/api/flaky/quarantine", put, nil); code != http.StatusCreated {
		t.Fatalf("quarantine: %d %s", code, body)
	}
	if code, _ := doBody(h, http.MethodPut, "/api/flaky/quarantine", put, nil); code != http.StatusOK {
		t.Errorf("repeating the quarantine must be idempotent: %d", code)
	}
	if got := govEntries(st, "flaky.quarantine"); len(got) != 2 || got[0].Actor != "local" || got[0].Target != "o/r" || !strings.Contains(got[0].Detail, "test=TestWobbly") {
		t.Fatalf("audit = %+v", got)
	}
	rep = getJSON[model.FlakyReport](t, h, "/api/flaky")
	if len(rep.Tests) != 0 || len(rep.Quarantined) != 1 || !rep.Quarantined[0].Quarantined || rep.Quarantined[0].Quarantine.Reason != "tracked in an issue" || rep.Quarantined[0].Flips != 2 {
		t.Fatalf("after quarantine = %+v", rep)
	}
	list := getJSON[map[string][]model.QuarantineEntry](t, h, "/api/flaky/quarantine")
	if len(list["quarantined"]) != 1 {
		t.Fatalf("list = %+v", list)
	}
	if code, body := doBody(h, http.MethodDelete, "/api/flaky/quarantine", `{"repo":"o/r","suite":"pkg","name":"TestWobbly"}`, nil); code != http.StatusNoContent {
		t.Fatalf("lift: %d %s", code, body)
	}
	if code, _ := doBody(h, http.MethodDelete, "/api/flaky/quarantine", `{"repo":"o/r","suite":"pkg","name":"TestWobbly"}`, nil); code != http.StatusNotFound {
		t.Errorf("lifting twice: %d", code)
	}
	if len(govEntries(st, "flaky.unquarantine")) != 2 {
		t.Errorf("unquarantine audit = %+v", govEntries(st, "flaky.unquarantine"))
	}
	if rep = getJSON[model.FlakyReport](t, h, "/api/flaky"); len(rep.Tests) != 1 || len(rep.Quarantined) != 0 {
		t.Fatalf("after lift = %+v", rep)
	}
}

func TestAQuarantineEndsAndSaysSo(t *testing.T) {
	t.Parallel()
	h, st := flakyServer(t)
	now := time.Unix(1700000000, 0).Add(time.Hour).UTC()
	until := now.Add(48 * time.Hour)
	put := func(reason, until string) (int, model.QuarantineEntry) {
		code, body := doBody(h, http.MethodPut, "/api/flaky/quarantine", `{"repo":"o/r","suite":"pkg","name":"TestWobbly","stack":"go","reason":"`+reason+`","until":`+until+`}`, nil)
		var e model.QuarantineEntry
		if err := json.Unmarshal([]byte(body), &e); err != nil {
			t.Fatal(err)
		}
		return code, e
	}
	code, first := put("a race", `"`+until.Format(time.RFC3339)+`"`)
	if code != http.StatusCreated || first.Until == nil || !first.Until.Equal(until) || first.Stack != "go" || first.Expired {
		t.Fatalf("put: %d %+v", code, first)
	}
	if got := govEntries(st, "flaky.quarantine"); !strings.Contains(got[0].Detail, "until="+until.Format(time.RFC3339)) {
		t.Errorf("audit = %+v", got)
	}
	if code, second := put("still a race", "null"); code != http.StatusOK || second.Until != nil || second.Reason != "still a race" || !second.At.Equal(first.At) {
		t.Errorf("a change keeps the day it began: %d %+v, first %+v", code, second, first)
	}
	over := first
	over.Until = new(now)
	if _, err := st.PutQuarantine(t.Context(), over); err != nil {
		t.Fatal(err)
	}
	rep := getJSON[model.FlakyReport](t, h, "/api/flaky")
	if len(rep.Tests) != 1 || rep.Tests[0].Quarantined || rep.Tests[0].Quarantine == nil || !rep.Tests[0].Quarantine.Expired {
		t.Errorf("a test whose quarantine ended is ranked again and says so: %+v", rep.Tests)
	}
	if len(rep.Quarantined) != 1 || rep.Quarantined[0].Quarantined || !rep.Quarantined[0].Quarantine.Expired {
		t.Errorf("a quarantine that ended stays in the list: %+v", rep.Quarantined)
	}
	if list := getJSON[map[string][]model.QuarantineEntry](t, h, "/api/flaky/quarantine")["quarantined"]; len(list) != 1 || !list[0].Expired {
		t.Errorf("list = %+v", list)
	}
}

func TestQuarantineRefusesBadBodiesAndASilentAuditLog(t *testing.T) {
	t.Parallel()
	h, st := flakyServer(t)
	for name, body := range map[string]string{
		"until past":  `{"repo":"o/r","name":"T","until":"2020-01-01T00:00:00Z"}`,
		"until late":  `{"repo":"o/r","name":"T","until":"2099-01-01T00:00:00Z"}`,
		"until text":  `{"repo":"o/r","name":"T","until":"tomorrow"}`,
		"no repo":     `{"suite":"p","name":"T"}`,
		"no name":     `{"repo":"o/r","suite":"p"}`,
		"multi line":  `{"repo":"o/r","name":"T","reason":"a\nb"}`,
		"unknown key": `{"repo":"o/r","name":"T","admin":true}`,
		"long reason": `{"repo":"o/r","name":"T","reason":"` + strings.Repeat("x", model.MaxQuarantineReason+1) + `"}`,
	} {
		if code, _ := doBody(h, http.MethodPut, "/api/flaky/quarantine", body, nil); code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", name, code)
		}
	}
	if code, _ := doBody(h, http.MethodPut, "/api/flaky/quarantine", `{"repo":"o/elsewhere","name":"T"}`, nil); code != http.StatusNotFound {
		t.Errorf("repository outside the allowlist: %d", code)
	}
	st.mu.Lock()
	st.auditErr = errors.New("audit down")
	st.mu.Unlock()
	if code, _ := doBody(h, http.MethodPut, "/api/flaky/quarantine", `{"repo":"o/r","suite":"p","name":"T"}`, nil); code != http.StatusInternalServerError {
		t.Errorf("a failed audit write must fail the request: %d", code)
	}
	if es, _ := st.ListQuarantine(context.Background(), "o/r"); len(es) != 0 {
		t.Errorf("nothing may be saved without its audit entry: %+v", es)
	}
}

func TestQuarantineIsAdminOnlyInTeamMode(t *testing.T) {
	t.Parallel()
	body := `{"repo":"o/web","suite":"p","name":"T","reason":"x"}`
	f, c := govAdmin(t)
	if code, b := doBody(f.h, http.MethodPut, "/api/flaky/quarantine", body, govWrite(c, govOrigin)); code != http.StatusCreated {
		t.Fatalf("admin: %d %s", code, b)
	}
	if got := govEntries(f.st, "flaky.quarantine"); len(got) != 1 || got[0].Actor == "" {
		t.Fatalf("audit = %+v", got)
	}
	if code, _ := doBody(f.h, http.MethodDelete, "/api/flaky/quarantine", body, govWrite(nil, govOrigin)); code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", code)
	}
	if code, _ := doBody(f.h, http.MethodDelete, "/api/flaky/quarantine", body, govWrite(c, "https://evil.example")); code != http.StatusForbidden {
		t.Errorf("foreign origin: %d", code)
	}
	v, vc := govViewer(t)
	if code, _ := doBody(v.h, http.MethodPut, "/api/flaky/quarantine", body, govWrite(vc, govOrigin)); code != http.StatusNotFound {
		t.Errorf("viewer: %d, want 404", code)
	}
	if code, _ := doBody(v.h, http.MethodDelete, "/api/flaky/quarantine", body, govWrite(vc, govOrigin)); code != http.StatusNotFound {
		t.Errorf("viewer delete: %d, want 404", code)
	}
	if es, _ := v.st.ListQuarantine(context.Background(), "o/web"); len(es) != 0 {
		t.Errorf("a viewer quarantined a test: %+v", es)
	}
	if code := v.get("/api/flaky/quarantine?repo=o/web", vc); code != http.StatusOK {
		t.Errorf("a viewer may read the quarantine: %d", code)
	}
}
