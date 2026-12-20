package auth

import (
	"net/http"
	"testing"

	"github.com/versatile-sh/mitoshi/internal/model"
	"github.com/versatile-sh/mitoshi/internal/server/rbac"
)

func TestTokenIdentityScopesAreACeilingOnActions(t *testing.T) {
	t.Parallel()
	reads := []rbac.Action{rbac.ActionReadRuns, rbac.ActionReadSamples, rbac.ActionReadAnalysis, rbac.ActionExport, rbac.ActionUseAI}
	admins := []rbac.Action{rbac.ActionAdminAudit, rbac.ActionAdminAccess, rbac.ActionAdminSettings, rbac.ActionAdminAI}
	for _, tc := range []struct {
		scopes       []string
		reads, admin bool
	}{
		{[]string{model.ScopeRead}, true, false},
		{[]string{model.ScopeIngest}, false, false},
		{[]string{model.ScopeAdmin}, true, true},
		{[]string{model.ScopeRead, model.ScopeIngest}, true, false},
	} {
		id := TokenIdentity{Scopes: tc.scopes}
		for _, a := range reads {
			if id.AllowsAction(a) != tc.reads {
				t.Errorf("%v %s = %v", tc.scopes, a, !tc.reads)
			}
		}
		for _, a := range admins {
			if id.AllowsAction(a) != tc.admin {
				t.Errorf("%v %s = %v", tc.scopes, a, !tc.admin)
			}
		}
	}
}

func TestTokenIdentityRepoLimits(t *testing.T) {
	t.Parallel()
	open := TokenIdentity{}
	if !open.AllowsRepo("any/thing") {
		t.Error("no limits must allow every repository")
	}
	id := TokenIdentity{Repos: []string{"acme/*", "other/api"}}
	for repo, want := range map[string]bool{"acme/web": true, "ACME/Web": true, "other/api": true, "other/web": false, "acmex/web": false} {
		if got := id.AllowsRepo(repo); got != want {
			t.Errorf("%s = %v, want %v", repo, got, want)
		}
	}
}

func TestTokenIdentityRequestGate(t *testing.T) {
	t.Parallel()
	read := TokenIdentity{Scopes: []string{model.ScopeRead}}
	admin := TokenIdentity{Scopes: []string{model.ScopeAdmin}}
	ingest := TokenIdentity{Scopes: []string{model.ScopeIngest}}
	for _, tc := range []struct {
		id           TokenIdentity
		method, path string
		want         bool
	}{
		{read, http.MethodGet, "/api/runs", true},
		{read, http.MethodPost, "/api/runs", false},
		{read, http.MethodGet, "/api/admin/access", false},
		{admin, http.MethodPut, "/api/admin/access/bindings", true},
		{admin, http.MethodGet, "/api/tokens", false},
		{admin, http.MethodPost, "/api/tokens", false},
		{admin, http.MethodDelete, "/api/tokens/abc", false},
		{ingest, http.MethodGet, "/api/runs", false},
		{admin, http.MethodGet, "/api/admin/tokens", false},
		{admin, http.MethodDelete, "/api/admin/tokens/x", false},
		{admin, http.MethodGet, "/api/admin/service-accounts", false},
		{admin, http.MethodPut, "/api/admin/service-accounts/ci", false},
		{admin, http.MethodDelete, "/api/admin/service-accounts/ci", false},
		{admin, http.MethodPost, "/api/admin/service-accounts/ci/tokens", false},
		{admin, http.MethodGet, "/api/admin/access", true},
	} {
		if got := tc.id.AllowsRequest(tc.method, tc.path); got != tc.want {
			t.Errorf("%v %s %s = %v, want %v", tc.id.Scopes, tc.method, tc.path, got, tc.want)
		}
	}
}

func TestTokenIdentityNeverActsOnGitHub(t *testing.T) {
	t.Parallel()
	for _, scopes := range [][]string{{model.ScopeRead}, {model.ScopeIngest}, {model.ScopeAdmin}, {model.ScopeAdmin, model.ScopeRead}} {
		if (TokenIdentity{Scopes: scopes}).AllowsAction(rbac.ActionActGitHub) {
			t.Errorf("%v reached act_github", scopes)
		}
	}
}
