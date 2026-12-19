package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/oidc"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

type vtcSource struct {
	model.Source
	runs map[int64][]model.VTCRun
}

func (v vtcSource) RunTests(_ context.Context, _ string, id int64, _ []string) (model.RunTests, error) {
	recs := v.runs[id]
	return model.RunTests{Cases: []model.TestCase{{Suite: "ex/a", Name: "TestOne", DurationS: 0.2, Status: model.TestPassed, Source: model.SourceVTC, Retries: 2, Cached: id == 2}}, Artifacts: 1, VTC: recs}, nil
}

func vtcServer(t *testing.T) http.Handler {
	t.Helper()
	hub := newFakeHub()
	hub.views = map[int64]model.RunView{}
	at := time.Unix(1700000000, 0)
	recs := map[int64][]model.VTCRun{}
	for i, branch := range []string{"main", "main", "feature"} {
		id := int64(i + 1)
		hub.runs["o/r"] = append(hub.runs["o/r"], model.RunSummary{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", Branch: branch, Status: model.StatusCompleted, CreatedAt: at.Add(time.Duration(i) * time.Minute)})
		hub.views[id] = model.RunView{Run: model.Run{RunRef: model.RunRef{Provider: "github", Repo: "o/r", ID: id, Attempt: 1}, Workflow: "ci", Branch: branch, CreatedAt: at}}
		recs[id] = []model.VTCRun{
			{ID: "r", Kind: "shard", Task: "unit", ShardIndex: 0, ShardOf: 2, WallMS: 9000, CacheUnits: 4, CacheHits: 3, CacheSavedMS: 700, Start: at, Units: []model.VTCUnit{{Key: "ex/a TestOne", MS: 100 * id, Pass: true}}},
			{ID: "r2", Kind: "shard", Task: "unit", ShardIndex: 1, ShardOf: 2, WallMS: 3000, CacheUnits: 4, Start: at},
		}
	}
	srv := New(Deps{
		Hub: hub, Store: &fakeStore{}, Source: vtcSource{runs: recs}, UI: testUI,
		Now: func() time.Time { return at.Add(time.Hour) },
	}, Options{Mode: core.ModeLocal, Repos: []string{"o/r"}})
	return srv.Handler()
}

func TestTestsReportCarriesVTCCacheAndShardBalance(t *testing.T) {
	t.Parallel()
	rep := getJSON[model.TestsReport](t, vtcServer(t), "/api/tests?repo=o/r")
	v := rep.VTC
	if v.Records != 6 || v.Runs != 3 || v.CacheUnits != 24 || v.CacheHits != 9 || v.SavedMS != 2100 {
		t.Fatalf("vtc = %+v", v)
	}
	if len(v.Shards) == 0 || v.Shards[0].Shards != 2 || v.Shards[0].Balance != 1.5 {
		t.Fatalf("shards = %+v", v.Shards)
	}
	if len(rep.Slowest) == 0 || !rep.Slowest[0].VTC || rep.Slowest[0].Retries != 6 || rep.Slowest[0].Cached != 1 {
		t.Fatalf("slowest = %+v", rep.Slowest)
	}
}

func TestTimingsServesTheVTCFileOfOneBranch(t *testing.T) {
	t.Parallel()
	h := vtcServer(t)
	rec := do(h, http.MethodGet, "/api/tests/timings?repo=o/r&branch=main&step=unit", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("code=%d type=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	want := "{\n  \"schema\": 2,\n  \"keep\": 5,\n  \"step\": \"unit\",\n  \"units\": {\n    \"ex/a TestOne\": {\"samples\":[{\"ms\":150,\"at\":\"2023-11-14T22:13:20Z\",\"pass\":true}]}\n  }\n}\n"
	if rec.Body.String() != want {
		t.Fatalf("body = %q", rec.Body)
	}
	if rec.Header().Get("X-Timing-Records") != "4" {
		t.Fatalf("records header = %q", rec.Header().Get("X-Timing-Records"))
	}
}

func TestTimingsRejectsMissingAndUnreadableRepos(t *testing.T) {
	t.Parallel()
	h := vtcServer(t)
	if code := do(h, http.MethodGet, "/api/tests/timings", nil).Code; code != http.StatusBadRequest {
		t.Fatalf("no repo = %d", code)
	}
	if code := do(h, http.MethodGet, "/api/tests/timings?repo=o/other", nil).Code; code != http.StatusNotFound {
		t.Fatalf("other repo = %d", code)
	}
	if code := do(h, http.MethodGet, "/api/tests/timings?repo=..%2Fx", nil).Code; code != http.StatusNotFound {
		t.Fatalf("bad repo = %d", code)
	}
}

func TestTimingsFollowTheCallersOwnGitHubReadAccess(t *testing.T) {
	t.Parallel()
	f, c := govViewer(t)
	rec := do(f.h, http.MethodGet, "/api/tests/timings?repo=o/web", govWrite(c, ""))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"schema": 2`) {
		t.Fatalf("viewer = %d %s", rec.Code, rec.Body)
	}
	if code := do(f.h, http.MethodGet, "/api/tests/timings?repo=o/hidden", govWrite(c, "")).Code; code != http.StatusNotFound {
		t.Fatalf("not allowlisted = %d", code)
	}
	blind := newBindingFixture(t, []rbac.Binding{{Provider: "github", GitHubOrg: "acme", Role: "viewer"}}, "o/web")
	blind.setMember(auth.Membership{Orgs: []string{"acme"}}, nil)
	bc := login(t, blind.authFixture, blind.h)
	if code := do(blind.h, http.MethodGet, "/api/tests/timings?repo=o/web", govWrite(bc, "")).Code; code != http.StatusNotFound {
		t.Fatalf("no github read = %d", code)
	}
}

func timingsOIDCServer(t *testing.T, js *jwksServer) (http.Handler, *fakeStore) {
	t.Helper()
	f := newAuthFixture(t)
	st := &fakeStore{}
	v := &oidc.OIDCVerifier{Issuer: js.URL, Audience: "mitoshi", Now: func() time.Time { return oidcNow }}
	policy := rbac.BindingsPolicy()
	s := newTestServer(t, newFakeHub(), st, Options{
		Mode: core.ModeServer, Auth: f.auth, OIDC: v, Repos: []string{"o/*"}, SecureCookies: true, Policy: policy,
		Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: policy},
	})
	return s.Handler(), st
}

func getBearer(h http.Handler, target, token string) *httptest.ResponseRecorder {
	return do(h, http.MethodGet, target, func(r *http.Request) {
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
	})
}

func TestTimingsAcceptTheJobOIDCTokenOfThatRepositoryOnly(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	h, st := timingsOIDCServer(t, js)
	base := goodClaims(js.URL)
	good := mint(t, a, "kid-a", base)
	for name, tc := range map[string]struct {
		token, target string
		code          int
	}{
		"valid token for the repository": {good, "/api/tests/timings?repo=o/r", http.StatusOK},
		"token of another repository":    {good, "/api/tests/timings?repo=o/other", http.StatusNotFound},
		"repository case differs":        {good, "/api/tests/timings?repo=O/R", http.StatusOK},
		"token for a repo off the list":  {mint(t, a, "kid-a", with(base, "repository", "evil/r")), "/api/tests/timings?repo=evil/r", http.StatusNotFound},
		"wrong audience":                 {mint(t, a, "kid-a", with(base, "aud", "other")), "/api/tests/timings?repo=o/r", http.StatusUnauthorized},
		"expired":                        {mint(t, a, "kid-a", with(base, "exp", oidcNow.Add(-time.Hour).Unix())), "/api/tests/timings?repo=o/r", http.StatusUnauthorized},
		"garbage token":                  {"not.a.jwt", "/api/tests/timings?repo=o/r", http.StatusUnauthorized},
		"no credential":                  {"", "/api/tests/timings?repo=o/r", http.StatusUnauthorized},
	} {
		if code := getBearer(h, tc.target, tc.token).Code; code != tc.code {
			t.Errorf("%s: %d, want %d", name, code, tc.code)
		}
	}
	if code := getBearer(h, "/api/tests?repo=o/r", good).Code; code != http.StatusUnauthorized {
		t.Errorf("the token must open nothing but the timings: %d", code)
	}
	rec := getBearer(h, "/api/tests/timings?repo=o/r", good)
	if !strings.Contains(rec.Body.String(), `"schema": 2`) {
		t.Fatalf("body = %s", rec.Body)
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	var audited bool
	for _, e := range st.audits {
		audited = audited || (e.Action == "timings.oidc" && e.Target == "o/r" && e.Actor == "github-actions/o/r")
	}
	if !audited {
		t.Fatalf("no timings.oidc audit row: %+v", st.audits)
	}
}

func TestTimingsOIDCIsRateLimitedPerRepository(t *testing.T) {
	t.Parallel()
	a, _ := testKeys(t)
	js := newJWKS(t, jwk("kid-a", &a.PublicKey))
	h, _ := timingsOIDCServer(t, js)
	good := mint(t, a, "kid-a", goodClaims(js.URL))
	limited := 0
	for range 40 {
		if getBearer(h, "/api/tests/timings?repo=o/r", good).Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 {
		t.Fatal("no request was rate limited")
	}
}
