package server

import (
	"net/http"
	"testing"
	"time"

	"github.com/versatile-sh/mitoshi/internal/discover"
	"github.com/versatile-sh/mitoshi/internal/orgscope"
	"github.com/versatile-sh/mitoshi/internal/server/auth"
	"github.com/versatile-sh/mitoshi/internal/server/core"
	"github.com/versatile-sh/mitoshi/internal/server/guard"
	"github.com/versatile-sh/mitoshi/internal/server/secrets"
	"github.com/versatile-sh/mitoshi/internal/server/settingsapi"
	"github.com/versatile-sh/mitoshi/internal/settings"
)

func orgHooks(finder *discover.Finder, pinnedBy string) *settingsapi.Hooks {
	return &settingsapi.Hooks{
		OrgScope:    orgscope.New(settings.NewMemory(nil), finder, nil),
		OrgPinnedBy: pinnedBy,
		OrgOwners: func(*http.Request, *auth.Session) (discover.Owners, error) {
			return discover.Owners{List: []discover.Owner{{Login: "acme", Repos: 3}, {Login: "ana", Repos: 1}}}, nil
		},
	}
}

func TestOrgsLocalFlowListsOwnersAndSavesTheChoice(t *testing.T) {
	t.Parallel()
	finder := discover.New(discover.Options{})
	s, _ := newSettingsServer(t, orgHooks(finder, ""), Options{Mode: core.ModeLocal})
	v := decode(t, send(s.Handler(), http.MethodGet, "/api/settings/orgs", ""))
	if v["chosen"] != false || v["pinned"] != false || len(v["owners"].([]any)) != 2 {
		t.Fatalf("view = %v", v)
	}
	rec := send(s.Handler(), http.MethodPut, "/api/settings/orgs", `{"version":0,"owners":["Acme"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("put = %d: %s", rec.Code, rec.Body)
	}
	v = decode(t, rec)
	if v["chosen"] != true || v["version"] != float64(1) || len(v["selected"].([]any)) != 1 || !finder.InScope("acme/x") || finder.InScope("ana/x") {
		t.Fatalf("saved = %v", v)
	}
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/orgs", `{"version":0,"owners":[]}`); rec.Code != http.StatusConflict {
		t.Fatalf("stale = %d", rec.Code)
	}
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/orgs", `{"version":1,"owners":["bad owner"]}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid = %d", rec.Code)
	}
}

func TestOrgsPinnedScopeIsReadOnlyWithItsReason(t *testing.T) {
	t.Parallel()
	finder := discover.New(discover.Options{Orgs: []string{"acme"}})
	s, _ := newSettingsServer(t, orgHooks(finder, "the --org flag of this server"), Options{Mode: core.ModeLocal})
	v := decode(t, send(s.Handler(), http.MethodGet, "/api/settings/orgs", ""))
	if v["pinned"] != true || v["pinned_reason"] != "the --org flag of this server" {
		t.Fatalf("view = %v", v)
	}
	if rec := send(s.Handler(), http.MethodPut, "/api/settings/orgs", `{"version":0,"owners":["ana"]}`); rec.Code != http.StatusConflict {
		t.Fatalf("pinned put = %d", rec.Code)
	}
}

func TestOrgsAreNotFoundWithoutDiscovery(t *testing.T) {
	t.Parallel()
	s, _ := newSettingsServer(t, &settingsapi.Hooks{}, Options{Mode: core.ModeLocal})
	if rec := send(s.Handler(), http.MethodGet, "/api/settings/orgs", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get = %d", rec.Code)
	}
}

func TestOrgsAreAdminOnlyAndAuditedInTeamMode(t *testing.T) {
	t.Parallel()
	f := newSSOFixtureWith(t, ssoSystemPolicy)
	finder := discover.New(discover.Options{})
	srv := New(Deps{Hub: f.hub, UI: testUI, Store: f.store, Settings: orgHooks(finder, ""), Now: func() time.Time { return f.now }}, Options{
		Mode: core.ModeServer, Auth: f.auth, Authz: &guard.PolicyAuthorizer{Auth: f.auth, Policy: f.policy}, Policy: f.policy,
		Repos: []string{"o/*"}, SecureCookies: true, SCIMToken: secrets.Fixed(ssoScimToken),
	})
	f.h = srv.Handler()
	alice := f.signIn(t, "alice", []string{"platform"}, "alice")
	carol := f.signIn(t, "carol", []string{"contractors"}, "carol")
	if got := f.get("/api/settings/orgs", nil).Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", got)
	}
	if got := f.get("/api/settings/orgs", carol).Code; got != http.StatusNotFound {
		t.Fatalf("contractor: %d", got)
	}
	if got := f.get("/api/settings/orgs", alice).Code; got != http.StatusOK {
		t.Fatalf("admin: %d", got)
	}
	if finder.Orgs() != nil {
		t.Fatalf("a read changed the scope")
	}
}
